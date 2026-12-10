package portal

import "github.com/hruizjr/sms/backend/internal/passwordhash"

// Password hashing (owner decisions G3-2 and G3-3, decision log §20) lives in the shared technical
// package internal/passwordhash, so the platform administration process can run its own hashing
// queue (G8-18). These names keep the portal's API unchanged.

// Password rules: at least 12 characters; the upper bound only limits the work done per request.
const (
	MinPasswordCharacters = passwordhash.MinCharacters
	MaxPasswordBytes      = passwordhash.MaxBytes
)

// ErrWeakPassword: the password does not meet the password rules.
var ErrWeakPassword = passwordhash.ErrWeakPassword

// ErrBusy: the password-hashing capacity is exhausted. The password was not checked, so nothing was
// learned about it and no failure was counted. HTTP 503 with Retry-After.
var ErrBusy = passwordhash.ErrBusy

// HashLimits bounds password hashing (passwordhash.Limits).
type HashLimits = passwordhash.Limits

// DefaultHashLimits are the initial defaults (passwordhash.DefaultLimits).
var DefaultHashLimits = passwordhash.DefaultLimits
