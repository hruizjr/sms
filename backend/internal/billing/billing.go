// Package billing is the prepaid credit ledger (Phase 4 Group 13, decision log §31): each organization's rate
// versions, its balance (available and reserved) and the append-only ledger of top-ups, adjustments, reservations,
// charges and releases (ADR-0011 option B). Amounts are whole numbers of ₱0.0001 (Amount, ADR-0019 option B).
//
// The messaging engine calls Reserve when it accepts a message, ReserveBlast when it accepts a blast,
// ReserveBlastMessages when it creates a blast's messages and Settle when a message's status shows that the provider
// accepted it (charge) or that it ended before provider acceptance (release), each inside its own transaction, so the
// balance changes only together with the message (G13-4). Everything here runs inside the tenant's
// transaction-local context; every query also filters by tenant_id (AGENTS.md §10.7).
//
// Guarantees: the balance always equals the sum of its ledger entries; ledger entries are never changed or deleted;
// a message is reserved, charged and released at most once each (unique keys), so duplicate events or receipts
// never charge or release twice; concurrent reservations never spend more than the available balance (a conditional
// update of the balance row). Not provided: refunds, invoices, taxes, wholesale cost tracking (G13-10).
package billing

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Errors. ErrInsufficientCredit and ErrRateNotConfigured refuse a message or blast whole (G13-3, G13-5).
var (
	ErrInsufficientCredit = errors.New("insufficient credit")
	ErrRateNotConfigured  = errors.New("no rate is configured")
	// ErrInvalidRate: a rate outside ₱0.0001 to ₱100.0000.
	ErrInvalidRate = errors.New("invalid rate")
	// ErrInvalidAdministrativeAmount: a top-up that is not positive, an adjustment of zero, or more than the bound.
	ErrInvalidAdministrativeAmount = errors.New("invalid amount")
	// ErrReferenceUsed: a top-up reference already used by the organization (G13-6).
	ErrReferenceUsed = errors.New("top-up reference already used")
	// ErrInvalidText: a missing, too long or control-character reference or reason.
	ErrInvalidText = errors.New("invalid reference or reason")
	// ErrBalanceTooLow: a negative adjustment larger than the available balance.
	ErrBalanceTooLow = errors.New("adjustment larger than the available balance")
)

// EntryType is the type of a ledger entry (G13-2).
type EntryType string

// Entry types.
const (
	EntryTopUp       EntryType = "top_up"
	EntryAdjustment  EntryType = "adjustment"
	EntryReservation EntryType = "reservation"
	EntryCharge      EntryType = "charge"
	EntryRelease     EntryType = "release"
)

// Outcome settles a message's reservation (G13-4).
type Outcome string

// Outcomes.
const (
	// Charged: the provider accepted the message; the reserved amount is paid for.
	Charged Outcome = "charged"
	// Released: the message ended before provider acceptance; the reserved amount returns to the available balance.
	Released Outcome = "released"
)

// Balance is an organization's balance. An organization without any entry has a zero balance.
type Balance struct {
	Available Amount
	Reserved  Amount
}

// Rate is a rate version: the price of one segment.
type Rate struct {
	ID         [16]byte
	PerSegment Amount
	Since      time.Time
}

// Entry is one ledger entry. MessageID and BlastID are zero when the entry concerns no message or blast.
type Entry struct {
	ID             [16]byte
	Type           EntryType
	Amount         Amount
	AvailableAfter Amount
	ReservedAfter  Amount
	MessageID      [16]byte
	BlastID        [16]byte
	Reference      string
	Reason         string
	CreatedAt      time.Time
}

// Service reads and administers balances, rates and the ledger. It is safe for concurrent use.
type Service struct {
	db *database.DB
}

// NewService returns a Service.
func NewService(db *database.DB) *Service { return &Service{db: db} }

