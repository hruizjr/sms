package admin

import (
	"net/netip"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDisplayText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in, want string
		truncated      bool
	}{
		{"plain", "Mozilla/5.0 (X11; Linux x86_64)", "Mozilla/5.0 (X11; Linux x86_64)", false},
		{"empty", "", "", false},
		{"control (Cc)", "a\x07b\nc", `a\u0007b\u000Ac`, false},
		{"C1 control (Cc)", "a\u0085b", `a\u0085b`, false},
		{"bidi override (Cf)", "abc\u202edcba", `abc\u202Edcba`, false},
		{"zero-width space (Cf)", "a\u200bb", `a\u200Bb`, false},
		{"line separator (Zl)", "a\u2028b", `a\u2028b`, false},
		{"paragraph separator (Zp)", "a\u2029b", `a\u2029b`, false},
		{"private use (Co)", "a\ue000b", `a\uE000b`, false},
		{"supplementary private use (Co)", "a\U000F0000b", `a\U000F0000b`, false},
		{"backslash", `C:\path`, `C:\\path`, false},
		{"escape-like text stays distinguishable", `\u202E`, `\\u202E`, false},
		{"invalid UTF-8", "a\xffb", `a\xFFb`, false},
		{"non-Latin letters are kept", "Ünïcödé 日本", "Ünïcödé 日本", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, truncated := DisplayText(tc.in)
			if got != tc.want || truncated != tc.truncated {
				t.Errorf("DisplayText(%q) = %q, %v; want %q, %v", tc.in, got, truncated, tc.want, tc.truncated)
			}
		})
	}
}

func TestDisplayTextTruncation(t *testing.T) {
	t.Parallel()
	exact := strings.Repeat("a", MaxDisplayTextCharacters)
	if got, truncated := DisplayText(exact); got != exact || truncated {
		t.Errorf("512 characters: truncated %v", truncated)
	}
	got, truncated := DisplayText(exact + "b")
	if !truncated || got != exact {
		t.Errorf("513 characters: %d characters, truncated %v", utf8.RuneCountInString(got), truncated)
	}
	// The cut never splits an escape: 510 letters and a 6-character escape leave 510 characters.
	got, truncated = DisplayText(strings.Repeat("a", 510) + "\u202e")
	if !truncated || got != strings.Repeat("a", 510) {
		t.Errorf("escape at the limit: %q…, truncated %v", got[len(got)-8:], truncated)
	}
	// Every result is valid UTF-8 within the limit, whatever the input.
	for _, in := range []string{strings.Repeat("\xff", 600), strings.Repeat("日", 600), strings.Repeat("\u2028", 200)} {
		got, _ := DisplayText(in)
		if !utf8.ValidString(got) || utf8.RuneCountInString(got) > MaxDisplayTextCharacters {
			t.Errorf("DisplayText(%q…) is not a valid display string", in[:6])
		}
	}
}

func TestValidSourcePrefix(t *testing.T) {
	t.Parallel()
	for prefix, want := range map[string]bool{
		"203.0.113.0/24":         true,
		"203.0.0.0/16":           true,
		"0.0.0.0/0":              true,
		"203.0.113.0/25":         false, // narrower than the masking width
		"203.0.113.7/32":         false,
		"203.0.113.1/24":         false, // host bits set
		"2001:db8:1234::/48":     true,
		"2001:db8::/32":          true,
		"2001:db8:1234:5::/64":   false,
		"2001:db8:1234::1/48":    false,
		"::ffff:203.0.113.0/120": false, // an IPv4-mapped prefix: filter with the IPv4 form
	} {
		if got := ValidSourcePrefix(netip.MustParsePrefix(prefix)); got != want {
			t.Errorf("ValidSourcePrefix(%s) = %v, want %v", prefix, got, want)
		}
	}
	if ValidSourcePrefix(netip.Prefix{}) {
		t.Error("the zero prefix is valid")
	}
}

func TestMaskSourceIP(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"203.0.113.77":          "203.0.113.0/24",
		"::ffff:203.0.113.77":   "203.0.113.0/24",
		"2001:db8:1234:5678::9": "2001:db8:1234::/48",
	} {
		if got := MaskSourceIP(netip.MustParseAddr(in)); got != want {
			t.Errorf("MaskSourceIP(%s) = %s, want %s", in, got, want)
		}
	}
}
