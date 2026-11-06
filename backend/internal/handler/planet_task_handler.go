package handler

// PlanetHandler / TaskHandler 游戏化（星球解锁 + 任务中心）端点。
// mustUserID 为包内共享的登录态提取助手（同包 ShareToken 域也用）。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/plastic-chain/backend/pkg/response"
)

// PlanetHandler manages gamification planets.
type PlanetHandler struct {
	svc      gamification.PlanetService
	carbonOf func(userID uint64) (float64, error)
}

// NewPlanetHandler creates a PlanetHandler.
// carbonOf 是「按用户取累计减碳量」的诚实数据源（生产接
// repository.CarbonRepository.CarbonForUser）——以函数值注入，
// 避免 handler 为拿一个数字而依赖整个 repository 具体类型。
func NewPlanetHandler(svc gamification.PlanetService, carbonOf func(userID uint64) (float64, error)) *PlanetHandler {
	return &PlanetHandler{svc: svc, carbonOf: carbonOf}
}

// mustUserID 提取鉴权中间件注入的 user_id；缺失时响应 401 并返回 ok=false。
func mustUserID(c *gin.Context) (uint64, bool) {
	v, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return 0, false
	}
	uid, ok := v.(uint64)
	if !ok || uid == 0 {
		response.Unauthorized(c, "authentication required")
		return 0, false
	}
	return uid, true
}

func (h *PlanetHandler) ListPlanets(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	state, err := h.svc.ListPlanets(uid, kg)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, state)
}

func (h *PlanetHandler) GetNextPlanet(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	next, err := h.svc.GetNextPlanet(kg)
	if err != nil {
		// 当前实现中唯一错误路径是「全部星球已解锁」（见 planet_service.go）。
		response.NotFound(c, "all planets unlocked")
		return
	}
	response.Success(c, next)
}

func (h *PlanetHandler) CalculateProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	next, err := h.svc.GetNextPlanet(kg)
	if err != nil {
		// 全部解锁：进度诚实为 100%。
		response.Success(c, gin.H{"progress": 100.0, "all_unlocked": true})
		return
	}
	response.Success(c, gin.H{
		"progress":        h.svc.CalculateProgress(kg, next.UnlockCarbonKg),
		"next_planet":     next.Code,
		"next_planet_kg":  next.UnlockCarbonKg,
		"total_carbon_kg": kg,
	})
}

// TaskHandler manages gamification tasks.
type TaskHandler struct {
	svc service.TaskService
}

// NewTaskHandler creates a new TaskHandler.
func NewTaskHandler(svc service.TaskService) *TaskHandler {
	return &TaskHandler{svc: svc}
}

// taskIDFromParam 解析 :id 路径参数；非法时响应 400 并返回 ok=false。
func taskIDFromParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "valid task id is required")
		return 0, false
	}
	return id, true
}

func (h *TaskHandler) ListActive(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.ListActive()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetDailyTasks(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.GetDailyTasks()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetWeeklyTasks(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.GetWeeklyTasks()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

// ListProgress 返回全部活跃任务 + 当前周期进度。
//
// 批量接口是为了避免前端为 14 个任务发 14 次请求；数据来源与单条接口完全
// 相同（同一 service），不会出现两套口径。
func (h *TaskHandler) ListProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	progresses, err := h.svc.ListProgress(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": progresses})
}

// GetTaskProgress 返回单个任务的当前周期进度。
//
// 前端已统一改用批量接口 GET /tasks/progress，因此该端点当前没有本站调用方。
// 它被刻意保留而不是删除（R19 P2-1）：
//   - 只读、鉴权后仅能读自己的数据，没有刷分或越权面；
//   - 与批量接口走同一个 service，口径一致，不存在两套算法；
//   - 无法证实外部没有调用方（历史版本曾对外提供），单方面删除等于静默破坏兼容。
//
// 若将来确立 API 弃用窗口，再按「先标记 Deprecation、后删除」的流程处置。
func (h *TaskHandler) GetTaskProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	progress, err := h.svc.GetProgress(uid, taskID)
	if err != nil {
		if errors.Is(err, gamification.ErrTaskNotFound) {
			response.NotFound(c, "task not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, progress)
}

// UpdateTaskProgress 永久返回 410 Gone。
//
// 进度只能由服务端从核销/邀请事件派生。允许客户端上报 increment，等于允许
// 用户自己给自己发进度，再由 claim 接口兑换成积分——这是一个直接的刷分洞。
// 因此这里不是"暂未实现"，而是"该能力已被产品性移除"：410 比 403 更能让
// 客户端知道不该重试。
func (h *TaskHandler) UpdateTaskProgress(c *gin.Context) {
	if _, ok := mustUserID(c); !ok {
		return
	}
	response.Error(c, http.StatusGone, "任务进度由系统按核销记录自动计算，客户端不能自行上报")
}

// RecordShare 记录一次真实分享动作 - POST /tasks/share。
//
// 分享只能由客户端在真实分享后上报；服务端按自然日去重（唯一索引），
// 重复上报返回 recorded=false 而不是错误——同一天多点几次分享不是异常。
func (h *TaskHandler) RecordShare(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	var req struct {
		Channel string `json:"channel"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "channel is required")
		return
	}
	result, err := h.svc.RecordShare(uid, req.Channel)
	if err != nil {
		if errors.Is(err, gamification.ErrTaskShareChannelInvalid) {
			response.BadRequest(c, "不支持的分享渠道")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, result)
}

// ClaimReward 完成领取：校验进度 → 插入领取事实 → 记积分流水，三步同事务。
func (h *TaskHandler) ClaimReward(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	result, err := h.svc.ClaimReward(uid, taskID)
	if err != nil {
		switch {
		case errors.Is(err, gamification.ErrTaskNotFound):
			response.NotFound(c, "task not found")
		case errors.Is(err, gamification.ErrTaskAlreadyClaimed):
			response.Error(c, http.StatusConflict, "该周期奖励已领取")
		case errors.Is(err, gamification.ErrTaskNotCompleted):
			response.Error(c, http.StatusPreconditionFailed, "任务尚未完成，暂不能领取")
		case errors.Is(err, gamification.ErrTaskMetricUnsupported):
			response.Error(c, http.StatusUnprocessableEntity, "该任务的进度口径暂未开放")
		default:
			response.InternalError(c, err.Error())
		}
		return
	}
	response.Success(c, result)
}

// ADR-025 §3 C 通道：ScenarioHandler / CarbonAssetHandler / MarketplaceHandler /
// TreeProjectHandler 已随路由一并移除（零调用方，v3 裁定砍掉的扩展面）。