// Reserve reserves the price of one message (rate × segments) at its acceptance, in the acceptance transaction
// (G13-4): it records the message's reservation and a reservation entry. It returns ErrRateNotConfigured without a
// rate and ErrInsufficientCredit when the available balance is lower than the price; the caller rolls the whole
// acceptance back.
func Reserve(ctx context.Context, q *sqlcgen.Queries, tenantID tenancy.ID, messageID [16]byte, segments int) error {
	tid := pgUUID(tenantID)
	rate, price, err := currentPrice(ctx, q, tid, int64(segments))
	if err != nil {
		return err
	}
	bal, err := q.ReserveBalance(ctx, sqlcgen.ReserveBalanceParams{TenantID: tid, AmountUnits: int64(price)})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInsufficientCredit
	}
	if err != nil {
		return fmt.Errorf("reserve credit: %w", err)
	}
	mid := pgUUID(messageID)
	if err := q.InsertMessageCharge(ctx, sqlcgen.InsertMessageChargeParams{
		TenantID: tid, MessageID: mid, RateID: rate.ID, AmountUnits: int64(price),
	}); err != nil {
		return fmt.Errorf("record message reservation: %w", err)
	}
	return insertEntry(ctx, q, sqlcgen.InsertBillingLedgerEntryParams{
		TenantID: tid, EntryType: string(EntryReservation), AmountUnits: int64(price),
		AvailableAfter: bal.AvailableUnits, ReservedAfter: bal.ReservedUnits, MessageID: mid, RateID: rate.ID,
	})
}

// ReserveBlast reserves the price of a whole blast (rate × segments × the recipients that get a message) at its
// acceptance, in the acceptance transaction (G13-5), with one reservation entry. The blast's messages get their own
// reservations from it when they are created (ReserveBlastMessages). Errors as for Reserve.
func ReserveBlast(ctx context.Context, q *sqlcgen.Queries, tenantID tenancy.ID, blastID [16]byte, segments, recipients int) error {
	tid := pgUUID(tenantID)
	rate, price, err := currentPrice(ctx, q, tid, int64(segments)*int64(recipients))
	if err != nil {
		return err
	}
	bal, err := q.ReserveBalance(ctx, sqlcgen.ReserveBalanceParams{TenantID: tid, AmountUnits: int64(price)})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInsufficientCredit
	}
	if err != nil {
		return fmt.Errorf("reserve blast credit: %w", err)
	}
	return insertEntry(ctx, q, sqlcgen.InsertBillingLedgerEntryParams{
		TenantID: tid, EntryType: string(EntryReservation), AmountUnits: int64(price),
		AvailableAfter: bal.AvailableUnits, ReservedAfter: bal.ReservedUnits, BlastID: pgUUID(blastID), RateID: rate.ID,
	})
}

// ReserveBlastMessages records the reservations of a blast's messages at positions first to last, in the
// transaction that created them, at the blast's rate version. It writes no ledger entry: the blast's reservation
// already covers them. A blast accepted before prepaid credits gets none. It returns how many it recorded.
func ReserveBlastMessages(ctx context.Context, q *sqlcgen.Queries, tenantID tenancy.ID, blastID [16]byte, first, last int32) (int, error) {
	n, err := q.InsertBlastMessageCharges(ctx, sqlcgen.InsertBlastMessageChargesParams{
		TenantID: pgUUID(tenantID), BlastID: pgUUID(blastID), FirstPosition: first, LastPosition: last,
	})
	if err != nil {
		return 0, fmt.Errorf("record blast message reservations: %w", err)
	}
	return int(n), nil
}

