// Command smsload is a load generator for development and testing only (Phase 4 Group 14, decision log §32,
// G14-7). It submits synthetic messages to the public API (POST /v1/messages) at a fixed rate for a fixed time
// through a bounded pool of workers, and reports the responses and the acceptance latency.
//
// Safety:
//   - it refuses an API address that is not on the loopback interface unless -allow-remote is given;
//   - every destination is in the simulator's synthetic range (+639000000000 to +639000000009, the "delivered"
//     scenario), so nothing could reach a real person even through a real provider;
//   - API keys are read from a file (one per line; requests use them in turn) and are never printed.
//
// Dispatch throughput and queueing delay are measured from the database, not by this tool (tests/load/README.md).
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Synthetic message bodies. Three in ten requests use the two-segment body, so a run averages 1.3 segments per
// message (G14-6).
const (
	shortBody = "Your verification code is 000000. It expires in 5 minutes. Do not share this code with anyone."
	longBody  = "Store notice: your order 000000 has been packed and will be handed to the courier today. " +
		"Track it in the app with the order number. Delivery usually takes two to three working days within " +
		"Metro Manila and three to five days elsewhere. Reply STOP to opt out of store notices."
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "smsload:", err)
		os.Exit(1)
	}
}

type options struct {
	baseURL     string
	keysFile    string
	sender      string
	rate        float64
	duration    time.Duration
	workers     int
	timeout     time.Duration
	allowRemote bool
}

func parseFlags(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("smsload", flag.ContinueOnError)
	fs.StringVar(&o.baseURL, "url", "http://127.0.0.1:8080", "public API base URL")
	fs.StringVar(&o.keysFile, "keys", "", "file with one API key per line (required; never printed)")
	fs.StringVar(&o.sender, "sender", "EXAMPLECO", "approved sender ID of the keys' organizations")
	fs.Float64Var(&o.rate, "rate", 10, "requests per second")
	fs.DurationVar(&o.duration, "duration", 10*time.Second, "how long to send")
	fs.IntVar(&o.workers, "workers", 64, "most requests in flight")
	fs.DurationVar(&o.timeout, "timeout", 10*time.Second, "timeout of one request")
	fs.BoolVar(&o.allowRemote, "allow-remote", false, "allow an API address that is not on the loopback interface")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	switch {
	case o.keysFile == "":
		return o, errors.New("-keys is required")
	case o.rate <= 0 || o.rate > 100000:
		return o, errors.New("-rate must be greater than 0 and at most 100000")
	case o.duration <= 0 || o.duration > 2*time.Hour:
		return o, errors.New("-duration must be greater than 0 and at most 2h")
	case o.workers < 1 || o.workers > 4096:
		return o, errors.New("-workers must be from 1 to 4096")
	case o.timeout <= 0:
		return o, errors.New("-timeout must be greater than 0")
	}
	return o, checkTarget(o.baseURL, o.allowRemote)
}

// checkTarget accepts an http(s) URL without a path; its host must be a loopback address or "localhost" unless
// remote targets are allowed. Host names are not resolved.
func checkTarget(raw string, allowRemote bool) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("-url must be an http or https URL without a path, such as http://127.0.0.1:8080; got %q", raw)
	}
	if allowRemote {
		return nil
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("-url host %q is not on the loopback interface; pass -allow-remote only for a development environment", host)
}

// readKeys reads one API key per line, ignoring blank lines and lines starting with '#'.
func readKeys(r io.Reader) ([]string, error) {
	var keys []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		keys = append(keys, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errors.New("the keys file has no API key")
	}
	return keys, nil
}

// request returns the destination and body of request number i.
func request(i int) (to, body string) {
	to = fmt.Sprintf("+63900000000%d", i%10)
	if i%10 < 3 {
		return to, longBody
	}
	return to, shortBody
}

// result is the outcome of one request.
type result struct {
	status  int // 0 when the request failed before a response
	latency time.Duration
}

// report summarizes the results of a run.
type report struct {
	planned, sent  int
	elapsed        time.Duration
	byStatus       map[int]int
	failed         int
	p50, p90, p99  time.Duration
	maxLatency     time.Duration
	lateDispatches int
}

