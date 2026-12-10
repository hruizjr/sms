package webhook

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"unicode/utf8"
)

// MaxURLLength is the longest endpoint URL accepted (G12-1).
const MaxURLLength = 2048

// ErrBlockedDestination reports a connection to an address that callbacks may not reach (G12-6).
var ErrBlockedDestination = errors.New("destination address is not allowed")

// URLError explains why an endpoint URL was refused. Reason is a short English sentence for the owner.
type URLError struct {
	Reason string
}

func (e *URLError) Error() string { return "invalid endpoint URL: " + e.Reason }

// blockedPrefixes are special-purpose ranges that netip's classification methods do not cover (RFC 6890 and its
// updates): shared address space (carrier-grade NAT), IETF protocol assignments, documentation, benchmarking,
// reserved, NAT64 (which can translate to any IPv4 address, private ones included), discard-only and 6to4 and
// Teredo (which embed IPv4 addresses), and IPv4-compatible IPv6.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

// BlockedAddress reports whether callbacks may not connect to a: anything but a public unicast address. This
// covers private, loopback, link-local (and so the cloud metadata address 169.254.169.254), unique-local,
// multicast and unspecified addresses (G12-6).
func BlockedAddress(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ValidateURL checks an endpoint URL before it is stored (G12-1, G12-6) and returns it unchanged. allowPrivate
// (local development and tests only, refused in production by the configuration) also permits http and private,
// loopback and link-local hosts.
func ValidateURL(raw string, allowPrivate bool) (string, error) {
	switch {
	case raw == "":
		return "", &URLError{Reason: "Enter the endpoint's URL."}
	case len(raw) > MaxURLLength:
		return "", &URLError{Reason: fmt.Sprintf("The URL is longer than %d characters.", MaxURLLength)}
	case !utf8.ValidString(raw) || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f }):
		return "", &URLError{Reason: "The URL contains spaces or control characters."}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", &URLError{Reason: "The URL is not valid."}
	}
	switch {
	case u.Scheme != "https" && !(allowPrivate && u.Scheme == "http"):
		return "", &URLError{Reason: "The URL must start with https://."}
	case u.Opaque != "" || u.Host == "":
		return "", &URLError{Reason: "The URL has no host."}
	case u.User != nil:
		return "", &URLError{Reason: "The URL may not contain a user name or password."}
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return "", &URLError{Reason: "The URL may not contain a fragment (#)."}
	}
	host := u.Hostname()
	if port := u.Port(); port != "" && !validPort(port) {
		return "", &URLError{Reason: "The URL's port is not valid."}
	}
	if allowPrivate {
		return raw, nil
	}
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return "", &URLError{Reason: "The URL's host must be a public address."}
	}
	if a, err := netip.ParseAddr(host); err == nil && BlockedAddress(a) {
		return "", &URLError{Reason: "The URL's host must be a public address."}
	}
	if !strings.Contains(lower, ".") && !strings.Contains(host, ":") {
		// A single-label name only resolves on a private network.
		return "", &URLError{Reason: "The URL's host must be a public address."}
	}
	return raw, nil
}

// Host returns the host of an endpoint URL, which is all the audit log keeps of it (G12-9).
func Host(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func validPort(p string) bool {
	if len(p) > 5 {
		return false
	}
	n := 0
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n >= 1 && n <= 65535
}

// DialControl is a net.Dialer Control function that refuses blocked addresses (G12-6). It runs after name
// resolution, for every address the dialer tries, so a name that resolves (or later re-resolves) to a private
// address is refused at connection time.
func DialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return ErrBlockedDestination
	}
	a, err := netip.ParseAddr(host)
	if err != nil || BlockedAddress(a) {
		return ErrBlockedDestination
	}
	return nil
}
