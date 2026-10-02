package opendpp

import (
	"testing"
)

func TestValidateGTIN_Success(t *testing.T) {
	tests := []string{
		"12345678",
		"123456789012",
		"1234567890123",
		"8901234567890",
	}
	for _, gtin := range tests {
		if err := ValidateGTIN(gtin); err != nil {
			t.Errorf("ValidateGTIN(%q) should succeed: %v", gtin, err)
		}
	}
}

func TestValidateGTIN_Empty(t *testing.T) {
	if err := ValidateGTIN(""); err == nil {
		t.Error("ValidateGTIN(empty) should fail")
	}
}

func TestValidateGTIN_TooShort(t *testing.T) {
	if err := ValidateGTIN("1234567"); err == nil {
		t.Error("ValidateGTIN(7 digits) should fail")
	}
}

func TestValidateGTIN_TooLong(t *testing.T) {
	if err := ValidateGTIN("123456789012345"); err == nil {
		t.Error("ValidateGTIN(15 digits) should fail")
	}
}

func TestValidateGTIN_NonNumeric(t *testing.T) {
	if err := ValidateGTIN("1234567A"); err == nil {
		t.Error("ValidateGTIN(non-numeric) should fail")
	}
}

func TestValidateBatchNo_Success(t *testing.T) {
	tests := []string{
		"BATCH-001",
		"B001",
		"ABC123",
		"X-1-Y-2",
	}
	for _, bn := range tests {
		if err := ValidateBatchNo(bn); err != nil {
			t.Errorf("ValidateBatchNo(%q) should succeed: %v", bn, err)
		}
	}
}

func TestValidateBatchNo_Empty(t *testing.T) {
	if err := ValidateBatchNo(""); err == nil {
		t.Error("ValidateBatchNo(empty) should fail")
	}
}

func TestValidateBatchNo_InvalidChars(t *testing.T) {
	if err := ValidateBatchNo("batch 001"); err == nil {
		t.Error("ValidateBatchNo(space) should fail")
	}
}

func TestValidateBatchNo_SpecialChars(t *testing.T) {
	if err := ValidateBatchNo("batch@001"); err == nil {
		t.Error("ValidateBatchNo(@) should fail")
	}
}
