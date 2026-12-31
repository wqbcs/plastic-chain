package handler

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// roleManager 是核验员账号的角色值。AdminLogin 只认 "admin"，MAdminAuth 只认
// manager/admin —— 两者必须分开，否则核验员能进后台（或反过来管理员进不了 M 端）。
const roleManager = "manager"

// verifierBcryptCost 与 C 端/后台登录一致；显式写出，避免各处 seed 用不同 cost
// 导致同一条口令在某个入口永远比对失败。
const verifierBcryptCost = 10

// VerifierPointRepo 是「给点位配核验员」用到的最小点位仓储面。
type VerifierPointRepo interface {
	FindByID(id uint64) (*model.RecoveryPoint, error)
	FindByContactPhone(phone string) (*model.RecoveryPoint, error)
	UpdateFields(id uint64, changes map[string]interface{}) error
}

// VerifierUserRepo 是「给点位配核验员」用到的最小用户仓储面。
type VerifierUserRepo interface {
	FindByPhone(phone string) (*model.User, error)
	Create(user *model.User) error
	Update(id uint64, changes map[string]interface{}) error
}

// VerifierAdminHandler 管理回收点与核验员账号的绑定。
//
// # 为什么需要这一组接口
//
// 闭环里唯一把「已投递」变成「积分」的角色是核验员：他在 /m/login 用手机号+
// 口令登录，扫码核销，积分与碳账才落账。而在此之前，**产品自身没有任何入口能
// 造出这个账号**：CreateRecoveryPoint 虽然收 manager_user_id / contact_phone，
// 但管理员手里只有用户 ID，没法给那个用户设口令；password_hash 只能手工写库。
// 结果是每个真实点位都停在「有点位、没核验员」，M 端在真实数据下 100% 登不进。
// 这里把「造账号 + 绑点位 + 一次性交回初始口令」做成一个原子动作。
type VerifierAdminHandler struct {
	pointRepo VerifierPointRepo
	userRepo  VerifierUserRepo
}

// NewVerifierAdminHandler builds a VerifierAdminHandler backed by real repositories.
func NewVerifierAdminHandler(pointRepo VerifierPointRepo, userRepo VerifierUserRepo) *VerifierAdminHandler {
	return &VerifierAdminHandler{pointRepo: pointRepo, userRepo: userRepo}
}

