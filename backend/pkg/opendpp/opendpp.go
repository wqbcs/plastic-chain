package opendpp

import (
	"fmt"
	"regexp"
)

// gtinRegex validates GTIN format (8-14 digits).
var gtinRegex = regexp.MustCompile(`^\d{8,14}$`)

// batchNoRegex validates batch number format (alphanumeric with hyphens).
var batchNoRegex = regexp.MustCompile(`^[a-zA-Z0-9\-]+$`)

// ValidateGTIN checks if the given product ID is a valid GTIN.
func ValidateGTIN(productID string) error {
	if productID == "" {
		return fmt.Errorf("product ID cannot be empty")
	}
	if !gtinRegex.MatchString(productID) {
		return fmt.Errorf("invalid GTIN format: %q", productID)
	}
	return nil
}

// ValidateBatchNo checks if the batch number is valid.
func ValidateBatchNo(batchNo string) error {
	if batchNo == "" {
		return fmt.Errorf("batch number cannot be empty")
	}
	if !batchNoRegex.MatchString(batchNo) {
		return fmt.Errorf("invalid batch number format: %q", batchNo)
	}
	return nil
}
