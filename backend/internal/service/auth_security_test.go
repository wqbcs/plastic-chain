package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
)

func TestDualTokenTypeSeparation(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	// WechatLogin to create user instead of Register/Login
	_, rt, err := svc.WechatLogin("dual_user")
	if err != nil {
		t.Fatalf("WechatLogin: %v", err)
	}

	// Access token must validate as access type and reject as refresh type.
	at, rt2, err := svc.RefreshToken(rt)
	if err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}

	if _, err := jwt.ParseAccessToken(at); err != nil {
		t.Fatalf("access token should parse as access: %v", err)
	}
	if _, err := jwt.ParseRefreshToken(at); err == nil {
		t.Fatal("access token must NOT validate as a refresh token")
	}

	// Refresh token must validate as refresh type and reject as access type.
	if _, err := jwt.ParseRefreshToken(rt2); err != nil {
		t.Fatalf("refresh token should parse as refresh: %v", err)
	}
	if _, err := jwt.ParseAccessToken(rt2); err == nil {
		t.Fatal("refresh token must NOT validate as an access token")
	}
}

func TestRefreshRotationHappyPath(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	_, rt, err := svc.WechatLogin("rot_user")
	if err != nil {
		t.Fatalf("WechatLogin: %v", err)
	}

	// Rotate the refresh token.
	at2, rt2, err := svc.RefreshToken(rt)
	if err != nil {
		t.Fatalf("RefreshToken failed: %v", err)
	}
	if at2 == "" || rt2 == "" {
		t.Fatal("expected new token pair")
	}
	if rt2 == rt {
		t.Fatal("refresh rotation must issue a new refresh token")
	}
	if _, err := jwt.ParseAccessToken(at2); err != nil {
		t.Fatalf("new access token invalid: %v", err)
	}

	// The new pair works for a second rotation.
	if _, _, err := svc.RefreshToken(rt2); err != nil {
		t.Fatalf("second rotation with new refresh failed: %v", err)
	}

	// The OLD refresh token must now fail (reuse detection).
	if _, _, err := svc.RefreshToken(rt); err == nil {
		t.Fatal("old refresh token should be rejected after rotation")
	}
}

func TestRefreshReuseDetectionRevokesAll(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	_, rt, err := svc.WechatLogin("reuse_user")
	if err != nil {
		t.Fatalf("WechatLogin: %v", err)
	}

	// First refresh succeeds and returns a new refresh token.
	at2, rt2, err := svc.RefreshToken(rt)
	if err != nil {
		t.Fatalf("first RefreshToken failed: %v", err)
	}
	_ = at2

	// Reuse the OLD refresh token: must be rejected AND revoke everything.
	if _, _, err := svc.RefreshToken(rt); err == nil {
		t.Fatal("reused refresh token should be rejected")
	}

	// The legitimately-issued new refresh token is also revoked (reuse = compromise).
	if _, _, err := svc.RefreshToken(rt2); err == nil {
		t.Fatal("after reuse detection, the newer refresh token must also be revoked")
	}
}

func TestLogoutRevokesRefresh(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	_, rt, err := svc.WechatLogin("logout_user")
	if err != nil {
		t.Fatalf("WechatLogin: %v", err)
	}
	at, _, err := svc.RefreshToken(rt)
	if err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}

	if err := svc.Logout(at); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}

	// After logout, the refresh token can no longer be rotated.
	if _, _, err := svc.RefreshToken(rt); err == nil {
		t.Fatal("refresh token must be unusable after logout")
	}
}

// Ensure the repository's not-found path is consistent with errcode.ErrNotFound.
func TestRefreshTokenRepoNotFound(t *testing.T) {
	db := setupTestDB(t)
	repo := repository.NewRefreshTokenRepository(db)
	if _, err := repo.GetByUserID(999999); err != errcode.ErrNotFound {
		t.Fatalf("expected ErrNotFound for unknown user, got %v", err)
	}
}
