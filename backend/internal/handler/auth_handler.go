package handler

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/middleware"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/plastic-chain/backend/pkg/response"
)

// AuthHandler handles authentication HTTP endpoints
type AuthHandler struct {
	authService  service.AuthService
	userService  UserService
	recoveryRepo RecoveryPointService
}

// UserService is the interface for user operations needed by AuthHandler.
type UserService interface {
	GetMe(userID uint64) (*model.User, error)
}

// RecoveryPointService is the interface for recovery point operations needed by AuthHandler.
type RecoveryPointService interface {
	FindByContactPhone(phone string) (*model.RecoveryPoint, error)
}

// NewAuthHandler builds an AuthHandler. recoveryRepo is used for M-end manager login.
func NewAuthHandler(authService service.AuthService, userService UserService, recoveryRepo RecoveryPointService) *AuthHandler {
	return &AuthHandler{authService: authService, userService: userService, recoveryRepo: recoveryRepo}
}

// RefreshToken rotates a refresh token: validates it, revokes the old refresh,
// and returns a brand new access + refresh pair (refresh rotation). The refresh
// token is read from the HttpOnly cookie the browser attaches automatically —
// it is never accepted from the request body, which would expose it to XSS.
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	refresh := middleware.RefreshTokenFromCookie(c)
	if refresh == "" {
		response.Unauthorized(c, "missing refresh token")
		return
	}

	accessToken, newRefreshToken, err := h.authService.RefreshToken(refresh)
	if err != nil {
		response.Unauthorized(c, "invalid or expired refresh token")
		return
	}

	// Rotate the cookie: the service has already revoked the old refresh token;
	// store the new one in a fresh HttpOnly cookie.
	middleware.SetRefreshCookie(c, newRefreshToken)

	claims, _ := jwt.ParseAccessToken(accessToken)
	response.Success(c, gin.H{
		"access_token": accessToken,
		"user_id":      claims.UserID,
		"role":         claims.Role,
	})
}

// Logout ends every session for the caller and drops the refresh cookie.
//
// Logout is deliberately unconditional and idempotent. Earlier it bailed out
// with 401 when the Authorization header was missing or expired — which, after
// the move to HttpOnly refresh cookies, is an actual account-takeover hazard:
// access tokens live ~15 minutes, so a user returning to an idle tab, clicking
// "sign out" and walking away from a shared machine would get a 401, keep the
// 7-day refresh cookie, and be silently signed back in on the next page load.
// Clearing one's own cookie requires no credentials, so we always do it.
func (h *AuthHandler) Logout(c *gin.Context) {
	// 1) Always drop the cookie first — this must not depend on token validity.
	refresh := middleware.RefreshTokenFromCookie(c)
	middleware.ClearRefreshCookie(c)

	// 2) Revoke the server-side sessions. Prefer the refresh token: it is the
	//    long-lived credential and is still valid in the common "access token
	//    already expired" case.
	revoked := false
	if refresh != "" {
		if err := h.authService.LogoutByRefresh(refresh); err == nil {
			revoked = true
		}
	}
	// 3) Fall back to the access token (e.g. non-browser clients with no cookie).
	if !revoked {
		authHeader := c.GetHeader("Authorization")
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		if authHeader != "" && tokenStr != authHeader {
			if err := h.authService.Logout(tokenStr); err == nil {
				revoked = true
			}
		}
	}

	// 4) Report success even when nothing could be revoked. The client-side
	//    goal (cookie gone) is met, repeat calls stay safe, and we avoid
	//    turning this endpoint into a "was that token valid?" oracle.
	response.Success(c, gin.H{"message": "logged out", "revoked": revoked})
}

// WechatLogin handles WeChat mini-program code-to-user login and returns a dual-token pair.
func (h *AuthHandler) WechatLogin(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required,max=128"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing or invalid code parameter")
		return
	}

	accessToken, refreshToken, err := h.authService.WechatLogin(req.Code)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrWechatUnavailable):
			// 未配置真实微信登录（或交换服务不可达）：明确告诉调用方"不可用"，
			// 而不是用 500 掩盖，更不能退化成"任意 code 都能登录"。
			response.Error(c, 503, "wechat login unavailable")
		case errors.Is(err, service.ErrWechatCodeInvalid):
			response.Unauthorized(c, "invalid wechat login code")
		default:
			response.InternalError(c, "wechat login failed")
		}
		return
	}

	// Split-token: the refresh token goes into an HttpOnly cookie (JS can't read
	// it, so XSS can't steal the long-lived credential). Only the short-lived
	// access token is returned to the SPA, where it lives in memory.
	middleware.SetRefreshCookie(c, refreshToken)

	claims, _ := jwt.ParseAccessToken(accessToken)
	response.Success(c, gin.H{
		"user_id":      claims.UserID,
		"role":         claims.Role,
		"access_token": accessToken,
	})
}

// AdminLogin handles admin dashboard login and issues a dual-token pair.
func (h *AuthHandler) AdminLogin(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required,min=2"`
		Password string `json:"password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid_credentials")
		return
	}

	accessToken, refreshToken, err := h.authService.AdminLogin(req.Username, req.Password)
	if err != nil {
		response.BadRequest(c, errcode.GetMessage(errcode.InvalidCredentials))
		return
	}

	// Split-token: refresh token → HttpOnly cookie; only access token in body.
	middleware.SetRefreshCookie(c, refreshToken)

	claims, _ := jwt.ParseAccessToken(accessToken)
	response.Success(c, gin.H{
		"admin_id":     claims.UserID,
		"role":         claims.Role,
		"access_token": accessToken,
	})
}

// MLogin handles M-end recovery point manager login and issues a "manager" JWT.
func (h *AuthHandler) MLogin(c *gin.Context) {
	var req struct {
		Phone    string `json:"phone" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing credentials")
		return
	}

	// Find the recovery point by contact phone.
	point, err := h.recoveryRepo.FindByContactPhone(req.Phone)
	if err != nil {
		response.Unauthorized(c, "invalid phone or password")
		return
	}

	// Load the manager user linked to this recovery point.
	manager, err := h.userService.GetMe(point.ManagerUserID)
	if err != nil {
		response.Unauthorized(c, "manager account not found")
		return
	}

	// Validate the password against the stored bcrypt hash.
	if !crypto.ComparePasswordHash(req.Password, manager.PasswordHash) {
		response.Unauthorized(c, "invalid phone or password")
		return
	}

	token, err := jwt.GenerateAccessToken(manager.ID, "manager")
	if err != nil {
		response.InternalError(c, "failed_to_generate_token")
		return
	}

	response.Success(c, gin.H{
		"m_admin_id": manager.ID,
		"role":       "manager",
		"token":      token,
		// 核验员登录即代表「我在这个点位值班」，把点位一起返回：
		// 否则库存登记 / 异常上报只能让回收员手填一个他根本不知道的点位 ID，
		// 手填错了就会把库存记到别人的点位上。
		"recovery_point_id":   point.ID,
		"recovery_point_name": point.Name,
		// 点位状态必须随登录一起下发，且**不在这里拦停用点位**：
		// 停用的是「收新料」的资格，不是「结清存量」的资格。停用之前已经
		// 投递出去的订单还压在 PENDING_VERIFY 上，如果连登录都拦住，这些单
		// 就只能等 2 小时宽限期被系统自动关掉，用户白白丢积分，货也计不进账。
		// 所以这里如实下发状态，由 M 端界面把「只处理存量、不要再收新料」
		// 说清楚——拦截点应该在收货动作（后台派单/C 端可见性），不在核销。
		"recovery_point_status": point.Status,
	})
}
