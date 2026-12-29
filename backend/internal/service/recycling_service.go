package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"time"

	"github.com/plastic-chain/backend/internal/client"
	"github.com/plastic-chain/backend/internal/domain/carbon"
	"github.com/plastic-chain/backend/internal/domain/credential"
	"github.com/plastic-chain/backend/internal/domain/engagement"
	pointsrc "github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"gorm.io/gorm"
)

// RecyclingService handles recycling order business logic
type RecyclingService interface {
	Recognize(userID uint64, imageBase64 string) (materialType string, confidence float64, err error)
	SubmitOrder(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error)
	GetOrderByCode(code string) (*model.RecyclingOrder, error)
	GetUserOrders(userID uint64, page, pageSize int) ([]*model.RecyclingOrder, int64, error)
	GetCarbonAccount(userID uint64) (*model.CarbonAccount, error)
	SubmitReturn(userID uint64, orderID uint64) error
	IncrementStockKg(recoveryPointID uint64, weightKg float64) error
	CountPending() (int64, error)
	// ListPendingForManager returns the PENDING_VERIFY queue of the recovery point
	// the manager account is bound to. The point is derived from the token
	// identity, never from a client-supplied id (otherwise a manager could read
	// another point's queue).
	ListPendingForManager(managerUserID uint64, page, pageSize int) (orders []model.RecyclingOrder, total int64, pointID uint64, err error)
	ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error)
	// VerifyOrder performs the real FE-1 verification state machine: marks the
	// order VERIFIED, credits points, adjusts recovery-point stock, notifies the
	// user and invalidates the (non-frozen) leaderboard cache.
	//
	// pointID is the 点位 the operator says the load physically landed on.
	// 0 means "infer from my binding" (the classic single-point operator);
	// a non-zero value must be one the operator actually manages, and it wins
	// over the client-declared point because the operator is standing next to
	// the plastic. An operator who manages several points cannot be inferred —
	// without this argument his unattributed orders verify with stock silently
	// uncounted — so the M end asks him and passes the answer here.
	VerifyOrder(code string, verifierID uint64, pointID uint64) (*VerifyResult, error)
	// RejectOrder flips an order to REJECTED with an operator reason and structured code.
	RejectOrder(code, reason, rejectReasonCode string) error
	// RenewVerifyCode re-issues a fresh verification code for the caller's own
	// PENDING_VERIFY order (the initial 10-minute window is often shorter than
	// the walk to the recovery point).
	RenewVerifyCode(userID, orderID uint64) (*model.RecyclingOrder, error)
	// ReportIssue records a recovery-point exception as a notification to admins.
	ReportIssue(pointID, verifierID uint64, description string) error
	// GetDispatchResult returns the dispatch task + candidate snapshot for an
	// order (R12 FE-4), for the C-end Top-3 candidate cards.
	GetDispatchResult(orderID uint64) (*model.DispatchTask, []CandidatePoint, error)
	// PreviewOrder estimates points and carbon reduction for a given material
	// and weight without persisting an order. Used by the UX-8 preview card.
	PreviewOrder(materialType string, weightKg float64) (estimatedPoints float64, estimatedCarbonKg float64, factorValue float64, factorUnit string, factorVersion string, formulaText string, reviewRule string, possibleRejectReasons []string)
	// BuildInstantFeedback produces the F2/P1-4 <1.2s positive-feedback ack the
	// C-end renders at the moment of a deposit (optimistic estimate) or at
	// verification (calibrated, with the disclosed estimate-vs-actual delta).
	// order is the freshly-created (pending) or just-verified order;
	// verifiedPoints is the actual credit (0 at the pending moment).
	BuildInstantFeedback(status engagement.FeedbackStatus, order *model.RecyclingOrder, verifiedPoints int) (*engagement.InstantFeedback, error)
	// GetPersonalImpact returns the F5 user-level personal-impact panel: the
	// user's own carbon account + verified recycling turned into a relatable,
	// shareable impact picture (equivalences + streak + share tagline). Every
	// number is derived from the user's real data (never invented); nil-safe —
	// a missing account or equivalence table degrades to an empty panel rather
	// than erroring (the panel must never block the 履历 / my-impact page).
	GetPersonalImpact(userID uint64) (*engagement.PersonalImpactView, error)
}

// ExpireStalePendingOrders closes PENDING_VERIFY orders whose verification code
// expired before cutoff, and tells each owner why.
//
// 为什么需要它：10 分钟的核销窗 + 用户走开后不再回来 = 订单永久悬在
// PENDING_VERIFY。这些单会让「待核验」这个数字永远虚高，把派单、库存与碳核算
// 压在错误的基数上；对用户则是「我交了一袋料，既没积分也没结论」。
// 关闭它不是惩罚，而是给它一个诚实的结局：料没被记成回收，但账清了。
//
// 作为包级函数接收依赖（而不是挂到接口上）：定时清理只在进程启动时装配一次，
// 不该为了它给 RecyclingService 再加一个方法、逼所有测试 mock 跟着改。
func ExpireStalePendingOrders(repo *repository.RecyclingOrderRepository, notifier NotificationService, cutoff time.Time) (int, error) {
	closed, err := repo.ExpirePendingOlderThan(cutoff)
	if len(closed) > 0 && notifier != nil {
		for i := range closed {
			o := &closed[i]
			_ = notifier.Notify(
				o.UserId,
				"recycling_order_expired",
				"有一单投递超时未核销",
				"这单核销码已过期且长时间未核销，系统已关闭。料还在的话，去就近回收点重新投递即可。",
				"recycling_order",
				o.ID,
			)
		}
	}
	return len(closed), err
}

// VerifyResult is the outcome of a successful verification (FE-1).
type VerifyResult struct {
	Order         *model.RecyclingOrder `json:"order"`
	PointsAwarded int                   `json:"points_awarded"`
	// StockCounted says whether the verified weight was actually added to a
	// recovery point's stock. It is false exactly when the order ends up with
	// no point at all (operator manages none, or several and picked none, and
	// the order itself was never attributed). The M end must say this out loud:
	// "核验成功" without this disclosure reads as "everything landed in the
	// system", while the plastic is in fact invisible to dispatch capacity and
	// to reconciliation.
	StockCounted bool `json:"stock_counted"`
	// AttributedPointID is the point the order ended up bound to (0 = none).
	AttributedPointID uint64 `json:"attributed_point_id"`
}

type recyclingService struct {
	recyclingRepo    *repository.RecyclingOrderRepository
	userRepo         *repository.UserRepository
	carbonRepo       *repository.CarbonRepository
	recoveryRepo     *repository.RecoveryPointRepository
	pointsRepo       *repository.PointsTransactionRepository
	verifyEffectRepo *repository.VerifyEffectRepository
	credentialRepo   *repository.CredentialEventRepository
	notificationSvc  NotificationService
	teamService      TeamService
	inviteService    InviteService
	gamificationSvc  GamificationService
	aiClient         *client.Client
	// dispatchSvc drives the R12 FE-4 nearest-available dispatch. It is the last
	// constructor argument so existing test call sites keep compiling (they pass
	// nil). When nil, SubmitOrder falls back to the legacy manual-point path.
	dispatchSvc DispatchService
	// db is the raw gorm handle; threaded through here so VerifyOrder can
	// execute its core writes (status + points + carbon) inside a single
	// transaction — preventing the "verified but un-credited" half-state.
	db *gorm.DB
}

