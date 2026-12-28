package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/plastic-chain/backend/pkg/wechat"
)

// WechatCodeExchanger 抽象微信 code2session，便于在测试中替换。
type WechatCodeExchanger interface {
	Exchange(ctx context.Context, code string) (*wechat.Session, error)
}

// ErrWechatUnavailable 表示服务端未配置微信登录（或交换服务不可达）。
// 调用方应映射为 503，而不是 401/500。
var ErrWechatUnavailable = errors.New("wechat login is unavailable")

// ErrWechatCodeInvalid 表示 code 无效/过期/已被使用。
var ErrWechatCodeInvalid = errors.New("wechat login code is invalid")

// AuthService handles authentication and registration business logic.
type AuthService interface {
	WechatLogin(code string) (string, string, error)
	// RefreshToken validates a refresh token, rotates it (issues a new access +
	// refresh pair and revokes the old refresh), and returns the new pair. If
	// the presented refresh token does not match the stored hash, reuse is
	// detected and all of the user's refresh tokens are revoked.
	RefreshToken(refresh string) (string, string, error)
	// Logout revokes every refresh token for the user identified by the access
	// token (effectively ending all sessions for that user).
	Logout(access string) error
	// LogoutByRefresh revokes every refresh token for the user identified by a
	// refresh token. Needed because access tokens live only ~15 minutes: a user
	// clicking "sign out" after an idle period would otherwise present an
	// expired access token and fail to end the session, leaving the long-lived
	// refresh cookie usable.
	LogoutByRefresh(refresh string) error
	AdminLogin(username, password string) (string, string, error)
}

type authService struct {
	userRepo        *repository.UserRepository
	carbonRepo      *repository.CarbonRepository
	pointsRepo      *repository.PointsTransactionRepository
	refreshRepo     *repository.RefreshTokenRepository
	inviteService   InviteService
	wechatExchanger WechatCodeExchanger
	// allowDemoLogin 只在非生产环境为 true。演示通道必须显式开启，
	// 绝不因为"没配凭证"而自动生效于生产。
	allowDemoLogin bool
}

// NewAuthService builds an AuthService backed by real repositories.
//
// wechatExchanger 为 nil 时不会自动降级：只有 allowDemoLogin=true 才接受
// 演示 code。生产环境由 config.Load 保证 exchanger 非 nil（缺凭证直接启动失败）。
func NewAuthService(
	userRepo *repository.UserRepository,
	carbonRepo *repository.CarbonRepository,
	pointsRepo *repository.PointsTransactionRepository,
	refreshRepo *repository.RefreshTokenRepository,
	inviteService InviteService,
	wechatExchanger WechatCodeExchanger,
	allowDemoLogin bool,
) AuthService {
	return &authService{
		userRepo:        userRepo,
		carbonRepo:      carbonRepo,
		pointsRepo:      pointsRepo,
		refreshRepo:     refreshRepo,
		inviteService:   inviteService,
		wechatExchanger: wechatExchanger,
		allowDemoLogin:  allowDemoLogin,
	}
}

// resolveOpenID 把一次性登录 code 换成稳定用户标识。
//
// 旧实现直接把 code 拼进 openid，而 code 是一次性临时凭证：同一设备每次登录
// 都会得到新 openid，进而新建账号、重新发放登录积分，历史订单与碳资产全部
// "消失"。这里区分三种情况：
//  1. 已配置微信客户端 → 官方 code2session；
//  2. 未配置且允许演示 → demo:<code>（前端使用本机持久化的 guest code）；
//  3. 未配置且不允许演示 → ErrWechatUnavailable（fail-closed）。
func (s *authService) resolveOpenID(code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", ErrWechatCodeInvalid
	}
	if s.wechatExchanger != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		session, err := s.wechatExchanger.Exchange(ctx, code)
		if err != nil {
			if errors.Is(err, wechat.ErrInvalidCode) {
				return "", ErrWechatCodeInvalid
			}
			return "", ErrWechatUnavailable
		}
		return session.OpenID, nil
	}
	if !s.allowDemoLogin {
		return "", ErrWechatUnavailable
	}
	return "demo:" + code, nil
}

// defaultNickname 为新用户生成可读昵称。真实微信昵称需要用户主动授权
// （getUserProfile 已受限），在拿到授权前不要把英文占位符直接展示给用户。
// openid 是稳定标识，取末四位既避免重名，也不泄露完整 openid。
func defaultNickname(openid string) string {
	suffix := openid
	if len(suffix) > 4 {
		suffix = suffix[len(suffix)-4:]
	}
	return "塑链用户" + strings.ToUpper(suffix)
}

// hashToken returns the hex-encoded SHA-256 of a raw token. Only this hash is
// persisted, never the raw token.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// issueTokens generates a fresh access + refresh pair for a user and persists
// the SHA-256 hash of the refresh token so it can be rotated and validated. Any
// previously stored refresh token for the user is revoked first, so a user has
// at most one active refresh token (single-session semantics).
func (s *authService) issueTokens(userID uint64, role string) (string, string, error) {
	// Revoke any prior refresh token for this user before issuing a new one.
	if err := s.refreshRepo.DeleteByUserID(userID); err != nil {
		return "", "", err
	}

	access, err := jwt.GenerateAccessToken(userID, role)
	if err != nil {
		return "", "", err
	}
	refresh, err := jwt.GenerateRefreshToken(userID, role)
	if err != nil {
		return "", "", err
	}
	if err := s.refreshRepo.Store(userID, hashToken(refresh), time.Now().Add(jwt.RefreshTokenTTL)); err != nil {
		return "", "", err
	}
	return access, refresh, nil
}

