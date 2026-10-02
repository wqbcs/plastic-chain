package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

// EncryptAES256GCM encrypts plaintext using AES-256-GCM authenticated encryption.
// Returns base64-encoded ciphertext (nonce + ciphertext concatenated).
func EncryptAES256GCM(plaintext []byte, key []byte) (string, error) {
	if len(key) < 32 {
		return "", errors.New("key must be at least 32 bytes")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// Generate cryptographically secure nonce (NIST SP 800-38A recommends 12 bytes for GCM)
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := aead.Seal(nil, nonce, plaintext, nil)
	result := append(nonce, ciphertext...)
	return base64.StdEncoding.EncodeToString(result), nil
}

// DecryptAES256GCM decrypts a base64-encoded AES-256-GCM ciphertext.
func DecryptAES256GCM(encoded string, key []byte) ([]byte, error) {
	if len(key) < 32 {
		return nil, errors.New("key must be at least 32 bytes")
	}

	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := aead.NonceSize()
	if len(data) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	return aead.Open(nil, nonce, ciphertext, nil)
}

// MaskPhone masks a Chinese phone number: 138****5678
func MaskPhone(phone string) string {
	if len(phone) < 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

// MaskStudentID masks student ID: 2026****01
func MaskStudentID(id string) string {
	if len(id) < 6 {
		return id
	}
	return id[:2] + "****" + id[len(id)-2:]
}

// MaskName masks a Chinese name using rune-level slicing to avoid breaking UTF-8.
// "张三" → "张*", "张三丰" → "张**", "J" → "J"
func MaskName(name string) string {
	runes := []rune(name)
	if len(runes) <= 1 {
		return name
	}
	return string(runes[:1]) + strings.Repeat("*", len(runes)-1)
}

// MaskAddress masks a delivery address to street level using rune-level slicing.
// Keeps all but the last 2 characters, appends "***室".
func MaskAddress(addr string) string {
	runes := []rune(addr)
	if len(runes) < 10 {
		return addr
	}
	keep := len(runes) - 2
	return string(runes[:keep]) + "***室"
}
