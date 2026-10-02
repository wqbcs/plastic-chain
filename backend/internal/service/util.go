package service

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// generateVerificationCode returns a zero-padded 6-digit numeric code for a
// recycling order. It uses crypto/rand so the code is unpredictable; the
// fallback value is only reached in the (practically impossible) error path.
func generateVerificationCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64())
}
