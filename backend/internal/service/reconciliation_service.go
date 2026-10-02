package service

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/plastic-chain/backend/internal/repository"
)

// ReconciliationService 是 S7「跨页对账闸门」。
//
// 它要回答的问题只有一个：**平台自己的几张导出页，数字互相对得上吗。**
//
// 为什么值得单独做一层：
//
// S4 外部佐证核对引擎的全部价值建立在一个前提上——"平台数字是唯一真源"。
// 如果平台自己第六页各省加起来 380kg、第一页写累计 420kg，那 S4 拿哪一个去和
// 外部材料比都站不住，整条证据链当场作废。评委不需要懂技术，只需要按一次
// 计算器。
//
// 而这种不一致恰恰最难自己发现。datapanda 对账词条里那句话说得很准：
// *"管道跑绿了也可能悄悄丢两行……小而合理的错误活得最久，因为它们看起来
// 没坏。"* 覆盖矩阵渲染出来是完全正常的一张表，没有任何地方提示你它漏了东西。
//
// # 三条设计红线
//
//  1. **必须是两条独立算路，不能同一条算两遍。**
//     左侧走 recovery_points LEFT JOIN 分组聚合，右侧直查 recycling_orders 全量
//     聚合。两侧若共用同一句 SQL，对账就退化成自证，永远绿。
//
//  2. **残差只能进具名调节项，不许 plug。**
//     会计上把"为了轧平硬填的无解释差额"叫 plug，plug 本身就是造假信号。
//     所以差额要么归入一个写明原因和修法的调节项，要么判定为「无法轧平」并
//     阻断——绝不允许悄悄吸收。
//
//  3. **对账只报告，绝不修数。**
//     这一层永远不会去调整任何一张页面上的数字让它们看起来一致。发现不一致
//     的正确反应是让人去修数据，不是让对账器把差额抹平。
//
// # 容差的用法
//
// Google 的 Data Validation Tool 把 --threshold 默认设成 0.0，这个默认值是对的：
// 容差是用来吸收**小数表示误差**的，不是用来吸收业务差异的。所以本层对整数
// 指标（订单数、点位数）零容差；对浮点指标用 slackFor(n) —— 按参与取整的项数
// 线性给出，每项半分钱。固定写死一个 0.01 是错的：调节项一多，那个常数就会
// 悄悄变成藏东西的地方。
//
// # 不做什么
//
// 不出综合评分、不出"总体误差率"这类合成指标（延续 S4/S5 红线）。把量纲不同
// 的几项误差揉成一个百分比，唯一的用途就是让难看的那项被平均掉。
type ReconciliationService struct {
	coverage      *CoverageService
	recyclingRepo *repository.RecyclingOrderRepository
	recoveryRepo  *repository.RecoveryPointRepository
}

// NewReconciliationService wires the S7 gate.
func NewReconciliationService(
	coverage *CoverageService,
	recyclingRepo *repository.RecyclingOrderRepository,
	recoveryRepo *repository.RecoveryPointRepository,
) *ReconciliationService {
	return &ReconciliationService{
		coverage:      coverage,
		recyclingRepo: recyclingRepo,
		recoveryRepo:  recoveryRepo,
	}
}

// Tie-out 判定结果。刻意只有三档，且「调节后相符」不等于「相符」——
// 后者两侧本来就一样，前者是"差额已被解释清楚"，答辩时说法完全不同。
const (
	TieTied       = "相符"
	TieReconciled = "调节后相符"
	TieBroken     = "无法轧平"
)

// 严重度分级，语义与 S4 保持一致，便于两张页面并读。
const (
	TieLevelBlocker = "阻断"
	TieLevelWarn    = "告警"
	TieLevelInfo    = "提示"
)

// 对账口径归属，用于在页面上把"跨页"和"页内"两类问题分开看。
// 页内不一致是纯 bug（同一份数据自己跟自己对不上），跨页不一致通常是数据条件。
const (
	ScopeCrossSheet = "跨页对账"
	ScopeInternal   = "页内自洽"
)