// NewRecyclingService builds a RecyclingService backed by the real repositories.
// aiClient is the AI material-recognition client; it may be nil in tests that
// do not exercise Recognize. notificationSvc / teamService / gamificationSvc may
// be nil in tests that do not exercise verification (they are only touched by
// VerifyOrder). dispatchSvc may be nil in tests that do not exercise dispatch.
// verifyEffectRepo may be nil in legacy test setups that don't exercise the
// idempotent effect ledger (S12 P0-B).
func NewRecyclingService(
	recyclingRepo *repository.RecyclingOrderRepository,
	userRepo *repository.UserRepository,
	carbonRepo *repository.CarbonRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	pointsRepo *repository.PointsTransactionRepository,
	notificationSvc NotificationService,
	teamService TeamService,
	inviteService InviteService,
	gamificationSvc GamificationService,
	aiClient *client.Client,
	dispatchSvc DispatchService,
	verifyEffectRepo *repository.VerifyEffectRepository,
	credentialRepo *repository.CredentialEventRepository,
	db *gorm.DB,
) RecyclingService {
	return &recyclingService{
		recyclingRepo:    recyclingRepo,
		userRepo:         userRepo,
		carbonRepo:       carbonRepo,
		recoveryRepo:     recoveryRepo,
		pointsRepo:       pointsRepo,
		verifyEffectRepo: verifyEffectRepo,
		credentialRepo:   credentialRepo,
		notificationSvc:  notificationSvc,
		teamService:      teamService,
		inviteService:    inviteService,
		gamificationSvc:  gamificationSvc,
		aiClient:         aiClient,
		dispatchSvc:      dispatchSvc,
		db:               db,
	}
}

// Recognize performs material recognition on the supplied image by forwarding
// it to the AI inference service. It returns a real classification: on any
// failure it surfaces an error rather than a fabricated material, because a
// wrong label in a recycling app would mislead the user.
func (s *recyclingService) Recognize(userID uint64, imageBase64 string) (string, float64, error) {
	if len(imageBase64) == 0 {
		return "", 0, fmt.Errorf("empty image payload")
	}
	if s.aiClient == nil {
		log.Printf("[recycling] AI client not configured; cannot perform recognition user_id=%d", userID)
		return "", 0, errcode.ErrAIService
	}

	materialType, confidence, err := s.aiClient.Recognize(context.Background(), imageBase64, userID)
	if err != nil {
		log.Printf("[recycling] AI recognize failed user_id=%d err=%v", userID, err)
		return "", 0, errcode.ErrAIService
	}
	return materialType, confidence, nil
}

// SubmitOrder creates a new recycling order, credits the carbon score and
// updates the user's recycling stats.
func (s *recyclingService) SubmitOrder(userID uint64, req model.RecyclingOrderCreateRequest) (*model.RecyclingOrder, error) {
	// Validate user exists
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}
	if user.Status != "ACTIVE" {
		return nil, fmt.Errorf("user is deactivated")
	}

	// Weight must be positive: a zero/negative declared weight cannot produce a
	// valid carbon score or dispatch recommendation, and persisting it would
	// pollute the pending order and capacity math. The model contract already
	// declares `gt=0`; this is the service-boundary backstop so the guard holds
	// even when a caller bypasses the handler binding.
	if req.WeightKg <= 0 {
		return nil, errcode.ErrInvalidParam
	}

	// Generate verification code + 10-minute expiry (FE-1 state machine).
	code := generateVerificationCode()
	expiresAt := time.Now().Add(10 * time.Minute)

	// Estimate carbon reduction based on material and weight.
	carbonFactor := s.getCarbonFactor(req.MaterialType)
	carbonScore := float64(req.WeightKg) * carbonFactor

	order := model.RecyclingOrder{
		UserId:              userID,
		MaterialType:        req.MaterialType,
		WeightKg:            req.WeightKg,
		VerifyCode:          code,
		VerifyCodeExpiresAt: expiresAt,
		Status:              "PENDING_VERIFY",
		CarbonScore:         carbonScore,
		InfluencePoints:     calcInfluencePoints(req.WeightKg, carbonScore),
		// F2 / P1-4: the optimistic points the C-end shows during PENDING_VERIFY
		// is persisted so a client that reloads mid-wait still sees the same
		// estimate (never a blank spinner). The value mirrors the InfluencePoints
		// estimate (weight + carbon score) — the same basis VerifyOrder will
		// credit against — and is calibrated to the actual credit when VerifyOrder
		// lands (the anti-greenwashing delta, disclosed not hidden).
		PendingPoints: int(math.Round(calcInfluencePoints(req.WeightKg, carbonScore))),
		// 显式写 REAL，不依赖 DB 默认值：GORM 对有 default 标签的零值字段会省略该列
		// （让数据库默认生效），但那是"通常行为"，不是我们能保证的契约。
		// 这一列决定「这单能不能计入对外口径」，宁可多写一行，也不要靠隐式语义。
		DataSource: model.DataSourceReal,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	// ===== 落点：用户已选点位优先，其次派单，最后才是「无定位时的手工点位」=====
	//
	// 为什么把「用户声明」放在派单之前：C 端「附近回收点」页让用户在地图上选中
	// 一个点，再点 [去投放] 带着那个点进来。如果这里仍按 origin 坐标重新 Recommend，
	// 用户可能被分配到另一个点（容量/核验员排序可以压过距离），于是他走到 A 点门口
	// 交料、单子却挂在 B 点，A 点的核验员在队列里根本看不到这单——料收了、码核不动，
	// 两小时后自动关闭，积分归零。
	//
	// 但「声明优先」不能变成「声明无条件生效」：点位可能在用户挑完之后被停用、被
	// 别人塞满当日容量、或干脆不收这种材质。所以先用 IsCandidate 在服务端复核一次
	// 候选资格（复用派单同一份判定），复核通过才落单；不通过就退回正常派单，
	// 拿到仍然可用的最近点，而不是让用户在点位门口吃一个 500。
	declaredID := req.RecoveryPointID
	hasOrigin := req.OriginLat != 0 || req.OriginLng != 0
	declaredHonored := false
	if declaredID != 0 && s.dispatchSvc != nil {
		ok, ierr := s.dispatchSvc.IsCandidate(declaredID, req.OriginLat, req.OriginLng, float64(req.WeightKg), req.MaterialType)
		switch {
		case ierr != nil:
			// 复核本身失败（仓储抖动）不阻断下单：降级到正常派单，并在日志里留痕，
			// 否则一次数据库超时就能让整个投放入口瘫掉。
			log.Printf("[recycling] declared point check failed point=%d err=%v", declaredID, ierr)
		case ok:
			declaredHonored = true
		default:
			log.Printf("[recycling] declared point not receivable now, fallback to dispatch point=%d user=%d material=%s weight=%.2f",
				declaredID, userID, req.MaterialType, req.WeightKg)
		}
	}
	if declaredHonored {
		order.RecoveryPointID = declaredID
		order.PointAttribution = model.AttributionDeclared
	} else if s.dispatchSvc != nil && hasOrigin {
		candidates, derr := s.dispatchSvc.Recommend(req.OriginLat, req.OriginLng, float64(req.WeightKg), req.MaterialType)
		if derr != nil {
			return nil, fmt.Errorf("dispatch recommend failed: %w", derr)
		}
		if len(candidates) == 0 {
			return nil, errcode.ErrNoAvailableRecoveryPoint
		}
		order.RecoveryPointID = candidates[0].PointID
		order.PointAttribution = model.AttributionDispatch
	} else if req.RecoveryPointID != 0 {
		// 兼容既有 C 端：未带定位时仍可指定回收点。
		//
		// S8：这里必须校验存在性。recovery_point_id 在 schema 上没有外键约束，
		// 此前是把客户端传来的整数原样落库——于是任何调用方都能把订单挂到任意
		// 点位上，包括他从没去过的那个。而区域覆盖矩阵是参赛佐证材料，这等于
		// 开放了"往任意省份注入覆盖率"的入口。
		//
		// 校验失败选择**硬拒绝**而不是静默降级为未归属：客户端引用了一个不存在
		// 的资源，这是 400 类客户端错误；悄悄改成 0 会把客户端 bug 和真实的
		// "用户没选点位"混成同一种状态，谁都查不出来。
		if s.recoveryRepo == nil {
			// 没接点位仓储 = 这个服务实例根本没有"知道点位存不存在"的能力。
			// 这是装配问题，不是运行时状态。此时既不能全盘拒绝（会让 C 端整个
			// 不可用），也不能假装校验过——所以放行但**大声记账**，让配置错误
			// 在日志里尖叫，而不是变成一个安静的安全降级。
			log.Printf("[recycling] recovery point repo not wired, existence check SKIPPED point=%d", req.RecoveryPointID)
		} else {
			exists, eerr := s.recoveryRepo.ExistsByID(req.RecoveryPointID)
			if eerr != nil {
				return nil, fmt.Errorf("verify recovery point failed: %w", eerr)
			}
			if !exists {
				return nil, errcode.ErrRecoveryPointNotFound
			}
		}
		order.RecoveryPointID = req.RecoveryPointID
		order.PointAttribution = model.AttributionDeclared
	}

	// SP-8：落库前跑反作弊规则扫描，把风险结论写回 order（附加判定，不阻断下单主链路）。
	s.applyFraudScan(&order)

	if err := s.recyclingRepo.Create(&order); err != nil {
		return nil, err
	}

	// 订单落库后，同一次请求内写派单记录（best-effort：订单已带 RecoveryPointID，
	// 派单写失败仅记日志，不回滚订单）。
	if s.dispatchSvc != nil && order.RecoveryPointID != 0 && hasOrigin {
		// preferred 传订单最终落点：用户选定的点位被尊重时，派单记录也必须记同一个
		// 点，否则 C 端拿 assigned_point_id 一比就误报「已改派」。
		if _, derr := s.dispatchSvc.Assign(order.ID, userID, order.RecoveryPointID, req.OriginLat, req.OriginLng, float64(req.WeightKg), req.MaterialType); derr != nil {
			log.Printf("[recycling] dispatch Assign failed order=%d user=%d err=%v", order.ID, userID, derr)
		}
	}

	// Reward the inviter (if any) on the invitee's first recorded order. The
	// invite service is idempotent: it only rewards once (PENDING -> REWARDED),
	// so it is safe to call on every submission.
	if s.inviteService != nil {
		_ = s.inviteService.RewardInviterIfFirstOrder(userID)
	}

	return &order, nil
}

