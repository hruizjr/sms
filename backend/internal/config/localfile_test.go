package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeLocalFile writes content to a .env file in a fresh directory and returns its path.
func writeLocalFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), LocalFileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mapLookup(m map[string]string) LookupFunc {
	return func(key string) (string, bool) {
		v, ok := m[key]
		return v, ok
	}
}

func mustGet(t *testing.T, lookup LookupFunc, key string) string {
	t.Helper()
	v, ok := lookup(key)
	if !ok {
		t.Fatalf("%s is not set", key)
	}
	return v
}

func TestWithLocalFileMissingFileChangesNothing(t *testing.T) {
	t.Parallel()
	env := mapLookup(map[string]string{"HTTP_ADDR": "127.0.0.1:1"})
	lookup, read, err := WithLocalFile(env, filepath.Join(t.TempDir(), LocalFileName), LocalRoleApp)
	if err != nil || read {
		t.Fatalf("read=%v err=%v, want false, nil", read, err)
	}
	if got := mustGet(t, lookup, "HTTP_ADDR"); got != "127.0.0.1:1" {
		t.Fatalf("HTTP_ADDR = %q", got)
	}
	if _, ok := lookup(EnvDBUser); ok {
		t.Fatal("DB_USER is set without a file")
	}
}

func TestWithLocalFileNeverOpenedOutsideDevelopmentAndTest(t *testing.T) {
	t.Parallel()
	// A malformed file proves it is not even parsed.
	path := writeLocalFile(t, "not a setting\n")
	for _, env := range []string{"production", "Production ", "staging"} {
		lookup, read, err := WithLocalFile(mapLookup(map[string]string{EnvAppEnv: env}), path, LocalRoleApp)
		if err != nil || read {
			t.Fatalf("APP_ENV=%q: read=%v err=%v, want false, nil", env, read, err)
		}
		if _, ok := lookup(EnvDBPassword); ok {
			t.Fatalf("APP_ENV=%q: DB_PASSWORD came from the file", env)
		}
	}
	for _, env := range []string{"development", "test", " Test"} {
		if _, _, err := WithLocalFile(mapLookup(map[string]string{EnvAppEnv: env}), path, LocalRoleApp); err == nil {
			t.Fatalf("APP_ENV=%q: the malformed file was not read", env)
		}
	}
}

func TestWithLocalFileRefusesProductionInTheFile(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, "APP_ENV=production\nDB_APP_PASSWORD=file-secret-value\n")
	_, read, err := WithLocalFile(mapLookup(nil), path, LocalRoleApp)
	if err == nil || read {
		t.Fatalf("read=%v err=%v, want a refusal", read, err)
	}
	if !strings.Contains(err.Error(), "APP_ENV must be development or test") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "file-secret-value") {
		t.Fatal("the error contains a value from the file")
	}
	// The environment's APP_ENV decides; the file's is then ignored.
	if _, read, err := WithLocalFile(mapLookup(map[string]string{EnvAppEnv: "development"}), path, LocalRoleApp); err != nil || !read {
		t.Fatalf("APP_ENV=development in the environment: read=%v err=%v", read, err)
	}
}