// TieItem 是一条具名调节项。
//
// Name 必须说清"这笔差额是什么"，Fix 必须说清"怎么让它消失"。
// 一条没有 Fix 的调节项等于承认这个差额将永远存在，那就该重新想想
// 它到底该不该被当成"已解释"。
type TieItem struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Reason string  `json:"reason"`
	Fix    string  `json:"fix"`
}

// TieOut 是对账表的一行。
type TieOut struct {
	Metric string `json:"metric"`
	Unit   string `json:"unit"`
	Scope  string `json:"scope"`

	LeftLabel  string  `json:"left_label"`
	Left       float64 `json:"left"`
	RightLabel string  `json:"right_label"`
	Right      float64 `json:"right"`

	Items []TieItem `json:"items"`

	// Residual = Right - Left - Σ Items。**保留符号**：
	// 正数代表左侧（分项）少了东西，负数代表左侧多了东西，两者成因完全不同，
	// 取绝对值会把这个信息丢掉。
	Residual float64 `json:"residual"`
	Slack    float64 `json:"slack"`
	Status   string  `json:"status"`
	Formula  string  `json:"formula"`
}

// TieFinding 与 S4 的 EvFinding 同形，便于两页并读。
type TieFinding struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// TieStatement 是 S7 的完整返回体。
type TieStatement struct {
	Start       string `json:"start"`
	End         string `json:"end"`
	GeneratedAt string `json:"generated_at"`

	TieOuts  []TieOut     `json:"tie_outs"`
	Findings []TieFinding `json:"findings"`

	// RepairList 是无归属订单的可操作清单（datapanda：逐键比对给你修复清单）。
	// 只给了总额而不给单号的对账报告是没法执行的。
	RepairList     []uint64 `json:"repair_list"`
	RepairListCap  int      `json:"repair_list_cap"`
	RepairListMore bool     `json:"repair_list_more"`

	// Verdict 是闸门结论，不是评分。
	Verdict  string `json:"verdict"`
	Blocking bool   `json:"blocking"`

	Limits []string `json:"limits"`
}

// repairListCap 是修复清单的输出上限。命中上限本身会被 RepairListMore
// 如实标记——静默截断会让人以为问题只有这么多。
const repairListCap = 200

// slackFor 给出"纯粹由十进制取整造成的最大差额"。
//
// 每一项都只取整一次，最坏情况各贡献半分钱，所以容差按参与取整的项数线性给出，
// 而不是写死一个常数：常数在调节项变多时不会跟着变，于是会悄悄变宽，变成藏
// 业务差异的地方。整数指标传 0 表示零容差。
func slackFor(terms int) float64 {
	if terms < 1 {
		terms = 1
	}
	return float64(terms)*0.005 + 1e-9
}

// tieSpec 描述一行对账怎么做。抽出来是为了让"新增一个被对账的指标"变成加一行
// 数据，而不是复制一段 if。
type tieSpec struct {
	metric     string
	unit       string
	scope      string
	leftLabel  string
	rightLabel string
	// exact 为真表示整数口径，零容差。
	exact bool
	left  float64
	right float64
	items []TieItem
}