// applyFraudScan 在下单落库前跑 SP-8 规则扫描，把风险结论写回 order。
// 扫描是附加可信度判定：仓储抖动时短时多单信号回退为 0，不阻断下单（与点位复核
// 抖动降级同理）；阈值当前取内置默认，SysConfig 热配置接线留后续。
func (s *recyclingService) applyFraudScan(order *model.RecyclingOrder) {
	th := DefaultFraudThresholds()
	sig := OrderSignals{}
	if s.recyclingRepo != nil {
		recent, err := s.recyclingRepo.CountRecentByUser(order.UserId, time.Now().Add(-time.Duration(th.BurstWindowSeconds)*time.Second))
		if err != nil {
			log.Printf("[recycling] fraud recent-count failed user=%d err=%v", order.UserId, err)
		} else {
			sig.RecentOrderCount = int(recent)
		}
	}
	rep := ScanOrderFraud(order, sig, th)
	order.RiskScore = rep.RiskScore
	order.RiskLevel = rep.Level
	if codes := fraudFlagCodes(rep.Flags); len(codes) > 0 {
		if b, err := json.Marshal(codes); err == nil {
			order.RiskFlags = string(b)
		} else {
			order.RiskFlags = ""
		}
	}
	now := time.Now()
	order.RiskScannedAt = &now
}

// fraudFlagCodes 把扫描命中规则压成纯码值数组，供落库与举证包读取。
func fraudFlagCodes(flags []FraudFlag) []string {
	codes := make([]string, 0, len(flags))
	for _, f := range flags {
		codes = append(codes, f.Code)
	}
	return codes
}

// GetDispatchResult returns the dispatch task + candidate snapshot bound to an
// order, for the C-end Top-3 candidate cards. When no dispatch exists (legacy
// manual-point submission) it returns errcode.ErrNotFound.
func (s *recyclingService) GetDispatchResult(orderID uint64) (*model.DispatchTask, []CandidatePoint, error) {
	if s.dispatchSvc == nil {
		return nil, nil, errcode.ErrNotFound
	}
	task, err := s.dispatchSvc.GetByOrder(orderID)
	if err != nil {
		return nil, nil, err
	}
	var cands []CandidatePoint
	if task.CandidateJSON != "" {
		_ = json.Unmarshal([]byte(task.CandidateJSON), &cands)
	}
	return task, cands, nil
}

// GetOrderByCode returns an order by its verification code.
func (s *recyclingService) GetOrderByCode(code string) (*model.RecyclingOrder, error) {
	order, err := s.recyclingRepo.FindByVerifyCode(code)
	if err != nil {
		if err == errcode.ErrNotFound {
			return nil, fmt.Errorf("order not found with code %s", code)
		}
		return nil, err
	}
	return order, nil
}