func summarize(planned int, elapsed time.Duration, late int, results []result) report {
	r := report{planned: planned, sent: len(results), elapsed: elapsed, byStatus: map[int]int{}, lateDispatches: late}
	var latencies []time.Duration
	for _, res := range results {
		if res.status == 0 {
			r.failed++
			continue
		}
		r.byStatus[res.status]++
		latencies = append(latencies, res.latency)
	}
	slices.Sort(latencies)
	r.p50, r.p90, r.p99 = percentile(latencies, 50), percentile(latencies, 90), percentile(latencies, 99)
	if len(latencies) > 0 {
		r.maxLatency = latencies[len(latencies)-1]
	}
	return r
}

// percentile returns the p-th percentile (nearest rank) of sorted values, or 0 when there are none.
func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := (p*len(sorted) + 99) / 100
	return sorted[min(max(rank, 1), len(sorted))-1]
}

func (r report) write(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "planned %d requests, sent %d in %s (%.1f/s)\n", r.planned, r.sent, r.elapsed.Round(time.Millisecond),
		float64(r.sent)/max(r.elapsed.Seconds(), 1e-9))
	codes := make([]int, 0, len(r.byStatus))
	for c := range r.byStatus {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	for _, c := range codes {
		fmt.Fprintf(&b, "  HTTP %d: %d\n", c, r.byStatus[c])
	}
	fmt.Fprintf(&b, "  failed without a response: %d\n", r.failed)
	fmt.Fprintf(&b, "  requests that started late (all workers busy): %d\n", r.lateDispatches)
	fmt.Fprintf(&b, "acceptance latency: p50 %s, p90 %s, p99 %s, max %s\n",
		r.p50.Round(time.Microsecond), r.p90.Round(time.Microsecond), r.p99.Round(time.Microsecond), r.maxLatency.Round(time.Microsecond))
	_, err := io.WriteString(w, b.String())
	return err
}

func run(args []string, out io.Writer) error {
	o, err := parseFlags(args)
	if err != nil {
		return err
	}
	f, err := os.Open(o.keysFile)
	if err != nil {
		return fmt.Errorf("open keys file: %w", err)
	}
	keys, err := readKeys(f)
	_ = f.Close() // read-only file: a close error cannot lose data
	if err != nil {
		return fmt.Errorf("read keys file: %w", err)
	}
	var runID [6]byte
	if _, err := rand.Read(runID[:]); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client := &http.Client{Timeout: o.timeout, Transport: &http.Transport{
		MaxIdleConns: o.workers, MaxIdleConnsPerHost: o.workers, IdleConnTimeout: 30 * time.Second,
	}}
	defer client.CloseIdleConnections()
	endpoint := strings.TrimSuffix(o.baseURL, "/") + "/v1/messages"
	prefix := "load-" + hex.EncodeToString(runID[:]) + "-"

	planned := int(o.rate * o.duration.Seconds())
	if _, err := fmt.Fprintf(out, "sending %d requests at %.1f/s for %s to %s with %d API key(s), %d workers\n",
		planned, o.rate, o.duration, endpoint, len(keys), o.workers); err != nil {
		return err
	}

	jobs := make(chan int, o.workers)
	results := make([]result, 0, planned)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range o.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				res := send(ctx, client, endpoint, keys[i%len(keys)], prefix, o.sender, i)
				mu.Lock()
				results = append(results, res)
				mu.Unlock()
			}
		}()
	}

	start := time.Now()
	interval := time.Duration(float64(time.Second) / o.rate)
	late := 0
	timer := time.NewTimer(0)
	defer timer.Stop()
schedule:
	for i := range planned {
		due := start.Add(time.Duration(i) * interval)
		if wait := time.Until(due); wait > 0 {
			timer.Reset(wait)
			select {
			case <-ctx.Done():
				break schedule
			case <-timer.C:
			}
		}
		select {
		case jobs <- i:
		default:
			// Every worker is busy and the queue is full: the request starts late.
			late++
			select {
			case jobs <- i:
			case <-ctx.Done():
				break schedule
			}
		}
	}
	close(jobs)
	wg.Wait()
	return summarize(planned, time.Since(start), late, results).write(out)
}

// send submits request number i and returns its outcome. The response body is read and discarded; it is
// never printed.
func send(ctx context.Context, client *http.Client, endpoint, key, prefix, sender string, i int) result {
	to, body := request(i)
	payload, err := json.Marshal(map[string]string{"to": to, "sender_id": sender, "body": body})
	if err != nil {
		return result{}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return result{}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("%s%d", prefix, i))
	began := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return result{}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20)) // drained only to reuse the connection
	_ = resp.Body.Close()                                        // read-only response: nothing to lose
	return result{status: resp.StatusCode, latency: time.Since(began)}
}