func TestWithLocalFileConnectsAsTheCommandsRole(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, strings.Join([]string{
		"APP_ENV=development",
		"DB_USER=sms",
		"DB_PASSWORD=superuser-password",
		"DB_MIGRATOR_PASSWORD=migrator-password",
		"DB_APP_PASSWORD=app-password",
		"DB_ADMIN_PASSWORD=admin-password",
		"DB_ADMIN_BOOTSTRAP_PASSWORD=bootstrap-password",
		"DB_ADMIN_REVIEW_PASSWORD=review-password",
	}, "\n"))
	tests := []struct {
		role              LocalRole
		user, password    string
		reviewPassword    string
		reviewPasswordSet bool
	}{
		{LocalRoleMigrator, "sms_migrator", "migrator-password", "", false},
		{LocalRoleApp, "sms_app", "app-password", "", false},
		{LocalRoleAdmin, "sms_admin", "admin-password", "review-password", true},
		{LocalRoleAdminBootstrap, "sms_admin_bootstrap", "bootstrap-password", "", false},
	}
	for _, tt := range tests {
		lookup, read, err := WithLocalFile(mapLookup(nil), path, tt.role)
		if err != nil || !read {
			t.Fatalf("%s: read=%v err=%v", tt.user, read, err)
		}
		if got := mustGet(t, lookup, EnvDBUser); got != tt.user {
			t.Fatalf("%s: DB_USER = %q", tt.user, got)
		}
		if got := mustGet(t, lookup, EnvDBPassword); got != tt.password {
			t.Fatalf("%s: DB_PASSWORD is not the role's password", tt.user)
		}
		got, ok := lookup(EnvAdminReviewDBPassword)
		if ok != tt.reviewPasswordSet || got != tt.reviewPassword {
			t.Fatalf("%s: ADMIN_REVIEW_DB_PASSWORD set=%v, want %v", tt.user, ok, tt.reviewPasswordSet)
		}
	}
}

func TestWithLocalFileEnvironmentWins(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, strings.Join([]string{
		"HTTP_ADDR=127.0.0.1:1111",
		"LOG_LEVEL=debug",
		"DB_APP_PASSWORD=app-password",
		"DB_ADMIN_PASSWORD=admin-password",
		"DB_ADMIN_REVIEW_PASSWORD=review-password",
	}, "\n"))
	env := mapLookup(map[string]string{
		"HTTP_ADDR":              "127.0.0.1:2222",
		EnvDBUser:                "someone",
		EnvDBPassword:            "environment-password",
		EnvAdminReviewDBPassword: "environment-review-password",
	})
	lookup, read, err := WithLocalFile(env, path, LocalRoleAdmin)
	if err != nil || !read {
		t.Fatalf("read=%v err=%v", read, err)
	}
	for key, want := range map[string]string{
		"HTTP_ADDR":              "127.0.0.1:2222",
		"LOG_LEVEL":              "debug",
		EnvDBUser:                "someone",
		EnvDBPassword:            "environment-password",
		EnvAdminReviewDBPassword: "environment-review-password",
	} {
		if got := mustGet(t, lookup, key); got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}

	// DB_USER alone in the environment: no role mapping, and the file's DB_PASSWORD is never used.
	onlyUser := mapLookup(map[string]string{EnvDBUser: "someone"})
	path = writeLocalFile(t, "DB_PASSWORD=superuser-password\nDB_APP_PASSWORD=app-password\n")
	lookup, _, err = WithLocalFile(onlyUser, path, LocalRoleApp)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := lookup(EnvDBPassword); ok {
		t.Fatal("DB_PASSWORD came from the file although the environment set DB_USER")
	}
}

func TestWithLocalFileReviewPasswordSetInTheFileWins(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, "DB_ADMIN_PASSWORD=a\nADMIN_REVIEW_DB_PASSWORD=direct\nDB_ADMIN_REVIEW_PASSWORD=mapped\n")
	lookup, _, err := WithLocalFile(mapLookup(nil), path, LocalRoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, lookup, EnvAdminReviewDBPassword); got != "direct" {
		t.Fatalf("ADMIN_REVIEW_DB_PASSWORD = %q, want the file's own setting", got)
	}
}

func TestWithLocalFileRequiresTheRolePassword(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, "DB_PASSWORD=superuser-password\nDB_APP_PASSWORD=\n")
	_, _, err := WithLocalFile(mapLookup(nil), path, LocalRoleApp)
	if err == nil {
		t.Fatal("no error without DB_APP_PASSWORD")
	}
	if !strings.Contains(err.Error(), "DB_APP_PASSWORD is required") || !strings.Contains(err.Error(), "sms_app") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "superuser-password") {
		t.Fatal("the error contains a value from the file")
	}
}

