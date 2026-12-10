package m360

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
)

// dlrPayload holds the fields of the documented delivery-report payload (§4.4) that the adapter
// uses; the whole report is kept as Raw. status_code is documented as an integer; error_code is
// documented as an integer but sent as "" in the sample, so both are read leniently.
type dlrPayload struct {
	TransID    string          `json:"transid"`
	Channel    string          `json:"channel"`
	StatusCode json.RawMessage `json:"status_code"`
	ErrorCode  json.RawMessage `json:"error_code"`
}

// Documented SMS status codes (§4.4) and their normalized meaning (decision G9-2).
const (
	smsStatusAcknowledged = 8  // "acknowledged by the telco provider": delivered (G9-2)
	smsStatusRejected     = 16 // rejected by the telco provider: undelivered
	smsStatusExpired      = 34 // expired: undelivered, provider-reported expiry
)

// maxReportBytes bounds a delivery-report body (decision G9-4).
const maxReportBytes = 64 << 10

// Run implements provider.Provider: it serves the delivery-report webhook on DLRListenAddr until
// ctx is done, passing each report to sink. Without a listen address it only waits for ctx.
func (a *Adapter) Run(ctx context.Context, sink provider.ReceiptSink) error {
	if a.cfg.DLRListenAddr == "" {
		<-ctx.Done()
		return nil
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", a.cfg.DLRListenAddr)
	if err != nil {
		return fmt.Errorf("m360: listen for delivery reports on %s: %w", a.cfg.DLRListenAddr, err)
	}
	srv := &http.Server{
		Handler:           a.ReportHandler(sink),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       reportTimeout,
		WriteTimeout:      reportTimeout + time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("m360: delivery-report webhook: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reportTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close() // force-close remaining connections; the error is not actionable
		}
		if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("m360: delivery-report webhook: %w", err)
		}
		return nil
	}
}

// ReportHandler returns the delivery-report webhook handler. It is exported so that tests and the
// M360-compatible simulator's end-to-end tests can mount it on their own server.
func (a *Adapter) ReportHandler(sink provider.ReceiptSink) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+DLRPathPrefix+"{token}", func(w http.ResponseWriter, r *http.Request) {
		a.handleReport(w, r, sink)
	})
	return mux
}

func (a *Adapter) handleReport(w http.ResponseWriter, r *http.Request, sink provider.ReceiptSink) {
	if !a.sourceAllowed(r.RemoteAddr) || !a.tokenValid(r.PathValue("token")) {
		// Answer like an unknown path, so the endpoint does not confirm that the prefix exists.
		a.counters.refused.Add(1)
		http.NotFound(w, r)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		a.counters.refused.Add(1)
		writeAnswer(w, http.StatusUnsupportedMediaType)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReportBytes))
	if err != nil {
		a.counters.refused.Add(1)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeAnswer(w, http.StatusRequestEntityTooLarge)
			return
		}
		writeAnswer(w, http.StatusBadRequest)
		return
	}
	receipt, store, err := parseReport(raw)
	if err != nil {
		a.counters.refused.Add(1)
		writeAnswer(w, http.StatusBadRequest)
		return
	}
	if !store {
		// A report the platform cannot map (another channel, an undocumented status). Acknowledged
		// so M360 does not retry it, and counted (G9-10).
		a.counters.ignored.Add(1)
		a.logger.Warn("M360 delivery report acknowledged but not stored (unmapped channel or status)", "provider", ID)
		writeAnswer(w, http.StatusOK)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	if err := sink.Deliver(ctx, ID, receipt); err != nil {
		// Not stored: answer with an error so that M360 retries (up to 3 times, §4.4).
		a.counters.sinkFailures.Add(1)
		a.logger.Error("could not store an M360 delivery report; M360 may retry it", "provider", ID, "error", err.Error())
		writeAnswer(w, http.StatusServiceUnavailable)
		return
	}
	a.counters.stored.Add(1)
	writeAnswer(w, http.StatusOK)
}

// parseReport validates a report and normalizes it. store is false for a well-formed report that
// cannot be mapped to a receipt.
func parseReport(raw []byte) (receipt provider.Receipt, store bool, err error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var p dlrPayload
	if err := dec.Decode(&p); err != nil {
		return provider.Receipt{}, false, err
	}
	if dec.More() {
		return provider.Receipt{}, false, errors.New("trailing data")
	}
	if p.TransID == "" || len(p.TransID) > 255 {
		return provider.Receipt{}, false, errors.New("missing or invalid transid")
	}
	code, ok := lenientInt(p.StatusCode)
	if !ok {
		return provider.Receipt{}, false, errors.New("missing or invalid status_code")
	}
	if !strings.EqualFold(p.Channel, "sms") {
		return provider.Receipt{}, false, nil
	}
	var status provider.ReceiptStatus
	switch code {
	case smsStatusAcknowledged:
		status = provider.ReceiptDelivered
	case smsStatusRejected:
		status = provider.ReceiptUndelivered
	case smsStatusExpired:
		status = provider.ReceiptExpired
	default:
		return provider.Receipt{}, false, nil
	}
	providerCode := strconv.Itoa(code)
	if errCode, ok := lenientInt(p.ErrorCode); ok && errCode != 0 {
		providerCode += ":" + strconv.Itoa(errCode)
	}
	return provider.Receipt{
		ProviderMessageRef: p.TransID,
		IdentityKey:        p.TransID + ":" + strconv.Itoa(code),
		Status:             status,
		ProviderStatusCode: providerCode,
		// ProviderReportedAt stays empty: the time zone of "datetime" is not documented
		// (TODO(telco-confirm), decision G9-10).
		Raw: raw,
	}, true, nil
}

// lenientInt reads a JSON number or a numeric string.
func lenientInt(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		i, err := strconv.Atoi(n.String())
		return i, err == nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		i, err := strconv.Atoi(strings.TrimSpace(s))
		return i, err == nil
	}
	return 0, false
}

// tokenValid compares the path token in constant time (hashing first makes the comparison
// independent of the token's length).
func (a *Adapter) tokenValid(token string) bool {
	if a.cfg.DLRToken == "" {
		return false
	}
	got := sha256.Sum256([]byte(token))
	want := sha256.Sum256([]byte(a.cfg.DLRToken))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

// sourceAllowed checks the TCP peer against the optional allowlist.
func (a *Adapter) sourceAllowed(remoteAddr string) bool {
	if len(a.cfg.DLRAllowedSources) == 0 {
		return true
	}
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return false
	}
	addr := ap.Addr().Unmap()
	for _, p := range a.cfg.DLRAllowedSources {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// writeAnswer writes the documented answer shape: {"code":200,"name":"OK"} or an error with the
// standard status text.
func writeAnswer(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	body := map[string]any{"code": status, "name": http.StatusText(status)}
	if status != http.StatusOK {
		body["message"] = http.StatusText(status)
	}
	_ = json.NewEncoder(w).Encode(body) // the client may have gone; nothing to do
}
