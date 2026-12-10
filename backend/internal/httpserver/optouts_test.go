package httpserver

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hruizjr/sms/backend/internal/optout"
)

func TestParseOptOutRequest(t *testing.T) {
	t.Parallel()
	tooMany := `{"phone_numbers":[` + strings.TrimSuffix(strings.Repeat(`"+639000000001",`, optout.MaxNumbersPerRequest+1), ",") + `]}`
	for _, tc := range []struct {
		name      string
		body      string
		malformed bool
		numbers   int
		errors    []string // "pointer code"
	}{
		{"valid", `{"phone_numbers":["+639000000001","09000000002"]}`, false, 2, nil},
		{"not JSON", `{"phone_numbers":`, true, 0, nil},
		{"trailing data", `{"phone_numbers":["+639000000001"]} {}`, true, 0, nil},
		{"not an object", `["+639000000001"]`, false, 0, []string{" invalid_type"}},
		{"missing", `{}`, false, 0, []string{"/phone_numbers required"}},
		{"null", `{"phone_numbers":null}`, false, 0, []string{"/phone_numbers invalid_type"}},
		{"empty", `{"phone_numbers":[]}`, false, 0, []string{"/phone_numbers too_short"}},
		{"too many", tooMany, false, 0, []string{"/phone_numbers too_long"}},
		{"not strings", `{"phone_numbers":["+639000000001",5,null]}`, false, 3, []string{"/phone_numbers/1 invalid_type", "/phone_numbers/2 invalid_type"}},
		{"unknown fields", `{"phone_numbers":["+639000000001"],"z":1,"a/b":2}`, false, 1, []string{"/a~1b unknown_field", "/z unknown_field"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			numbers, errs, malformed := parseOptOutRequest([]byte(tc.body))
			if malformed != tc.malformed || len(numbers) != tc.numbers {
				t.Fatalf("malformed %v, %d numbers; want %v, %d", malformed, len(numbers), tc.malformed, tc.numbers)
			}
			got := make([]string, len(errs))
			for i, e := range errs {
				pointer := ""
				if e.Pointer != nil {
					pointer = *e.Pointer
				}
				got[i] = pointer + " " + e.Code
			}
			if fmt.Sprint(got) != fmt.Sprint(append([]string{}, tc.errors...)) {
				t.Errorf("errors = %v, want %v", got, tc.errors)
			}
		})
	}
}
