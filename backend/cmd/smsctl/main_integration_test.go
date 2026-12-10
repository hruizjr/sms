//go:build integration

package main

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

func TestIntegrationBootstrapIssuesAWorkingKeyAndRevokes(t *testing.T) {
	t.Parallel()
	roles := dbtest.NewMigratedDatabase(t)
	cfg := roles.App
	lookup := func(key string) (string, bool) {
		switch key {
		case config.EnvDBName:
			return cfg.Name, true
		case config.EnvDBUser:
			return cfg.User, true
		case config.EnvDBPassword:
			return cfg.Password.Reveal(), true
		case config.EnvAppEnv:
			return "test", true
		}
		return os.LookupEnv(key)
	}
	smsctlIn := func(stdin string, args ...string) (int, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := run(context.Background(), args, lookup, strings.NewReader(stdin), &out, &errOut)
		if strings.Contains(out.String()+errOut.String(), cfg.Password.Reveal()) {
			t.Fatal("smsctl printed the database password")
		}
		return code, out.String() + errOut.String()
	}
	smsctl := func(args ...string) (int, string) {
		t.Helper()
		return smsctlIn("", args...)
	}

	code, out := smsctl("bootstrap", "--name", "Local Demo Co", "--sender-id", "EXAMPLECO")
	if code != exitOK {
		t.Fatalf("bootstrap: %d %s", code, out)
	}
	tenantID := regexp.MustCompile(`tenant: ([0-9a-f-]{36}) \(active\)`).FindStringSubmatch(out)
	token := regexp.MustCompile(`(?m)^(smsk_\S+)$`).FindStringSubmatch(out)
	keyID := regexp.MustCompile(`api key id: (\S+)`).FindStringSubmatch(out)
	if tenantID == nil || token == nil || keyID == nil || !strings.Contains(out, "sender ID approved: EXAMPLECO") {
		t.Fatalf("bootstrap output: %s", out)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := database.Open(ctx, cfg, "sms-smsctl-test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// The sender ID approval is in the organization's audit log, as the system actor via smsctl.
	tid, err := tenancy.ParseID(tenantID[1])
	if err != nil {
		t.Fatal(err)
	}
	var approval string
	if err := db.InTenantTx(ctx, tid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT actor_type || ' ' || (details->>'sender_id') || ' ' || (details->>'via') FROM security_audit_events
			WHERE tenant_id = $1 AND action = 'sender_id.approve'`, tid.String()).Scan(&approval)
	}); err != nil || approval != "system EXAMPLECO smsctl" {
		t.Errorf("sender ID approval event = %q, %v; want %q", approval, err, "system EXAMPLECO smsctl")
	}

	keys := apikey.NewService(db)
	p, err := keys.Authenticate(ctx, token[1])
	if err != nil || !p.Has(apikey.ScopeMessagesSend) || !p.Has(apikey.ScopeMessagesRead) {
		t.Fatalf("issued key: %+v, %v", p, err)
	}

	if code, out = smsctl("api-key", "list", "--tenant", tenantID[1]); code != exitOK || !strings.Contains(out, keyID[1]) || strings.Contains(out, token[1]) {
		t.Errorf("api-key list: %d %s", code, out)
	}
	if code, out = smsctl("api-key", "revoke", "--tenant", tenantID[1], "--key-id", keyID[1]); code != exitOK {
		t.Fatalf("revoke: %d %s", code, out)
	}
	if _, err := keys.Authenticate(ctx, token[1]); err == nil {
		t.Error("revoked key still authenticates")
	}
	if code, out = smsctl("message", "trace", "--tenant", tenantID[1], "--message-id", "msg_00000000000000000000000000"); code != exitError {
		t.Errorf("trace of an unknown message: %d %s", code, out)
	}
	if code, _ = smsctl("api-key", "create"); code != exitUsage {
		t.Errorf("missing --tenant: exit %d, want usage", code)
	}

	// Portal users: a generated password printed once, or one read from standard input.
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	code, out = smsctl("portal-user", "create", "--tenant", tenantID[1], "--email", "Owner@Example.invalid", "--role", "owner")
	password := regexp.MustCompile(`(?m)^([0-9a-z]{32})$`).FindStringSubmatch(out)
	if code != exitOK || password == nil || !strings.Contains(out, "portal user: owner@example.invalid (role owner)") {
		t.Fatalf("portal-user create: %d %s", code, out)
	}
	if _, err := accounts.Login(ctx, "owner@example.invalid", password[1]); err != nil {
		t.Errorf("sign-in with the printed password: %v", err)
	}
	const typed = "a typed password 123"
	if code, out = smsctlIn(typed+"\n", "portal-user", "create", "--tenant", tenantID[1], "--email", "viewer@example.invalid", "--role", "viewer", "--password-stdin"); code != exitOK || strings.Contains(out, typed) {
		t.Fatalf("portal-user create --password-stdin: %d %s", code, out)
	}
	if _, err := accounts.Login(ctx, "viewer@example.invalid", typed); err != nil {
		t.Errorf("sign-in with the password from standard input: %v", err)
	}
	if code, out = smsctlIn("short\n", "portal-user", "create", "--tenant", tenantID[1], "--email", "weak@example.invalid", "--role", "viewer", "--password-stdin"); code != exitError {
		t.Errorf("weak password accepted: %d %s", code, out)
	}
	if code, out = smsctl("portal-user", "create", "--tenant", tenantID[1], "--email", "x@example.invalid", "--role", "admin"); code != exitError {
		t.Errorf("unknown role accepted: %d %s", code, out)
	}
	if code, out = smsctl("portal-user", "list", "--tenant", tenantID[1]); code != exitOK ||
		!strings.Contains(out, "owner@example.invalid\towner\tactive") || !strings.Contains(out, "viewer@example.invalid\tviewer") || strings.Contains(out, "argon2") {
		t.Errorf("portal-user list: %d %s", code, out)
	}
	if code, out = smsctl("portal-user", "revoke-sessions", "--tenant", tenantID[1], "--email", "owner@example.invalid"); code != exitOK || !strings.Contains(out, "1 session(s) of owner@example.invalid revoked") {
		t.Errorf("portal-user revoke-sessions: %d %s", code, out)
	}
	if code, out = smsctl("portal-user", "unlock", "--tenant", tenantID[1], "--email", "owner@example.invalid"); code != exitOK {
		t.Errorf("portal-user unlock: %d %s", code, out)
	}
}

func TestIntegrationRateLimitAndQuotaCommands(t *testing.T) {
	t.Parallel()
	roles := dbtest.NewMigratedDatabase(t)
	cfg := roles.App
	lookup := func(key string) (string, bool) {
		switch key {
		case config.EnvDBName:
			return cfg.Name, true
		case config.EnvDBUser:
			return cfg.User, true
		case config.EnvDBPassword:
			return cfg.Password.Reveal(), true
		case config.EnvAppEnv:
			return "test", true
		}
		return os.LookupEnv(key)
	}
	smsctl := func(args ...string) (int, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := run(context.Background(), args, lookup, strings.NewReader(""), &out, &errOut)
		return code, out.String() + errOut.String()
	}
	code, out := smsctl("bootstrap", "--name", "Limits Co", "--sender-id", "EXAMPLECO")
	tenantID := regexp.MustCompile(`tenant: ([0-9a-f-]{36}) \(active\)`).FindStringSubmatch(out)
	keyID := regexp.MustCompile(`api key id: (\S+)`).FindStringSubmatch(out)
	if code != exitOK || tenantID == nil || keyID == nil {
		t.Fatalf("bootstrap: %d %s", code, out)
	}
	tid := tenantID[1]

	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"rate-limit", "show", "--tenant", tid}, exitOK, []string{"organization\tsubmit\t20/s\tcapacity 100\tdefault", "organization\tread\t20/s\tcapacity 100\tdefault"}},
		{[]string{"rate-limit", "show", "--tenant", tid, "--key-id", keyID[1]}, exitOK, []string{"submit\t10/s\tcapacity 50\tdefault"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--operation", "submit", "--rate", "5", "--capacity", "25"}, exitOK, []string{"organization submit rate limit updated"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--operation", "submit", "--rate", "5", "--capacity", "25"}, exitOK, []string{"unchanged"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--key-id", keyID[1], "--operation", "read", "--rate", "2", "--capacity", "4"}, exitOK, []string{"updated"}},
		{[]string{"rate-limit", "show", "--tenant", tid}, exitOK, []string{"submit\t5/s\tcapacity 25\toverride"}},
		{[]string{"rate-limit", "reset", "--tenant", tid, "--operation", "submit"}, exitOK, []string{"updated"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--operation", "submit", "--rate", "0", "--capacity", "25"}, exitError, []string{"requests per second must be from 1"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--operation", "submit", "--rate", "5", "--capacity", "0"}, exitError, []string{"capacity must be from 1"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--operation", "submit", "--rate", "5"}, exitUsage, []string{"--rate and --capacity are required"}},
		{[]string{"rate-limit", "set", "--tenant", tid, "--operation", "write", "--rate", "5", "--capacity", "5"}, exitUsage, []string{"--operation must be submit or read"}},
		{[]string{"quota", "show", "--tenant", tid}, exitOK, []string{"daily messages\tnone", "monthly segments\tnone"}},
		{[]string{"quota", "set", "--tenant", tid, "--daily-messages", "100", "--monthly-segments", "5000"}, exitOK, []string{"quotas updated", "daily messages\t100", "monthly segments\t5000", "monthly messages\tnone"}},
		{[]string{"quota", "set", "--tenant", tid, "--daily-messages", "none"}, exitOK, []string{"daily messages\tnone", "monthly segments\t5000"}},
		{[]string{"quota", "set", "--tenant", tid, "--daily-messages", "0"}, exitError, []string{"a quota must be from 1"}},
		{[]string{"quota", "set", "--tenant", tid, "--daily-messages", "lots"}, exitUsage, []string{"must be a whole number or none"}},
		{[]string{"quota", "set", "--tenant", tid}, exitUsage, []string{"name at least one quota"}},
		{[]string{"usage", "show", "--tenant", tid}, exitOK, []string{"0 messages\t0 segments", "quota segments per month\t0 of 5000"}},
	} {
		code, out := smsctl(tc.args...)
		if code != tc.code {
			t.Errorf("smsctl %v: exit %d, want %d: %s", tc.args, code, tc.code, out)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("smsctl %v: output missing %q: %s", tc.args, w, out)
			}
		}
	}

	// Each change is in the organization's audit log, as the system actor via smsctl; refusals and
	// unchanged values are not.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := database.Open(ctx, cfg, "sms-smsctl-test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id, err := tenancy.ParseID(tid)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	if err := db.InTenantTx(ctx, id, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT action || ' ' || actor_type || ' ' || (details->>'via') FROM security_audit_events
			WHERE tenant_id = $1 AND action IN ('rate_limit.update', 'rate_limit.reset', 'quota.update') ORDER BY occurred_at, id`, id.String())
		if err != nil {
			return err
		}
		actions, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"rate_limit.update system smsctl", "rate_limit.update system smsctl", "rate_limit.reset system smsctl",
		"quota.update system smsctl", "quota.update system smsctl"}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Errorf("audit events %v, want %v", actions, want)
	}
}

