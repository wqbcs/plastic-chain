package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/plastic-chain/backend/pkg/wechat"
	"gorm.io/gorm"
)

// setupTestDB opens an in-memory SQLite database and runs AutoMigrate for all models.
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.CarbonAccount{}, &model.PointsTransaction{},
		&model.RecyclingOrder{}, &model.CarbonCoefficient{}, &model.RecoveryPoint{},
		&model.Product{}, &model.ExchangeItem{}, &model.ExchangeOrder{},
		&model.SourceRecord{}, &model.SysConfig{}, &model.RefreshToken{},
		&model.InviteRelation{}, &model.Challenge{},
		&model.Team{}, &model.TeamMember{},
		&model.VerifyEffect{},      // S12 P0-B 核销效果账本
		&model.CarbonEquivalence{}, // F5 个人影响面板等价物参考表
		&model.ChallengeClaim{},    // 挑战奖励发放事实表（00012）
	); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

// newTestAuthService wires an AuthService with all repositories for tests.
func newTestAuthService(t *testing.T, db *gorm.DB) AuthService {
	t.Helper()
	return newTestAuthServiceWith(t, db, nil, true)
}

func newTestAuthServiceWith(t *testing.T, db *gorm.DB, exchanger WechatCodeExchanger, allowDemo bool) AuthService {
	t.Helper()
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	refreshRepo := repository.NewRefreshTokenRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)
	return NewAuthService(userRepo, carbonRepo, pointsRepo, refreshRepo, inviteSvc, exchanger, allowDemo)
}

type fakeExchanger struct {
	session *wechat.Session
	err     error
}

func (f fakeExchanger) Exchange(context.Context, string) (*wechat.Session, error) {
	return f.session, f.err
}

