package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptDecryptAES256GCM(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	plaintext := []byte("Hello, World! This is a test message for AES-256-GCM encryption.")

	encrypted, err := EncryptAES256GCM(plaintext, key)
	require.NoError(t, err)
	assert.NotEmpty(t, encrypted)

	decrypted, err := DecryptAES256GCM(encrypted, key)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

func TestEncryptDecryptAES256GCMEmpty(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	// Empty plaintext should still work
	encrypted, err := EncryptAES256GCM([]byte{}, key)
	require.NoError(t, err)

	decrypted, err := DecryptAES256GCM(encrypted, key)
	require.NoError(t, err)
	assert.Empty(t, decrypted)
}

func TestEncryptDecryptAES256GCMChinese(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	plaintext := []byte("中文测试消息：塑料链回收系统")

	encrypted, err := EncryptAES256GCM(plaintext, key)
	require.NoError(t, err)

	decrypted, err := DecryptAES256GCM(encrypted, key)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

func TestEncryptKeyTooShort(t *testing.T) {
	key := make([]byte, 31)
	for i := range key {
		key[i] = byte(i)
	}

	_, err := EncryptAES256GCM([]byte("test"), key)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "key must be at least 32 bytes")
}

func TestDecryptKeyTooShort(t *testing.T) {
	key := make([]byte, 31)
	for i := range key {
		key[i] = byte(i)
	}

	_, err := DecryptAES256GCM("dGVzdA==", key)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "key must be at least 32 bytes")
}

func TestDecryptCiphertextTooShort(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	// Base64 encoded data that's too short (less than nonce size)
	_, err := DecryptAES256GCM("dGVzdA==", key)
	assert.Error(t, err)
}

func TestDecryptInvalidBase64(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	_, err := DecryptAES256GCM("not-valid-base64!!!", key)
	assert.Error(t, err)
}

func TestDecryptTamperedCiphertext(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	plaintext := []byte("secret message")
	encrypted, err := EncryptAES256GCM(plaintext, key)
	require.NoError(t, err)

	// Tamper with the ciphertext
	tampered := encrypted[:len(encrypted)-1] + "X"
	_, err = DecryptAES256GCM(tampered, key)
	assert.Error(t, err)
}

func TestDecryptWrongKey(t *testing.T) {
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	for i := range key1 {
		key1[i] = byte(i)
		key2[i] = byte(i + 1)
	}

	plaintext := []byte("secret message")
	encrypted, err := EncryptAES256GCM(plaintext, key1)
	require.NoError(t, err)

	_, err = DecryptAES256GCM(encrypted, key2)
	assert.Error(t, err)
}