// BuildStatement 生成 [start, end] 的跨页对账表。
//
//	GET /api/v1/admin/competition/reconciliation
func (s *ReconciliationService) BuildStatement(start, end time.Time) (*TieStatement, error) {
	// —— 左侧：分组聚合（经 recovery_points LEFT JOIN）——
	matrix, err := s.coverage.BuildMatrix(start, end)
	if err != nil {
		return nil, fmt.Errorf("build coverage matrix: %w", err)
	}

	// —— 右侧：全量聚合（不经点位，独立算路）——
	allOrders, err := s.recyclingRepo.CountByDateRange(start, end)
	if err != nil {
		return nil, fmt.Errorf("count orders: %w", err)
	}
	verifiedOrders, err := s.recyclingRepo.VerifiedCountByDateRange(start, end)
	if err != nil {
		return nil, fmt.Errorf("count verified orders: %w", err)
	}
	rawWeight, rawCarbon, err := s.recyclingRepo.VerifiedWeightCarbonByDateRange(start, end)
	if err != nil {
		return nil, fmt.Errorf("sum verified weight/carbon: %w", err)
	}
	pointsAll, err := s.recoveryRepo.CountAll()
	if err != nil {
		return nil, fmt.Errorf("count recovery points: %w", err)
	}

	// —— 具名调节项来源 ——
	buckets, err := s.recyclingRepo.UnattributedByDateRange(start, end)
	if err != nil {
		return nil, fmt.Errorf("scan unattributed orders: %w", err)
	}

	out := &TieStatement{
		Start:         start.Format("2006-01-02"),
		End:           end.Format("2006-01-02"),
		GeneratedAt:   time.Now().Format("2006-01-02 15:04:05"),
		RepairListCap: repairListCap,
		Limits:        tieLimits(),
	}

	sum := matrix.Summary
	specs := []tieSpec{
		{
			metric: "回收订单数（全部状态）", unit: "单", scope: ScopeCrossSheet, exact: true,
			leftLabel: "覆盖矩阵各点位合计", rightLabel: "平台全量聚合",
			left: float64(sum.TotalOrders), right: float64(allOrders),
			items: itemsFrom(buckets, func(b repository.UnattributedBucket) float64 { return float64(b.Orders) }),
		},
		{
			metric: "核证订单数", unit: "单", scope: ScopeCrossSheet, exact: true,
			leftLabel: "覆盖矩阵各点位合计", rightLabel: "平台全量聚合",
			left: float64(sum.TotalVerified), right: float64(verifiedOrders),
			items: itemsFrom(buckets, func(b repository.UnattributedBucket) float64 { return float64(b.Verified) }),
		},
		{
			metric: "核证回收量", unit: "kg", scope: ScopeCrossSheet,
			leftLabel: "覆盖矩阵各点位合计", rightLabel: "平台全量聚合",
			left: sum.TotalWeightKg, right: round2(rawWeight),
			items: itemsFrom(buckets, func(b repository.UnattributedBucket) float64 { return round2(b.WeightKg) }),
		},
		{
			metric: "核证减碳量", unit: "kgCO2e", scope: ScopeCrossSheet,
			leftLabel: "覆盖矩阵各点位合计", rightLabel: "平台全量聚合",
			left: sum.TotalCarbonKg, right: round2(rawCarbon),
			items: itemsFrom(buckets, func(b repository.UnattributedBucket) float64 { return round2(b.CarbonKg) }),
		},
		{
			// 点位不按时间过滤，CoverageStats 用 LEFT JOIN 保留零单点位，
			// 所以这两侧本就应当恒等；一旦不等，说明 JOIN 被改成了 INNER
			// 之类的回归，属于纯 bug。
			metric: "回收点数量", unit: "个", scope: ScopeCrossSheet, exact: true,
			leftLabel: "覆盖矩阵点位行数", rightLabel: "点位登记表总数",
			left: float64(sum.TotalPoints), right: float64(pointsAll),
		},
		{
			metric: "省级分项点位数", unit: "个", scope: ScopeInternal, exact: true,
			leftLabel: "各省行合计", rightLabel: "本页点位总数",
			left:  float64(sumInts(matrix.Provinces, func(p ProvinceCoverage) int { return p.Points })),
			right: float64(sum.TotalPoints),
		},
		{
			metric: "场景分桶点位数", unit: "个", scope: ScopeInternal, exact: true,
			leftLabel: "各场景行合计", rightLabel: "本页点位总数",
			left:  float64(sumInts(matrix.Scenes, func(b BucketCoverage) int { return b.Points })),
			right: float64(sum.TotalPoints),
		},
		{
			metric: "城乡分桶点位数", unit: "个", scope: ScopeInternal, exact: true,
			leftLabel: "各城乡层级行合计", rightLabel: "本页点位总数",
			left:  float64(sumInts(matrix.Levels, func(b BucketCoverage) int { return b.Points })),
			right: float64(sum.TotalPoints),
		},
		{
			metric: "点位明细行数", unit: "行", scope: ScopeInternal, exact: true,
			leftLabel: "明细表行数", rightLabel: "本页点位总数",
			left: float64(len(matrix.Points)), right: float64(sum.TotalPoints),
		},
	}

	for _, sp := range specs {
		out.TieOuts = append(out.TieOuts, buildTieOut(sp))
	}

	out.Findings = tieFindings(out.TieOuts, buckets)
	out.Verdict, out.Blocking = tieVerdict(out.Findings)

	// 修复清单只在确有无归属订单时才查，避免每次对账都跑一次全表扫描。
	if len(buckets) > 0 {
		ids, err := s.recyclingRepo.UnattributedOrderIDs(start, end, repairListCap+1)
		if err != nil {
			return nil, fmt.Errorf("list unattributed order ids: %w", err)
		}
		if len(ids) > repairListCap {
			out.RepairListMore = true
			ids = ids[:repairListCap]
		}
		out.RepairList = ids
	}
	return out, nil
}

