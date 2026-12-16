// Command admin runs the platform administration API (Phase 4 Group 8, decision log §25).
//
// It serves /admin/v1 (contracts/openapi/admin-api-v1.yaml), /healthz and /readyz on its own listener,
// and Prometheus metrics on a separate, loopback-only listener. It is a separate executable from the API
// (G8-18): it connects as the sms_admin database role and refuses to start, or to use any connection, if
// the role is not exactly sms_admin or is unsafe (database.RequireAdministrationRole). It never serves the
// public API or the client portal API.
//
// Usage:
//
//	admin [serve]
//	admin bootstrap --email EMAIL [--operator NAME] [--reference REF]
//	admin mfa-rekey
//
// "serve" (the default) runs the admin API until SIGINT or SIGTERM.
//
// "bootstrap" creates the first Super Admin, invited, and prints its single-use setup link (24 hours) on
// standard output only (G8-42, G8-48). It connects with the bootstrap role's own credentials
// (DB_USER=sms_admin_bootstrap), never with the runtime sms_admin credentials, and it is refused once any
// administrator exists. The operator and the deployment or change reference are recorded as declared,
// unverified values (G8-43); both are required in production.
//
// "mfa-rekey" re-encrypts every TOTP secret stored under an older key version with the current
// ADMIN_MFA_ENCRYPTION_KEY (TD-8). Run it after a key rotation, then remove the old key from
// ADMIN_MFA_ENCRYPTION_PREVIOUS_KEYS.
//
// Production (G8-24, G8-77, Batch 3 closure §7): admin functionality is enabled in production only with an
// audit-export attestation embedded at build by the protected release job and signed by a key pinned in
// internal/auditattest. No key is pinned and no attestation exists yet, so every command refuses to run
// with APP_ENV=production. Attestation environment variables are refused in production.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/auditattest"
	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/httpserver"
	"github.com/hruizjr/sms/backend/internal/observability"
	"github.com/hruizjr/sms/backend/internal/passwordhash"
)

// Build values, set only by the protected release job with -ldflags "-X main.attestationBundle=... -X
// main.attestationStatementID=..." (Batch 3 closure §7). attestationBundle is the statement bundle in
// standard base64. They are empty in every other build.
var (
	attestationBundle      string
	attestationStatementID string
)

// attestationEnvPrefix: no environment variable may supply or override the attestation in production.
const attestationEnvPrefix = "ADMIN_AUDIT_EXPORT_"

// Background intervals.
const (
	throttleCleanupInterval = 5 * time.Minute
	gaugeInterval           = time.Minute
	// sharingInterval: how often the sender ID sharing operations are resumed and expired authorizations swept.
	sharingInterval   = 30 * time.Second
	backgroundTimeout = 30 * time.Second
)

func main() {
	// In development and test, settings missing from the environment come from backend/.env, as the role of the
	// subcommand (sms_admin_bootstrap for bootstrap, sms_admin otherwise). The file is never read in production,
	// so it can never supply an attestation variable there.
	role := config.LocalRoleAdmin
	if len(os.Args) > 1 && os.Args[1] == "bootstrap" {
		role = config.LocalRoleAdminBootstrap
	}
	lookup, fromFile, err := config.WithLocalFile(os.LookupEnv, config.LocalFileName, role)
	if err != nil {
		fmt.Fprintln(os.Stderr, "admin:", err)
		os.Exit(1)
	}
	if fromFile {
		fmt.Fprintln(os.Stderr, "admin: settings read from", config.LocalFileName)
	}
	if err := run(os.Args[1:], lookup, os.Environ(), os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "admin:", err)
		os.Exit(1)
	}
}

func run(args []string, lookup config.LookupFunc, environ []string, stdout, stderr io.Writer) error {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		if len(args) > 0 {
			return fmt.Errorf("serve takes no arguments")
		}
		return serve(lookup, environ)
	case "bootstrap":
		return bootstrap(args, lookup, environ, stdout, stderr)
	case "mfa-rekey":
		if len(args) > 0 {
			return fmt.Errorf("mfa-rekey takes no arguments")
		}
		return rekey(lookup, environ, stdout)
	default:
		return fmt.Errorf("unknown command %q (want serve, bootstrap or mfa-rekey)", cmd)
	}
}