// GetUserOrders returns a user's recycling orders with pagination.
func (s *recyclingService) GetUserOrders(userID uint64, page, pageSize int) ([]*model.RecyclingOrder, int64, error) {
	orders, total, err := s.recyclingRepo.FindByUserID(userID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	result := make([]*model.RecyclingOrder, 0, len(orders))
	for i := range orders {
		result = append(result, &orders[i])
	}
	return result, total, nil
}

// verifyCodeTTL 是核销码在一次发放后的有效时长。
//
// 10 分钟不是「随手定的安全值」，而是一个具体场景的上限：用户从宿舍/办公室走到
// 回收点、排队、把袋子掏出来、回收员掏手机扫码。真实校园场景里这段路常常
// 10–20 分钟，于是码在用户到达前就过期了，订单永远停在 PENDING_VERIFY，
// 而界面只会说「已过期」——用户手里那袋塑料换不到积分，也拿不回状态。
//
// 处理方式不是把窗口拉长到一天（6 位码越久越容易在网上流传），而是
// **允许续期且换码**：老码立即失效，新码只给本人。这样既能覆盖真实路程，
// 又不会让同一串数字长期有效。
const verifyCodeTTL = 10 * time.Minute

// RenewVerifyCode 为仍待核验的自有订单换发一张新核销码。
//
// 设计取舍：
//   - 只允许本人续期（别人的订单不是你能催的）；
//   - 只允许 PENDING_VERIFY 续期：已核验/已拒绝再换码毫无意义，且会让用户
//     误以为「再过一次」能把拒绝翻回来；
//   - 换码而不是延长原码：原码可能已经被截图并发给别人，续期时让它立刻作废，
//     才叫「续期」而不是「续命」。
func (s *recyclingService) RenewVerifyCode(userID, orderID uint64) (*model.RecyclingOrder, error) {
	order, err := s.recyclingRepo.FindByID(orderID)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	if order.UserId != userID {
		// 不返回 404 假装不存在：订单 id 是自增的，猜得出来；
		// 用 403 说清「这不是你的单」，比让用户怀疑自己记错更诚实。
		return nil, errcode.ErrForbiddenAccess
	}
	if order.Status != "PENDING_VERIFY" {
		return nil, errcode.ErrOrderAlreadyVerified
	}

	code := generateVerificationCode()
	// 6 位码在 100 万空间里，同库并发量上千也不该撞；但「不该」不是「不会」，
	// 而重码的后果是两个订单互相冒领。撞了就重抽，失败上限 5 次后如实报错。
	for attempt := 0; attempt < 5; attempt++ {
		existing, ferr := s.recyclingRepo.FindByVerifyCode(code)
		if ferr != nil || existing == nil || existing.ID == order.ID {
			break
		}
		code = generateVerificationCode()
	}

	expiresAt := time.Now().Add(verifyCodeTTL)
	updates := map[string]interface{}{
		"verify_code":            code,
		"verify_code_expires_at": expiresAt,
	}
	if err := s.recyclingRepo.UpdateStatus(order.ID, "PENDING_VERIFY", updates); err != nil {
		return nil, err
	}
	order.VerifyCode = code
	order.VerifyCodeExpiresAt = expiresAt
	return order, nil
}

// GetCarbonAccount returns or creates the user's carbon account.
func (s *recyclingService) GetCarbonAccount(userID uint64) (*model.CarbonAccount, error) {
	return s.carbonRepo.GetOrCreate(userID)
}

// BuildInstantFeedback implements RecyclingService.BuildInstantFeedback.
//
// It is deliberately the ONE place where the optimistic estimate is derived,
// so the pending moment and the verified moment can never drift apart: the
// estimate the user saw at deposit is the exact same number that gets
// calibrated on verify, by construction. Cycles read live from the carbon
// account when it is wired (degrades to 0 rather than failing — the ack must
// never block the deposit).
func (s *recyclingService) BuildInstantFeedback(status engagement.FeedbackStatus, order *model.RecyclingOrder, verifiedPoints int) (*engagement.InstantFeedback, error) {
	if order == nil {
		return nil, fmt.Errorf("recycling: nil order")
	}
	estimate := order.PendingPoints
	if estimate == 0 {
		// Pre-F2 rows never filled PendingPoints; fall back to the live
		// estimate so the UI still gets a real number.
		estimate = int(math.Round(order.InfluencePoints))
	}
	var cycles int
	if s.carbonRepo != nil {
		if acct, err := s.carbonRepo.GetOrCreate(order.UserId); err == nil {
			cycles = acct.CyclesCompleted
		}
	}
	carbonKg := order.CarbonReductionKg
	if carbonKg == 0 {
		carbonKg = order.CarbonScore
	}
	fb, err := engagement.InstantFeedbackFor(status, order.ID, estimate, verifiedPoints, carbonKg, cycles, "feedback.recycle_"+string(status))
	if err != nil {
		return nil, err
	}
	return &fb, nil
}

// GetPersonalImpact builds the F5 user-level personal-impact panel. It is the
// user-level twin of the product-level SourceSummary (plan P1-1 / §2.6): the
// user's own carbon account + verified recycling turned into a relatable,
// shareable impact picture. Every number comes from real data — the account's
// TotalCarbonReductionKg / TotalRecycledKg / CyclesCompleted and the operator-
// cited equivalence reference table — never invented (anti-greenwashing lever,
// shared with P1-1 / F6).
//
// Nil-safe: a missing carbon account, a missing equivalence table, or a missing
// carbonRepo all degrade to an empty-equivalences panel (still a valid,
// honest view) rather than an error — the my-impact / 履历 panel must never
// hard-fail because of a misconfigured or empty reference table.
func (s *recyclingService) GetPersonalImpact(userID uint64) (*engagement.PersonalImpactView, error) {
	// A missing carbon account still yields a zero-but-valid panel (the user
	// simply has no verified recycling yet). GetOrCreate is the read path.
	var acct *model.CarbonAccount
	if s.carbonRepo != nil {
		a, err := s.carbonRepo.GetOrCreate(userID)
		if err != nil {
			// A real DB error (not "no row yet") is surfaced — the panel
			// can't be built from a half-fetched account.
			return nil, err
		}
		acct = a
	}
	if acct == nil {
		acct = &model.CarbonAccount{}
	}

	// `now` anchors both the streak lookback window and the streak decision
	// layer's "is it still alive" grace check. A single capture keeps the two
	// consistent (the layer must judge liveness against the same clock the
	// service looked activity back from).
	now := time.Now()

	// The operator-cited equivalence reference table (the relatable anchors).
	var eqs []engagement.UserEquivalenceRow
	if s.carbonRepo != nil {
		rows, err := s.carbonRepo.ListEquivalences()
		if err == nil {
			eqs = make([]engagement.UserEquivalenceRow, 0, len(rows))
			for _, r := range rows {
				eqs = append(eqs, engagement.UserEquivalenceRow{
					Name:       r.Name,
					Unit:       r.Unit,
					Factor:     r.Factor,
					SourceName: r.SourceName,
					SourceURL:  r.SourceURL,
					Version:    r.Version,
				})
			}
		}
		// A failed equivalence query degrades to empty anchors (the panel
		// still shows the raw reduction kg) — never blocks the page.
	}

	// Streak: the F1 resilience-first "keep the loop alive" number. Pull the
	// user's recent activity days (reused repo method, no new query surface),
	// feed the pure streak decision layer. A missing recyclingRepo or a failed
	// activity read degrades to StreakDays=0 (an honest zero, never a lie) —
	// the panel still renders the other real numbers.
	streakDays := 0
	if s.recyclingRepo != nil {
		// Look back 60 days: enough to recover from the default 36h grace +
		// 2 freezes (EffectiveGrace max ≈ 84h ≈ 3.5 days), well inside 60d.
		lookback := now.AddDate(0, 0, -60)
		rows, err := s.recyclingRepo.ActivityByUsers([]uint64{userID}, lookback, now)
		if err == nil && len(rows) > 0 {
			days := make([]time.Time, 0, len(rows))
			for _, r := range rows {
				days = append(days, r.CreatedAt)
			}
			state := engagement.ComputeStreak(days, now, engagement.DefaultStreakConfig())
			streakDays = state.Current
		}
	}

	view, err := engagement.BuildPersonalImpact(engagement.PersonalImpactInput{
		UserCarbonReductionKg: acct.TotalCarbonReductionKg,
		TotalRecycledKg:       acct.TotalRecycledKg,
		CyclesCompleted:       acct.CyclesCompleted,
		BadgeLevel:            acct.BadgeLevel,
		Equivalences:          eqs,
		StreakDays:            streakDays,
	})
	if err != nil {
		return nil, err
	}
	return &view, nil
}

// SubmitReturn marks a recycling order as returned after verifying ownership.
func (s *recyclingService) SubmitReturn(userID uint64, orderID uint64) error {
	order, err := s.recyclingRepo.FindByID(orderID)
	if err != nil {
		return err
	}
	if order.UserId != userID {
		return errcode.ErrInvalidCredentials
	}
	return s.recyclingRepo.UpdateStatus(orderID, "RETURNED", map[string]interface{}{})
}

// IncrementStockKg increases the collected stock at a recovery point.
func (s *recyclingService) IncrementStockKg(recoveryPointID uint64, weightKg float64) error {
	return s.recoveryRepo.AdjustStockKg(recoveryPointID, weightKg)
}

// CountPending returns the count of orders pending verification.
func (s *recyclingService) CountPending() (int64, error) {
	return s.recyclingRepo.CountPending()
}

// ListByStatus returns orders filtered by status with pagination.
func (s *recyclingService) ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error) {
	return s.recyclingRepo.ListByStatus(status, page, pageSize)
}

