package crypto

import (
	"golang.org/x/crypto/bcrypt"
)

// BcryptHash hashes a password using bcrypt with the given cost
func BcryptHash(password string, cost int) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// ComparePasswordHash compares a password with its hashed version.
// The arguments follow the (plaintextPassword, storedHash) order used by
// callers; internally the hash must be passed first to bcrypt.
// Returns true if the password matches the hash.
func ComparePasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