// errProductionNotEnabled: production admin functionality needs a verified audit-export attestation.
var errProductionNotEnabled = errors.New("production admin functionality is not enabled: it requires an audit-export " +
	"attestation embedded at build and signed by a pinned key (G8-24, G8-77)")

// checkProduction refuses production unless the build carries a valid attestation for this environment.
// With no pinned key (the current state) it always refuses.
func checkProduction(env config.Environment, environ []string, now time.Time) error {
	if env != config.EnvironmentProduction {
		return nil
	}
	for _, kv := range environ {
		if strings.HasPrefix(kv, attestationEnvPrefix) {
			name, _, _ := strings.Cut(kv, "=")
			return fmt.Errorf("%s is not accepted in production: the attestation is embedded at build (Batch 3 closure §7)", name)
		}
	}
	if attestationBundle == "" || attestationStatementID == "" {
		return errProductionNotEnabled
	}
	bundle, err := base64.StdEncoding.DecodeString(attestationBundle)
	if err != nil {
		return fmt.Errorf("%w: the embedded attestation is not valid base64", errProductionNotEnabled)
	}
	p, err := auditattest.VerifyAttestation(bundle, auditattest.PinnedKeys, string(env), now)
	if err != nil {
		return fmt.Errorf("%w: %w", errProductionNotEnabled, err)
	}
	if p.Statement.StatementID != attestationStatementID {
		return fmt.Errorf("%w: the embedded statement ID does not match the attestation", errProductionNotEnabled)
	}
	// The continuous head check against the write-once store and the admin.production_enabled record
	// (closure §7) need the store and its reader, which do not exist yet (S-8). Until they do, production
	// stays refused.
	return fmt.Errorf("%w: the export store head check is not implemented (S-8)", errProductionNotEnabled)
}

func serve(lookup config.LookupFunc, environ []string) error {
	cfg, err := config.LoadAdmin(lookup)
	if err != nil {
		return err
	}
	if err := checkProduction(cfg.Env, environ, time.Now()); err != nil {
		return err
	}
	keys, err := admin.ParseMFAKeyRing(string(cfg.MFAKey), cfg.MFAKeyVersion, string(cfg.MFAPreviousKeys))
	if err != nil {
		return fmt.Errorf("invalid configuration: %s: %w", config.EnvAdminMFAEncryptionKey, err)
	}

	logger := observability.NewLogger(os.Stdout, cfg.Log, "admin")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// An explicit, non-sensitive summary: never the environment, a password, a key or a connection string.
	logger.Info("starting admin",
		"env", string(cfg.Env),
		"http_addr", cfg.HTTP.Addr,
		"origin", cfg.Origin,
		"db_host", cfg.Database.Host,
		"db_port", cfg.Database.Port,
		"db_name", cfg.Database.Name,
		"db_sslmode", string(cfg.Database.SSLMode),
		"db_max_conns", cfg.Database.MaxConns,
		"review_db_user", cfg.ReviewDatabase.User,
		"trusted_proxies", len(cfg.HTTP.Proxies.Prefixes),
		"trusted_proxies_set", cfg.HTTP.Proxies.Set,
		"mfa_key_version", keys.CurrentVersion(),
		"mfa_previous_key_versions", len(keys.Versions())-1,
		"password_hash_concurrency", cfg.PasswordHash.Concurrency,
	)

	db, err := database.Open(ctx, cfg.Database, "sms-admin", database.RequireAdministrationRole())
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
		logger.Warn("database not reachable at startup; /readyz will report not ready", "error", err.Error())
	}

	// The sender ID reviewer pool (sms_admin_review, G8-59): used only by the review queue.
	review, err := database.Open(ctx, cfg.ReviewDatabase, "sms-admin-review", database.RequireReviewRole())
	if err != nil {
		return err
	}
	defer func() {
		review.Close()
		logger.Info("review database pool closed")
	}()
	pingCtx, cancel = context.WithTimeout(ctx, cfg.ReviewDatabase.ConnectTimeout)
	err = review.Ping(pingCtx)
	cancel()
	if errors.Is(err, database.ErrUnsafeRole) {
		return err
	}
	if err != nil {
		logger.Warn("review database not reachable at startup", "error", err.Error())
	}

	metrics := observability.NewMetrics()
	adminMetrics := observability.NewAdminMetrics(metrics)
	svc, err := admin.NewService(db, keys,
		admin.WithReviewDB(review),
		admin.WithHashLimits(passwordhash.Limits{Concurrency: cfg.PasswordHash.Concurrency,
			Queue: cfg.PasswordHash.Queue, MaxWait: cfg.PasswordHash.MaxWait}),
		admin.WithRestrictedMode(cfg.Env == config.EnvironmentProduction),
		admin.WithLogger(logger),
		admin.WithMetrics(adminMetrics),
	)
	if err != nil {
		return err
	}

	// Background work owned here: throttle cleanup and the gauges. Stopped and waited for before the
	// pool is closed (deferred after db.Close, so it runs first).
	bgCtx, stopBackground := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		runBackground(bgCtx, svc, adminMetrics, logger)
	}()
	defer func() {
		stopBackground()
		wg.Wait()
	}()

	readiness := &httpserver.Readiness{}
	router := httpserver.NewAdminRouter(httpserver.AdminRouterDeps{
		Logger:         logger,
		Metrics:        metrics,
		Readiness:      readiness,
		Database:       db,
		TrustedProxies: cfg.HTTP.Proxies.Prefixes,
		Admin:          svc,
		Origin:         cfg.Origin,
		Environment:    string(cfg.Env),
	})
	server := httpserver.NewServer(httpserver.ServerConfig{
		Addr:              cfg.HTTP.Addr,
		MetricsAddr:       cfg.Metrics.Addr,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		ShutdownTimeout:   cfg.ShutdownTimeout,
	}, logger, router, metrics.Handler(), readiness)
	return server.Run(ctx)
}

