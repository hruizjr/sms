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

	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Prepaid credits (Phase 4 Group 13, G13-6) are administered only with smsctl: rate versions, top-ups with a unique
// reference and adjustments with a reason, each audited.
func TestIntegrationBillingCommands(t *testing.T) {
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
	code, out := smsctl("bootstrap", "--name", "Billing Co", "--sender-id", "EXAMPLECO")
	tenantID := regexp.MustCompile(`tenant: ([0-9a-f-]{36}) \(active\)`).FindStringSubmatch(out)
	if code != exitOK || tenantID == nil || !strings.Contains(out, "billing: no rate and no credit yet") {
		t.Fatalf("bootstrap: %d %s", code, out)
	}
	tid := tenantID[1]

	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"billing", "show", "--tenant", tid}, exitOK, []string{"rate\tnot configured", "available\tPHP 0.0000",
			"reserved\tPHP 0.0000", "ledger\t0 entries, consistent"}},
		{[]string{"billing", "set-rate", "--tenant", tid, "--rate", "0.35"}, exitOK, []string{"rate set: PHP 0.3500 per segment"}},
		{[]string{"billing", "set-rate", "--tenant", tid, "--rate", "0.3575"}, exitOK, []string{"rate set: PHP 0.3575 per segment"}},
		{[]string{"billing", "set-rate", "--tenant", tid, "--rate", "0"}, exitError, []string{"invalid rate"}},
		{[]string{"billing", "set-rate", "--tenant", tid, "--rate", "100.0001"}, exitError, []string{"invalid rate"}},
		{[]string{"billing", "set-rate", "--tenant", tid, "--rate", "0.12345"}, exitUsage, []string{"at most 4 decimals"}},
		{[]string{"billing", "set-rate", "--tenant", tid, "--rate", "1e2"}, exitUsage, []string{"at most 4 decimals"}},
		{[]string{"billing", "set-rate", "--tenant", tid}, exitUsage, []string{"--rate is required"}},
		{[]string{"billing", "top-up", "--tenant", tid, "--amount", "1000", "--reference", "OR-0001"}, exitOK,
			[]string{"topped up PHP 1000.0000: available PHP 1000.0000, reserved PHP 0.0000"}},
		{[]string{"billing", "top-up", "--tenant", tid, "--amount", "5", "--reference", "OR-0001"}, exitError,
			[]string{"already used", "nothing was added"}},
		{[]string{"billing", "top-up", "--tenant", tid, "--amount", "-5", "--reference", "OR-0002"}, exitError, []string{"invalid amount"}},
		{[]string{"billing", "top-up", "--tenant", tid, "--amount", "5"}, exitUsage, []string{"--reference is required"}},
		{[]string{"billing", "top-up", "--tenant", tid, "--amount", "5", "--reference", " padded"}, exitError, []string{"invalid reference or reason"}},
		{[]string{"billing", "adjust", "--tenant", tid, "--amount", "-0.5", "--reason", "Goodwill correction"}, exitOK,
			[]string{"adjusted PHP -0.5000: available PHP 999.5000"}},
		{[]string{"billing", "adjust", "--tenant", tid, "--amount", "-2000", "--reason", "Too much"}, exitError,
			[]string{"larger than the available balance", "nothing was changed"}},
		{[]string{"billing", "adjust", "--tenant", tid, "--amount", "0", "--reason", "Nothing"}, exitError, []string{"invalid amount"}},
		{[]string{"billing", "adjust", "--tenant", tid, "--amount", "1"}, exitUsage, []string{"--reason is required"}},
		{[]string{"billing", "show", "--tenant", tid}, exitOK, []string{"rate\tPHP 0.3575 per segment", "available\tPHP 999.5000",
			"ledger\t2 entries, consistent", "\ttop_up\t1000.0000\tavailable 1000.0000\treserved 0.0000\tOR-0001",
			"\tadjustment\t-0.5000\tavailable 999.5000\treserved 0.0000\tGoodwill correction"}},
		{[]string{"billing", "show", "--tenant", tid, "--limit", "1"}, exitOK, []string{"older entries not shown"}},
		{[]string{"billing", "show"}, exitUsage, []string{"--tenant is required"}},
		{[]string{"billing", "refund", "--tenant", tid}, exitUsage, []string{"unknown command billing refund"}},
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

	// Each change is in the organization's audit log, as the system actor via smsctl, with its details; refusals are
	// not.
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
	var events []string
	if err := db.InTenantTx(ctx, id, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT action || ' ' || actor_type || ' ' || (details->>'via') || ' ' ||
				coalesce(details->>'billing_rate', '') || '/' || coalesce(details->>'previous_billing_rate', '') || '/' ||
				coalesce(details->>'billing_amount', '') || '/' || coalesce(details->>'billing_reference', '') || '/' ||
				coalesce(details->>'billing_reason', '')
			FROM security_audit_events WHERE tenant_id = $1 AND action LIKE 'billing.%' ORDER BY occurred_at, id`, id.String())
		if err != nil {
			return err
		}
		events, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"billing.rate_set system smsctl 0.3500////",
		"billing.rate_set system smsctl 0.3575/0.3500///",
		"billing.top_up system smsctl //1000.0000/OR-0001/",
		"billing.adjust system smsctl //-0.5000//Goodwill correction",
	}
	if strings.Join(events, "\n") != strings.Join(want, "\n") {
		t.Errorf("audit events:\n%s\nwant:\n%s", strings.Join(events, "\n"), strings.Join(want, "\n"))
	}
}