// WechatLogin exchanges a WeChat code for a user, creating one if needed, and
// returns a real access + refresh token pair.
func (s *authService) WechatLogin(code string) (string, string, error) {
	openid, err := s.resolveOpenID(code)
	if err != nil {
		return "", "", err
	}

	user, err := s.userRepo.FindByOpenID(openid)
	if err != nil && err != errcode.ErrNotFound {
		return "", "", err
	}

	if user == nil {
		// New user from WeChat
		user = &model.User{
			OpenID:        openid,
			Nickname:      defaultNickname(openid),
			PointsBalance: 50, // Login bonus
			Status:        "ACTIVE",
			CreatedAt:     time.Now(),
			UpdatedAt:     time.Now(),
		}
		if err := s.userRepo.Create(user); err != nil {
			return "", "", err
		}

		// Create carbon account for the new user.
		carbonAccount := &model.CarbonAccount{
			UserID:     user.ID,
			BadgeLevel: "BRONZE",
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		}
		if err := s.carbonRepo.Create(carbonAccount); err != nil {
			return "", "", err
		}

		// Record the WeChat login bonus points transaction.
		pointsTx := model.PointsTransaction{
			UserID:       user.ID,
			Amount:       50,
			BalanceAfter: 50,
			Type:         "EARN",
			SourceType:   points.SourceWechatLoginBonus,
			SourceID:     "wx_" + openid,
			// 描述与其它发放方保持一致用中文：这条会原样出现在 C 端积分流水里，
			// 之前写的是 "WeChat login bonus"，中文界面上突然冒一句英文。
			Description: "微信登录奖励",
			Status:      "CREDITED",
			CreatedAt:   time.Now(),
		}
		if err := s.pointsRepo.Create(&pointsTx); err != nil {
			return "", "", err
		}
	} else {
		// Update last activity time for existing user.
		user.UpdatedAt = time.Now()
		if err := s.userRepo.Update(user.ID, map[string]interface{}{"updated_at": user.UpdatedAt}); err != nil {
			return "", "", err
		}
	}

	return s.issueTokens(user.ID, user.GetRole())
}

// RefreshToken validates a refresh token and rotates it: a new access + refresh
// pair is issued and the old refresh hash is revoked. If the presented refresh
// token's hash does not match the stored hash, reuse is detected — the user's
// entire refresh set is revoked and an error is returned (the client must
// re-authenticate).
func (s *authService) RefreshToken(refresh string) (string, string, error) {
	claims, err := jwt.ParseRefreshToken(refresh)
	if err != nil {
		return "", "", errcode.ErrTokenInvalid
	}

	stored, err := s.refreshRepo.GetByUserID(claims.UserID)
	if err != nil {
		// No stored refresh for this user -> not logged in or already revoked.
		return "", "", errcode.ErrTokenInvalid
	}

	if stored.TokenHash != hashToken(refresh) {
		// Reuse detected: the stored token differs from the one presented.
		// Revoke all refresh tokens for this user (possible token theft).
		_ = s.refreshRepo.DeleteByUserID(claims.UserID)
		return "", "", errcode.ErrTokenInvalid
	}

	// Valid refresh: issue a brand new pair. issueTokens revokes the old
	// refresh token before storing the new one (rotation).
	return s.issueTokens(claims.UserID, claims.Role)
}

// Logout revokes every refresh token for the user identified by the access
// token, ending all of that user's sessions.
func (s *authService) Logout(access string) error {
	claims, err := jwt.ParseAccessToken(access)
	if err != nil {
		return errcode.ErrTokenInvalid
	}
	return s.refreshRepo.DeleteByUserID(claims.UserID)
}

// LogoutByRefresh revokes every refresh token for the user identified by the
// presented refresh token.
//
// This is the primary logout path once refresh tokens live in an HttpOnly
// cookie: the browser always attaches the cookie, while the in-memory access
// token may already have expired. Note we deliberately do NOT require the
// presented token to match the stored hash — an already-rotated-away token
// still proves which user is asking, and the desired end state (that user has
// no live sessions) is the same either way.
func (s *authService) LogoutByRefresh(refresh string) error {
	claims, err := jwt.ParseRefreshToken(refresh)
	if err != nil {
		return errcode.ErrTokenInvalid
	}
	return s.refreshRepo.DeleteByUserID(claims.UserID)
}

// AdminLogin validates admin credentials and returns an access + refresh pair.
func (s *authService) AdminLogin(username, password string) (string, string, error) {
	user, err := s.userRepo.FindByOpenID(username)
	if err != nil || user == nil {
		// Use generic error message to prevent user enumeration attacks
		return "", "", errcode.ErrInvalidCredentials
	}

	// Verify password against stored bcrypt hash
	if !crypto.ComparePasswordHash(password, user.PasswordHash) {
		return "", "", errcode.ErrInvalidCredentials
	}

	// Verify user has admin role
	if strings.EqualFold(user.GetRole(), "admin") {
		return s.issueTokens(user.ID, user.GetRole())
	}

	return "", "", errcode.ErrInvalidCredentials // Not an admin user
}