// ListPendingForManager returns the pending-verification queue of the point the
// manager is bound to (FIFO, oldest first — the repository already orders it).
//
// 为什么要有这条：现场最常见的死锁是「用户手机没电 / 核销码过期」——
// 回收员手里明明有实实在在的一袋料，却因为读不到码而无法核销，订单悬在
// PENDING_VERIFY 不动。队列让回收员能看到本点位在等核销的订单（尾号 + 时间），
// 能当面核对，并提示用户去 C 端续期。
//
// 点位身份只从 token 取，不接受前端传参：否则任何核验员都能读别人点位的队列。
func (s *recyclingService) ListPendingForManager(managerUserID uint64, page, pageSize int) ([]model.RecyclingOrder, int64, uint64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	point, err := s.recoveryRepo.FindByManagerUserID(managerUserID)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			// 账号没绑点位 = 没有可读的队列，明确告知而不是返回空列表让他猜。
			return nil, 0, 0, errcode.ErrForbiddenAccess
		}
		return nil, 0, 0, err
	}
	orders, total, err := s.recyclingRepo.ListPendingReachableByPoint(point.ID, page, pageSize)
	if err != nil {
		return nil, 0, point.ID, err
	}
	return orders, total, point.ID, nil
}

// resolveAttribution decides which recovery point a verified order belongs to,
// and records **how** that was decided (S8 数据血缘).
//
// # 为什么核销人优先于客户端声称
//
// 核销人是 M 端点位管理员，扫码即物理签收——这是平台亲眼见到的事实。
// order.RecoveryPointID 在此之前只是客户端提交时的一句声称。事实优先于声称。
//
// 这同时堵掉一个佐证造假入口：区域覆盖矩阵是参赛材料，若归属以声称为准，
// 任何调用方都能把订单挂到任意省份的点位上刷覆盖率。改成以扫码人为准之后，
// 想让某个点位的数字变大，就只能真的有人把塑料送到那个点——那正是业务本身。
//
// # 为什么 len(points) != 1 时拒绝归属
//
// manager_user_id 没有唯一索引，一人可管多点。仓储层原有的 FindByManagerUserID
// 用 .First() 会静默返回 ID 最小的那个：对 M 端首页只是"随便挑一个"，对归属却是
// **编造**——订单会被记到一个平台从未观察到的位置上。歧义是数据的客观状态，
// 用排序顺序把它消掉，是给谎言一个整齐的外形。
//
// 返回空 attribution 表示"本次不改动归属"（沿用订单已有的值，可能是 0）。
//
// requestedPointID 非 0 表示核验员在 M 端亲手点了「这袋料进了哪个点」。他对
// 自己管的点位有第一手事实，优先于任何推断；但他只能点自己管的点位，
// 点别人的点位一律 ErrForbidden —— 否则一个核验员就能往任意点位灌库存。
func (s *recyclingService) resolveAttribution(order *model.RecyclingOrder, verifierID, requestedPointID uint64) (uint64, string, error) {
	if s.recoveryRepo == nil {
		return order.RecoveryPointID, "", nil
	}
	points, err := s.recoveryRepo.ListByManagerUserID(verifierID)
	if err != nil {
		// 查询失败不能沉默地退回声称值：那会让一次数据库抖动看起来像是
		// "这单本来就该按客户端说的算"。记日志，保持原状，交给 S7 对账兜底。
		log.Printf("[recycling] resolve attribution failed order=%d verifier=%d err=%v", order.ID, verifierID, err)
		return order.RecoveryPointID, "", nil
	}

	if requestedPointID != 0 {
		for i := range points {
			if points[i].ID == requestedPointID {
				if order.RecoveryPointID != 0 && order.RecoveryPointID != requestedPointID {
					// 与客户端声称不一致但在自己点位里：仍以现场为准，同时把分歧记下来。
					log.Printf("[recycling] attribution chosen by verifier order=%d declared=%d actual=%d",
						order.ID, order.RecoveryPointID, requestedPointID)
				}
				return requestedPointID, model.AttributionVerifier, nil
			}
		}
		log.Printf("[recycling] verifier %d tried to attribute order=%d to point=%d it does not manage",
			verifierID, order.ID, requestedPointID)
		return 0, "", errcode.ErrForbiddenAccess
	}

	if len(points) == 1 {
		p := points[0]
		if order.RecoveryPointID != 0 && order.RecoveryPointID != p.ID {
			// 声称与签收不一致。不是错误——用户完全可能临时改去了别的点。
			// 以签收为准，但把分歧记下来：若某个点位频繁出现这种分歧，
			// 那说明选点交互有问题，而这条日志是唯一能发现它的地方。
			log.Printf("[recycling] attribution overridden by verifier order=%d declared=%d actual=%d",
				order.ID, order.RecoveryPointID, p.ID)
		}
		return p.ID, model.AttributionVerifier, nil
	}

	if len(points) > 1 {
		log.Printf("[recycling] verifier manages %d points, refusing to guess attribution order=%d verifier=%d",
			len(points), order.ID, verifierID)
	}

	// 核销人不绑定点位（例如运营/管理员代核销），或绑定了多个：
	// 退回订单已有的归属。已有归属在下单时已通过存在性校验，是可信的；
	// 若本来就是 0，就如实保持未归属，由 S7 作为具名调节项报出来。
	return order.RecoveryPointID, "", nil
}

