package portal

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Owner@Example.invalid":     "owner@example.invalid",
		"  user.name+x@example.ph ": "user.name+x@example.ph",
	} {
		if got, err := NormalizeEmail(in); got != want || err != nil {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "a@", "@b", "no-at-sign", "a@b@c", "a b@c.d", "ä@example.invalid", "a@b\x00", strings.Repeat("a", 65) + "@x.y", "a@" + strings.Repeat("b", 260)} {
		if _, err := NormalizeEmail(bad); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) = %v, want ErrInvalidEmail", bad, err)
		}
	}
}

func TestRolePermissions(t *testing.T) {
	t.Parallel()
	for role, want := range map[Role][3]bool{
		RoleOwner: {true, true, true}, RoleSender: {true, true, false}, RoleViewer: {true, false, false}, "admin": {false, false, false},
	} {
		p := Principal{Role: role}
		got := [3]bool{p.Has(PermissionMessagesRead), p.Has(PermissionMessagesSend), p.Has(PermissionAPIKeysManage)}
		if got != want {
			t.Errorf("%s: read, send, manage API keys = %v, want %v", role, got, want)
		}
	}
	if Role("admin").Valid() || !RoleViewer.Valid() {
		t.Error("Role.Valid is wrong")
	}
}

func TestSessionTokenAndCSRF(t *testing.T) {
	t.Parallel()
	secret := make([]byte, secretBytes)
	secret[0] = 1
	tenant, session := [16]byte{0x01, 0x9a}, [16]byte{0x01, 0x9b}
	token := encoding.EncodeToString(tenant[:]) + "." + encoding.EncodeToString(session[:]) + "." + encoding.EncodeToString(secret)
	gotTenant, gotSession, gotSecret, ok := parseToken(token)
	if !ok || gotTenant != tenant || gotSession != session || string(gotSecret) != string(secret) {
		t.Fatalf("parseToken round trip failed")
	}
	for _, bad := range []string{"", token + ".x", strings.ToUpper(token), strings.Replace(token, ".", "_", 1), token[:len(token)-1]} {
		if _, _, _, ok := parseToken(bad); ok {
			t.Errorf("parseToken(%q) accepted", bad)
		}
	}

	// The CSRF token is derived from the secret, differs from the stored hash form, and is checked
	// exactly.
	csrf := csrfToken(secret)
	other := make([]byte, secretBytes)
	if csrf == csrfToken(other) || csrf == "" {
		t.Fatal("CSRF tokens of different secrets are equal")
	}
	p := Principal{CSRFToken: csrf}
	if !p.CheckCSRF(csrf) || p.CheckCSRF("") || p.CheckCSRF(csrf[:len(csrf)-1]) || p.CheckCSRF(csrfToken(other)) {
		t.Error("CheckCSRF accepted a wrong token or refused the right one")
	}
	if (Principal{}).CheckCSRF("") {
		t.Error("an empty token matched an empty principal")
	}
}
