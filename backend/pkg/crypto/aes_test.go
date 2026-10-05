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

// TestDecryptTamperedCiphertext 篡改任一字节都必须解密失败（GCM 认证标签生效）。
//
// 旧写法 `encrypted[:len-1] + "X"` 是个**假绿**：当密文最后一个 base64 字符
// 恰好就是 'X' 时，篡改什么都没改，解密自然成功。实测 300 次失败 6 次（≈1/64），
// 与"末位字符随 nonce 均匀取 64 个值之一"完全吻合。
//
// 一条 98% 时间绿、2% 时间红的用例，比恒红更危险——它会让 CI 看起来基本正常。
// 修法不是改断言放宽，而是让篡改**必然**改变输入，并显式自证这一点。
func TestDecryptTamperedCiphertext(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	plaintext := []byte("secret message")
	encrypted, err := EncryptAES256GCM(plaintext, key)
	require.NoError(t, err)
	require.NotEmpty(t, encrypted)

	// 覆盖 nonce 区与密文区各若干位置（nonce 12 字节 → base64 前 16 字符）。
	positions := []int{0, 5, 15, 20, 30, len(encrypted) - 1}
	for _, i := range positions {
		// 选一个与原文不同的 base64 字符，确保篡改真的改变了字节。
		repl := byte('A')
		if encrypted[i] == 'A' {
			repl = 'B'
		}
		tampered := encrypted[:i] + string(repl) + encrypted[i+1:]

		// 自证：篡改必须改变输入。少了这一句，本用例仍可能退化为空操作。
		require.NotEqual(t, encrypted, tampered,
			"测试自证失败：位置 %d 的篡改未改变输入，本用例将退化为假绿", i)

		_, err := DecryptAES256GCM(tampered, key)
		assert.Error(t, err, "位置 %d 被篡改后必须解密失败 —— GCM 认证标签未生效？", i)
	}
}

// TestDecryptTamperedCiphertextNeverReturnsPlaintext 更强的不变式：任何篡改下
// 都不得**同时**返回 nil 错误与正确明文。分开写是为了让"返回了错误"与
// "返回了错数据"两种失败可区分。
func TestDecryptTamperedCiphertextNeverReturnsPlaintext(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	plaintext := []byte("secret message")
	encrypted, err := EncryptAES256GCM(plaintext, key)
	require.NoError(t, err)

	for i := 0; i < len(encrypted); i++ {
		repl := byte('A')
		if encrypted[i] == 'A' {
			repl = 'B'
		}
		tampered := encrypted[:i] + string(repl) + encrypted[i+1:]
		got, err := DecryptAES256GCM(tampered, key)
		if err == nil && string(got) == string(plaintext) {
			t.Fatalf("P0：第 %d 位被篡改后仍返回正确明文且无错误 —— 认证形同虚设", i)
		}
	}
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