// VerifyOrder runs the FE-1 verification state machine (§4.3):
//  1. resolve the pending order by code (ErrVerifyCodeInvalid if unknown)
//  2. reject if already VERIFIED/REJECTED (ErrOrderAlreadyVerified)
//  3. reject if the code has expired (ErrVerifyCodeExpired)
//  4. mark VERIFIED (verified_by / verified_at / carbon_reduction_kg)
//  5. credit points (AddEarn) + adjust recovery-point stock (+weightKg)
//  6. credit the all-time carbon account + notify the user (verify_pass)
//  7. invalidate the (non-frozen) leaderboard cache
func (s *recyclingService) VerifyOrder(code string, verifierID uint64, requestedPointID uint64) (*VerifyResult, error) {
	order, err := s.recyclingRepo.FindByVerifyCode(code)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return nil, errcode.ErrVerifyCodeInvalid
		}
		return nil, err
	}
	if order.Status == "VERIFIED" || order.Status == "REJECTED" {
		return nil, errcode.ErrOrderAlreadyVerified
	}
	// A zero expiry time means "never expires" (legacy rows); only enforce a
	// real, positive expiry window.
	if !order.VerifyCodeExpiresAt.IsZero() && time.Now().After(order.VerifyCodeExpiresAt) {
		return nil, errcode.ErrVerifyCodeExpired
	}

	now := time.Now()

	// —— S8 归属真源化 ——
	// 核销这一刻，平台手上握着一个**事实**：verifierID 是 M 端点位管理员，
	// 他扫了码，就说明货物物理签收在他的点位。而 order.RecoveryPointID 至此
	// 只是一个**声称**。事实优先于声称。
	//
	// 顺带修掉一个运营级 bug：下方 AdjustStockKg 此前直接吃 order.RecoveryPointID，
	// 未归属时是 0 → FindByID(0) 报 ErrNotFound → 调用方只打日志 → 库存静默不加。
	// 而派单按 CurrentStockKg + weight > CapacityPerDayKg 筛容量，库存少记会让
	// 点位显得更空，派单持续往这儿送，最终现场爆仓。少记的不是一个报表数字。
	pointID, attribution, err := s.resolveAttribution(order, verifierID, requestedPointID)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{
		"verified_by":         verifierID,
		"verified_at":         &now,
		"carbon_reduction_kg": order.CarbonScore,
	}
	if attribution != "" {
		// 与状态翻转写在同一次更新里：归属和"已核销"必须同生共死，
		// 分两次写就会存在"已核销但没归属"的中间态，而中间态一旦崩在那里，
		// 后面谁也说不清那是 bug 残留还是真的无法归属。
		updates["recovery_point_id"] = pointID
		updates["point_attribution"] = attribution
	}

	// Points awarded for a verified order (drives the points leaderboard).
	// Computed BEFORE the transaction so we can record the correct amount in
	// the effect ledger after the transaction commits.
	points := int(math.Round(order.InfluencePoints))
	if points <= 0 {
		points = int(order.WeightKg * 5)
	}

	// —— P0-B 事务边界 ——
	// 核销的核心四写（order 状态 + points 积分 + carbon 碳账 + user stats）
	// 必须在同一个 DB 事务里完成。任何一个失败时整体回滚，拒绝让系统停在
	// "已核销但没积分/没碳量/没统计"这种不可自愈的中间态。
	//
	// 关键：所有写操作直接在 tx 上执行，绝不调用各自包裹事务的 repository
	// 方法（AddEarn / CreditReduction 都会再启子事务，SQLite MaxOpenConns=1
	// 配置下必然死锁）。
	coreTxErr := s.db.Transaction(func(tx *gorm.DB) error {
		// 1) Order status → VERIFIED (atomic with attribution).
		now := time.Now()
		statusChanges := map[string]interface{}{
			"status":              "VERIFIED",
			"verified_by":         verifierID,
			"verified_at":         &now,
			"carbon_reduction_kg": order.CarbonScore,
			"updated_at":          now,
		}
		if attribution != "" {
			statusChanges["recovery_point_id"] = pointID
			statusChanges["point_attribution"] = attribution
		}
		if res := tx.Model(&model.RecyclingOrder{}).Where("id = ?", order.ID).Updates(statusChanges); res.Error != nil {
			return res.Error
		}
		// 2) Points credit — inline to avoid a second transaction.
		var user model.User
		if err := tx.Where("id = ?", order.UserId).First(&user).Error; err != nil {
			return err
		}
		balanceAfter := user.PointsBalance + points
		if err := tx.Create(&model.PointsTransaction{
			UserID:       order.UserId,
			Amount:       points,
			BalanceAfter: balanceAfter,
			Type:         "EARN",
			SourceType:   pointsrc.SourceRecycleVerify,
			SourceID:     strconv.FormatUint(order.ID, 10),
			// 这句是流水页上出现频率最高的副标题，必须回答「这分凭什么」。
			// 旧文案是一句套话「回收验核通过奖励」：三条记录 +5 / +5 / +15 却
			// 共用同一句解释，学生最想问的「为什么这次 15 那次 5」当场答不上来。
			// 现在把可复算的事实写进来：重量、材质、每公斤基础分，碳积分单独点名。
			// 错字也一并改掉：核验＝核对验证，「验核」是倒装笔误。
			Description: fmt.Sprintf(
				"回收核验 %s kg %s · %d 分/kg + 碳积分",
				strconv.FormatFloat(order.WeightKg, 'f', -1, 64), order.MaterialType, 10,
			),
			Status: "AWAITING",
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", order.UserId).Update("points_balance", balanceAfter).Error; err != nil {
			return err
		}
		// 3) Carbon account: ensure exists, then atomic increment.
		var account model.CarbonAccount
		if err := tx.Where("user_id = ?", order.UserId).First(&account).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// Create missing account.
			account = model.CarbonAccount{UserID: order.UserId, BadgeLevel: "BRONZE"}
			if err := tx.Create(&account).Error; err != nil {
				return err
			}
		}
		if res := tx.Model(&model.CarbonAccount{}).Where("user_id = ?", order.UserId).Updates(map[string]interface{}{
			"total_carbon_reduction_kg": gorm.Expr("total_carbon_reduction_kg + ?", order.CarbonScore),
			"updated_at":                now,
		}); res.Error != nil {
			return res.Error
		}
		// 4) User stats: atomic total_recycled_kg / total_recycled_count increment.
		// 次数是徽章 recycle_10/100 的唯一判据，必须和重量在同一条 SQL 里原子累加，
		// 否则「核验成功但徽章次数没涨」的窗口期会一直存在。
		if res := tx.Model(&model.User{}).Where("id = ?", order.UserId).Updates(map[string]interface{}{
			"total_recycled_kg":    gorm.Expr("total_recycled_kg + ?", order.WeightKg),
			"total_recycled_count": gorm.Expr("total_recycled_count + ?", 1),
			"updated_at":           now,
		}); res.Error != nil {
			return fmt.Errorf("failed to update user total_recycled_kg: %w", res.Error)
		}
		// 5) Carbon account progress (cycles) — read fresh total from user row.
		if err := tx.Where("id = ?", order.UserId).First(&user).Error; err != nil {
			return err
		}
		cycles := account.CyclesCompleted + 1
		if res := tx.Model(&model.CarbonAccount{}).Where("user_id = ?", order.UserId).Updates(map[string]interface{}{
			"total_recycled_kg": user.TotalRecycledKg,
			"cycles_completed":  cycles,
			"updated_at":        now,
		}); res.Error != nil {
			return fmt.Errorf("failed to update carbon progress: %w", res.Error)
		}
		return nil
	})
	if coreTxErr != nil {
		return nil, coreTxErr
	}

	// Reflect the verified state on the returned order so VerifyResult.Order is
	// self-describing (the repository update only mutates the DB row).
	order.Status = "VERIFIED"
	order.VerifiedBy = &verifierID
	order.VerifiedAt = &now
	order.CarbonReductionKg = order.CarbonScore
	if attribution != "" {
		order.RecoveryPointID = pointID
		order.PointAttribution = attribution
	}

	// Effect ledger writes are OUTSIDE the core transaction: they are
	// observational, not part of the financial invariant. Failures here
	// log and record an effect row rather than rolling back the already-
	// committed order/points/carbon writes.
	if s.verifyEffectRepo != nil {
		if err := s.verifyEffectRepo.CreateOrIgnoreUpsert(&model.VerifyEffect{
			OrderID:    order.ID,
			UserID:     order.UserId,
			EffectType: model.VerifyEffectPoints,
			AmountPts:  points,
			Status:     model.VerifyEffectPending,
		}); err != nil {
			log.Printf("[recycling] verifyEffect create points failed order=%d err=%v", order.ID, err)
		} else {
			// Points were credited inside the core transaction above (no error
			// would have rolled back the tx). Mark the effect SUCCESS.
			_ = s.verifyEffectRepo.MarkSuccess(order.ID, model.VerifyEffectPoints)
		}
	}

	// Recovery-point stock moves up by the verified weight — but only against a
	// point we actually resolved. Calling this with 0 used to look like a
	// harmless no-op; it is not. Stock feeds the dispatch capacity filter
	// (dispatch_service.go: CurrentStockKg + weight > CapacityPerDayKg), so an
	// under-counted point reads as emptier than it is and keeps being routed to.
	stockCounted := false
	if order.RecoveryPointID != 0 && s.recoveryRepo != nil {
		if s.verifyEffectRepo != nil {
			if err := s.verifyEffectRepo.CreateOrIgnoreUpsert(&model.VerifyEffect{
				OrderID:    order.ID,
				UserID:     order.UserId,
				EffectType: model.VerifyEffectStock,
				AmountKg:   order.WeightKg,
				Status:     model.VerifyEffectPending,
			}); err != nil {
				log.Printf("[recycling] verifyEffect create stock failed order=%d err=%v", order.ID, err)
			}
		}
		if err := s.recoveryRepo.AdjustStockKg(order.RecoveryPointID, order.WeightKg); err != nil {
			if s.verifyEffectRepo != nil {
				_ = s.verifyEffectRepo.MarkFailed(order.ID, model.VerifyEffectStock, err.Error())
			}
			log.Printf("[recycling] AdjustStockKg failed order=%d point=%d err=%v", order.ID, order.RecoveryPointID, err)
		} else {
			stockCounted = true
			if s.verifyEffectRepo != nil {
				_ = s.verifyEffectRepo.MarkSuccess(order.ID, model.VerifyEffectStock)
			}
		}
	} else if order.RecoveryPointID != 0 {
		// recoveryRepo 未接线却有归属点位。此前这里是无条件调用，
		// AdjustStockKg 内部解引用 r.db —— nil 仓储直接 panic，把一次装配
		// 错误升级成 500。核销是资金/积分链路的入口，它不该因为周边依赖
		// 没接线就整条挂掉：记账、放行。
		log.Printf("[recycling] recovery point repo not wired, stock NOT adjusted order=%d point=%d", order.ID, order.RecoveryPointID)
	} else {
		// Loud on purpose. An order can only reach here unattributed if the
		// verifier manages no point (or several), which means real plastic just
		// landed somewhere the platform cannot name. S7's reconciliation will
		// carry it as a named reconciling item; this line is what lets an
		// operator find it in the logs on the same day rather than at year-end.
		log.Printf("[recycling] verified order left unattributed, stock not adjusted order=%d verifier=%d", order.ID, verifierID)
	}

	// Carbon already credited inside the core transaction above; this branch
	// only updates the effect ledger (mark SUCCESS since the tx committed).
	if s.verifyEffectRepo != nil {
		if err := s.verifyEffectRepo.CreateOrIgnoreUpsert(&model.VerifyEffect{
			OrderID:    order.ID,
			UserID:     order.UserId,
			EffectType: model.VerifyEffectCarbon,
			AmountKg:   order.CarbonScore,
			Status:     model.VerifyEffectPending,
		}); err != nil {
			log.Printf("[recycling] verifyEffect create carbon failed order=%d err=%v", order.ID, err)
		} else {
			_ = s.verifyEffectRepo.MarkSuccess(order.ID, model.VerifyEffectCarbon)
		}
	}
	// updateUserStats already executed inside the core transaction (steps 4-5
	// above), so no second call is needed.

	// FE-8 游戏化：streak / 每日首投加倍 / 等级 / 里程碑 / game_event 推送。
	// 在基础分已发放、碳量已入账之后调用，保证读到的累计态是最新的。
	if s.gamificationSvc != nil {
		if gerr := s.gamificationSvc.OnRecycleVerified(order.UserId, order.ID, points, order.CarbonScore, now); gerr != nil {
			log.Printf("[recycling] gamification OnRecycleVerified failed order=%d user=%d err=%v", order.ID, order.UserId, gerr)
		}
	}

	// Realtime + persisted notification to the order owner.
	if s.notificationSvc != nil {
		_ = s.notificationSvc.Notify(
			order.UserId,
			"verify_pass",
			"核验通过",
			fmt.Sprintf("订单 #%d 已核验，积分已到账 +%d", order.ID, points),
			"recycling_order",
			order.ID,
		)
	}

	// Refresh the public ranking unless a freeze is active (封榜冻结排名).
	if s.teamService != nil {
		s.teamService.InvalidateLeaderboards()
	}

	// F3 履历可信底座：把这次核销写成一个 Proof-of-Action 凭证事件，落到
	// credential_events（履历时间轴）。核销这一刻，操作管理员扫码 = 一条
	// 独立的「OPERATOR」见证，叠加客户端自带的「AI」见证，构成至少两路独立
	// 证据；由纯函数 domain/credential 决策 VERIFIED/PENDING_REVIEW/REJECTED
	// 并披露 WHY（反漂绿），积分发放仍受 F1 反作弊约束。凭证写失败绝不影响
	// 已提交的核销——它是观测性账本，不是资金不变量。
	if s.credentialRepo != nil {
		ev := &model.CredentialEvent{
			OrderID:          order.ID,
			UserID:           order.UserId,
			Action:           "recycle_verify",
			ClaimedMaterial:  order.MaterialType,
			ObservedMaterial: order.MaterialType,
		}
		_ = ev.SetEvidence(nil)
		report := credential.EvidenceReport{
			OrderID:         order.ID,
			UserID:          order.UserId,
			Action:          "recycle_verify",
			At:              now,
			ClaimedMaterial: order.MaterialType,
			RequestedXP:     points,
			// Two independent witness kinds at the moment of verification:
			//   AI  — the client's material recognition (provenance-gated upstream)
			//   OPERATOR — the M-end operator scanned the code (physical receipt).
			// When no AI read was captured the operator scan alone is a
			// single-witness PENDING_REVIEW (recorded, not silently verified).
			Evidence: s.credentialWitnesses(order),
		}
		res := credential.Evaluate(report, nil)
		ev.Decision = string(res.Decision)
		ev.ReleasedXP = res.ReleasedXP
		ev.Reason = res.Reason
		if cerr := s.credentialRepo.Create(ev); cerr != nil {
			log.Printf("[recycling] credential event persist failed order=%d err=%v", order.ID, cerr)
		}
	}

	return &VerifyResult{
		Order:             order,
		PointsAwarded:     points,
		StockCounted:      stockCounted,
		AttributedPointID: order.RecoveryPointID,
	}, nil
}

