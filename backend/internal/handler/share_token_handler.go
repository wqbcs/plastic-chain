package handler

// ShareTokenHandler 分享令牌端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// ShareTokenHandler manages share tokens.
type ShareTokenHandler struct {
	svc      *service.ShareTokenService
	carbonOf func(userID uint64) (float64, error)
}

// NewShareTokenHandler creates a new ShareTokenHandler.
// carbonOf 与 PlanetHandler 同款：用户累计减碳量的诚实数据源
// （生产接 repository.CarbonRepository.CarbonForUser）。ADR-025 批次三。
func NewShareTokenHandler(svc *service.ShareTokenService, carbonOf func(userID uint64) (float64, error)) *ShareTokenHandler {
	return &ShareTokenHandler{svc: svc, carbonOf: carbonOf}
}

// UserCarbon returns carbon data for a share token.
// 公开分享视图：令牌有效才返回数据，且只返回碳量与范围，不暴露用户标识之外的任何信息。
func (h *ShareTokenHandler) UserCarbon(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		response.BadRequest(c, "token is required")
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "share token service unavailable")
		return
	}
	uid, err := h.svc.Verify(token)
	if err != nil {
		response.NotFound(c, "invalid or expired token")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"carbon_kg": kg})
}

// Create creates a new share token.
func (h *ShareTokenHandler) Create(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	var req struct {
		Scope      string `json:"scope" binding:"required"`
		TTLSeconds int    `json:"ttl_seconds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: scope is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "share token service unavailable")
		return
	}
	token, err := h.svc.Generate(uid, req.Scope, req.TTLSeconds)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{
		"token":       token.Token,
		"scope":       token.Scope,
		"ttl_seconds": token.TTLSeconds,
	})
}

// Revoke revokes a share token.
func (h *ShareTokenHandler) Revoke(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		response.BadRequest(c, "token is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "share token service unavailable")
		return
	}
	if err := h.svc.Revoke(token); err != nil {
		response.NotFound(c, "token not found")
		return
	}
	response.Success(c, gin.H{"revoked": true})
}
