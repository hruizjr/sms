// Command m360sim runs the M360-compatible simulator (Phase 4 Group 9, decision log §27): a local fake
// of M360's documented SMS API for development and tests. It serves POST /v4/sms/send and posts
// delivery reports to the configured webhook. It never connects to M360, never sends an SMS, and
// refuses to start with APP_ENV=production (decision log §15, S6).
//
// Configuration (environment; every value is synthetic):
//
//	M360SIM_LISTEN_ADDR   listen address (default 127.0.0.1:8090)
//	M360SIM_APP_KEY       app key the simulator accepts (required)
//	M360SIM_APP_SECRET    app secret the simulator accepts (required)
//	M360SIM_SENDER_IDS    comma-separated provisioned sender IDs (required)
//	M360SIM_REPORT_URL    delivery-report webhook URL (optional; empty sends no reports)
//	M360SIM_REPORT_DELAY  delay before a report is sent (default 1s)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider/m360/m360sim"
)

func main() {
	if err := run(os.LookupEnv); err != nil {
		fmt.Fprintln(os.Stderr, "m360sim:", err)
		os.Exit(1)
	}
}

type settings struct {
	listen string
	cfg    m360sim.Config
}

func load(lookup func(string) (string, bool)) (settings, error) {
	get := func(key, def string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return def
	}
	if strings.EqualFold(get("APP_ENV", ""), "production") {
		return settings{}, errors.New("the M360-compatible simulator cannot run with APP_ENV=production")
	}
	s := settings{listen: get("M360SIM_LISTEN_ADDR", "127.0.0.1:8090")}
	s.cfg.AppKey = get("M360SIM_APP_KEY", "")
	s.cfg.AppSecret = get("M360SIM_APP_SECRET", "")
	if s.cfg.AppKey == "" || s.cfg.AppSecret == "" {
		return settings{}, errors.New("M360SIM_APP_KEY and M360SIM_APP_SECRET are required")
	}
	for _, id := range strings.Split(get("M360SIM_SENDER_IDS", ""), ",") {
		if id = strings.TrimSpace(id); id != "" {
			s.cfg.SenderIDs = append(s.cfg.SenderIDs, id)
		}
	}
	if len(s.cfg.SenderIDs) == 0 {
		return settings{}, errors.New("M360SIM_SENDER_IDS must list at least one sender ID")
	}
	s.cfg.ReportURL = get("M360SIM_REPORT_URL", "")
	d, err := time.ParseDuration(get("M360SIM_REPORT_DELAY", "1s"))
	if err != nil || d < 0 {
		return settings{}, fmt.Errorf("M360SIM_REPORT_DELAY must be a duration such as 1s; got %q", get("M360SIM_REPORT_DELAY", ""))
	}
	s.cfg.ReportDelay = d
	return s, nil
}

func run(lookup func(string) (string, bool)) error {
	s, err := load(lookup)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sim := m360sim.New(s.cfg)
	srv := &http.Server{
		Addr:              s.listen,
		Handler:           sim.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	reports := make(chan error, 1)
	go func() { reports <- sim.Run(ctx) }()
	serve := make(chan error, 1)
	go func() { serve <- srv.ListenAndServe() }()
	logger.Info("M360-compatible simulator started (synthetic; never connects to M360)",
		"listen", s.listen, "sender_ids", len(s.cfg.SenderIDs), "reports_enabled", s.cfg.ReportURL != "")

	select {
	case err := <-serve:
		stop()
		if rerr := <-reports; rerr != nil {
			logger.Warn("report loop", "error", rerr.Error())
		}
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("shutdown", "error", err.Error())
	}
	if err := <-reports; err != nil {
		logger.Warn("report loop", "error", err.Error())
	}
	st := sim.Stats()
	logger.Info("M360-compatible simulator stopped", "reports_sent", st.ReportsSent, "reports_failed", st.ReportsFailed, "reports_dropped", st.ReportsDropped)
	return nil
}