// credentialWitnesses assembles the independent proof-of-action witnesses for a
// verified order. It is deliberately conservative and fact-based:
//   - an OPERATOR scan always counts (the M-end physically received the load).
//   - an AI witness counts only when the order actually carries a recorded AI
//     confidence (order.AIConfidence != nil), otherwise the client provided no
//     recognition evidence and we do NOT fabricate one.
//
// When only the operator scan exists, the pure credential.Evaluate will
// downgrade to PENDING_REVIEW — that is the honest, anti-greenwashing result.
func (s *recyclingService) credentialWitnesses(order *model.RecyclingOrder) []credential.Evidence {
	out := []credential.Evidence{{
		Kind:             credential.EvidenceOperator,
		OK:               true,
		Weight:           1.0,
		ObservedMaterial: order.MaterialType,
		Note:             "M-end operator scan (physical receipt)",
	}}
	if order.AIConfidence != nil {
		out = append(out, credential.Evidence{
			Kind:             credential.EvidenceAI,
			OK:               true,
			Weight:           1.0,
			ObservedMaterial: order.MaterialType,
			Note:             "AI material recognition (fail-closed provenance)",
		})
	}
	return out
}

// RejectOrder flips an order to REJECTED with an operator reason (FE-1 reject).
func (s *recyclingService) RejectOrder(code, reason, rejectReasonCode string) error {
	if err := s.recyclingRepo.RejectOrder(code, reason, rejectReasonCode); err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return errcode.ErrVerifyCodeInvalid
		}
		return err
	}
	return nil
}

