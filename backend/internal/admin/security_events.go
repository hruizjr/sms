package admin

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
)

// Platform security events (pull request 8.4; DG-5, G8-57, G8-76, TD-11 to TD-13) and the audited reveal of a
// full source address, for security events and for the platform audit (TD-14).

// Security event query limits (DG-5.3).
const (
	DefaultSecurityEventPageSize = 50
	MaxSecurityEventPageSize     = 100
	// MaxSecurityEventRange is the widest time range of one query.
	MaxSecurityEventRange = 31 * 24 * time.Hour
	// Narrowest masked-prefix filters (TD-12): the masking widths, so a filter never confirms more of an
	// address than the list shows.
	MaxIPv4FilterBits = 24
	MaxIPv6FilterBits = 48
)

var (
	// ErrInvalidTimeRange: the time range is missing, empty, reversed or wider than MaxSecurityEventRange.
	ErrInvalidTimeRange = errors.New("invalid time range")
	// ErrInvalidSourcePrefix: the source prefix filter is malformed or narrower than the masking width.
	ErrInvalidSourcePrefix = errors.New("invalid source prefix")
	// ErrNoSourceAddress: the record has no source address to reveal.
	ErrNoSourceAddress = errors.New("the record has no source address")
)

// SecurityEventFilter filters the security events list. From and Before are required.
type SecurityEventFilter struct {
	From, Before time.Time
	Action       string
	Outcome      string
	// SourcePrefix is a masked prefix (at most /24 for IPv4, /48 for IPv6); its host bits must be zero.
	SourcePrefix *netip.Prefix
	Cursor       string
	Limit        int
}

// SecurityEvent is one platform security event as shown in the admin application. The source address is
// masked; the user agent is the sanitized display string (TD-13).
type SecurityEvent struct {
	ID                 [16]byte
	OccurredAt         time.Time
	Action             string
	Outcome            string
	RequestID          string
	SourceIPMasked     string
	UserAgent          string
	UserAgentTruncated bool
	Details            []byte
}

// SecurityEventOutcomes are the outcomes of platform security events (the table's CHECK constraint).
var SecurityEventOutcomes = []string{"success", "failure", "denied"}

// ValidSourcePrefix reports whether prefix is a usable masked-prefix filter (TD-12): canonical (no host bits)
// and no narrower than the masking width.
func ValidSourcePrefix(prefix netip.Prefix) bool {
	if !prefix.IsValid() || prefix.Masked() != prefix || prefix.Addr().Is4In6() {
		return false
	}
	if prefix.Addr().Is4() {
		return prefix.Bits() <= MaxIPv4FilterBits
	}
	return prefix.Bits() <= MaxIPv6FilterBits
}

