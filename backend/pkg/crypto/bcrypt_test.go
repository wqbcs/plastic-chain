package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashPassword(t *testing.T) {
	hash, err := BcryptHash("test_password_123", 10)
	require.NoError(t, err)
	assert.NotEmpty(t, hash)
	assert.True(t, len(hash) > 20) // bcrypt hash is typically 60 characters
}

func TestHashPasswordEmpty(t *testing.T) {
	hash, err := BcryptHash("", 10)
	require.NoError(t, err)
	assert.NotEmpty(t, hash)
}

func TestComparePasswordHash(t *testing.T) {
	password := "secure_password_123"
	hash, err := BcryptHash(password, 10)
	require.NoError(t, err)

	assert.True(t, ComparePasswordHash(password, hash))
	assert.False(t, ComparePasswordHash("wrong_password", hash))
	assert.False(t, ComparePasswordHash("", hash))
}

func TestComparePasswordHashEdgeCases(t *testing.T) {
	_, err := BcryptHash("test", 10)
	require.NoError(t, err)

	// Empty hash
	assert.False(t, ComparePasswordHash("test", ""))

	// Invalid hash format
	assert.False(t, ComparePasswordHash("test", "invalid_hash"))
}