// Settle charges or releases a message's reservation, in the transaction of the status change (G13-4). A message
// without a reservation (accepted before prepaid credits) or already settled is left unchanged, so a duplicate or
// late receipt never charges or releases twice.
func Settle(ctx context.Context, q *sqlcgen.Queries, tenantID tenancy.ID, messageID [16]byte, outcome Outcome) error {
	tid, mid := pgUUID(tenantID), pgUUID(messageID)
	amount, err := q.SettleMessageCharge(ctx, sqlcgen.SettleMessageChargeParams{TenantID: tid, MessageID: mid, State: string(outcome)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("settle message reservation: %w", err)
	}
	var (
		after sqlcgen.ChargeReservedBalanceRow
		entry EntryType
	)
	switch outcome {
	case Charged:
		entry = EntryCharge
		after, err = q.ChargeReservedBalance(ctx, sqlcgen.ChargeReservedBalanceParams{TenantID: tid, AmountUnits: amount})
	case Released:
		entry = EntryRelease
		var r sqlcgen.ReleaseReservedBalanceRow
		r, err = q.ReleaseReservedBalance(ctx, sqlcgen.ReleaseReservedBalanceParams{TenantID: tid, AmountUnits: amount})
		after = sqlcgen.ChargeReservedBalanceRow(r)
	default:
		return fmt.Errorf("settle message reservation: unknown outcome %q", outcome)
	}
	if err != nil {
		return fmt.Errorf("settle message reservation: %w", err)
	}
	return insertEntry(ctx, q, sqlcgen.InsertBillingLedgerEntryParams{
		TenantID: tid, EntryType: string(entry), AmountUnits: amount,
		AvailableAfter: after.AvailableUnits, ReservedAfter: after.ReservedUnits, MessageID: mid,
	})
}

func currentPrice(ctx context.Context, q *sqlcgen.Queries, tid pgtype.UUID, count int64) (sqlcgen.GetCurrentBillingRateRow, Amount, error) {
	rate, err := q.GetCurrentBillingRate(ctx, tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return rate, 0, ErrRateNotConfigured
	}
	if err != nil {
		return rate, 0, fmt.Errorf("read rate: %w", err)
	}
	price, err := Price(Amount(rate.RateUnits), count)
	if err != nil {
		return rate, 0, err
	}
	return rate, price, nil
}

func insertEntry(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.InsertBillingLedgerEntryParams) error {
	if _, err := q.InsertBillingLedgerEntry(ctx, p); err != nil {
		return fmt.Errorf("record %s entry: %w", p.EntryType, err)
	}
	return nil
}

// Estimate is what a message or blast would cost now (G13-7): computed by the server with the current rate.
type Estimate struct {
	// RateConfigured is false when the organization has no rate: nothing can be sent (G13-3).
	RateConfigured bool
	Rate           Amount
	Cost           Amount
	Available      Amount
}

// Estimate prices count segments (segments × recipients for a blast) at the organization's current rate. It
// reserves nothing.
func (s *Service) Estimate(ctx context.Context, tenantID tenancy.ID, count int64) (Estimate, error) {
	var e Estimate
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		bal, err := balance(ctx, q, tid)
		if err != nil {
			return err
		}
		e.Available = bal.Available
		rate, price, err := currentPrice(ctx, q, tid, count)
		if errors.Is(err, ErrRateNotConfigured) {
			return nil
		}
		if err != nil {
			return err
		}
		e.RateConfigured, e.Rate, e.Cost = true, Amount(rate.RateUnits), price
		return nil
	})
	if err != nil {
		return Estimate{}, fmt.Errorf("estimate cost: %w", err)
	}
	return e, nil
}

func balance(ctx context.Context, q *sqlcgen.Queries, tid pgtype.UUID) (Balance, error) {
	row, err := q.GetBillingBalance(ctx, tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return Balance{}, nil
	}
	if err != nil {
		return Balance{}, fmt.Errorf("read balance: %w", err)
	}
	return Balance{Available: Amount(row.AvailableUnits), Reserved: Amount(row.ReservedUnits)}, nil
}

// Summary is an organization's balance, its current rate (nil without one) and the ledger check.
type Summary struct {
	Balance Balance
	Rate    *Rate
	// LedgerBalance is what the ledger entries add up to; it equals Balance unless something is wrong (G13-2).
	LedgerBalance Balance
	EntryCount    int64
}

// Consistent reports whether the balance equals the sum of its ledger entries.
func (s Summary) Consistent() bool { return s.Balance == s.LedgerBalance }

// Summary returns the organization's balance, current rate and ledger check.
func (s *Service) Summary(ctx context.Context, tenantID tenancy.ID) (Summary, error) {
	var sum Summary
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		var err error
		if sum.Balance, err = balance(ctx, q, tid); err != nil {
			return err
		}
		rate, err := q.GetCurrentBillingRate(ctx, tid)
		switch {
		case err == nil:
			sum.Rate = &Rate{ID: rate.ID.Bytes, PerSegment: Amount(rate.RateUnits), Since: rate.CreatedAt.UTC()}
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		total, err := q.SumBillingLedger(ctx, tid)
		if err != nil {
			return err
		}
		sum.LedgerBalance = Balance{Available: Amount(total.AvailableUnits), Reserved: Amount(total.ReservedUnits)}
		sum.EntryCount = total.EntryCount
		return nil
	})
	if err != nil {
		return Summary{}, fmt.Errorf("billing summary: %w", err)
	}
	return sum, nil
}

