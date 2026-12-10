package admin

import (
	"math"
	"time"
)

// Admin sign-in throttling (owner decision G8-47, DG-3.7). Three layers, all kept in PostgreSQL and
// shared by every cmd/admin instance:
//
//  1. Per source (an IPv4 address or an IPv6 /64), counting failed attempts of any factor: after
//     SourceFreeFailures failures in SourceWindow, each further attempt must wait 2^(n−5) seconds after
//     the last failure, capped at SourceMaxDelay. A completed sign-in from the source resets it.
//  2. Per account and source: from the AccountSourceFreeFailures-th failure, 1, 2, 4 … seconds, capped
//     at AccountSourceMaxDelay. The counter is forgotten AccountSourceMemory after the last failure
//     (an implementation assumption: G8-47 does not state when it ends) and reset by a completed sign-in.
//  3. Per account, all sources: after AccountWideFailures failures in AccountWindow, each attempt for
//     the account from a source with recent failures must come at least AccountWideDelay after the
//     previous attempt. Sources without recent failures pass, so the real administrator waits at most
//     AccountWideDelay, and an account can never be locked indefinitely.
//
// Delays are refusals (429 with Retry-After), never sleeps. An attempt is reserved as a failure before
// any credential is checked, so concurrent attempts cannot all slip past a delay, and refunded when the
// factor is correct. Accounts are keyed by a hash of the normalized email, for unknown emails as well,
// so throttling reveals nothing about which accounts exist. The values are the approved initial
// defaults; changing one needs a measured rationale and owner approval.
const (
	SourceWindow              = 15 * time.Minute
	SourceFreeFailures        = 5
	SourceMaxDelay            = 5 * time.Minute
	AccountSourceFreeFailures = 3
	AccountSourceMaxDelay     = 15 * time.Minute
	AccountSourceMemory       = time.Hour
	AccountWindow             = time.Hour
	AccountWideFailures       = 20
	AccountWideDelay          = 30 * time.Second
)

// ThrottleLayer names the layer that refused an attempt (metrics and audit details).
type ThrottleLayer string

// Layers.
const (
	LayerSource        ThrottleLayer = "source"
	LayerAccountSource ThrottleLayer = "account_source"
	LayerAccount       ThrottleLayer = "account"
)

type sourceThrottle struct {
	WindowStart time.Time
	Failures    int32
	LastFailure time.Time
}

type accountSourceThrottle struct {
	Failures    int32
	LastFailure time.Time
}

type accountThrottle struct {
	WindowStart time.Time
	Failures    int32
	LastAttempt time.Time
}

// throttleState is the locked state of one attempt's three rows.
type throttleState struct {
	Source        sourceThrottle
	AccountSource accountSourceThrottle
	Account       accountThrottle
}

// backoff returns 2^(failures−free) seconds, capped at maxDelay, or 0 below free failures.
func backoff(failures, free int32, maxDelay time.Duration) time.Duration {
	if failures < free {
		return 0
	}
	exp := float64(failures - free)
	if exp > 30 {
		return maxDelay
	}
	d := time.Duration(math.Pow(2, exp)) * time.Second
	return min(d, maxDelay)
}

// expire forgets counters whose window or memory has ended at now.
func (s throttleState) expire(now time.Time) throttleState {
	if !now.Before(s.Source.WindowStart.Add(SourceWindow)) {
		s.Source = sourceThrottle{WindowStart: now, LastFailure: s.Source.LastFailure}
	}
	if !now.Before(s.AccountSource.LastFailure.Add(AccountSourceMemory)) {
		s.AccountSource.Failures = 0
	}
	if !now.Before(s.Account.WindowStart.Add(AccountWindow)) {
		s.Account = accountThrottle{WindowStart: now, LastAttempt: s.Account.LastAttempt}
	}
	return s
}

// decideThrottle returns, for an attempt at now, either the layer that refuses it and how long to
// wait, or (when layer is "") the state with the attempt reserved as a failure.
func decideThrottle(s throttleState, now time.Time) (ThrottleLayer, time.Duration, throttleState) {
	s = s.expire(now)
	if d := backoff(s.Source.Failures, SourceFreeFailures, SourceMaxDelay); d > 0 {
		if until := s.Source.LastFailure.Add(d); now.Before(until) {
			return LayerSource, until.Sub(now), s
		}
	}
	if d := backoff(s.AccountSource.Failures, AccountSourceFreeFailures, AccountSourceMaxDelay); d > 0 {
		if until := s.AccountSource.LastFailure.Add(d); now.Before(until) {
			return LayerAccountSource, until.Sub(now), s
		}
	}
	sourceHasFailures := s.Source.Failures > 0 || s.AccountSource.Failures > 0
	if s.Account.Failures >= AccountWideFailures && sourceHasFailures {
		if until := s.Account.LastAttempt.Add(AccountWideDelay); now.Before(until) {
			return LayerAccount, until.Sub(now), s
		}
	}
	s.Source.Failures = min(s.Source.Failures, math.MaxInt32-1) + 1
	s.Source.LastFailure = now
	s.AccountSource.Failures = min(s.AccountSource.Failures, math.MaxInt32-1) + 1
	s.AccountSource.LastFailure = now
	s.Account.Failures = min(s.Account.Failures, math.MaxInt32-1) + 1
	s.Account.LastAttempt = now
	return "", 0, s
}

// refundThrottle returns a reserved failure (the factor was correct). reserved is the state that was
// saved by the reservation and before the state it replaced: a counter is decreased only if it still
// is in the reservation's window, and a last-failure time the reservation set is put back.
func refundThrottle(current, reserved, before throttleState) throttleState {
	if current.Source.WindowStart.Equal(reserved.Source.WindowStart) && current.Source.Failures > 0 {
		current.Source.Failures--
		if current.Source.LastFailure.Equal(reserved.Source.LastFailure) {
			current.Source.LastFailure = before.Source.LastFailure
		}
	}
	if current.AccountSource.Failures > 0 && current.AccountSource.LastFailure.Equal(reserved.AccountSource.LastFailure) {
		current.AccountSource.Failures--
		current.AccountSource.LastFailure = before.AccountSource.LastFailure
	}
	if current.Account.WindowStart.Equal(reserved.Account.WindowStart) && current.Account.Failures > 0 {
		current.Account.Failures--
	}
	return current
}

// resetAfterSignIn clears the source and account-and-source counters after a completed sign-in
// (G8-47 items 2 and 3) and refunds the reserved account-wide failure.
func resetAfterSignIn(current, reserved, before throttleState) throttleState {
	refunded := refundThrottle(current, reserved, before)
	refunded.Source.Failures = 0
	refunded.AccountSource.Failures = 0
	return refunded
}
