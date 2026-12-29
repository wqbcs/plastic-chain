package jwt

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// jwtSecret holds the HMAC signing secret shared by access and refresh tokens.
// Both token types are signed with the same secret (a single required
// JWT_SECRET env var) and are distinguished at parse time by the `type` claim.
var jwtSecret []byte

// Token type claims distinguish an access token from a refresh token so that
// a refresh token can never be used as an access token (and vice-versa).
const (
	AccessTokenType  = "access"
	RefreshTokenType = "refresh"
)

// Token lifetimes per the P1 security hardening spec (R5).
const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 7 * 24 * time.Hour
)

// MinJWTSecretLength is the minimum length for the JWT secret per RFC 7518 §3.2.
// HS256 requires a key >= 256 bits = 32 bytes.
const MinJWTSecretLength = 32

// ValidJWTAlgorithms is the whitelist of allowed signing algorithms.
// Only HS256 is permitted to prevent alg confusion attacks.
var ValidJWTAlgorithms = []string{"HS256"}

// Claims contains user identity info for JWT tokens.
type Claims struct {
	UserID uint64 `json:"user_id"`
	Role   string `json:"role"` // "user", "admin", "manager"
	Type   string `json:"type"` // AccessTokenType | RefreshTokenType
	JTI    string `json:"jti"`  // unique token id, guarantees uniqueness even when issued in the same second
	jwt.RegisteredClaims
}

// Init sets the JWT signing secret. Must be called at startup.
// Returns an error if the secret is shorter than MinJWTSecretLength.
func Init(secret string) error {
	if len(secret) < MinJWTSecretLength {
		return fmt.Errorf("JWT secret must be at least %d characters, got %d", MinJWTSecretLength, len(secret))
	}
	jwtSecret = []byte(secret)
	return nil
}

func generateToken(userID uint64, role, tokenType string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID: userID,
		Role:   role,
		Type:   tokenType,
		JTI:    randomJTI(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "plastic-chain",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

// randomJTI returns a cryptographically random token id. It guarantees that
// two tokens issued for the same user within the same second are still unique
// (which keeps the stored refresh-token hash unique and makes rotation/reuse
// detection correct).
func randomJTI() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// rand.Read should never fail; fall back to a time-based value.
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(b)
}

// GenerateAccessToken issues a short-lived access token (type="access", 15m).
func GenerateAccessToken(userID uint64, role string) (string, error) {
	return generateToken(userID, role, AccessTokenType, AccessTokenTTL)
}

// GenerateRefreshToken issues a long-lived refresh token (type="refresh", 7d).
func GenerateRefreshToken(userID uint64, role string) (string, error) {
	return generateToken(userID, role, RefreshTokenType, RefreshTokenTTL)
}

func parseClaims(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	}, jwt.WithValidMethods(ValidJWTAlgorithms))
	if err != nil {
		return nil, errors.New("invalid or expired token")
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token claims")
	}
	return claims, nil
}

// ParseAndValidate parses and validates any JWT token (legacy helper).
func ParseAndValidate(tokenStr string) (*Claims, error) {
	return parseClaims(tokenStr)
}

// ParseAccessToken parses and validates a token, requiring type="access".
func ParseAccessToken(tokenStr string) (*Claims, error) {
	claims, err := parseClaims(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Type != AccessTokenType {
		return nil, errors.New("not an access token")
	}
	return claims, nil
}

// ParseRefreshToken parses and validates a token, requiring type="refresh".
func ParseRefreshToken(tokenStr string) (*Claims, error) {
	claims, err := parseClaims(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Type != RefreshTokenType {
		return nil, errors.New("not a refresh token")
	}
	return claims, nil
}
