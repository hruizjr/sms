// Command dispatcher runs the messaging engine's background work (Phase 4 Group 2): it hands
// accepted messages to the configured provider, records every submission attempt and its
// classified outcome, receives and applies delivery receipts, and moves overdue messages to
// unknown. Several dispatchers may run against one database.
//
// It connects as the application role (sms_app) and refuses an unsafe role, like the API. It
// never resubmits an uncertain submission. With the simulator provider (the only one available,
// decision log §15) nothing leaves the process and no SMS is sent. It stops gracefully on SIGINT
// or SIGTERM: in-flight submissions finish, then the database pool is closed. When WEBHOOK_SECRET_KEY is set it
// also delivers status callbacks (Phase 4 Group 12, package webhook/delivery).
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/messaging/providers"
	"github.com/hruizjr/sms/backend/internal/observability"
	"github.com/hruizjr/sms/backend/internal/webhook"
	"github.com/hruizjr/sms/backend/internal/webhook/delivery"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "dispatcher:", err)
		os.Exit(1)
	}
}

func run() error {
	// In development and test, settings missing from the environment come from backend/.env (as sms_app).
	lookup, fromFile, err := config.WithLocalFile(os.LookupEnv, config.LocalFileName, config.LocalRoleApp)
	if err != nil {
		return err
	}
	cfg, err := config.Load(lookup)
	if err != nil {
		return err
	}
	logger := observability.NewLogger(os.Stdout, cfg.Log, "dispatcher")
	if fromFile {
		logger.Info("settings read from the local file", "file", config.LocalFileName)
	}

	p, err := providers.New(cfg.Provider, logger)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	caps := p.Capabilities()
	logger.Info("starting dispatcher",
		"env", string(cfg.Env),
		"db_host", cfg.Database.Host,
		"db_name", cfg.Database.Name,
		"provider", p.ID(),
		"provider_capabilities_basis", caps.Basis,
		"poll_interval", cfg.Dispatch.PollInterval.String(),
		"concurrency", cfg.Dispatch.Concurrency,
		"submit_timeout", cfg.Dispatch.SubmitTimeout.String(),
		"lease", cfg.Dispatch.Lease.String(),
		"max_attempts", cfg.Dispatch.MaxAttempts,
		"batch_size", cfg.Dispatch.BatchSize,
		"max_rate", cfg.Dispatch.MaxRate,
		"rate_burst", cfg.Dispatch.RateBurst,
		"report_window", cfg.Provider.ReportWindow().String(),
	)

	db, err := database.Open(ctx, cfg.Database, "sms-dispatcher", database.RequireApplicationRole())
	if err != nil {
		return err
	}
	defer func() {
		db.Close()
		logger.Info("database pool closed")
	}()
	pingCtx, cancel := context.WithTimeout(ctx, cfg.Database.ConnectTimeout)
	err = db.Ping(pingCtx)
	cancel()
	if errors.Is(err, database.ErrUnsafeRole) {
		return err
	}
	if err != nil {
		logger.Warn("database not reachable at startup; retrying every cycle", "error", err.Error())
	}

	d, err := messaging.NewDispatcher(db, p, messaging.DispatcherConfig{
		PollInterval:   cfg.Dispatch.PollInterval,
		BatchSize:      cfg.Dispatch.BatchSize,
		Concurrency:    cfg.Dispatch.Concurrency,
		SubmitTimeout:  cfg.Dispatch.SubmitTimeout,
		Lease:          cfg.Dispatch.Lease,
		MaxAttempts:    cfg.Dispatch.MaxAttempts,
		RetryBaseDelay: cfg.Dispatch.RetryBaseDelay,
		RetryMaxDelay:  cfg.Dispatch.RetryMaxDelay,
		MaxMessageAge:  cfg.Dispatch.MaxMessageAge,
		ReportWindow:   cfg.Provider.ReportWindow(),
		MaxRate:        cfg.Dispatch.MaxRate,
		RateBurst:      cfg.Dispatch.RateBurst,
	}, logger)
	if err != nil {
		return err
	}
	// Status callbacks (Phase 4 Group 12) are delivered by a worker of this process, owned here: it stops with
	// the dispatcher and is waited for before the database pool is closed.
	var callbacks sync.WaitGroup
	if cfg.Webhooks.Enabled() {
		cipher, err := webhook.NewCipher(cfg.Webhooks.SecretKey)
		if err != nil {
			return err
		}
		deliverer, err := delivery.New(db, cipher, delivery.Config{
			Concurrency:              cfg.Webhooks.Concurrency,
			Timeout:                  cfg.Webhooks.Timeout,
			AllowPrivateDestinations: cfg.Webhooks.AllowPrivateDestinations,
		}, logger)
		if err != nil {
			return err
		}
		if cfg.Webhooks.AllowPrivateDestinations {
			logger.Warn("status callbacks may reach private addresses (WEBHOOK_ALLOW_PRIVATE_DESTINATIONS); development only")
		}
		logger.Info("delivering status callbacks", "concurrency", cfg.Webhooks.Concurrency, "timeout", cfg.Webhooks.Timeout.String())
		ctx, cancel := context.WithCancel(ctx)
		defer func() {
			cancel()
			callbacks.Wait()
		}()
		callbacks.Add(1)
		go func() {
			defer callbacks.Done()
			defer func() {
				if r := recover(); r != nil {
					logger.Error("status callback worker panicked", "panic", fmt.Sprint(r))
				}
			}()
			if err := deliverer.Run(ctx); err != nil {
				logger.Error("status callback worker stopped", "error", err.Error())
			}
		}()
	} else {
		logger.Info("status callbacks are not configured (WEBHOOK_SECRET_KEY unset); events wait until they are")
	}

	err = d.Run(ctx)
	logger.Info("dispatcher stopped")
	return err
}
