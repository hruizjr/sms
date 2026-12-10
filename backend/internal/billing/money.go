package billing

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Amount is an amount of Philippine pesos as a whole number of ₱0.0001 (G13-1, ADR-0019 option B): ₱1 is 10,000.
// It is exact: amounts are only added, subtracted and multiplied by whole numbers, so nothing is ever rounded.
// Never convert an Amount to or from a floating-point number (financial integrity F1).
type Amount int64

// UnitsPerPeso is the number of Amount units in one peso: the scale is 4 decimals.
const UnitsPerPeso = 10_000

// Rate bounds (G13-1): a rate per segment is more than zero and at most ₱100.0000.
const (
	MinRate Amount = 1
	MaxRate Amount = 100 * UnitsPerPeso
)

// maxAdministrativeAmount bounds one top-up or adjustment (₱100,000,000.0000), against typing errors; the balance
// itself can grow beyond it.
const maxAdministrativeAmount Amount = 100_000_000 * UnitsPerPeso

// Decimals is the number of decimals of every amount and rate in the APIs ("12.3550").
const Decimals = 4

// ErrInvalidAmount reports a text that is not an amount of pesos with at most 4 decimals.
var ErrInvalidAmount = errors.New("invalid amount")

// ParseAmount reads an amount of pesos written with a point and at most 4 decimals ("12", "0.35", "-5.2500"). A
// leading minus sign is accepted; callers that need a positive amount check it. It never uses floating point.
func ParseAmount(s string) (Amount, error) {
	text := s
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = text[1:]
	}
	whole, frac, hasPoint := strings.Cut(text, ".")
	if whole == "" || !allDigits(whole) || len(whole) > 12 || (hasPoint && (frac == "" || len(frac) > Decimals || !allDigits(frac))) {
		return 0, fmt.Errorf("%w: %q: write pesos with at most %d decimals, such as 12.3550", ErrInvalidAmount, s, Decimals)
	}
	var units int64
	for _, c := range whole {
		units = units*10 + int64(c-'0')
	}
	frac += strings.Repeat("0", Decimals-len(frac))
	for _, c := range frac {
		units = units*10 + int64(c-'0')
	}
	if negative {
		units = -units
	}
	return Amount(units), nil
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// String writes the amount in pesos with exactly 4 decimals, as the APIs carry it ("12.3550", "-0.5000").
func (a Amount) String() string {
	sign := ""
	u := uint64(a) //nolint:gosec // G115: the magnitude is taken below for negative values
	if a < 0 {
		sign = "-"
		u = uint64(-(a + 1)) + 1 //nolint:gosec // G115: -(a+1) is non-negative for every negative int64
	}
	return fmt.Sprintf("%s%d.%04d", sign, u/UnitsPerPeso, u%UnitsPerPeso)
}

// ErrAmountTooLarge reports a price that does not fit an Amount (it cannot happen within the platform's limits).
var ErrAmountTooLarge = errors.New("amount too large")

// Price is rate × count (segments, or segments × recipients), exactly (G13-1).
func Price(rate Amount, count int64) (Amount, error) {
	if rate < 0 || count < 0 {
		return 0, fmt.Errorf("price of %d × %d: negative input", rate, count)
	}
	if count != 0 && int64(rate) > math.MaxInt64/count {
		return 0, ErrAmountTooLarge
	}
	return rate * Amount(count), nil
}