// Cursor is the position after the last entry of a page of the ledger history.
type Cursor struct {
	CreatedAt time.Time
	ID        [16]byte
}

// ErrInvalidCursor reports a cursor that ParseCursor cannot read.
var ErrInvalidCursor = errors.New("invalid cursor")

// String is the cursor's opaque form for an API (base64url of the entry's time and ID).
func (c Cursor) String() string {
	b := make([]byte, 0, 8+16)
	b = binary.BigEndian.AppendUint64(b, uint64(c.CreatedAt.UnixMicro())) //nolint:gosec // G115: a time after 1970
	b = append(b, c.ID[:]...)
	return base64.RawURLEncoding.EncodeToString(b)
}

// ParseCursor reads a cursor written by Cursor.String.
func ParseCursor(s string) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) != 8+16 {
		return Cursor{}, ErrInvalidCursor
	}
	micros := int64(binary.BigEndian.Uint64(b[:8])) //nolint:gosec // G115: written by String
	if micros <= 0 {
		return Cursor{}, ErrInvalidCursor
	}
	return Cursor{CreatedAt: time.UnixMicro(micros).UTC(), ID: [16]byte(b[8:])}, nil
}

// Entries returns up to limit ledger entries older than after (nil: the newest), newest first, and whether more
// follow.
func (s *Service) Entries(ctx context.Context, tenantID tenancy.ID, limit int, after *Cursor) ([]Entry, bool, error) {
	var (
		entries []Entry
		more    bool
	)
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		p := sqlcgen.ListBillingLedgerEntriesParams{TenantID: pgUUID(tenantID), PageLimit: int32(limit + 1)} //nolint:gosec // G115: a small page size
		if after != nil {
			p.CursorCreatedAt, p.CursorID = &after.CreatedAt, pgUUID(after.ID)
		}
		rows, err := sqlcgen.New(tx).ListBillingLedgerEntries(ctx, p)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows, more = rows[:limit], true
		}
		entries = make([]Entry, 0, len(rows))
		for _, r := range rows {
			e := Entry{
				ID: r.ID.Bytes, Type: EntryType(r.EntryType), Amount: Amount(r.AmountUnits),
				AvailableAfter: Amount(r.AvailableAfter), ReservedAfter: Amount(r.ReservedAfter),
				MessageID: r.MessageID.Bytes, BlastID: r.BlastID.Bytes, CreatedAt: r.CreatedAt.UTC(),
			}
			if r.Reference != nil {
				e.Reference = *r.Reference
			}
			if r.Reason != nil {
				e.Reason = *r.Reason
			}
			entries = append(entries, e)
		}
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("list ledger entries: %w", err)
	}
	return entries, more, nil
}

// SetRate sets the organization's rate: a new rate version, effective for messages and blasts accepted afterwards
// (G13-3), audited with the previous rate (G13-6). via names the administration tool.
func (s *Service) SetRate(ctx context.Context, tenantID tenancy.ID, perSegment Amount, via string) (Rate, error) {
	if perSegment < MinRate || perSegment > MaxRate {
		return Rate{}, fmt.Errorf("%w: a rate per segment is from %s to %s pesos", ErrInvalidRate, MinRate, MaxRate)
	}
	var r Rate
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		previous := ""
		old, err := q.GetCurrentBillingRate(ctx, tid)
		switch {
		case err == nil:
			previous = Amount(old.RateUnits).String()
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		row, err := q.InsertBillingRate(ctx, sqlcgen.InsertBillingRateParams{TenantID: tid, RateUnits: int64(perSegment)})
		if err != nil {
			return err
		}
		r = Rate{ID: row.ID.Bytes, PerSegment: Amount(row.RateUnits), Since: row.CreatedAt.UTC()}
		return audit.Insert(ctx, tx, tenantID, audit.Event{
			Action: audit.ActionBillingRateSet, Outcome: audit.OutcomeSuccess, Actor: audit.System,
			Details: audit.Details{Via: via, BillingRate: perSegment.String(), PreviousBillingRate: previous},
		})
	})
	if err != nil {
		return Rate{}, fmt.Errorf("set rate: %w", err)
	}
	return r, nil
}

