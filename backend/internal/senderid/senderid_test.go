package senderid

import (
	"errors"
	"strings"
	"testing"
)

// comparisonCases are shared with the integration test that checks the database function agrees.
var comparisonCases = map[string]string{
	"EXAMPLECO":    "exampleco",
	"ExampleCo":    "exampleco",
	" ExampleCo  ": "exampleco",
	"\tExampleCo":  "\texampleco", // only U+0020 is trimmed
	"BANK-1":       "bank-1",
	"Ünïcode":      "Ünïcode", // only A to Z fold
	"ＥＸＡＭＰＬＥ":      "ＥＸＡＭＰＬＥ", // full-width letters stay distinct (look-alikes, DG-10.7)
	"EXAMPLEİ":     "exampleİ",
	"a b":          "a b",
	"":             "",
	"   ":          "",
}

func TestComparisonKeyRuleVersion1(t *testing.T) {
	t.Parallel()
	for in, want := range comparisonCases {
		if got := ComparisonKey(in); got != want {
			t.Errorf("ComparisonKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidation(t *testing.T) {
	t.Parallel()
	for v, ok := range map[string]bool{
		"A": true, "EXAMPLECO": true, "ABCDEFGHIJK": true, "ABCDEFGHIJKL": false, "": false, " ABC": false, "ABC ": false,
		"AB\x00C": false, "AB\nC": false, "AB\u0085C": false, "MY SHOP": true,
	} {
		if err := ValidateRequested(v); (err == nil) != ok {
			t.Errorf("ValidateRequested(%q) = %v, want ok %v", v, err, ok)
		}
	}
	if err := ValidateExisting(strings.Repeat("A", 32)); err != nil {
		t.Errorf("32 characters under the earlier rule: %v", err)
	}
	if err := ValidateExisting(strings.Repeat("A", 33)); err == nil {
		t.Error("33 characters accepted")
	}
	if ValidatePurpose("too short") == nil || ValidatePurpose(strings.Repeat("x", 501)) == nil || ValidatePurpose("Order updates for customers") != nil {
		t.Error("purpose length rule")
	}
	if ValidatePurpose("Order\x07updates for customers") == nil || ValidatePurpose("          ") == nil {
		t.Error("purpose control characters or blank")
	}
	if ValidateCustomerReference("") != nil || ValidateCustomerReference(strings.Repeat("r", 65)) == nil {
		t.Error("customer reference rule")
	}
	if !errors.Is(ValidateCustomerReason("", true), ErrCustomerReasonRequired) || ValidateCustomerReason("", false) != nil {
		t.Error("required customer reason")
	}
	if ValidateCustomerReason("short", false) == nil || ValidateCustomerReason("The brand owner withdrew consent.", true) != nil {
		t.Error("customer reason length rule")
	}
	if ValidateProvisioningReference("") == nil || ValidateProvisioningReference(" M360-1") == nil ||
		ValidateProvisioningReference(strings.Repeat("p", 129)) == nil || ValidateProvisioningReference("M360-PROV-0001") != nil {
		t.Error("provisioning reference rule")
	}
}
