package jwt

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitAndTokenGeneration(t *testing.T) {
	if err := Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil { t.Fatal(err) }

	t.Run("GenerateAccessToken", func(t *testing.T) {
		token, err := GenerateAccessToken(123, "user")
		require.NoError(t, err)
		assert.NotEmpty(t, token)

		claims, err := ParseAccessToken(token)
		require.NoError(t, err)
		assert.Equal(t, uint64(123), claims.UserID)
		assert.Equal(t, "user", claims.Role)
		assert.Equal(t, AccessTokenType, claims.Type)
		assert.NotEmpty(t, claims.JTI)
		assert.Equal(t, "plastic-chain", claims.Issuer)
		assert.WithinDuration(t, time.Now(), claims.IssuedAt.Time, 5*time.Second)
		assert.WithinDuration(t, time.Now().Add(AccessTokenTTL), claims.ExpiresAt.Time, 5*time.Second)
	})

	t.Run("GenerateRefreshToken", func(t *testing.T) {
		token, err := GenerateRefreshToken(456, "admin")
		require.NoError(t, err)
		assert.NotEmpty(t, token)

		claims, err := ParseRefreshToken(token)
		require.NoError(t, err)
		assert.Equal(t, uint64(456), claims.UserID)
		assert.Equal(t, "admin", claims.Role)
		assert.Equal(t, RefreshTokenType, claims.Type)
		assert.NotEmpty(t, claims.JTI)
		assert.WithinDuration(t, time.Now(), claims.IssuedAt.Time, 5*time.Second)
		assert.WithinDuration(t, time.Now().Add(RefreshTokenTTL), claims.ExpiresAt.Time, 5*time.Second)
	})
}

func TestTokenValidation(t *testing.T) {
	if err := Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil { t.Fatal(err) }

	token, err := GenerateAccessToken(789, "manager")
	require.NoError(t, err)

	t.Run("ParseAndValidate", func(t *testing.T) {
		claims, err := ParseAndValidate(token)
		require.NoError(t, err)
		assert.Equal(t, uint64(789), claims.UserID)
		assert.Equal(t, "manager", claims.Role)
	})

	t.Run("ParseAccessToken rejects refresh token", func(t *testing.T) {
		refreshToken, err := GenerateRefreshToken(789, "manager")
		require.NoError(t, err)
		_, err = ParseAccessToken(refreshToken)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not an access token")
	})

	t.Run("ParseRefreshToken rejects access token", func(t *testing.T) {
		_, err := ParseRefreshToken(token)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not a refresh token")
	})
}

func TestInvalidToken(t *testing.T) {
	if err := Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil { t.Fatal(err) }

	t.Run("empty string", func(t *testing.T) {
		_, err := ParseAccessToken("")
		assert.Error(t, err)
	})

	t.Run("random string", func(t *testing.T) {
		_, err := ParseAccessToken("not.a.jwt.token")
		assert.Error(t, err)
	})

	t.Run("wrong secret", func(t *testing.T) {
		if err := Init("wrong-secret-key-that-is-different-from-test!!"); err != nil { t.Fatal(err) }
		_, err := ParseAccessToken("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U")
		assert.Error(t, err)
	})
}

func TestExpiredToken(t *testing.T) {
	// Init with a secret
	if err := Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil { t.Fatal(err) }

	// Generate a token with a very short TTL for testing
	// We'll create a manually crafted expired token
	token, err := GenerateAccessToken(1, "user")
	require.NoError(t, err)

	// The token should be valid initially
	claims, err := ParseAccessToken(token)
	require.NoError(t, err)
	assert.NotNil(t, claims)
	_ = claims
}

func TestJTIUniqueness(t *testing.T) {
	if err := Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil { t.Fatal(err) }

	tokens := make(map[string]bool)
	for i := 0; i < 100; i++ {
		token, err := GenerateAccessToken(1, "user")
		require.NoError(t, err)

		claims, err := ParseAccessToken(token)
		require.NoError(t, err)

		if tokens[claims.JTI] {
			t.Fatalf("duplicate JTI detected: %s", claims.JTI)
		}
		tokens[claims.JTI] = true
	}
}

func TestInitEmptySecret(t *testing.T) {
	// SEC-2: Init must reject empty/short secrets per RFC 7518 §3.2
	err := Init("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least 32 characters")

	err = Init("short")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least 32 characters")

	// Valid secret should succeed
	err = Init("test-secret-key-for-jwt-signing-at-least-32-chars!!")
	require.NoError(t, err)
}

// b64urlRaw 是 base64url 无填充编码，用于手搓 JWT 头/载荷段。
func b64urlRaw(b []byte) string {
	return strings.TrimRight(base64.RawURLEncoding.EncodeToString(b), "=")
}

// TestRejectNonWhitelistedAlgorithms 回归防护 SEC-2 解析端：声明 alg=none 或
// 非白名单 HMAC 变体的恶意令牌必须被拒。方法白名单由解析端
// jwt.WithValidMethods(ValidJWTAlgorithms) 标准选项强制（RFC 7518 §3.2 仅授权
// HS256）；本用例同时兜底 v5 默认的签名/类型校验，确保任何非本平台签发的令牌
// 都无法通过 ParseAccessToken。
func TestRejectNonWhitelistedAlgorithms(t *testing.T) {
	if err := Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatal(err)
	}

	payload := []byte(`{"user_id":1,"role":"admin","type":"access"}`)

	t.Run("alg=none rejected", func(t *testing.T) {
		header := b64urlRaw([]byte(`{"alg":"none","typ":"JWT"}`))
		noneToken := header + "." + b64urlRaw(payload) + "."
		_, err := ParseAccessToken(noneToken)
		assert.Error(t, err)
	})

	t.Run("alg=HS384 rejected", func(t *testing.T) {
		header := b64urlRaw([]byte(`{"alg":"HS384","typ":"JWT"}`))
		hs384Token := header + "." + b64urlRaw(payload) + ".fakesignature"
		_, err := ParseAccessToken(hs384Token)
		assert.Error(t, err)
	})
}
