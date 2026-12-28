package middleware

import (
	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// VerifierPointLookup 是「这个账号现在还绑着哪些回收点」的最小读面。
// 单独定义而不是吃整个仓储：中间件只需要这一个查询，多依赖一项就多一处
// 构造点要跟着改。
type VerifierPointLookup interface {
	ListByManagerUserID(managerUserID uint64) ([]model.RecoveryPoint, error)
}

// RequireVerifierBinding 拦住「曾经是核验员，现在不是」的旧令牌。
//
// 为什么必须在中间件这一层做：
// MAdminAuth 只验 JWT 签名与本机角色，**不查库**——这是刻意的（每个 M 请求
// 都去查一次用户表不值得）。但代价是后台「解除绑定」「改绑给别人」之后，
// 旧令牌在剩余有效期内仍然通行：被撤下来的账号继续扫码核销，积分照发、
// 库存照记，而运营以为已经撤干净了。
//
// 为什么不在 RecyclingService 里拦：
// 核销是资金路径，服务层有一条明确的产品决策——「归属缺失不能阻断用户拿积分」
// （verification is the money path，见 recycling_attribution_test）。把身份
// 有效性校验上移到 HTTP 边界，既保住了那条语义，又把「这个请求是谁」这件事
// 卡在离身份最近的地方。
//
// 语义边界：只校验「是否仍绑着至少一个点位」，不校验点位状态。
// 停用点位的存量订单必须还能结清（停用只关收料，不关结账）。
func RequireVerifierBinding(repo VerifierPointLookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		if repo == nil {
			// 没接仓储时放行而不是 500：这条中间件是「附加校验」，
			// 挂漏了应该在集成层面被发现（app 构造处必挂），
			// 不该让线下核销整体不可用。
			c.Next()
			return
		}
		raw, exists := c.Get("m_admin_id")
		if !exists {
			c.JSON(401, gin.H{"code": 2001, "message": "missing authorization header"})
			c.Abort()
			return
		}
		managerID, ok := raw.(uint64)
		if !ok || managerID == 0 {
			c.JSON(401, gin.H{"code": 2002, "message": "token expired or invalid"})
			c.Abort()
			return
		}
		points, err := repo.ListByManagerUserID(managerID)
		if err != nil {
			c.JSON(500, gin.H{"code": 5000, "message": "failed to verify verifier binding"})
			c.Abort()
			return
		}
		if len(points) == 0 {
			// 用与业务层同一个 403 码：前端已经会把它翻成
			// 「当前账号已不再绑定回收点」，不需要为这条路径再造一个新原因。
			c.JSON(403, gin.H{
				"code":    int(errcode.ForbiddenAccess),
				"message": "current account is not bound to any recovery point",
			})
			c.Abort()
			return
		}
		c.Set("m_point_ids", func() []uint64 {
			ids := make([]uint64, 0, len(points))
			for _, p := range points {
				ids = append(ids, p.ID)
			}
			return ids
		}())
		c.Next()
	}
}