func TestAdminLogin(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestAuthService(t, db)

	hash, err := crypto.BcryptHash("adminpw123", 12)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	admin := &model.User{OpenID: "admin1", Nickname: "A", Role: "admin", PasswordHash: hash, Status: "ACTIVE"}
	if err := userRepo.Create(admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	at, rt, err := svc.AdminLogin("admin1", "adminpw123")
	if err != nil {
		t.Fatalf("AdminLogin failed: %v", err)
	}
	if at == "" || rt == "" {
		t.Fatal("expected both tokens to be returned")
	}
	claims, err := jwt.ParseAccessToken(at)
	if err != nil {
		t.Fatalf("access token must parse as access type: %v", err)
	}
	if claims.Role != "admin" {
		t.Fatalf("expected admin role, got %s", claims.Role)
	}

	// A non-admin user must be rejected by AdminLogin.
	hash2, _ := crypto.BcryptHash("userpw123", 12)
	normal := &model.User{OpenID: "normal1", Nickname: "N", Role: "user", PasswordHash: hash2, Status: "ACTIVE"}
	if err := userRepo.Create(normal); err != nil {
		t.Fatalf("create normal: %v", err)
	}
	if _, _, err := svc.AdminLogin("normal1", "userpw123"); err == nil {
		t.Fatal("expected non-admin user to be rejected")
	}
}

func TestWechatLogin(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	at, rt, err := svc.WechatLogin("abc123")
	if err != nil {
		t.Fatalf("WechatLogin failed: %v", err)
	}
	if at == "" || rt == "" {
		t.Fatal("expected both tokens")
	}

	// A second login with the same code returns the same user but rotates the
	// refresh token (the old refresh is revoked).
	_, rt2, err := svc.WechatLogin("abc123")
	if err != nil {
		t.Fatalf("WechatLogin second call failed: %v", err)
	}
	if rt == rt2 {
		t.Fatal("expected a newly issued refresh token on repeated login")
	}
}

// 演示身份必须由 code 稳定映射：同一台设备的 guest code 重复登录只能是
// 同一个 user_id，不同 code 才是不同账号。旧实现把一次性 code 直接当 openid，
// 每次登录都新建账号、重发登录积分。
func TestWechatLogin_DemoIdentityIsStable(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	first, _, err := svc.WechatLogin("guest-device-A")
	if err != nil {
		t.Fatalf("first login: %v", err)
	}
	second, _, err := svc.WechatLogin("guest-device-A")
	if err != nil {
		t.Fatalf("second login: %v", err)
	}
	other, _, err := svc.WechatLogin("guest-device-B")
	if err != nil {
		t.Fatalf("other device login: %v", err)
	}

	idOf := func(token string) uint64 {
		claims, err := jwt.ParseAccessToken(token)
		if err != nil {
			t.Fatalf("parse token: %v", err)
		}
		return claims.UserID
	}
	if idOf(first) != idOf(second) {
		t.Fatalf("same guest code must map to the same user: %d vs %d", idOf(first), idOf(second))
	}
	if idOf(first) == idOf(other) {
		t.Fatalf("different guest codes must map to different users, both got %d", idOf(first))
	}

	userRepo := repository.NewUserRepository(db)
	user, err := userRepo.FindByOpenID("demo:guest-device-A")
	if err != nil || user == nil {
		t.Fatalf("expected demo user persisted, got user=%v err=%v", user, err)
	}
	if strings.Contains(user.Nickname, "WeChat User") {
		t.Fatalf("new user must not show the English placeholder nickname, got %q", user.Nickname)
	}
	if !strings.HasPrefix(user.Nickname, "塑链用户") {
		t.Fatalf("expected readable default nickname, got %q", user.Nickname)
	}
}

func TestWechatLogin_FailsClosedWithoutExchangerOrDemo(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthServiceWith(t, db, nil, false)

	_, _, err := svc.WechatLogin("any-code")
	if !errors.Is(err, ErrWechatUnavailable) {
		t.Fatalf("expected ErrWechatUnavailable, got %v", err)
	}
}

func TestWechatLogin_UsesExchangedOpenID(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	exchanger := fakeExchanger{session: &wechat.Session{OpenID: "o-real-openid"}}
	svc := newTestAuthServiceWith(t, db, exchanger, false)

	_, _, err := svc.WechatLogin("one-time-code")
	if err != nil {
		t.Fatalf("login with real exchanger: %v", err)
	}

	userRepo := repository.NewUserRepository(db)
	user, err := userRepo.FindByOpenID("o-real-openid")
	if err != nil || user == nil {
		t.Fatalf("expected user persisted with exchanged openid, got user=%v err=%v", user, err)
	}
}

func TestWechatLogin_MapsInvalidCode(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthServiceWith(t, db, fakeExchanger{err: wechat.ErrInvalidCode}, false)

	_, _, err := svc.WechatLogin("expired-code")
	if !errors.Is(err, ErrWechatCodeInvalid) {
		t.Fatalf("expected ErrWechatCodeInvalid, got %v", err)
	}
}

func TestWechatLogin_MapsExchangeOutageToUnavailable(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthServiceWith(t, db, fakeExchanger{err: errors.New("network down")}, false)

	_, _, err := svc.WechatLogin("some-code")
	if !errors.Is(err, ErrWechatUnavailable) {
		t.Fatalf("expected ErrWechatUnavailable for exchange outage, got %v", err)
	}
}

func TestRefreshToken_Success(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	// Login to get a refresh token.
	_, oldRefresh, err := svc.WechatLogin("refresh-test")
	if err != nil {
		t.Fatalf("WechatLogin failed: %v", err)
	}

	// Refresh token rotation must succeed.
	newAccess, newRefresh, err := svc.RefreshToken(oldRefresh)
	if err != nil {
		t.Fatalf("RefreshToken failed: %v", err)
	}
	if newAccess == "" || newRefresh == "" {
		t.Fatal("expected both new tokens")
	}
	if newRefresh == oldRefresh {
		t.Fatal("expected a rotated refresh token")
	}

	// The old refresh must no longer work.
	_, _, err = svc.RefreshToken(oldRefresh)
	if err == nil {
		t.Fatal("expected error when using rotated-away refresh token")
	}
}

func TestRefreshToken_InvalidToken(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	_, _, err := svc.RefreshToken("bad-token")
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
}

func TestLogout(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	// Login to create a session.
	at, rt, err := svc.WechatLogin("logout-test")
	if err != nil {
		t.Fatalf("WechatLogin failed: %v", err)
	}

	// Logout using access token.
	if err := svc.Logout(at); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}

	// Refresh token must no longer work.
	_, _, err = svc.RefreshToken(rt)
	if err == nil {
		t.Fatal("expected error after logout")
	}
}

func TestLogoutByRefresh(t *testing.T) {
	if err := jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
	db := setupTestDB(t)
	svc := newTestAuthService(t, db)

	// Login to create a session.
	_, rt, err := svc.WechatLogin("logout-refresh-test")
	if err != nil {
		t.Fatalf("WechatLogin failed: %v", err)
	}

	// Rotate the refresh token first so we have a new one.
	_, newRefresh, err := svc.RefreshToken(rt)
	if err != nil {
		t.Fatalf("RefreshToken failed: %v", err)
	}

	// Logout by refresh must end the session.
	if err := svc.LogoutByRefresh(newRefresh); err != nil {
		t.Fatalf("LogoutByRefresh failed: %v", err)
	}

	// The new refresh token must no longer work.
	_, _, err = svc.RefreshToken(newRefresh)
	if err == nil {
		t.Fatal("expected error after logout by refresh")
	}
}