// runBackground cleans up idle throttle rows and refreshes the gauges until ctx ends. A panic is
// recovered and logged so that it never takes down the API.
func runBackground(ctx context.Context, svc *admin.Service, m *observability.AdminMetrics, logger *slog.Logger) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("admin background work stopped after a panic", "panic", fmt.Sprint(r))
		}
	}()
	cleanup := time.NewTicker(throttleCleanupInterval)
	defer cleanup.Stop()
	gauges := time.NewTicker(gaugeInterval)
	defer gauges.Stop()
	sharing := time.NewTicker(sharingInterval)
	defer sharing.Stop()
	cleanupThrottles(ctx, svc, m, logger)
	refreshGauges(ctx, svc, m, logger)
	runSharing(ctx, svc, logger)
	for {
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			cleanupThrottles(ctx, svc, m, logger)
		case <-gauges.C:
			refreshGauges(ctx, svc, m, logger)
		case <-sharing.C:
			runSharing(ctx, svc, logger)
		}
	}
}

// runSharing resumes the sender ID sharing operations in progress and sweeps expired authorizations (pull request
// 8.5b, closure specification §1.1, TD-3).
func runSharing(ctx context.Context, svc *admin.Service, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, backgroundTimeout)
	defer cancel()
	if _, err := svc.RunSenderIDOperations(ctx); err != nil && ctx.Err() == nil {
		logger.Warn("sender ID sharing operations", "error", err.Error())
	}
	if n, err := svc.SweepExpiredSenderIDSharing(ctx); err != nil && ctx.Err() == nil {
		logger.Warn("sender ID sharing expiry sweep", "error", err.Error())
	} else if n > 0 {
		logger.Info("sender ID sharing authorizations expired", "sender_ids", n)
	}
}

func cleanupThrottles(ctx context.Context, svc *admin.Service, m *observability.AdminMetrics, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, backgroundTimeout)
	defer cancel()
	start := time.Now()
	r, err := svc.CleanupThrottles(ctx)
	m.ObserveThrottleCleanup(err == nil, time.Since(start), r.Sources, r.AccountSources, r.Accounts)
	if err != nil && ctx.Err() == nil {
		logger.Warn("admin throttle cleanup failed", "error", err.Error())
	}
}