// The platform-wide opt-out list (Phase 4 Group 11, G11-5) is maintained only with smsctl.
func TestIntegrationPlatformOptOutCommands(t *testing.T) {
	t.Parallel()
	roles := dbtest.NewMigratedDatabase(t)
	cfg := roles.App
	lookup := func(key string) (string, bool) {
		switch key {
		case config.EnvDBName:
			return cfg.Name, true
		case config.EnvDBUser:
			return cfg.User, true
		case config.EnvDBPassword:
			return cfg.Password.Reveal(), true
		case config.EnvAppEnv:
			return "test", true
		}
		return os.LookupEnv(key)
	}
	smsctl := func(args ...string) (int, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := run(context.Background(), args, lookup, strings.NewReader(""), &out, &errOut)
		return code, out.String() + errOut.String()
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"platform-opt-out", "add", "--phone-number", "09000000002,+639000000001,09000000002"}, exitOK, "2 added, 0 already listed"},
		{[]string{"platform-opt-out", "add", "--phone-number", "+639000000001"}, exitOK, "0 added, 1 already listed"},
		{[]string{"platform-opt-out", "add", "--phone-number", "12345"}, exitUsage, "E.164"},
		{[]string{"platform-opt-out", "add"}, exitUsage, "--phone-number is required"},
		{[]string{"platform-opt-out", "list"}, exitOK, "+639000000001\t"},
		{[]string{"platform-opt-out", "list", "--after", "+639000000001"}, exitOK, "+639000000002\t"},
		{[]string{"platform-opt-out", "list", "--limit", "0"}, exitUsage, "--limit"},
		{[]string{"platform-opt-out", "remove", "--phone-number", "0900 000 0001"}, exitOK, "removed"},
		{[]string{"platform-opt-out", "remove", "--phone-number", "+639000000001"}, exitError, "not on the platform opt-out list"},
		{[]string{"platform-opt-out", "purge"}, exitUsage, "unknown command"},
	} {
		code, out := smsctl(tc.args...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("smsctl %v = %d %q, want %d containing %q", tc.args, code, out, tc.code, tc.want)
		}
	}
	if _, out := smsctl("platform-opt-out", "list"); strings.Contains(out, "+639000000001") || !strings.Contains(out, "+639000000002") {
		t.Errorf("list after removal: %q", out)
	}
}