// BindVerifier 给指定回收点配置核验员账号。
//
// 行为约定（都是为了让这个动作可重入、可交付）：
//   - 手机号必须能唯一定位一个账号；不存在则新建（role=manager）。
//   - 口令只在「新建」或显式 reset_password=true 时才会被写入/改写；
//     其余情况不动已有口令，避免管理员二次点按钮把核验员正在用的口令冲掉。
//   - 初始明文口令只在写入它的那一次响应里返回，之后无法再取（库里只有 bcrypt）。
//   - 同一手机号不允许挂到两个点位上：M 端登录是按手机号找点位的，
//     一号多点会让 /m/login 命中哪一个变成取决于数据库顺序的运气。
func (h *VerifierAdminHandler) BindVerifier(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}

	var req struct {
		Phone         string `json:"phone" binding:"required"`
		Password      string `json:"password"`
		ResetPassword bool   `json:"reset_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "phone is required")
		return
	}

	phone := normalizePhone(req.Phone)
	if !isPlausiblePhone(phone) {
		response.BadRequest(c, "手机号格式不正确（只接受 5-20 位数字）")
		return
	}

	point, err := h.pointRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "回收点不存在")
			return
		}
		response.InternalError(c, "failed to load recovery point")
		return
	}

	// 一号多点直接拒绝，并指名被占用的点位，管理员才知道去哪儿解绑。
	if holder, herr := h.pointRepo.FindByContactPhone(phone); herr == nil && holder != nil && holder.ID != point.ID {
		response.Error(c, 409, fmt.Sprintf("该手机号已绑定到回收点「%s」（id=%d），请先解绑或换一个号码", holder.Name, holder.ID))
		return
	}

	// 口令：显式给了就用给的；否则在需要写入口令时自动生成一条可读随机串。
	plain := strings.TrimSpace(req.Password)
	if plain != "" && len(plain) < 8 {
		response.BadRequest(c, "口令至少 8 位")
		return
	}

	manager, ferr := h.userRepo.FindByPhone(phone)
	created := false
	passwordIssued := ""
	switch {
	case ferr == nil:
		// 已存在的账号：绝不劫持后台管理员账号。
		if manager.Role == "admin" {
			response.Error(c, 409, "该手机号属于平台管理员账号，不能作为点位核验员")
			return
		}
		if manager.Role != roleManager {
			if uerr := h.userRepo.Update(manager.ID, map[string]interface{}{"role": roleManager}); uerr != nil {
				response.InternalError(c, "failed to promote manager account")
				return
			}
			manager.Role = roleManager
		}
		if req.ResetPassword || plain != "" {
			if plain == "" {
				plain = generateVerifierPassword()
			}
			hash, herr := crypto.BcryptHash(plain, verifierBcryptCost)
			if herr != nil {
				response.InternalError(c, "failed to hash password")
				return
			}
			if uerr := h.userRepo.Update(manager.ID, map[string]interface{}{"password_hash": hash}); uerr != nil {
				response.InternalError(c, "failed to update password")
				return
			}
			passwordIssued = plain
		}
	case errors.Is(ferr, errcode.ErrNotFound):
		if plain == "" {
			plain = generateVerifierPassword()
		}
		hash, herr := crypto.BcryptHash(plain, verifierBcryptCost)
		if herr != nil {
			response.InternalError(c, "failed to hash password")
			return
		}
		manager = &model.User{
			// open_id 有唯一索引且 C 端拿它当用户名，用前缀把 M 端账号与微信
			// 访客彻底分开，避免与真实 openid 撞车。
			OpenID:       "mgr:" + phone,
			Nickname:     point.Name + " 核验员",
			Phone:        phone,
			Role:         roleManager,
			PasswordHash: hash,
			Status:       "ACTIVE",
		}
		if cerr := h.userRepo.Create(manager); cerr != nil {
			response.InternalError(c, fmt.Sprintf("failed to create manager account: %v", cerr))
			return
		}
		created = true
		passwordIssued = plain
	case errors.Is(ferr, errcode.ErrInvalidParam):
		response.Error(c, 409, "该手机号对应多个账号，无法确定核验员身份，请先清理重复账号")
		return
	default:
		response.InternalError(c, "failed to look up manager account")
		return
	}

	// 绑定点位的两步写：manager_user_id 与 contact_phone 必须同时生效，
	// 只写一半会出现「手机号能登录但点位上找不到核验员」的悬空状态。
	if uerr := h.pointRepo.UpdateFields(point.ID, map[string]interface{}{
		"manager_user_id": manager.ID,
		"contact_phone":   phone,
	}); uerr != nil {
		response.InternalError(c, "failed to bind manager to recovery point")
		return
	}

	body := gin.H{
		"recovery_point_id": point.ID,
		"recovery_point":    point.Name,
		"manager_user_id":   manager.ID,
		"phone":             phone,
		"role":              manager.Role,
		"created":           created,
		// M 端入口提示：核验员拿到口令后去哪儿登录。
		"login_hint": "小程序「核验员」页用手机号 + 口令登录",
	}
	if passwordIssued != "" {
		body["initial_password"] = passwordIssued
		body["initial_password_notice"] = "口令只在此次响应返回，请立即交给点位负责人；遗失只能重置" // #nosec G101 -- 口令动态签发，本行仅提示文案，非硬编码凭证
	}
	response.Success(c, body)
}

// UnbindVerifier 解除某个回收点的核验员绑定。
//
//	DELETE /api/v1/admin/recovery-points/:id/verifier
//
// 为什么需要：此前只有「改绑」——想撤掉一个核验员，唯一的办法是把他换给
// 另一个人，这会顺手创建一个新账号并给出新口令；如果这个点位只是暂时
// 不收货（改造、换租），操作员根本没法「先撤下来，回头再说」。
//
// 只清点位上的两列（manager_user_id / contact_phone），**不删账号、不降角色**：
// 删账号会让历史订单的 verified_by 指向一个不存在的用户；降角色则会在
// 这个人其实是 C 端普通用户时把他一起降掉。清掉 contact_phone 之后
// /m/login 按手机号已经找不到点位，登录自然失效；已签发的 JWT 由
// VerifyOrder 的「必须仍然绑着点位」守卫兜住（见 recycling_service）。
func (h *VerifierAdminHandler) UnbindVerifier(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	point, err := h.pointRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "回收点不存在")
			return
		}
		response.InternalError(c, "failed to load recovery point")
		return
	}
	previousPhone := point.ContactPhone
	previousManager := point.ManagerUserID
	if previousManager == 0 && strings.TrimSpace(previousPhone) == "" {
		// 幂等：本来就没绑，直接说清楚，不写库。
		response.Success(c, gin.H{"recovery_point_id": point.ID, "unbound": false, "message": "该点位本来就没有绑定核验员"})
		return
	}
	if uerr := h.pointRepo.UpdateFields(point.ID, map[string]interface{}{
		"manager_user_id": uint64(0),
		"contact_phone":   "",
	}); uerr != nil {
		response.InternalError(c, "failed to unbind verifier")
		return
	}
	response.Success(c, gin.H{
		"recovery_point_id": point.ID,
		"unbound":           true,
		"previous_phone":    previousPhone,
		"previous_manager":  previousManager,
		// 交代后果：账号还在，但已经登不进 M 端，也核销不了任何单。
		"notice": "已解除绑定。该账号保留但无法再登录核验员端；如需恢复，重新配置同一个手机号即可（口令不变）。",
	})
}

// parseUintParam 解析路径参数为正的 uint64；失败时已写好 400，调用方 return 即可。
func parseUintParam(c *gin.Context, name string) (uint64, bool) {
	raw := c.Param(name)
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, fmt.Sprintf("path param %s must be a positive integer", name))
		return 0, false
	}
	return id, true
}

// generateVerifierPassword 生成 12 位口令：大小写 + 数字，去掉易混淆字符// （0/O、1/l/I），因为这类口令是要在门店现场念给或抄给核验员的。
func generateVerifierPassword() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
	out := make([]byte, 12)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			// 熵源不可用时退化为固定长度占位：宁可让管理员重试，也不要静默给出弱口令。
			return ""
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out)
}

// normalizePhone 只保留数字与可选的国际前缀 +，去掉空格、短横线、括号。
func normalizePhone(raw string) string {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isPlausiblePhone 只做长度与数字校验，不绑定到某个国家的号码规则：
// 平台后续可能接入海外点位，硬编码 11 位中国手机号会把它们挡在门外。
func isPlausiblePhone(phone string) bool {
	digits := strings.TrimPrefix(phone, "+")
	if len(digits) < 5 || len(digits) > 20 {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