func refreshGauges(ctx context.Context, svc *admin.Service, m *observability.AdminMetrics, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, backgroundTimeout)
	defer cancel()
	if n, err := svc.AccountsUnderDelay(ctx); err == nil {
		m.SetAccountsUnderDelay(n)
	} else if ctx.Err() == nil {
		logger.Warn("count accounts under delay", "error", err.Error())
	}
	if stalled, expiring, err := svc.SenderIDSharingGauges(ctx); err == nil {
		m.SetSharingGauges(stalled, expiring)
		if stalled > 0 {
			logger.Warn("sender ID sharing operations without progress for an hour", "operations", stalled)
		}
	} else if ctx.Err() == nil {
		logger.Warn("sender ID sharing gauges", "error", err.Error())
	}
	if on, err := svc.RestrictedNow(ctx); err == nil {
		m.SetRestrictedMode(on)
	} else if ctx.Err() == nil {
		logger.Warn("check restricted mode", "error", err.Error())
	}
}

func bootstrap(args []string, lookup config.LookupFunc, environ []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	fs.SetOutput(stderr)
	email := fs.String("email", "", "the first Super Admin's email address")
	operator := fs.String("operator", "", "the operator running the bootstrap (declared, unverified; required in production)")
	reference := fs.String("reference", "", "the deployment or change reference (declared, unverified; required in production)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("bootstrap: unexpected argument %q", fs.Arg(0))
	}
	if *email == "" {
		return fmt.Errorf("bootstrap: --email is required")
	}
	cfg, err := config.LoadAdminBootstrap(lookup)
	if err != nil {
		return err
	}
	if cfg.Env == config.EnvironmentProduction && (strings.TrimSpace(*operator) == "" || strings.TrimSpace(*reference) == "") {
		return fmt.Errorf("bootstrap: --operator and --reference are required in production (G8-43)")
	}
	if err := checkProduction(cfg.Env, environ, time.Now()); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, cfg.Database, "sms-admin-bootstrap", database.RequireBootstrapRole())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	link, err := admin.Bootstrap(ctx, db, admin.BootstrapInput{Email: *email,
		DeclaredOperator: strings.TrimSpace(*operator), DeclaredReference: strings.TrimSpace(*reference)}, time.Now())
	if errors.Is(err, admin.ErrAlreadyBootstrapped) {
		return fmt.Errorf("bootstrap refused: an administrator already exists; invite administrators from the admin application")
	}
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	// The setup link is a secret: printed once, on standard output only, never logged.
	_, _ = fmt.Fprintln(stdout, "First Super Admin created (invited). Its single-use setup link expires at", link.ExpiresAt.UTC().Format(time.RFC3339)+".")
	_, _ = fmt.Fprintln(stdout, "Give it to the administrator over a trusted channel; it is shown only once.")
	if cfg.Origin != "" {
		_, _ = fmt.Fprintln(stdout, "Setup link:", setupURL(cfg.Origin, link.Token))
	} else {
		_, _ = fmt.Fprintln(stdout, "Setup token:", link.Token)
	}
	return nil
}

// setupURL is the admin application's setup page with the token in the fragment, so that the token is
// never sent to a server or written to an access log.
func setupURL(origin, token string) string { return origin + "/setup#" + token }

func rekey(lookup config.LookupFunc, environ []string, stdout io.Writer) error {
	cfg, err := config.LoadAdmin(lookup)
	if err != nil {
		return err
	}
	if err := checkProduction(cfg.Env, environ, time.Now()); err != nil {
		return err
	}
	keys, err := admin.ParseMFAKeyRing(string(cfg.MFAKey), cfg.MFAKeyVersion, string(cfg.MFAPreviousKeys))
	if err != nil {
		return fmt.Errorf("invalid configuration: %s: %w", config.EnvAdminMFAEncryptionKey, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, cfg.Database, "sms-admin-rekey", database.RequireAdministrationRole())
	if err != nil {
		return err
	}
	defer db.Close()
	svc, err := admin.NewService(db, keys)
	if err != nil {
		return err
	}
	n, err := svc.Rekey(ctx)
	if err != nil {
		return fmt.Errorf("mfa-rekey (%d secrets re-encrypted before the error): %w", n, err)
	}
	_, _ = fmt.Fprintf(stdout, "mfa-rekey: %d TOTP secrets re-encrypted with key version %d\n", n, keys.CurrentVersion())
	return nil
}
