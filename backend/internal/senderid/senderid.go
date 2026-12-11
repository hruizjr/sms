// Package senderid is the sender ID lifecycle (Phase 4 Group 8, pull request 8.5a; decision log §25: G8-25,
// G8-62 to G8-74; closure specification docs/architecture/platform-administration-batch3-closure.md).
//
// An organization requests a sender ID in the client portal (Request, as sms_app); a platform operator approves or
// rejects the request, and later suspends, reinstates or revokes the sender ID, in the admin application (the
// Decisions functions, as sms_admin, in the organization's transaction-local context). The smsctl development
// fixture approves through the same function (G8-67).
//
// Every decision changes, in one transaction: the platform-owned registry (the sender ID's lock row and the
// organization's holder), the organization's dispatch projection (sender_ids) and approval generation, the request,
// the lifecycle history and the organization's audit log. The caller adds the platform audit event to the same
// transaction. One organization per sender ID: a sender ID held by another organization cannot be approved
// (G8-69; sharing authorizations follow in pull request 8.5b).
package senderid

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// RuleVersion is the version of the comparison rule that ComparisonKey implements.
const RuleVersion = 1

// ComparisonKey returns the comparison key of a sender ID under rule version 1 (TD-2, provisional; G8-78): leading
// and trailing spaces (U+0020) are removed and the ASCII letters A to Z are folded to lower case. Every other
// character is kept, so look-alike characters stay distinct (DG-10.7). It agrees with the database function
// sender_id_comparison_key_v1 (a test checks both). TODO(telco-confirm): carrier sender ID case and format rules
// (telco discovery checklist §9); the rule is provisional until they are confirmed.
func ComparisonKey(senderID string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, strings.Trim(senderID, " "))
}

// Limits of the request and decision fields (G8-63, G8-70, R7).
const (
	// MaxRequestedLength is the longest sender ID a customer can request (R7: M360 documents at most 11
	// characters). Existing sender IDs keep the earlier 1 to 32 rule until they are reviewed.
	MaxRequestedLength = 11
	// MaxExistingLength is the longest sender ID of the earlier rule (and of the smsctl fixture).
	MaxExistingLength = 32
	MinPurposeLength  = 10
	MaxPurposeLength  = 500
	// MaxCustomerReferenceLength bounds the customer's own reference for a request.
	MaxCustomerReferenceLength = 64
	MinCustomerReasonLength    = 10
	MaxCustomerReasonLength    = 500
	// MaxProvisioningReferenceLength bounds the M360 provisioning reference recorded with an approval (R7).
	MaxProvisioningReferenceLength = 128
	// MaxPendingRequests is the most pending requests an organization may have (G8-63).
	MaxPendingRequests = 10
)

// Validation errors. Their messages are safe to show to the person who entered the value.
var (
	ErrInvalidSenderID              = errors.New("a sender ID is 1 to 11 characters, without control characters or surrounding spaces")
	ErrInvalidPurpose               = errors.New("the purpose is 10 to 500 characters, without control characters")
	ErrInvalidCustomerReference     = errors.New("the reference is at most 64 characters, without control characters")
	ErrInvalidCustomerReason        = errors.New("the reason for the customer is 10 to 500 characters, without control characters")
	ErrCustomerReasonRequired       = errors.New("a reason for the customer is required")
	ErrInvalidProvisioningReference = errors.New("the M360 provisioning reference is 1 to 128 characters, without control characters")
	// ErrInvalidExistingSenderID is ValidateExisting's error; it wraps ErrInvalidSenderID.
	ErrInvalidExistingSenderID = fmt.Errorf("%w (an existing sender ID may have up to %d)", ErrInvalidSenderID, MaxExistingLength)
)

// ValidateRequested checks a sender ID that a customer requests (R7).
func ValidateRequested(senderID string) error {
	return validateValue(senderID, MaxRequestedLength)
}

// ValidateExisting checks a sender ID under the earlier rule (1 to 32 characters), for the fixture and for names
// that refer to existing sender IDs.
func ValidateExisting(senderID string) error {
	if err := validateValue(senderID, MaxExistingLength); err != nil {
		return ErrInvalidExistingSenderID
	}
	return nil
}

func validateValue(v string, maxLength int) error {
	n := utf8.RuneCountInString(v)
	if n < 1 || n > maxLength || !utf8.ValidString(v) || hasControl(v) || strings.Trim(v, " ") != v {
		return ErrInvalidSenderID
	}
	return nil
}

// ValidatePurpose checks a request's purpose.
func ValidatePurpose(purpose string) error {
	if !textOfLength(purpose, MinPurposeLength, MaxPurposeLength) {
		return ErrInvalidPurpose
	}
	return nil
}

// ValidateCustomerReference checks a request's optional customer reference ("" is none).
func ValidateCustomerReference(ref string) error {
	if ref != "" && !textOfLength(ref, 1, MaxCustomerReferenceLength) {
		return ErrInvalidCustomerReference
	}
	return nil
}

// ValidateCustomerReason checks a decision's customer reason ("" is none; required reports whether it must be
// given: for a rejection, a suspension and a revocation, G8-70).
func ValidateCustomerReason(reason string, required bool) error {
	if reason == "" {
		if required {
			return ErrCustomerReasonRequired
		}
		return nil
	}
	if !textOfLength(reason, MinCustomerReasonLength, MaxCustomerReasonLength) {
		return ErrInvalidCustomerReason
	}
	return nil
}

// ValidateProvisioningReference checks the M360 provisioning reference of an approval (R7).
func ValidateProvisioningReference(ref string) error {
	if !textOfLength(ref, 1, MaxProvisioningReferenceLength) || strings.TrimSpace(ref) != ref {
		return ErrInvalidProvisioningReference
	}
	return nil
}

func textOfLength(s string, minLength, maxLength int) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= minLength && n <= maxLength && !hasControl(s) && strings.TrimSpace(s) != ""
}

// hasControl reports a character that the database's [[:cntrl:]] class matches (C0, DEL and C1 controls).
func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}
