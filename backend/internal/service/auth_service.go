package service

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
)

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
	userRepo      *repository.UserRepository
	carbonRepo    *repository.CarbonRepository
	pointsRepo    *repository.PointsTransactionRepository
	refreshRepo   *repository.RefreshTokenRepository
	inviteService InviteService
}

// NewAuthService builds an AuthService backed by real repositories.
func NewAuthService(userRepo *repository.UserRepository, carbonRepo *repository.CarbonRepository, pointsRepo *repository.PointsTransactionRepository, refreshRepo *repository.RefreshTokenRepository, inviteService InviteService) AuthService {
	return &authService{userRepo: userRepo, carbonRepo: carbonRepo, pointsRepo: pointsRepo, refreshRepo: refreshRepo, inviteService: inviteService}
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
	// In production: exchange code for openid via WeChat API.
	// For now: derive a deterministic openid from the code.
	openid := "wechat_open_" + code

	user, err := s.userRepo.FindByOpenID(openid)
	if err != nil && err != errcode.ErrNotFound {
		return "", "", err
	}

	if user == nil {
		// New user from WeChat
		user = &model.User{
			OpenID:        openid,
			Nickname:      "WeChat User",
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
			SourceType:   "WECHAT_LOGIN_BONUS",
			SourceID:     "wx_" + openid,
			Description:  "WeChat login bonus",
			Status:       "CREDITED",
			CreatedAt:    time.Now(),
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
