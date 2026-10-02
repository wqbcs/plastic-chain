package gs1ext

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// RegistryEntry represents a single batch passport entry for EU DPP registry.
type RegistryEntry struct {
	RegistryURI  string    `json:"registryUri"`
	BatchNo      string    `json:"batch_no"`
	ProductID    string    `json:"product_id"`
	OrgID        string    `json:"org_id"`
	Status       string    `json:"status"`
	SealHash     string    `json:"seal_hash,omitempty"`
	Algo         string    `json:"algo,omitempty"`
	EidasSealHash string   `json:"eidas_seal_hash,omitempty"`
	SubmittedAt  time.Time `json:"submitted_at"`
}

// RegistryBatchRequest represents a batch registration request.
type RegistryBatchRequest struct {
	BatchNo     string          `json:"batch_no"`
	Entries     []RegistryEntry `json:"entries"`
	SubmittedAt string          `json:"submitted_at"`
}

// gtinRegex validates GS1 GTIN format (8, 12, 13, or 14 digits).
var gtinRegex = regexp.MustCompile(`^\d{8,14}$`)

// ValidateGTIN checks if the given string is a valid GS1 GTIN.
func ValidateGTIN(gtin string) error {
	if gtin == "" {
		return fmt.Errorf("GTIN cannot be empty")
	}
	if !gtinRegex.MatchString(gtin) {
		return fmt.Errorf("invalid GTIN format: %q (must be 8-14 digits)", gtin)
	}
	return nil
}

// BuildBatchEntry creates a RegistryEntry with a generated RegistryURI.
func BuildBatchEntry(
	registryURL, batchNo, productID string,
	orgID uint64,
	status, sealHash, algo, eidasSealHash string,
	createdAt time.Time,
) RegistryEntry {
	uri := fmt.Sprintf("urn:epcglobal:gs1:uri:%s/%s", registryURL, batchNo)
	if registryURL == "" {
		uri = fmt.Sprintf("test://batch/%s", batchNo)
	}
	return RegistryEntry{
		RegistryURI:   uri,
		BatchNo:       batchNo,
		ProductID:     productID,
		OrgID:         strconv.FormatUint(orgID, 10),
		Status:        status,
		SealHash:      sealHash,
		Algo:          algo,
		EidasSealHash: eidasSealHash,
		SubmittedAt:   createdAt,
	}
}