// buildTieOut 执行一行对账的判定。
func buildTieOut(sp tieSpec) TieOut {
	// 零值调节项不是调节项。留着它会让一张本来「相符」的行显示成
	// 「调节后相符」，凭空制造出一个需要解释的差额。
	items := make([]TieItem, 0, len(sp.items))
	var itemSum float64
	for _, it := range sp.items {
		if it.Value == 0 {
			continue
		}
		items = append(items, it)
		itemSum += it.Value
	}

	slack := 0.0
	if !sp.exact {
		// 参与取整的项：左、右各一次，外加每条调节项一次。
		slack = slackFor(2 + len(items))
	}

	residual := sp.right - sp.left - itemSum
	status := TieBroken
	switch {
	case math.Abs(residual) > slack:
		status = TieBroken
	case len(items) == 0:
		status = TieTied
	default:
		status = TieReconciled
	}

	t := TieOut{
		Metric: sp.metric, Unit: sp.unit, Scope: sp.scope,
		LeftLabel: sp.leftLabel, Left: sp.left,
		RightLabel: sp.rightLabel, Right: sp.right,
		Items:    items,
		Residual: round4(residual),
		Slack:    slack,
		Status:   status,
	}
	t.Formula = tieFormula(t, itemSum)
	return t
}

// tieFormula 用人话把这一行怎么轧的写清楚，让不看代码的人也能复算。
func tieFormula(t TieOut, itemSum float64) string {
	base := fmt.Sprintf("%s %g + 调节项 %g = %g，对照 %s %g",
		t.LeftLabel, t.Left, itemSum, t.Left+itemSum, t.RightLabel, t.Right)
	switch t.Status {
	case TieTied:
		return base + "；两侧直接相等，无需调节"
	case TieReconciled:
		return base + fmt.Sprintf("；差额已全部计入 %d 项具名调节项", len(t.Items))
	default:
		return base + fmt.Sprintf("；残差 %g 超出取整容差 %g，无法归因",
			t.Residual, t.Slack)
	}
}

// itemsFrom 把无归属订单桶投影成某个指标上的调节项。
func itemsFrom(buckets []repository.UnattributedBucket, pick func(repository.UnattributedBucket) float64) []TieItem {
	items := make([]TieItem, 0, len(buckets))
	for _, b := range buckets {
		items = append(items, TieItem{
			Name:   "无归属订单 · " + b.Reason,
			Value:  pick(b),
			Reason: unattributedReason(b.Reason),
			Fix:    unattributedFix(b.Reason),
		})
	}
	return items
}

func unattributedReason(reason string) string {
	if reason == repository.UnattributedUnset {
		return "下单时既未开启定位也未选择回收点，订单落库时 recovery_point_id 为 0，" +
			"覆盖矩阵按点位分组时整条不可见，但平台累计口径照常计入"
	}
	return "订单引用的 recovery_point_id 在点位登记表中查无此点（悬空引用），" +
		"同样被覆盖矩阵的 LEFT JOIN 排除在外"
}

func unattributedFix(reason string) string {
	if reason == repository.UnattributedUnset {
		return "产品侧：投放流程收口，未选点位不允许提交；存量数据按核销记录回填点位。" +
			"在回填完成前，覆盖矩阵各省合计必须与本调节项同时出示，不得单独引用"
	}
	return "数据侧：为 recycling_orders.recovery_point_id 建立外键约束或落库前校验存在性；" +
		"存量悬空订单逐单核实真实点位。这些订单当前无法回答\"来自哪个点位\"，属于举证空洞"
}

