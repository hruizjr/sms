// Package passwordhash computes and verifies Argon2id password hashes within bounded capacity.
//
// It is shared technical plumbing (no business rules): the client portal (internal/portal) and the
// platform administration service (internal/admin) each build their own Hasher, so the admin process
// has its own hashing queue and a flood of client sign-ins cannot starve administrator sign-ins
// (owner decision G8-18, decision log §25.3).
package passwordhash

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Password hashing (owner decision G3-2, decision log §20): Argon2id with the OWASP Password
// Storage Cheat Sheet's first parameter set — 19 MiB of memory, 2 iterations, 1 degree of
// parallelism — a 16-byte random salt and a 32-byte hash, stored in the PHC string format
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>
//
// (unpadded standard base64). Verification reads the parameters from the stored string, so they can
// be raised later without invalidating existing hashes.
const (
	argonMemoryKiB   = 19 * 1024
	argonIterations  = 2
	argonParallelism = 1
	argonSaltBytes   = 16
	argonKeyBytes    = 32

	// Upper bounds accepted when verifying a stored hash, so a corrupted or tampered value cannot
	// make one verification use unbounded memory or time.
	maxArgonMemoryKiB   = 256 * 1024
	maxArgonIterations  = 10
	maxArgonParallelism = 16
)

// Password rules (owner decision G3-3): at least 12 characters. The upper bound only limits the
// work done per request.
const (
	MinCharacters = 12
	MaxBytes      = 1024
)

// ErrWeakPassword: the password does not meet the password rules.
var ErrWeakPassword = fmt.Errorf("the password must be %d to %d characters", MinCharacters, MaxBytes)

// ErrMalformedHash: a stored hash is not an Argon2id PHC string within the accepted parameter bounds.
var ErrMalformedHash = errors.New("malformed password hash")

// ErrBusy: the password-hashing capacity is exhausted (every slot is busy and the wait queue is full,
// or the wait took too long). The password was not checked, so nothing was learned about it and no
// failure was counted. HTTP 503 with Retry-After.
var ErrBusy = errors.New("password hashing capacity exhausted")

// Limits bounds password hashing (AGENTS.md §7.4 bounded concurrency): each Argon2id computation
// holds argonMemoryKiB of memory and a CPU for tens of milliseconds, so an unbounded number at once
// would exhaust the server.
type Limits struct {
	// Concurrency is how many hashes are computed at once (memory: Concurrency × 19 MiB).
	Concurrency int
	// Queue is how many callers may wait for a slot; a caller arriving at a full queue is refused at
	// once with ErrBusy.
	Queue int
	// MaxWait is the longest a queued caller waits for a slot before it is refused with ErrBusy.
	MaxWait time.Duration
}

// DefaultLimits are initial defaults, measured on a 4-vCPU development container (Argon2id with
// these parameters: about 31 hashes/s at concurrency 1, 58/s at 4, 69/s at 8; see backend/README.md).
// They MUST be measured again on the production hardware before launch.
var DefaultLimits = Limits{Concurrency: 4, Queue: 32, MaxWait: time.Second}

// Validate reports unusable limits.
func (l Limits) Validate() error {
	if l.Concurrency < 1 || l.Concurrency > 256 || l.Queue < 0 || l.Queue > 100000 || l.MaxWait <= 0 {
		return fmt.Errorf("passwordhash: invalid password hashing limits %+v", l)
	}
	return nil
}

// Hasher computes and verifies Argon2id hashes within Limits. It is safe for concurrent use.
type Hasher struct {
	slots   chan struct{} // one token per running hash
	queue   chan struct{} // one token per waiting caller
	maxWait time.Duration
}

// New returns a Hasher with its own capacity. It returns an error for unusable limits.
func New(l Limits) (*Hasher, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	return &Hasher{slots: make(chan struct{}, l.Concurrency), queue: make(chan struct{}, l.Queue), maxWait: l.MaxWait}, nil
}

// Acquire takes a hashing slot: at once if one is free, otherwise after waiting in the bounded queue
// for at most maxWait. It returns ErrBusy (wrapping ctx's error if ctx ended) when no slot was taken.
func (h *Hasher) Acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	default:
	}
	select {
	case h.queue <- struct{}{}:
	default:
		return ErrBusy // the queue is full: refuse at once, do not pile up waiting callers
	}
	defer func() { <-h.queue }()
	timer := time.NewTimer(h.maxWait)
	defer timer.Stop()
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-timer.C:
		return ErrBusy
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrBusy, ctx.Err())
	}
}

// Release returns a slot taken by Acquire. Hash and Verify acquire and release their own slots;
// Acquire and Release are exported for callers (and tests) that must hold capacity explicitly.
func (h *Hasher) Release() { <-h.slots }

// Validate applies the password rules (G3-3): MinCharacters to MaxBytes of valid UTF-8.
func Validate(password string) error {
	if len(password) > MaxBytes || utf8.RuneCountInString(password) < MinCharacters || !utf8.ValidString(password) {
		return ErrWeakPassword
	}
	return nil
}

// Hash returns the PHC string of password with a new random salt.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	if err := h.Acquire(ctx); err != nil {
		return "", err
	}
	defer h.Release()
	key := argon2.IDKey([]byte(password), salt, argonIterations, argonMemoryKiB, argonParallelism, argonKeyBytes)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemoryKiB, argonIterations, argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify reports whether password matches the PHC string encoded, in constant time with respect to
// the hash value.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	p, err := parseHash(encoded)
	if err != nil {
		return false, err
	}
	if err := h.Acquire(ctx); err != nil {
		return false, err
	}
	defer h.Release()
	key := argon2.IDKey([]byte(password), p.salt, p.iterations, p.memory, p.parallelism, uint32(len(p.key))) //nolint:gosec // len(p.key) is bounded by parseHash
	return subtle.ConstantTimeCompare(key, p.key) == 1, nil
}

type argonParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	salt, key   []byte
}

// parseHash parses "$argon2id$v=19$m=..,t=..,p=..$salt$hash" and checks the parameter bounds.
func parseHash(encoded string) (argonParams, error) {
	var p argonParams
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return p, ErrMalformedHash
	}
	for _, kv := range strings.Split(parts[3], ",") {
		name, value, ok := strings.Cut(kv, "=")
		if !ok {
			return p, ErrMalformedHash
		}
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return p, ErrMalformedHash
		}
		switch name {
		case "m":
			p.memory = uint32(n)
		case "t":
			p.iterations = uint32(n)
		case "p":
			if n > maxArgonParallelism {
				return p, ErrMalformedHash
			}
			p.parallelism = uint8(n)
		default:
			return p, ErrMalformedHash
		}
	}
	var err1, err2 error
	p.salt, err1 = base64.RawStdEncoding.DecodeString(parts[4])
	p.key, err2 = base64.RawStdEncoding.DecodeString(parts[5])
	switch {
	case err1 != nil, err2 != nil,
		p.memory < 8*uint32(max(p.parallelism, 1)), p.memory > maxArgonMemoryKiB,
		p.iterations < 1, p.iterations > maxArgonIterations,
		p.parallelism < 1,
		len(p.salt) < 8, len(p.salt) > 64,
		len(p.key) < 16, len(p.key) > 64:
		return p, ErrMalformedHash
	}
	return p, nil
}