func TestWithLocalFileLoadsAValidConfiguration(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, "APP_ENV=development\r\nDB_HOST=127.0.0.1\r\nDB_APP_PASSWORD=app-password\r\n")
	lookup, _, err := WithLocalFile(mapLookup(nil), path, LocalRoleApp)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(lookup)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.User != "sms_app" || string(cfg.Database.Password) != "app-password" || cfg.Env != EnvironmentDevelopment {
		t.Fatalf("user=%q env=%q", cfg.Database.User, cfg.Env)
	}
}

func TestParseLocalFile(t *testing.T) {
	t.Parallel()
	data := "\xef\xbb\xbf# comment\r\n" +
		"\r\n" +
		"PLAIN = value with spaces  \r\n" +
		"export EXPORTED=1\n" +
		"DOUBLE=\"  keeps spaces # and hash \"\n" +
		"SINGLE='it''s'\n" +
		"HASH=abc#def\n" +
		"EMPTY=\n" +
		"EQUALS=a=b=c\n" +
		"  # indented comment\n"
	got, err := parseLocalFile([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PLAIN":    "value with spaces",
		"EXPORTED": "1",
		"DOUBLE":   "  keeps spaces # and hash ",
		"SINGLE":   "it''s",
		"HASH":     "abc#def",
		"EMPTY":    "",
		"EQUALS":   "a=b=c",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d settings, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseLocalFileErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, data, want string
	}{
		{"no equals", "A=1\nsecret-without-equals\n", "line 2: want KEY=VALUE"},
		{"lower-case key", "lower=secret-value\n", "line 1: \"lower\" is not a valid name"},
		{"digit first", "1A=secret-value\n", "is not a valid name"},
		{"empty key", "=secret-value\n", "is not a valid name"},
		{"duplicate", "A=1\nB=2\nA=secret-value\n", "line 3: A is already set on line 1"},
		{"unmatched double", "A=\"secret-value\n", "line 1: the value of A has an unmatched quote"},
		{"mismatched quotes", "A='secret-value\"\n", "unmatched quote"},
		{"lone quote", "A=\"\n", "unmatched quote"},
	}
	for _, tt := range tests {
		_, err := parseLocalFile([]byte(tt.data))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
		if strings.Contains(err.Error(), "secret-value") || strings.Contains(err.Error(), "secret-without-equals") {
			t.Fatalf("%s: the error contains a value from the file: %v", tt.name, err)
		}
	}
}

func TestWithLocalFileSizeLimit(t *testing.T) {
	t.Parallel()
	path := writeLocalFile(t, "A="+strings.Repeat("x", maxLocalFileSize)+"\n")
	if _, _, err := WithLocalFile(mapLookup(nil), path, LocalRoleApp); err == nil || !strings.Contains(err.Error(), "larger than 64 KiB") {
		t.Fatalf("err = %v", err)
	}
}

func TestWithLocalFileUnreadablePath(t *testing.T) {
	t.Parallel()
	// A directory where the file should be: reported, not ignored.
	dir := filepath.Join(t.TempDir(), LocalFileName)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := WithLocalFile(mapLookup(nil), dir, LocalRoleApp); err == nil {
		t.Fatal("no error for a directory")
	}
}

// TestLocalFileExampleLoads: backend/.env.example, copied unchanged to backend/.env, is a valid settings file for the
// commands that connect as sms_app (the admin settings it leaves empty are checked by admin's own loader).
func TestLocalFileExampleLoads(t *testing.T) {
	t.Parallel()
	lookup, read, err := WithLocalFile(mapLookup(nil), filepath.Join("..", "..", ".env.example"), LocalRoleApp)
	if err != nil || !read {
		t.Fatalf("read=%v err=%v", read, err)
	}
	cfg, err := Load(lookup)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.User != "sms_app" {
		t.Fatalf("DB_USER = %q, want sms_app", cfg.Database.User)
	}
	for _, role := range []LocalRole{LocalRoleMigrator, LocalRoleAdmin, LocalRoleAdminBootstrap} {
		if _, _, err := WithLocalFile(mapLookup(nil), filepath.Join("..", "..", ".env.example"), role); err != nil {
			t.Fatalf("%s: %v", role.User, err)
		}
	}
}
