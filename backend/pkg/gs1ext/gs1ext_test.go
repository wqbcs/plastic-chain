package gs1ext

import (
	"testing"
	"time"
)

func TestValidateGTINValid(t *testing.T) {
	cases := []string{"12345678", "123456789012", "1234567890123", "12345678901234"}
	for _, gtin := range cases {
		if err := ValidateGTIN(gtin); err != nil {
			t.Errorf("ValidateGTIN(%q) error: %v", gtin, err)
		}
	}
}

func TestValidateGTINInvalid(t *testing.T) {
	cases := []string{"", "123", "123456789012345", "abcdefghijkl"}
	for _, gtin := range cases {
		if err := ValidateGTIN(gtin); err == nil {
			t.Errorf("ValidateGTIN(%q) expected error, got nil", gtin)
		}
	}
}

func TestBuildBatchEntry(t *testing.T) {
	entry := BuildBatchEntry(
		"https://example.com", "BATCH-001", "1234567890123", 100,
		"DONE", "seal-hash", "ades", "eidas-hash",
		time.Now(),
	)
	if entry.BatchNo != "BATCH-001" {
		t.Errorf("BatchNo = %q, want %q", entry.BatchNo, "BATCH-001")
	}
	if entry.ProductID != "1234567890123" {
		t.Errorf("ProductID = %q, want %q", entry.ProductID, "1234567890123")
	}
	if entry.OrgID != "100" {
		t.Errorf("OrgID = %q, want %q", entry.OrgID, "100")
	}
	if entry.RegistryURI == "" {
		t.Error("RegistryURI should not be empty")
	}
}

func TestBuildBatchEntryNoRegistryURL(t *testing.T) {
	entry := BuildBatchEntry(
		"", "BATCH-002", "1234567890123", 100,
		"DONE", "", "", "",
		time.Now(),
	)
	if entry.RegistryURI == "" {
		t.Error("RegistryURI should not be empty")
	}
	if entry.BatchNo != "BATCH-002" {
		t.Errorf("BatchNo = %q, want %q", entry.BatchNo, "BATCH-002")
	}
}
