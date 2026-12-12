package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// LocalFileName is the local settings file the commands read from their working directory (backend/ when run
// with `go run ./cmd/...`), in development and test only (owner decision 2026-12-12). It is git-ignored.
const LocalFileName = ".env"

// maxLocalFileSize bounds the settings file; a larger file is refused rather than read.
const maxLocalFileSize = 64 << 10

// LocalRole names the database role a command connects as when its settings come from the local file, and the
// file's keys that supply that role's password. The file holds one password per role (DB_MIGRATOR_PASSWORD,
// DB_APP_PASSWORD, ...), so a single file serves every command; its DB_USER and DB_PASSWORD are the bootstrap
// superuser's, used only by the integration tests, and are never used by a command.
type LocalRole struct {
	// User is the role's name, used as DB_USER.
	User string
	// PasswordKey is the file's key holding the role's password, used as DB_PASSWORD.
	PasswordKey string
	// Also maps further settings to the file's keys that supply them (setting <- file key), each applied only
	// when neither the environment nor the file sets the setting itself.
	Also map[string]string
}

// The roles of the commands that read the local file.
//
//nolint:gosec // G101 false positive: these are role and environment variable names, not credentials.
var (
	// LocalRoleMigrator: migrate.
	LocalRoleMigrator = LocalRole{User: "sms_migrator", PasswordKey: "DB_MIGRATOR_PASSWORD"}
	// LocalRoleApp: api, dispatcher and smsctl.
	LocalRoleApp = LocalRole{User: "sms_app", PasswordKey: "DB_APP_PASSWORD"}
	// LocalRoleAdmin: admin serve and admin mfa-rekey, with the sender ID reviewer role's password.
	LocalRoleAdmin = LocalRole{
		User:        "sms_admin",
		PasswordKey: "DB_ADMIN_PASSWORD",
		Also:        map[string]string{EnvAdminReviewDBPassword: "DB_ADMIN_REVIEW_PASSWORD"},
	}
	// LocalRoleAdminBootstrap: admin bootstrap.
	LocalRoleAdminBootstrap = LocalRole{User: "sms_admin_bootstrap", PasswordKey: "DB_ADMIN_BOOTSTRAP_PASSWORD"}
)

// WithLocalFile returns lookup extended with the settings of the file at path, and whether the file was read.
//
// Rules:
//   - The file is never opened when the environment sets APP_ENV to anything other than development or test, so
//     a production process never reads it. A file that sets APP_ENV itself must set development or test.
//   - A missing file is not an error: lookup is returned unchanged.
//   - The environment always wins: a variable set in the environment is never replaced by the file.
//   - Unless the environment sets DB_USER or DB_PASSWORD, the command connects as role.User with the password in
//     the file's role.PasswordKey (required then). The file's own DB_USER and DB_PASSWORD are never used.
//
// Errors name the file, the line and the key, never a value.
func WithLocalFile(lookup LookupFunc, path string, role LocalRole) (LookupFunc, bool, error) {
	if env, ok := ExplicitEnvironment(lookup); ok && !localFileEnvironment(env) {
		return lookup, false, nil
	}
	f, err := os.Open(path) //nolint:gosec // G304: the path is the fixed LocalFileName, chosen by the command.
	if errors.Is(err, fs.ErrNotExist) {
		return lookup, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}
	defer f.Close() //nolint:errcheck // read-only file; a close error cannot lose data.

	data, err := io.ReadAll(io.LimitReader(f, maxLocalFileSize+1))
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}
	if len(data) > maxLocalFileSize {
		return nil, false, fmt.Errorf("read %s: larger than %d KiB", path, maxLocalFileSize>>10)
	}
	values, err := parseLocalFile(data)
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}
	if _, set := lookup(EnvAppEnv); !set {
		if v, ok := values[EnvAppEnv]; ok {
			if env := Environment(strings.ToLower(strings.TrimSpace(v))); env != "" && !localFileEnvironment(env) {
				return nil, false, fmt.Errorf("read %s: %s must be development or test (the file is never used in %s)",
					path, EnvAppEnv, EnvironmentProduction)
			}
		}
	}

	overlay := make(map[string]string, len(values)+2)
	for k, v := range values {
		overlay[k] = v
	}
	delete(overlay, EnvDBUser)
	delete(overlay, EnvDBPassword)
	_, userSet := lookup(EnvDBUser)
	_, passwordSet := lookup(EnvDBPassword)
	if !userSet && !passwordSet {
		password := values[role.PasswordKey]
		if password == "" {
			return nil, false, fmt.Errorf("read %s: %s is required (the password of %s, the role this command connects as)",
				path, role.PasswordKey, role.User)
		}
		overlay[EnvDBUser] = role.User
		overlay[EnvDBPassword] = password
	}
	for setting, key := range role.Also {
		if v, set := lookup(setting); set && v != "" {
			continue
		}
		if values[setting] != "" {
			continue
		}
		if v := values[key]; v != "" {
			overlay[setting] = v
		}
	}

	return func(key string) (string, bool) {
		if v, ok := lookup(key); ok {
			return v, true
		}
		v, ok := overlay[key]
		return v, ok
	}, true, nil
}

func localFileEnvironment(env Environment) bool {
	return env == EnvironmentDevelopment || env == EnvironmentTest
}

// parseLocalFile reads KEY=VALUE lines. Blank lines and lines starting with # are skipped, an optional
// "export " prefix is accepted, and Windows line endings are allowed. An unquoted value is trimmed; a value in
// matching single or double quotes is taken exactly as written between them. A # after a value is part of the
// value (no inline comments). A key may appear only once.
func parseLocalFile(data []byte) (map[string]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // a UTF-8 byte order mark, as some Windows editors write
	values := make(map[string]string)
	firstLine := make(map[string]int)
	for i, raw := range strings.Split(string(data), "\n") {
		n := i + 1
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: want KEY=VALUE", n)
		}
		key = strings.TrimSpace(key)
		if !validLocalKey(key) {
			return nil, fmt.Errorf("line %d: %q is not a valid name (A-Z, 0-9 and _, not starting with a digit)", n, key)
		}
		if first, dup := firstLine[key]; dup {
			return nil, fmt.Errorf("line %d: %s is already set on line %d", n, key, first)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') {
			if value[len(value)-1] != value[0] {
				return nil, fmt.Errorf("line %d: the value of %s has an unmatched quote", n, key)
			}
			value = value[1 : len(value)-1]
		} else if value == `"` || value == "'" {
			return nil, fmt.Errorf("line %d: the value of %s has an unmatched quote", n, key)
		}
		values[key] = value
		firstLine[key] = n
	}
	return values, nil
}

func validLocalKey(key string) bool {
	if key == "" || (key[0] >= '0' && key[0] <= '9') {
		return false
	}
	for _, c := range key {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}