// tieFindings 把对账结果翻译成可执行的发现项。
func tieFindings(tieOuts []TieOut, buckets []repository.UnattributedBucket) []TieFinding {
	var out []TieFinding

	for _, t := range tieOuts {
		if t.Status != TieBroken {
			continue
		}
		if t.Scope == ScopeInternal {
			out = append(out, TieFinding{
				Level: TieLevelBlocker, Code: "RC-B02",
				Message: fmt.Sprintf("页内自洽失败：%s 的分项合计 %g 与本页总数 %g 不符（残差 %g）",
					t.Metric, t.Left, t.Right, t.Residual),
				Fix: "同一张页面自己跟自己对不上，必然是聚合代码缺陷而非数据条件，" +
					"先修代码再谈导出；此状态下禁止导出证据包",
			})
			continue
		}
		out = append(out, TieFinding{
			Level: TieLevelBlocker, Code: "RC-B01",
			Message: fmt.Sprintf("无法轧平：%s 左侧 %g、右侧 %g，扣除具名调节项后仍余 %g%s，无法归因",
				t.Metric, t.Left, t.Right, t.Residual, t.Unit),
			Fix: "存在既非取整误差、也未被任何调节项解释的差额。会计上这叫 plug，" +
				"硬填即造假信号；必须查明成因并新增具名调节项，或修正聚合口径",
		})
	}

	for _, b := range buckets {
		code, level := "RC-W01", TieLevelWarn
		msg := fmt.Sprintf("存在 %d 单未指定回收点的订单（其中已核证 %d 单，%gkg）："+
			"覆盖矩阵各省合计会低于平台累计，差额 %gkg",
			b.Orders, b.Verified, round2(b.WeightKg), round2(b.WeightKg))
		if b.Reason == repository.UnattributedDangling {
			code = "RC-W02"
			msg = fmt.Sprintf("存在 %d 单引用了不存在回收点的订单（其中已核证 %d 单，%gkg）："+
				"这些订单无法回答\"来自哪个点位\"",
				b.Orders, b.Verified, round2(b.WeightKg))
		}
		out = append(out, TieFinding{
			Level: level, Code: code, Message: msg, Fix: unattributedFix(b.Reason),
		})
	}

	if len(out) == 0 {
		out = append(out, TieFinding{
			Level: TieLevelInfo, Code: "RC-I01",
			Message: "全部对账行两侧直接相符，无需调节项",
			Fix:     "—",
		})
	}

	// 排序保证同一份数据每次输出一致：阻断在前，同级按规则码。
	sort.SliceStable(out, func(i, j int) bool {
		li, lj := tieLevelRank(out[i].Level), tieLevelRank(out[j].Level)
		if li != lj {
			return li < lj
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func tieLevelRank(level string) int {
	switch level {
	case TieLevelBlocker:
		return 0
	case TieLevelWarn:
		return 1
	default:
		return 2
	}
}

// tieVerdict 给出闸门结论。刻意不是分数：一条阻断就是阻断，
// 不能被九条"相符"平均掉。
func tieVerdict(findings []TieFinding) (string, bool) {
	for _, f := range findings {
		if f.Level == TieLevelBlocker {
			return "阻断：存在无法解释的跨页差异，导出前必须修复", true
		}
	}
	for _, f := range findings {
		if f.Level == TieLevelWarn {
			return "通过（附调节项）：差额已全部具名解释，引用分项合计时必须同时出示调节项", false
		}
	}
	return "通过：各页数字直接相符", false
}

func tieLimits() []string {
	return []string{
		"本表只证明平台各导出页之间口径一致，不证明这些数字本身为真——" +
			"数字为真由核销流程与外部佐证核对（S4）负责",
		"容差仅用于吸收十进制取整的表示误差（每项半分钱），" +
			"任何超出容差的差额一律按业务差异处理，不做放宽",
		"本层只报告不修数：发现不一致的正确处理是修数据或修口径，" +
			"绝不由对账器调整任一页面上的数字",
	}
}

// sumInts 对切片的某个整型字段求和。
func sumInts[T any](rows []T, pick func(T) int) int {
	total := 0
	for _, r := range rows {
		total += pick(r)
	}
	return total
}

// round4 保留残差的量级信息：残差常常是很小的数，round2 会把它抹成 0，
// 让「无法轧平」的行看起来残差为零，反而更迷惑人。
func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