// TopUp adds a positive amount to the available balance with a reference that the organization has not used before
// (ErrReferenceUsed otherwise), audited (G13-6).
func (s *Service) TopUp(ctx context.Context, tenantID tenancy.ID, amount Amount, reference, via string) (Balance, error) {
	if amount <= 0 || amount > maxAdministrativeAmount {
		return Balance{}, fmt.Errorf("%w: a top-up is more than zero and at most %s pesos", ErrInvalidAdministrativeAmount, maxAdministrativeAmount)
	}
	if err := validText(reference, 100); err != nil {
		return Balance{}, fmt.Errorf("reference: %w", err)
	}
	b, err := s.credit(ctx, tenantID, EntryTopUp, amount, reference, audit.Event{
		Action: audit.ActionBillingTopUp, Outcome: audit.OutcomeSuccess, Actor: audit.System,
		Details: audit.Details{Via: via, BillingAmount: amount.String(), BillingReference: reference},
	})
	if err != nil {
		return Balance{}, fmt.Errorf("top up: %w", err)
	}
	return b, nil
}

// Adjust corrects the available balance by a positive or negative amount with a reason, audited (G13-6). A negative
// adjustment larger than the available balance is refused (ErrBalanceTooLow).
func (s *Service) Adjust(ctx context.Context, tenantID tenancy.ID, amount Amount, reason, via string) (Balance, error) {
	if amount == 0 || amount > maxAdministrativeAmount || amount < -maxAdministrativeAmount {
		return Balance{}, fmt.Errorf("%w: an adjustment is not zero and at most %s pesos either way", ErrInvalidAdministrativeAmount, maxAdministrativeAmount)
	}
	if err := validText(reason, 200); err != nil {
		return Balance{}, fmt.Errorf("reason: %w", err)
	}
	b, err := s.credit(ctx, tenantID, EntryAdjustment, amount, reason, audit.Event{
		Action: audit.ActionBillingAdjust, Outcome: audit.OutcomeSuccess, Actor: audit.System,
		Details: audit.Details{Via: via, BillingAmount: amount.String(), BillingReason: reason},
	})
	if err != nil {
		return Balance{}, fmt.Errorf("adjust: %w", err)
	}
	return b, nil
}

func (s *Service) credit(ctx context.Context, tenantID tenancy.ID, entry EntryType, amount Amount, text string, ev audit.Event) (Balance, error) {
	var b Balance
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		if err := q.EnsureBillingBalance(ctx, tid); err != nil {
			return err
		}
		if entry == EntryTopUp {
			used, err := q.TopUpReferenceExists(ctx, sqlcgen.TopUpReferenceExistsParams{TenantID: tid, Reference: &text})
			if err != nil {
				return err
			}
			if used {
				return ErrReferenceUsed
			}
		}
		row, err := q.AddAvailableBalance(ctx, sqlcgen.AddAvailableBalanceParams{TenantID: tid, AmountUnits: int64(amount)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBalanceTooLow
		}
		if err != nil {
			return err
		}
		p := sqlcgen.InsertBillingLedgerEntryParams{
			TenantID: tid, EntryType: string(entry), AmountUnits: int64(amount),
			AvailableAfter: row.AvailableUnits, ReservedAfter: row.ReservedUnits,
		}
		if entry == EntryTopUp {
			p.Reference = &text
		} else {
			p.Reason = &text
		}
		if err := insertEntry(ctx, q, p); err != nil {
			return err
		}
		b = Balance{Available: Amount(row.AvailableUnits), Reserved: Amount(row.ReservedUnits)}
		return audit.Insert(ctx, tx, tenantID, ev)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && entry == EntryTopUp { // a concurrent top-up with the same reference
		return Balance{}, ErrReferenceUsed
	}
	return b, err
}

func validText(s string, maxLen int) error {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > maxLen || !utf8.ValidString(s) || strings.TrimSpace(s) != s ||
		strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f || (r >= 0x80 && r < 0xa0) }) {
		return fmt.Errorf("%w: 1 to %d characters, without control characters or surrounding spaces", ErrInvalidText, maxLen)
	}
	return nil
}

func pgUUID(b [16]byte) pgtype.UUID { return pgtype.UUID{Bytes: b, Valid: true} }