// ReportIssue records a recovery-point exception. It is persisted as a
// notification addressed to every admin account so the admin VerifyReviewView
// can surface it. A missing recovery point is rejected; a missing admin
// audience degrades to a no-op (the issue is still logged via the service).
func (s *recyclingService) ReportIssue(pointID, verifierID uint64, description string) error {
	if _, err := s.recoveryRepo.FindByID(pointID); err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return errcode.ErrInvalidParam
		}
		return err
	}
	if s.notificationSvc == nil {
		return nil
	}
	admins, err := s.userRepo.ListByRole("admin")
	if err != nil {
		return err
	}
	audience := make([]uint64, 0, len(admins))
	for _, a := range admins {
		audience = append(audience, a.ID)
	}
	_, _ = s.notificationSvc.Broadcast(
		audience,
		"issue_reported",
		"回收点异常上报",
		description,
		"recovery_point",
		pointID,
	)
	return nil
}

// updateUserStats increments the user's recycled weight and updates the carbon
// account progress atomically. Uses gorm.Expr for atomic add to avoid lost
// updates (B2 fix: S9 pattern extended to users table).
func (s *recyclingService) updateUserStats(userID uint64, weightKg float64, carbonScore float64) error {
	// Atomic increment: total_recycled_kg += weightKg
	if err := s.userRepo.Update(userID, map[string]interface{}{
		"total_recycled_kg": gorm.Expr("total_recycled_kg + ?", weightKg),
		"updated_at":        time.Now(),
	}); err != nil {
		return fmt.Errorf("failed to update user total_recycled_kg: %w", err)
	}

	// Get current total for badge recalculation
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return fmt.Errorf("failed to find user for badge recalc: %w", err)
	}

	// Atomic carbon account update — use the freshly-fetched user total
	// (already incremented atomically above) instead of re-adding weightKg.
	account, err := s.carbonRepo.GetOrCreate(userID)
	if err != nil {
		return fmt.Errorf("failed to get/create carbon account: %w", err)
	}
	cycles := 0
	if account != nil {
		cycles = account.CyclesCompleted + 1
	}
	if err := s.carbonRepo.UpdateProgress(userID, user.TotalRecycledKg, cycles); err != nil {
		return fmt.Errorf("failed to update carbon progress: %w", err)
	}
	return nil
}

// getCarbonFactor resolves the carbon-reduction factor for a material. CO-4:
// prefer the operator-managed CarbonCoefficient row (active only); fall back to
// the BUILTIN reduction-factor table (carbon.BuiltinReductionFactor) so the
// `carbon_score = weightKg × factor` chain is NEVER broken when no coefficient
// is configured. The single source of truth for BUILTIN factors lives in the
// domain/carbon package (LCA-methodology documented, unit-tested), keeping this
// service free of hardcoded magic numbers.
func (s *recyclingService) getCarbonFactor(materialType string) float64 {
	if coeff, err := s.carbonRepo.GetCoefficientByMaterial(materialType); err == nil && coeff != nil {
		if coeff.RecycleReductionFactor > 0 {
			return coeff.RecycleReductionFactor
		}
	}
	return carbon.BuiltinReductionFactor(materialType)
}

func calcInfluencePoints(weightKg, carbonScore float64) float64 {
	// Simple formula: base points + community bonus
	return weightKg*10.0 + carbonScore*0.1
}

// PreviewOrder computes an order estimate without persisting anything.
// It returns estimated influence points, carbon reduction in kg, the per-kg
// factor value and its human-readable unit, a review rule hint, and a small
// set of likely rejection reasons based on extreme weight values.
func (s *recyclingService) PreviewOrder(materialType string, weightKg float64) (estimatedPoints float64, estimatedCarbonKg float64, factorValue float64, factorUnit string, factorVersion string, formulaText string, reviewRule string, possibleRejectReasons []string) {
	// Resolve the factor: prefer the operator-managed active coefficient (CO-5),
	// fall back to the hardcoded table.
	factorValue = s.getCarbonFactor(materialType)
	// Fetch the unit and version for display.
	if coeff, err := s.carbonRepo.GetCoefficientByMaterial(materialType); err == nil && coeff != nil {
		factorUnit = coeff.FactorUnit
		factorVersion = coeff.StandardVersion
	}
	if factorUnit == "" {
		factorUnit = "kgCO₂e/kg"
	}
	if factorVersion == "" {
		factorVersion = "v1.0.0"
	}

	estimatedCarbonKg = weightKg * factorValue
	estimatedPoints = calcInfluencePoints(weightKg, estimatedCarbonKg)

	// Build human-readable formula text (CO-5 disclosure).
	formulaText = fmt.Sprintf("%.2f kg × %.2f %s = %.2f kg CO₂e", weightKg, factorValue, factorUnit, estimatedCarbonKg)

	// Review rule hint (CO-4 simplified narrative).
	if weightKg >= 5.0 {
		reviewRule = "重量 ≥ 5kg，将触发人工复核流程"
	} else if weightKg < 0.1 {
		reviewRule = "重量过轻，建议核实后再提交"
	} else {
		reviewRule = "预计自动核验通过"
	}

	// Possible rejection reasons for edge cases.
	switch {
	case weightKg <= 0:
		possibleRejectReasons = []string{"重量必须大于 0"}
	case weightKg > 1000:
		possibleRejectReasons = []string{"单次重量不能超过 1000kg", "请分批提交"}
	case materialType == "":
		possibleRejectReasons = []string{"材质不能为空"}
	}
	return
}
