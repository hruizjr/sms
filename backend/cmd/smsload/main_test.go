package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
)

func TestCheckTarget(t *testing.T) {
	t.Parallel()
	tests := []struct {
		url         string
		allowRemote bool
		ok          bool
	}{
		{"http://127.0.0.1:8080", false, true},
		{"http://localhost:8080/", false, true},
		{"http://[::1]:8080", false, true},
		{"http://127.0.0.2:8080", false, true},
		{"http://192.0.2.10:8080", false, false},
		{"https://api.example.com", false, false},
		{"https://api.example.com", true, true},
		{"http://127.0.0.1:8080/v1/messages", false, false},
		{"ftp://127.0.0.1", false, false},
		{"http://user:pass@127.0.0.1:8080", false, false},
		{"127.0.0.1:8080", false, false},
	}
	for _, tc := range tests {
		if err := checkTarget(tc.url, tc.allowRemote); (err == nil) != tc.ok {
			t.Errorf("checkTarget(%q, %v) = %v, want ok %v", tc.url, tc.allowRemote, err, tc.ok)
		}
	}
}

func TestParseFlags(t *testing.T) {
	t.Parallel()
	if _, err := parseFlags([]string{"-keys", "k.txt", "-rate", "375", "-duration", "15m"}); err != nil {
		t.Errorf("valid flags: %v", err)
	}
	for _, args := range [][]string{
		{},
		{"-keys", "k.txt", "-rate", "0"},
		{"-keys", "k.txt", "-duration", "3h"},
		{"-keys", "k.txt", "-workers", "0"},
		{"-keys", "k.txt", "-url", "http://203.0.113.5:8080"},
	} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%v) accepted", args)
		}
	}
}

func TestReadKeys(t *testing.T) {
	t.Parallel()
	keys, err := readKeys(strings.NewReader("# synthetic\n\n  key-one  \nkey-two\n"))
	if err != nil || len(keys) != 2 || keys[0] != "key-one" || keys[1] != "key-two" {
		t.Errorf("readKeys = %v, %v", keys, err)
	}
	if _, err := readKeys(strings.NewReader("# nothing\n")); err == nil {
		t.Error("an empty keys file was accepted")
	}
}

// Every destination is a synthetic "delivered" number of the simulator, and the bodies average 1.3 segments.
func TestRequestsAreSyntheticAndAverageOnePointThreeSegments(t *testing.T) {
	t.Parallel()
	segments := 0
	for i := range 1000 {
		to, body := request(i)
		if !strings.HasPrefix(to, simulator.SyntheticRangePrefix) || simulator.ScenarioFor(to) != simulator.ScenarioDelivered {
			t.Fatalf("request %d goes to %s, not a synthetic delivered number", i, to)
		}
		segments += messaging.Segment(body).Segments
	}
	if segments != 1300 {
		t.Errorf("1000 requests have %d segments, want 1300", segments)
	}
}

func TestSummarize(t *testing.T) {
	t.Parallel()
	var results []result
	for i := 1; i <= 100; i++ {
		results = append(results, result{status: 202, latency: time.Duration(i) * time.Millisecond})
	}
	results = append(results, result{status: 429, latency: time.Millisecond}, result{})
	r := summarize(105, 2*time.Second, 3, results)
	if r.sent != 102 || r.byStatus[202] != 100 || r.byStatus[429] != 1 || r.failed != 1 || r.lateDispatches != 3 {
		t.Errorf("summary %+v", r)
	}
	if r.p50 != 50*time.Millisecond || r.p99 != 99*time.Millisecond || r.maxLatency != 100*time.Millisecond {
		t.Errorf("percentiles p50 %s p99 %s max %s", r.p50, r.p99, r.maxLatency)
	}
	var out bytes.Buffer
	if err := r.write(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "HTTP 202: 100") {
		t.Errorf("report:\n%s", out.String())
	}
}
