package handler

// ShareTokenHandler 分享令牌端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// ShareTokenHandler manages share tokens.
type ShareTokenHandler struct {
	svc      *service.ShareTokenService
	carbonOf func(userID uint64) (float64, error)
}

// MintSelf 的 TTL 口径：分享是「给别人看一会儿」，不是永久公开。
// 上限 7 天，默认 7 天，最短 1 小时（短到几分钟的链接分享出去就打不开了）。
const (
	shareTTLDefaultSeconds = 7 * 24 * 3600
	shareTTLMaxSeconds     = 7 * 24 * 3600
	shareTTLMinSeconds     = 3600
	// shareScopeCarbon 是碳账本只读范围；不要开放前端自选 scope，
	// 目前只有这一种消费方，多开一个就等于多一个越权面。
	shareScopeCarbon = "carbon:read"
)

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
	record, err := h.svc.Lookup(token)
	if err != nil {
		response.NotFound(c, "invalid or expired token")
		return
	}
	kg, err := h.carbonOf(record.UserID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	// expires_at / share_path 让落地页能对访问者说清「这条链接哪天失效」，
	// 而不是只显示一个数字然后不解释为什么明天就打不开。
	response.Success(c, gin.H{
		"carbon_kg":  kg,
		"scope":      record.Scope,
		"expires_at": record.CreatedAt.Add(time.Duration(record.TTLSeconds) * time.Second).Format(time.RFC3339),
		"share_path": "/share/carbon/" + token,
	})
}

// MintSelf 由 C 端用户自助签发碳分享链接。
// 为什么需要它：分享卡上的数字如果只是图片，朋友无法验证；要能验证，就必须有
// 一条「拿着链接就能读到同一数字」的只读通道。原来的 admin 代签路径要求管理员
// 登录，普通用户永远拿不到，等于分享不可验证。
func (h *ShareTokenHandler) MintSelf(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "share token service unavailable")
		return
	}
	var req struct {
		TTLSeconds int `json:"ttl_seconds"`
	}
	// body 可空：不传就按默认 7 天。空 body 不该报 400 让人猜格式。
	if c.Request != nil && c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, "invalid request body")
			return
		}
	}
	ttl := clampShareTTL(req.TTLSeconds)
	token, err := h.svc.Generate(uid, shareScopeCarbon, ttl)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, mintPayload(token))
}

func clampShareTTL(ttl int) int {
	switch {
	case ttl <= 0:
		return shareTTLDefaultSeconds
	case ttl < shareTTLMinSeconds:
		return shareTTLMinSeconds
	case ttl > shareTTLMaxSeconds:
		return shareTTLMaxSeconds
	default:
		return ttl
	}
}

// mintPayload 是一次分享的完整交付物：前端可直接拿 share_path 生成二维码或复制链接。
func mintPayload(token *model.ShareToken) gin.H {
	return gin.H{
		"token":       token.Token,
		"scope":       token.Scope,
		"ttl_seconds": token.TTLSeconds,
		"expires_at":  token.CreatedAt.Add(time.Duration(token.TTLSeconds) * time.Second).Format(time.RFC3339),
		"share_path":  "/share/carbon/" + token.Token,
	}
}
// Create 由管理员代某个用户签发分享令牌（客服/运营场景）。
//
// 这里从 body 取 user_id：本路由挂在 AdminAuth 组下，context 里只有 admin_id，
// 没有 user_id；原实现调 mustUserID 必然 401 —— 一条永远打不通的路由，
// 而它正是「碳分享」长期无法验证的第二个断点。
func (h *ShareTokenHandler) Create(c *gin.Context) {
	var req struct {
		UserID     uint64 `json:"user_id"`
		Scope      string `json:"scope"`
		TTLSeconds int    `json:"ttl_seconds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.UserID == 0 {
		response.BadRequest(c, "invalid request body: user_id is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "share token service unavailable")
		return
	}
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = shareScopeCarbon
	}
	token, err := h.svc.Generate(req.UserID, scope, clampShareTTL(req.TTLSeconds))
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, mintPayload(token))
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