// ListSecurityEvents lists platform security events, newest first (security_events:read). The read is
// recorded before any event is returned, once per administrator and filter set per five minutes, and fails
// closed if it cannot be recorded (DG-5.3, DG-4.6). Source addresses are masked.
func (s *Service) ListSecurityEvents(ctx context.Context, p Principal, f SecurityEventFilter) ([]SecurityEvent, string, error) {
	if err := s.Authorize(ctx, p, PermSecurityEventsRead); err != nil {
		return nil, "", err
	}
	if f.From.IsZero() || f.Before.IsZero() || !f.From.Before(f.Before) || f.Before.Sub(f.From) > MaxSecurityEventRange {
		return nil, "", ErrInvalidTimeRange
	}
	if f.Action != "" && !slices.Contains(audit.PlatformActions(), audit.Action(f.Action)) {
		return nil, "", fmt.Errorf("%w: unknown action", ErrInvalidState)
	}
	if f.Outcome != "" && !slices.Contains(SecurityEventOutcomes, f.Outcome) {
		return nil, "", fmt.Errorf("%w: unknown outcome", ErrInvalidState)
	}
	if f.SourcePrefix != nil && !ValidSourcePrefix(*f.SourcePrefix) {
		return nil, "", ErrInvalidSourcePrefix
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultSecurityEventPageSize
	}
	limit = min(limit, MaxSecurityEventPageSize)
	params := sqlcgen.ListPlatformSecurityEventsForAdminParams{OccurredFrom: f.From, OccurredBefore: f.Before,
		PageLimit: int32(limit + 1)} //nolint:gosec // limit is at most MaxSecurityEventPageSize+1
	filters := map[string]string{
		"from":   f.From.UTC().Format(time.RFC3339),
		"before": f.Before.UTC().Format(time.RFC3339),
	}
	if f.Action != "" {
		params.Action = ptr(f.Action)
		filters["action"] = f.Action
	}
	if f.Outcome != "" {
		params.Outcome = ptr(f.Outcome)
		filters["outcome"] = f.Outcome
	}
	if f.SourcePrefix != nil {
		params.SourcePrefix = f.SourcePrefix
		filters["source_prefix"] = f.SourcePrefix.String()
	}
	if f.Cursor != "" {
		at, id, err := parseAuditCursor(f.Cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		params.CursorOccurredAt, params.CursorID = &at, uuid(id)
	}
	now := s.clock()
	// Recorded first, outside the read: a failure to record refuses the read (fail closed).
	if err := insertEvent(ctx, s.db.Pool(), Event{Action: ActionSecurityEventsList, Outcome: OutcomeSuccess,
		Actor: adminActor(p), Details: Details{Filters: filters, DedupIntervalSeconds: int64(RefusalInterval / time.Second)},
		DedupKey: readKey(p.AdminID, ActionSecurityEventsList, filters, now)}); err != nil {
		s.metrics.AdminAuditWriteFailure()
		return nil, "", fmt.Errorf("security events read not recorded: %w", err)
	}
	rows, err := sqlcgen.New(s.db.Pool()).ListPlatformSecurityEventsForAdmin(ctx, params)
	if err != nil {
		return nil, "", fmt.Errorf("list security events: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = auditCursor(last.OccurredAt, last.ID.Bytes)
	}
	out := make([]SecurityEvent, 0, len(rows))
	for _, r := range rows {
		ev := SecurityEvent{ID: r.ID.Bytes, OccurredAt: r.OccurredAt, Action: r.Action, Outcome: r.Outcome,
			RequestID: deref(r.RequestID), Details: r.Details}
		if r.SourceIp != nil {
			ev.SourceIPMasked = MaskSourceIP(*r.SourceIp)
		}
		ev.UserAgent, ev.UserAgentTruncated = DisplayText(deref(r.UserAgent))
		out = append(out, ev)
	}
	return out, next, nil
}

// RevealSecurityEventSourceIP returns the full source address of one security event
// (security_events:reveal_source_ip, Super Admin and Operations, TD-11). It needs the fresh-MFA window, which
// a recovery code never opens (G8-31), and a justification of 10 to 500 characters. Every reveal is recorded
// with the event ID, the justification and the fresh-MFA flag, never deduplicated, and the address is
// returned only once that record is committed (G8-76, G8-54).
func (s *Service) RevealSecurityEventSourceIP(ctx context.Context, p Principal, id [16]byte, justification string) (netip.Addr, error) {
	return s.revealSourceIP(ctx, p, revealKind{
		perm: PermSecurityEventsRevealSourceIP, action: ActionSecurityEventsRevealSourceIP, target: TargetSecurityEvent,
		lookup: func(ctx context.Context, q *sqlcgen.Queries) (*netip.Addr, error) {
			return q.GetPlatformSecurityEventSourceIP(ctx, uuid(id))
		},
	}, id, justification)
}

// RevealAuditSourceIP returns the full source address of one platform audit record
// (platform_audit:reveal_source_ip, Super Admin only, TD-14), under the same rules as
// RevealSecurityEventSourceIP.
func (s *Service) RevealAuditSourceIP(ctx context.Context, p Principal, id [16]byte, justification string) (netip.Addr, error) {
	return s.revealSourceIP(ctx, p, revealKind{
		perm: PermPlatformAuditRevealSourceIP, action: ActionPlatformAuditRevealSourceIP, target: TargetAuditEvent,
		lookup: func(ctx context.Context, q *sqlcgen.Queries) (*netip.Addr, error) {
			return q.GetPlatformAdminAuditEventSourceIP(ctx, uuid(id))
		},
	}, id, justification)
}

type revealKind struct {
	perm   Permission
	action Action
	target string
	lookup func(context.Context, *sqlcgen.Queries) (*netip.Addr, error)
}

func (s *Service) revealSourceIP(ctx context.Context, p Principal, k revealKind, id [16]byte, justification string) (netip.Addr, error) {
	if err := s.Authorize(ctx, p, k.perm); err != nil {
		return netip.Addr{}, err
	}
	target := idString(id)
	justification, err := s.requireStepUpOn(ctx, p, k.action, k.target, target, justification)
	if err != nil {
		return netip.Addr{}, err
	}
	var addr netip.Addr
	err = pgx.BeginFunc(ctx, s.db.Pool(), func(tx pgx.Tx) error {
		ip, err := k.lookup(ctx, sqlcgen.New(tx))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ip == nil {
			return ErrNoSourceAddress
		}
		addr = ip.Unmap()
		// No DedupKey: every reveal is its own record (G8-76).
		if err := insertEvent(ctx, tx, Event{Action: k.action, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: justification, TargetType: k.target, TargetID: target}); err != nil {
			s.metrics.AdminAuditWriteFailure()
			return fmt.Errorf("source address reveal not recorded: %w", err)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoSourceAddress) {
			return netip.Addr{}, err
		}
		return netip.Addr{}, fmt.Errorf("reveal source address: %w", err)
	}
	return addr, nil
}

// MaxDisplayTextCharacters is the longest display string DisplayText returns (TD-13).
const MaxDisplayTextCharacters = 512

// DisplayText returns s as a display string for the admin application (TD-13): characters of the Unicode
// categories Cc, Cf, Zl, Zp and Co, and invalid UTF-8 bytes, are escaped visibly (\uXXXX, \UXXXXXXXX or \xXX;
// a backslash becomes \\), and the result is cut to at most MaxDisplayTextCharacters characters, never inside
// an escape. truncated reports a cut. The browser still renders it only as text.
func DisplayText(s string) (display string, truncated bool) {
	var b strings.Builder
	n := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		var piece string
		switch {
		case r == utf8.RuneError && size == 1:
			piece = fmt.Sprintf(`\x%02X`, s[i])
		case r == '\\':
			piece = `\\`
		case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co):
			if r > 0xFFFF {
				piece = fmt.Sprintf(`\U%08X`, r)
			} else {
				piece = fmt.Sprintf(`\u%04X`, r)
			}
		default:
			piece = string(r)
		}
		pieceLen := utf8.RuneCountInString(piece)
		if n+pieceLen > MaxDisplayTextCharacters {
			return b.String(), true
		}
		b.WriteString(piece)
		n += pieceLen
		i += size
	}
	return b.String(), false
}
