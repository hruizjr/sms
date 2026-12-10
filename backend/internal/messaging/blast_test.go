package messaging

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
)

// Synthetic numbers only (AGENTS.md rule 20).

func TestPlanBlast(t *testing.T) {
	t.Parallel()
	s := NewService(nil, provider.Capabilities{MaxSegments: 2})

	t.Run("duplicates removed, first entry kept, request order preserved", func(t *testing.T) {
		t.Parallel()
		plan, err := s.PlanBlast("Hello", []string{"+639000000002", "+639000000001", "+639000000002", "+639000000003", "+639000000001"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"+639000000002", "+639000000001", "+639000000003"}
		if strings.Join(plan.Recipients, ",") != strings.Join(want, ",") || plan.Duplicates != 2 {
			t.Fatalf("plan = %v, %d duplicates; want %v, 2", plan.Recipients, plan.Duplicates, want)
		}
		if plan.Characters != 5 || plan.Segmentation.Segments != 1 || plan.Segmentation.Encoding != EncodingGSM7 {
			t.Fatalf("segmentation = %+v, characters %d", plan.Segmentation, plan.Characters)
		}
	})

	t.Run("invalid entries refuse the blast and are reported with their index", func(t *testing.T) {
		t.Parallel()
		plan, err := s.PlanBlast("Hello", []string{"+639000000001", "09000000002", "+15555550100", "+639000000001"})
		var invalid *InvalidRecipientsError
		if !errors.As(err, &invalid) || !errors.Is(err, ErrInvalidRecipients) {
			t.Fatalf("err = %v, want *InvalidRecipientsError", err)
		}
		want := []RecipientProblem{{Index: 1, Code: RecipientInvalidPhoneNumber}, {Index: 2, Code: RecipientDestinationNotSupported}}
		if invalid.Total != 2 || fmt.Sprint(invalid.Problems) != fmt.Sprint(want) {
			t.Fatalf("problems = %+v (total %d), want %+v", invalid.Problems, invalid.Total, want)
		}
		// The valid entries are still planned, for the review step's counts.
		if len(plan.Recipients) != 1 || plan.Duplicates != 1 {
			t.Fatalf("plan = %+v", plan)
		}
	})

	t.Run("reported problems are bounded, the total is not", func(t *testing.T) {
		t.Parallel()
		bad := make([]string, MaxReportedRecipientProblems+50)
		for i := range bad {
			bad[i] = "not a number"
		}
		_, err := s.PlanBlast("Hello", bad)
		var invalid *InvalidRecipientsError
		if !errors.As(err, &invalid) || len(invalid.Problems) != MaxReportedRecipientProblems || invalid.Total != len(bad) {
			t.Fatalf("err = %v", err)
		}
	})

	tests := []struct {
		name       string
		body       string
		recipients []string
		want       error
	}{
		{"empty body", "", []string{"+639000000001"}, ErrInvalidBody},
		{"body too long", strings.Repeat("a", MaxBodyCharacters+1), []string{"+639000000001"}, ErrInvalidBody},
		{"invalid UTF-8", "\xff", []string{"+639000000001"}, ErrInvalidBody},
		{"no recipients", "Hello", nil, ErrNoRecipients},
		{"too many recipients", "Hello", make([]string, MaxBlastRecipients+1), ErrTooManyRecipients},
		{"more segments than the provider allows", strings.Repeat("a", 307), []string{"+639000000001"}, ErrMessageTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := s.PlanBlast(tt.body, tt.recipients); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	t.Run("the maximum number of entries is accepted", func(t *testing.T) {
		t.Parallel()
		many := make([]string, MaxBlastRecipients)
		for i := range many {
			many[i] = fmt.Sprintf("+6390%08d", i)
		}
		plan, err := s.PlanBlast("Hello", many)
		if err != nil || len(plan.Recipients) != MaxBlastRecipients {
			t.Fatalf("err = %v, %d recipients", err, len(plan.Recipients))
		}
	})
}

func TestNormalizeRecipient(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"+639000000001", "+639000000001"},
		{"09000000001", "+639000000001"},
		{"639000000001", "+639000000001"},
		{" 0900-000-0001 ", "+639000000001"},
		{"(0900) 000 0001", "+639000000001"},
		{"0900.000.0001", "+639000000001"},
		{"+63 900 000 0001", "+639000000001"},
		{"0900 000 0001", "+639000000001"},
		{"\t09000000001", "+639000000001"},
		// Ambiguous or foreign forms are left for PlanBlast to refuse.
		{"9000000001", "9000000001"},
		{"0900000000", "0900000000"},
		{"090000000011", "090000000011"},
		{"0900000000a", "0900000000a"},
		{"+15555550100", "+15555550100"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := NormalizeRecipient(tt.in); got != tt.want {
			t.Errorf("NormalizeRecipient(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBlastIDRoundTrip(t *testing.T) {
	t.Parallel()
	id := BlastID{0x01, 0x93, 0x2a, 0x10, 0x00, 0x00, 0x70, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01}
	s := id.String()
	if !strings.HasPrefix(s, "blast_") || len(s) != len("blast_")+26 {
		t.Fatalf("String() = %q", s)
	}
	got, err := ParseBlastID(s)
	if err != nil || got != id {
		t.Fatalf("ParseBlastID(%q) = %v, %v", s, got, err)
	}
	msg := MessageID(id).String()
	for _, bad := range []string{"", "blast_", s[:len(s)-1], s + "0", msg, strings.Replace(s, "blast_", "BLAST_", 1), strings.ToLower(s)} {
		if _, err := ParseBlastID(bad); !errors.Is(err, ErrInvalidBlastID) {
			t.Errorf("ParseBlastID(%q) err = %v, want ErrInvalidBlastID", bad, err)
		}
	}
}

func TestBlastFingerprint(t *testing.T) {
	t.Parallel()
	ref := "R1"
	base := BlastRequest{SenderID: "EXAMPLECO", Body: "Hello", ClientReference: &ref, Recipients: []string{"+639000000001", "+639000000002"}, IdempotencyKey: "k1"}
	same := base
	same.IdempotencyKey = "k2" // the key is not part of the request's fingerprint
	if BlastFingerprint(base) != BlastFingerprint(same) {
		t.Fatal("fingerprint depends on the idempotency key")
	}
	changes := map[string]func(*BlastRequest){
		"sender":           func(r *BlastRequest) { r.SenderID = "OTHERCO" },
		"body":             func(r *BlastRequest) { r.Body = "Hello!" },
		"client reference": func(r *BlastRequest) { r.ClientReference = nil },
		"recipient order":  func(r *BlastRequest) { r.Recipients = []string{"+639000000002", "+639000000001"} },
		"duplicate entry":  func(r *BlastRequest) { r.Recipients = append(r.Recipients, "+639000000001") },
	}
	for name, change := range changes {
		r := base
		r.Recipients = append([]string(nil), base.Recipients...)
		change(&r)
		if BlastFingerprint(r) == BlastFingerprint(base) {
			t.Errorf("fingerprint ignores a change of %s", name)
		}
	}
	if BlastIdempotencyReference("k1") == BlastIdempotencyReference("k2") {
		t.Fatal("idempotency references collide")
	}
}

func TestRecipientCursor(t *testing.T) {
	t.Parallel()
	c := recipientCursor{Position: 1000, Filters: "status:delivered"}
	got, err := decodeRecipientCursor(encodeRecipientCursor(c))
	if err != nil || got != c {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	for _, bad := range []string{"%%%", "e30", "eyJ4IjoxfQ"} { // invalid base64, {}, {"x":1}
		if got, err := decodeRecipientCursor(bad); err == nil && got.Position != 0 {
			t.Errorf("decodeRecipientCursor(%q) = %+v", bad, got)
		}
	}
	if _, err := decodeRecipientCursor("eyJ4IjoxfQ"); err == nil {
		t.Error("unknown cursor field accepted")
	}
}
