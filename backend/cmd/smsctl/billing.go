package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"time"

	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// billingCommands runs the prepaid credit commands (Phase 4 Group 13, decision log §31, G13-6). They have their own
// flags: --rate here is an amount of pesos per segment, not a number of requests per second. Every change is a
// ledger entry or a rate version and is recorded in the organization's audit log (system actor, via smsctl).
func (c *cli) billingCommands(ctx context.Context, cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	tenantFlag := fs.String("tenant", "", "tenant ID")
	rate := fs.String("rate", "", "price of one segment in pesos, at most 4 decimals")
	amount := fs.String("amount", "", "amount in pesos, at most 4 decimals")
	reference := fs.String("reference", "", "top-up reference (payment or receipt number)")
	reason := fs.String("reason", "", "reason for the adjustment")
	limit := fs.Int("limit", 20, "number of ledger entries to show")
	if err := fs.Parse(args); err != nil {
		return usageError{err.Error()}
	}
	if fs.NArg() > 0 {
		return usageError{"unexpected argument " + fs.Arg(0)}
	}
	if *tenantFlag == "" {
		return usageError{"--tenant is required"}
	}
	tenantID, err := tenancy.ParseID(*tenantFlag)
	if err != nil {
		return err
	}
	switch cmd {
	case "billing show":
		if *limit < 0 || *limit > 1000 {
			return usageError{"--limit must be between 0 and 1000"}
		}
		return c.showBilling(ctx, tenantID, *limit)
	case "billing set-rate":
		r, err := parsePesos("--rate", *rate)
		if err != nil {
			return err
		}
		set, err := c.billing.SetRate(ctx, tenantID, r, smsctlName)
		if err != nil {
			return err
		}
		say(c.out, "rate set: PHP %s per segment, from %s\n", set.PerSegment, set.Since.Format(time.RFC3339))
		return nil
	case "billing top-up":
		a, err := parsePesos("--amount", *amount)
		if err != nil {
			return err
		}
		if *reference == "" {
			return usageError{"--reference is required"}
		}
		b, err := c.billing.TopUp(ctx, tenantID, a, *reference, smsctlName)
		if errors.Is(err, billing.ErrReferenceUsed) {
			return errors.New("this reference was already used for a top-up of this organization; nothing was added")
		}
		if err != nil {
			return err
		}
		say(c.out, "topped up PHP %s: available PHP %s, reserved PHP %s\n", a, b.Available, b.Reserved)
		return nil
	case "billing adjust":
		a, err := parsePesos("--amount", *amount)
		if err != nil {
			return err
		}
		if *reason == "" {
			return usageError{"--reason is required"}
		}
		b, err := c.billing.Adjust(ctx, tenantID, a, *reason, smsctlName)
		if errors.Is(err, billing.ErrBalanceTooLow) {
			return errors.New("the adjustment is larger than the available balance; nothing was changed")
		}
		if err != nil {
			return err
		}
		say(c.out, "adjusted PHP %s: available PHP %s, reserved PHP %s\n", a, b.Available, b.Reserved)
		return nil
	default:
		return usageError{"unknown command " + cmd}
	}
}

func parsePesos(flagName, value string) (billing.Amount, error) {
	if value == "" {
		return 0, usageError{flagName + " is required"}
	}
	a, err := billing.ParseAmount(value)
	if err != nil {
		return 0, usageError{flagName + ": " + err.Error()}
	}
	return a, nil
}

func (c *cli) showBilling(ctx context.Context, tenantID tenancy.ID, limit int) error {
	sum, err := c.billing.Summary(ctx, tenantID)
	if err != nil {
		return err
	}
	if sum.Rate == nil {
		sayln(c.out, "rate\tnot configured (the organization cannot send)")
	} else {
		say(c.out, "rate\tPHP %s per segment, since %s\n", sum.Rate.PerSegment, sum.Rate.Since.Format(time.RFC3339))
	}
	say(c.out, "available\tPHP %s\nreserved\tPHP %s\n", sum.Balance.Available, sum.Balance.Reserved)
	if sum.Consistent() {
		say(c.out, "ledger\t%d entries, consistent with the balance\n", sum.EntryCount)
	} else {
		say(c.out, "ledger\t%d entries, NOT CONSISTENT: entries add up to available PHP %s, reserved PHP %s\n",
			sum.EntryCount, sum.LedgerBalance.Available, sum.LedgerBalance.Reserved)
	}
	if limit == 0 {
		return nil
	}
	entries, more, err := c.billing.Entries(ctx, tenantID, limit, nil)
	if err != nil {
		return err
	}
	for _, e := range entries {
		subject := e.Reference + e.Reason
		switch {
		case e.MessageID != [16]byte{}:
			subject = messaging.MessageID(e.MessageID).String()
		case e.BlastID != [16]byte{}:
			subject = messaging.BlastID(e.BlastID).String()
		}
		say(c.out, "%s\t%s\t%s\tavailable %s\treserved %s\t%s\n", e.CreatedAt.Format(time.RFC3339), e.Type, e.Amount,
			e.AvailableAfter, e.ReservedAfter, subject)
	}
	if more {
		say(c.out, "(older entries not shown; use --limit)\n")
	}
	return nil
}
