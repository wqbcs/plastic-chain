package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// VerifierPointReader 是「按 ID 取一个回收点」的最小读面。
type VerifierPointReader interface {
	FindByID(id uint64) (*model.RecoveryPoint, error)
}

// VerifierPointHandler 给 M 端提供「我值班的这个点位现在什么情况」。
//
// 为什么需要这个端点：M 端的「登记库存」页原来只有一个裸重量输入框，
// 回收员看不到这个点当前还剩多少容量、多久没清运，判断「还收不收得下」全靠感觉。
// 想接 C 端那套 GET /recovery-points 也不行 —— 那条查询只返回 REAL 数据源的点位
// （演示点被过滤掉），而演示环境里核验员绑的恰好就是演示点，于是页面永远显示
// 「库存数据暂不可用」。这里按令牌里的账号去查他自己绑的点，绕开公开列表的口径。
//
// 归属校验放在这一层：MAdminAuth 只验令牌签名，RequireVerifierBinding 只验
// 「还绑着至少一个点位」，两者都不回答「这个 id 是不是你的」。不查这一段，
// 任何一个核验员都能读到别的点位的库存。
type VerifierPointHandler struct {
	pointRepo VerifierPointReader
}

// NewVerifierPointHandler 构造 M 端点位的只读 handler。
func NewVerifierPointHandler(pointRepo VerifierPointReader) *VerifierPointHandler {
	return &VerifierPointHandler{pointRepo: pointRepo}
}

// GetMyPoint 返回本账号绑定的那个点位（含库存、容量、上次清运）。
//
//	GET /api/v1/m/point?point_id=4
//
// point_id 可省略：省略时取该账号绑定的第一个点位（单点核验员占绝大多数）。
func (h *VerifierPointHandler) GetMyPoint(c *gin.Context) {
	ids := mPointIDsFrom(c)
	if len(ids) == 0 {
		// 理论上 RequireVerifierBinding 已经拦过，这里只作为「中间件没挂」的兜底，
		// 不返回空对象让前端把「没绑点位」显示成「库存 0」。
		response.Error(c, http.StatusForbidden, "current account is not bound to any recovery point")
		return
	}

	want := uint64(0)
	if raw := c.Query("point_id"); raw != "" {
		// 这里是 query 参数，不能用 parseUintParam —— 那个 helper 读的是 c.Param（路径参数），
		// 拿 query 名去调它永远取到空串，于是「传了别人的点位」会被当成 400 而不是 403。
		parsed, perr := strconv.ParseUint(raw, 10, 64)
		if perr != nil || parsed == 0 {
			response.BadRequest(c, "query param point_id must be a positive integer")
			return
		}
		want = parsed
	}
	if want == 0 {
		want = ids[0]
	}
	if !containsID(ids, want) {
		response.Error(c, http.StatusForbidden, "this recovery point is not bound to current account")
		return
	}

	point, err := h.pointRepo.FindByID(want)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "recovery point not found")
			return
		}
		response.InternalError(c, "failed to load recovery point")
		return
	}

	// 复用 C 端 DTO：它已经在类型层面剥掉了 contact_phone 与 manager_user_id。
	response.Success(c, gin.H{"point": point.Public()})
}

// ListMyPoints 返回本账号绑定的**全部**点位，供 M 端在核销时选择落点。
//
//	GET /api/v1/m/points
//
// 为什么需要：管一个点的核验员可以由后端按绑定推断，管多个点的不能。服务端
// 拒绝猜测是硬规则（猜错就是把料记到别人点位上），但这条规则的后果不能是
// 「库存静默不计」—— 核销人当时就站在料旁边，他知道答案。这个端点把可选项
// 摆给他，核销时再把手选的点交回来。
//
// 与 GetMyPoint 一样只读本账号的集合；ctx 里的 m_point_ids 就是数据库算出来的
// 绑定关系，不是客户端传的，所以这里不需要额外的越权判断。
func (h *VerifierPointHandler) ListMyPoints(c *gin.Context) {
	ids := mPointIDsFrom(c)
	if len(ids) == 0 {
		response.Error(c, http.StatusForbidden, "current account is not bound to any recovery point")
		return
	}

	points := make([]model.RecoveryPointPublic, 0, len(ids))
	for _, id := range ids {
		point, err := h.pointRepo.FindByID(id)
		if err != nil {
			if errors.Is(err, errcode.ErrNotFound) {
				// 绑定关系里还指着一个已删除的点位：跳过它，别让整页 500。
				// 这种陈旧绑定本身要靠后台解绑修正，M 端不该被它卡住。
				continue
			}
			response.InternalError(c, "failed to load recovery points")
			return
		}
		points = append(points, point.Public())
	}

	response.Success(c, gin.H{"points": points})
}

// mPointIDsFrom 读中间件放进上下文的本账号点位集合。
func mPointIDsFrom(c *gin.Context) []uint64 {
	raw, exists := c.Get("m_point_ids")
	if !exists {
		return nil
	}
	ids, ok := raw.([]uint64)
	if !ok {
		return nil
	}
	return ids
}

func containsID(ids []uint64, id uint64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
