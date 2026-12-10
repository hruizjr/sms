package webhook

import (
	"bytes"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

// The Standard Webhooks specification's example: receivers' libraries must accept our signatures (G12-5).
func TestSignMatchesStandardWebhooksExample(t *testing.T) {
	t.Parallel()
	secret, err := ParseSecret("whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw") // the specification's published example, not a real secret
	if err != nil {
		t.Fatal(err)
	}
	got := Sign(secret, "msg_p5jXN8AQM9LWM0D4loKWxJek", 1614265330, []byte(`{"test": 2432232314}`))
	if want := "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="; got != want {
		t.Errorf("Sign = %s, want %s", got, want)
	}
}

func TestSecretFormatRoundTrip(t *testing.T) {
	t.Parallel()
	s, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	f := FormatSecret(s)
	if !strings.HasPrefix(f, "whsec_") {
		t.Fatalf("FormatSecret = %q", f)
	}
	back, err := ParseSecret(f)
	if err != nil || !bytes.Equal(back, s) {
		t.Fatalf("ParseSecret = %x, %v", back, err)
	}
	if _, err := ParseSecret("abc"); err == nil {
		t.Error("ParseSecret accepted a secret without the prefix")
	}
}

func TestCipherSealOpen(t *testing.T) {
	t.Parallel()
	c, err := NewCipher(bytes.Repeat([]byte{7}, KeySize)) // synthetic test key
	if err != nil {
		t.Fatal(err)
	}
	tenantA, tenantB := [16]byte{1}, [16]byte{2}
	secret := []byte("synthetic-secret-for-tests-0001")
	sealed, err := c.Seal(tenantA, secret)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, secret) {
		t.Fatal("sealed secret contains the plaintext")
	}
	got, err := c.Open(tenantA, sealed)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if _, err := c.Open(tenantB, sealed); !errors.Is(err, ErrSealedSecret) {
		t.Errorf("Open for another tenant = %v, want ErrSealedSecret", err)
	}
	other, _ := NewCipher(bytes.Repeat([]byte{8}, KeySize))
	if _, err := other.Open(tenantA, sealed); !errors.Is(err, ErrSealedSecret) {
		t.Errorf("Open with another key = %v, want ErrSealedSecret", err)
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	if _, err := c.Open(tenantA, tampered); !errors.Is(err, ErrSealedSecret) {
		t.Errorf("Open of tampered data = %v, want ErrSealedSecret", err)
	}
	if _, err := c.Open(tenantA, sealed[:5]); !errors.Is(err, ErrSealedSecret) {
		t.Errorf("Open of short data = %v, want ErrSealedSecret", err)
	}
	if _, err := NewCipher([]byte("short")); err == nil {
		t.Error("NewCipher accepted a short key")
	}
	again, _ := c.Seal(tenantA, secret)
	if bytes.Equal(again, sealed) {
		t.Error("two seals of one secret are equal: the nonce is not random")
	}
}

func TestBlockedAddress(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "0.0.0.0", "100.64.0.1",
		"224.0.0.1", "255.255.255.255", "198.18.0.1", "192.0.2.10", "::1", "::", "fe80::1", "fc00::1", "fd00:ec2::254",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "64:ff9b::a00:1", "2001:db8::1", "ff02::1", "2002:a00:1::",
	} {
		if !BlockedAddress(netip.MustParseAddr(s)) {
			t.Errorf("BlockedAddress(%s) = false, want true", s)
		}
	}
	for _, s := range []string{"93.184.216.34", "8.8.8.8", "2606:4700::1111", "::ffff:8.8.8.8"} {
		if BlockedAddress(netip.MustParseAddr(s)) {
			t.Errorf("BlockedAddress(%s) = true, want false", s)
		}
	}
}

func TestValidateURL(t *testing.T) {
	t.Parallel()
	ok := []string{
		"https://example.com/hooks/sms",
		"https://hooks.example.com:8443/a?b=c",
		"https://93.184.216.34/x",
	}
	for _, u := range ok {
		if _, err := ValidateURL(u, false); err != nil {
			t.Errorf("ValidateURL(%q) = %v", u, err)
		}
	}
	bad := []string{
		"", "http://example.com/x", "ftp://example.com", "https://", "https://user:pw@example.com/",
		"https://example.com/#frag", "https://example.com/a b", "https://localhost/x", "https://api.localhost/x",
		"https://127.0.0.1/x", "https://10.0.0.1/x", "https://[::1]/x", "https://169.254.169.254/latest",
		"https://intranet/x", "https://example.com:0/", "https://example.com:99999/", "mailto:a@example.com",
		"https://example.com/" + strings.Repeat("a", MaxURLLength),
	}
	for _, u := range bad {
		var ue *URLError
		if _, err := ValidateURL(u, false); !errors.As(err, &ue) || ue.Reason == "" {
			t.Errorf("ValidateURL(%q) = %v, want a URLError", u, err)
		}
	}
	// Local development and tests only.
	for _, u := range []string{"http://127.0.0.1:9000/hook", "https://localhost/x"} {
		if _, err := ValidateURL(u, true); err != nil {
			t.Errorf("ValidateURL(%q, allowPrivate) = %v", u, err)
		}
	}
	if _, err := ValidateURL("ftp://127.0.0.1/", true); err == nil {
		t.Error("ValidateURL accepted ftp with allowPrivate")
	}
}

func TestDialControl(t *testing.T) {
	t.Parallel()
	if err := DialControl("tcp", "10.0.0.1:443", nil); !errors.Is(err, ErrBlockedDestination) {
		t.Errorf("DialControl(private) = %v", err)
	}
	if err := DialControl("tcp", "[::1]:443", nil); !errors.Is(err, ErrBlockedDestination) {
		t.Errorf("DialControl(loopback) = %v", err)
	}
	if err := DialControl("tcp", "93.184.216.34:443", nil); err != nil {
		t.Errorf("DialControl(public) = %v", err)
	}
	if err := DialControl("tcp", "garbage", nil); !errors.Is(err, ErrBlockedDestination) {
		t.Errorf("DialControl(garbage) = %v", err)
	}
}

func TestIDsRoundTrip(t *testing.T) {
	t.Parallel()
	id := EndpointID{0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10, 0xff, 0xee}
	back, err := ParseEndpointID(id.String())
	if err != nil || back != id {
		t.Fatalf("ParseEndpointID(%s) = %v, %v", id, back, err)
	}
	for _, s := range []string{"", "whep_", "evt_" + id.String()[5:], strings.ToLower(id.String())} {
		if _, err := ParseEndpointID(s); !errors.Is(err, ErrInvalidEndpointID) {
			t.Errorf("ParseEndpointID(%q) = %v", s, err)
		}
	}
	if !strings.HasPrefix(EventID{}.String(), "evt_") || !strings.HasPrefix(DeliveryID{}.String(), "whdl_") {
		t.Error("unexpected ID prefixes")
	}
}

func TestHostAndDescription(t *testing.T) {
	t.Parallel()
	if h := Host("https://hooks.example.com:8443/path?token=secret"); h != "hooks.example.com" {
		t.Errorf("Host = %q", h)
	}
	if err := checkDescription(strings.Repeat("é", MaxDescriptionLength)); err != nil {
		t.Errorf("100 characters refused: %v", err)
	}
	for _, d := range []string{strings.Repeat("a", MaxDescriptionLength+1), "line\nbreak"} {
		if err := checkDescription(d); !errors.Is(err, ErrInvalidDescription) {
			t.Errorf("checkDescription(%q) = %v", d, err)
		}
	}
}
