package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/dataintegrity"
)

// ApplicationService builds the S1 「申报书数据页」 — the block of numbers a team
// has to type into 中国国际大学生创新大赛 / 挑战杯 project forms.
//
// # The problem it solves
//
// Teams currently hand-copy figures from the dashboard into a Word template.
// Three failure modes follow, all of them fatal at review time:
//
//  1. **口径漂移** — the number in the form no longer matches the number in the
//     evidence package, because the two were copied on different days from
//     different screens. Judges cross-check pages; a mismatch reads as fraud.
//  2. **无法回溯** — asked "这个 1,240kg 是怎么算的?", nobody can answer.
//  3. **人造痕迹** — figures get "tidied up" into round numbers and smooth
//     ramps, which reviewer training material explicitly flags as a red signal.
//
// # The design
//
// Every metric carries its own Source / Formula / CrossRef, so any number can
// be traced back to a table, a formula and a page of the evidence workbook.
//
// Totals are computed **twice, independently**: once by summing the order
// detail rows in Go, and once via the repository's SQL aggregates (the exact
// same calls the evidence package's sheet 一 uses). If the two disagree beyond
// a cent-level tolerance, the sheet says so out loud instead of silently
// picking one. That turns "口径漂移" from an invisible risk into a test
// failure — see TestApplicationCrossFootDetectsDrift.
type ApplicationService struct {
	recyclingRepo *repository.RecyclingOrderRepository
	userRepo      *repository.UserRepository
	pointsRepo    *repository.PointsTransactionRepository
	certRepo      *repository.CertRecordRepository
	recoveryRepo  *repository.RecoveryPointRepository
	coverage      *CoverageService
}

// NewApplicationService wires the application data-sheet builder. coverage may
// be nil, in which case the regional metrics are simply omitted rather than
// exported as zeros — a fabricated "覆盖 0 省" is worse than no row at all.
func NewApplicationService(
	recyclingRepo *repository.RecyclingOrderRepository,
	userRepo *repository.UserRepository,
	pointsRepo *repository.PointsTransactionRepository,
	certRepo *repository.CertRecordRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	coverage *CoverageService,
) *ApplicationService {
	return &ApplicationService{
		recyclingRepo: recyclingRepo,
		userRepo:      userRepo,
		pointsRepo:    pointsRepo,
		certRepo:      certRepo,
		recoveryRepo:  recoveryRepo,
		coverage:      coverage,
	}
}

// MetricItem is one traceable figure destined for the application form.
type MetricItem struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Value    float64 `json:"value"`
	Display  string  `json:"display"`
	Unit     string  `json:"unit"`
	Source   string  `json:"source"`
	Formula  string  `json:"formula"`
	CrossRef string  `json:"cross_ref"`
}

// MonthPoint is one row of the monthly trend table.
type MonthPoint struct {
	Month    string  `json:"month"`
	Orders   int64   `json:"orders"`
	Verified int64   `json:"verified"`
	WeightKg float64 `json:"weight_kg"`
	CarbonKg float64 `json:"carbon_kg"`
	NewUsers int64   `json:"new_users"`
}

// IntegrityReport bundles the data-credibility health check.
type IntegrityReport struct {
	Overall    string                              `json:"overall"`
	Findings   []dataintegrity.Finding             `json:"findings"`
	Benford    []dataintegrity.BenfordDistribution `json:"benford_distribution"`
	Disclaimer string                              `json:"disclaimer"`
}

// ApplicationSheet is the full payload: numbers + provenance + narrative draft
// + credibility health check.
type ApplicationSheet struct {
	Contest     string          `json:"contest"`
	Start       string          `json:"start"`
	End         string          `json:"end"`
	GeneratedAt string          `json:"generated_at"`
	Metrics     []MetricItem    `json:"metrics"`
	Monthly     []MonthPoint    `json:"monthly"`
	Narrative   string          `json:"narrative"`
	Integrity   IntegrityReport `json:"integrity"`
	Notes       []string        `json:"notes"`
}

// crossFootTolerance is the absolute slack allowed between the Go-side detail
// sum and the SQL aggregate. Floats accumulate differently across the two
// paths; a hundredth of a kilogram is noise, anything larger is a real defect.
const crossFootTolerance = 0.01

// orderPullPageSize matches the evidence package: pull everything, never
// silently truncate a figure that will be printed into an official form.
const orderPullPageSize = 2000

// BuildSheet assembles the application data sheet for [start, end].
func (s *ApplicationService) BuildSheet(start, end time.Time, contest string) (*ApplicationSheet, error) {
	if contest == "" {
		contest = "未命名赛事"
	}
	if end.Before(start) {
		start, end = end, start
	}

	// ---- 1. Pull the order detail once; everything monthly derives from it ----
	orders, err := s.pullOrders(start, end)
	if err != nil {
		return nil, err
	}

	// ---- 2. SQL aggregates (path B) — identical calls to evidence sheet 一 ----
	totalUsers, err := s.userRepo.CountAll()
	if err != nil {
		return nil, err
	}
	totalPoints, err := s.recoveryRepo.CountAll()
	if err != nil {
		return nil, err
	}
	sqlOrders, err := s.recyclingRepo.CountByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	sqlVerified, err := s.recyclingRepo.VerifiedCountByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	sqlWeight, sqlCarbon, err := s.recyclingRepo.VerifiedWeightCarbonByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	contributors, err := s.recyclingRepo.DistinctContributorsByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	cumWeight, cumCarbon, err := s.recyclingRepo.SumVerified()
	if err != nil {
		return nil, err
	}
	pointsIssued, err := s.pointsRepo.SumEarnByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	certs, err := s.certRepo.CountByDateRange(start, end)
	if err != nil {
		return nil, err
	}
	newUsers, err := s.userRepo.RegistrationTimestamps(start, end)
	if err != nil {
		return nil, err
	}

	// ---- 3. Monthly buckets (path A) ----
	monthly := buildMonthly(start, end, orders, newUsers)

	// ---- 4. Regional reach (optional collaborator) ----
	var matrix *CoverageMatrix
	if s.coverage != nil {
		matrix, err = s.coverage.BuildMatrix(start, end)
		if err != nil {
			return nil, err
		}
	}

	// ---- 5. Metrics with provenance ----
	metrics := []MetricItem{
		metric("total_users", "平台累计注册用户数", float64(totalUsers), "人",
			"users 表全表计数", "COUNT(users)", "举证数据包 第一页"),
		metric("recovery_points", "累计建成回收点数", float64(totalPoints), "个",
			"recovery_points 表全表计数", "COUNT(recovery_points)", "举证数据包 第一页 / 第六页"),
		metric("window_orders", "周期内回收订单数", float64(sqlOrders), "单",
			"recycling_orders.created_at 落在统计周期内", "COUNT(orders WHERE created_at∈[start,end])", "举证数据包 第一页 / 第二页明细"),
		metric("window_verified", "周期内已核证订单数", float64(sqlVerified), "单",
			"recycling_orders.status='VERIFIED'", "COUNT(orders WHERE status='VERIFIED')", "举证数据包 第一页 / 第二页明细"),
		metric("window_weight", "周期内核证回收塑料量", round2(sqlWeight), "kg",
			"recycling_orders.weight_kg，仅计已核证订单", "SUM(weight_kg WHERE status='VERIFIED')", "举证数据包 第一页 / 第六页合计"),
		metric("window_carbon", "周期内核证减碳量", round2(sqlCarbon), "kgCO2e",
			"recycling_orders.carbon_reduction_kg，仅计已核证订单", "SUM(carbon_reduction_kg WHERE status='VERIFIED')", "举证数据包 第一页 / 第三页"),
		metric("window_contributors", "周期内参与回收用户数(去重)", float64(contributors), "人",
			"recycling_orders.user_id 去重", "COUNT(DISTINCT user_id)", "举证数据包 第一页"),
		metric("window_new_users", "周期内新增注册用户数", float64(len(newUsers)), "人",
			"users.created_at 落在统计周期内", "COUNT(users WHERE created_at∈[start,end])", "本页月度趋势表逐月合计"),
		metric("cumulative_weight", "平台累计核证回收塑料量", round2(cumWeight), "kg",
			"recycling_orders 全量已核证", "SUM(weight_kg WHERE status='VERIFIED')", "举证数据包 第一页"),
		metric("cumulative_carbon", "平台累计核证减碳量", round2(cumCarbon), "kgCO2e",
			"recycling_orders 全量已核证", "SUM(carbon_reduction_kg WHERE status='VERIFIED')", "举证数据包 第一页"),
		metric("points_issued", "周期内发放绿色激励积分", float64(pointsIssued), "分",
			"points_transactions 中 earn 类流水", "SUM(amount WHERE type='EARN')", "举证数据包 第一页"),
		metric("cert_records", "周期内链上存证数量", float64(certs), "条",
			"cert_records.issued_at 落在统计周期内", "COUNT(cert_records)", "举证数据包 第四页"),
	}
	if matrix != nil {
		metrics = append(metrics,
			metric("province_count", "回收点覆盖省级行政区数", float64(matrix.Summary.ProvinceCount), "个",
				"recovery_points 结构化省份字段（缺失时按地址解析兜底）", "COUNT(DISTINCT province)", "举证数据包 第六页"),
			metric("city_count", "回收点覆盖地级市数", float64(matrix.Summary.CityCount), "个",
				"recovery_points 结构化城市字段（缺失时按地址解析兜底）", "COUNT(DISTINCT city)", "举证数据包 第六页"),
			metric("campus_points", "校园场景回收点数", float64(matrix.Summary.CampusPoints), "个",
				"回收点名称/地址命中校园关键词", "COUNT(points WHERE scene='校园')", "举证数据包 第六页"),
			metric("community_points", "社区场景回收点数", float64(matrix.Summary.CommunityPoints), "个",
				"回收点名称/地址命中社区关键词", "COUNT(points WHERE scene='社区')", "举证数据包 第六页"),
			metric("sinking_points", "下沉县域及以下回收点数", float64(matrix.Summary.SinkingPoints), "个",
				"城乡层级判定为县域或乡镇的点位", "COUNT(points WHERE level∈{县域,乡镇})", "举证数据包 第六页"),
			metric("sinking_rate", "下沉点位占比", round2(matrix.Summary.SinkingRate*100), "%",
				"下沉点位数 ÷ 已识别点位数", "sinking_points / resolved_points × 100", "举证数据包 第六页"),
		)
	}

	// ---- 6. Integrity health check ----
	integrity := s.checkIntegrity(orders, monthly, sqlOrders, sqlVerified, sqlWeight, sqlCarbon, len(newUsers))

	sheet := &ApplicationSheet{
		Contest:     contest,
		Start:       start.Format("2006-01-02"),
		End:         end.Format("2006-01-02"),
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
		Metrics:     metrics,
		Monthly:     monthly,
		Integrity:   integrity,
		Notes:       applicationNotes(),
	}
	sheet.Narrative = buildNarrative(sheet, matrix)
	return sheet, nil
}

// pullOrders pages through the whole window. Same rationale as the evidence
// package: a silent cap would understate the very figures being certified.
func (s *ApplicationService) pullOrders(start, end time.Time) ([]model.RecyclingOrder, error) {
	orders := make([]model.RecyclingOrder, 0, orderPullPageSize)
	for page := 1; ; page++ {
		batch, _, err := s.recyclingRepo.ListByDateRange(start, end, page, orderPullPageSize)
		if err != nil {
			return nil, err
		}
		orders = append(orders, batch...)
		if len(batch) < orderPullPageSize {
			return orders, nil
		}
	}
}

// buildMonthly buckets orders and registrations into calendar months.
//
// Every month between start and end is emitted, including empty ones. Skipping
// a dead month would silently compress the x-axis and make a stop-start pilot
// look like smooth continuous growth — the exact cosmetic distortion this
// feature exists to prevent.
func buildMonthly(start, end time.Time, orders []model.RecyclingOrder, registrations []time.Time) []MonthPoint {
	loc := start.Location()
	keys := monthKeys(start, end)
	idx := make(map[string]int, len(keys))
	points := make([]MonthPoint, 0, len(keys))
	for i, k := range keys {
		idx[k] = i
		points = append(points, MonthPoint{Month: k})
	}

	for _, o := range orders {
		i, ok := idx[o.CreatedAt.In(loc).Format("2006-01")]
		if !ok {
			continue
		}
		points[i].Orders++
		if o.Status == "VERIFIED" {
			points[i].Verified++
			points[i].WeightKg += o.WeightKg
			points[i].CarbonKg += o.CarbonReductionKg
		}
	}
	for _, t := range registrations {
		if i, ok := idx[t.In(loc).Format("2006-01")]; ok {
			points[i].NewUsers++
		}
	}
	for i := range points {
		points[i].WeightKg = round2(points[i].WeightKg)
		points[i].CarbonKg = round2(points[i].CarbonKg)
	}
	return points
}

// monthKeys lists every "2006-01" key from start's month to end's month.
//
// 枚举逻辑本身在 period.MonthsBetween：这份报表和后台看板的北极星序列
// 用的是同一套「哪些月份必须出现」的规则，两处各写一遍迟早会差一天。
func monthKeys(start, end time.Time) []string {
	windows := period.MonthsBetween(start, end)
	keys := make([]string, 0, len(windows))
	for _, w := range windows {
		keys = append(keys, w.Label)
	}
	return keys
}

// checkIntegrity runs the statistical smell tests plus the cross-foot audit.
func (s *ApplicationService) checkIntegrity(
	orders []model.RecyclingOrder,
	monthly []MonthPoint,
	sqlOrders, sqlVerified int64,
	sqlWeight, sqlCarbon float64,
	sqlNewUsers int,
) IntegrityReport {
	weights := make([]float64, 0, len(orders))
	for _, o := range orders {
		if o.Status == "VERIFIED" && o.WeightKg > 0 {
			weights = append(weights, o.WeightKg)
		}
	}
	verifiedSeries := make([]float64, 0, len(monthly))
	for _, m := range monthly {
		verifiedSeries = append(verifiedSeries, float64(m.Verified))
	}

	benfordFinding, dist := dataintegrity.CheckBenford(weights)
	findings := []dataintegrity.Finding{
		s.crossFoot(monthly, sqlOrders, sqlVerified, sqlWeight, sqlCarbon, sqlNewUsers),
		dataintegrity.CheckRoundNumbers(weights),
		dataintegrity.CheckArithmetic(verifiedSeries),
		dataintegrity.CheckGeometric(verifiedSeries),
		benfordFinding,
	}

	return IntegrityReport{
		Overall:  string(dataintegrity.Overall(findings)),
		Findings: findings,
		Benford:  dist,
		Disclaimer: "本体检不修改任何数据，也不判定真伪。它回答的唯一问题是：" +
			"评委扫一眼这组数字，会不会本能地起疑。样本量不足时一律标注「无法判定」，" +
			"绝不给出看似专业却不可靠的结论。WARN 项不代表数据有问题，" +
			"而是提示团队准备好业务侧解释与原始凭证。",
	}
}

// crossFoot re-adds the monthly table and compares it against the SQL
// aggregates. Any divergence means the two export paths have drifted apart —
// a defect the team must know about *before* a judge finds it.
func (s *ApplicationService) crossFoot(
	monthly []MonthPoint,
	sqlOrders, sqlVerified int64,
	sqlWeight, sqlCarbon float64,
	sqlNewUsers int,
) dataintegrity.Finding {
	f := dataintegrity.Finding{
		ID:            "cross_foot",
		Name:          "跨页勾稽校验（申报书数据页 vs 举证数据包）",
		StatisticName: "不一致项数量",
		Reference:     "审计勾稽（cross-footing）：同一指标经两条独立路径计算必须相等",
		SampleSize:    len(monthly),
	}

	var sumOrders, sumVerified, sumNewUsers int64
	var sumWeight, sumCarbon float64
	for _, m := range monthly {
		sumOrders += m.Orders
		sumVerified += m.Verified
		sumNewUsers += m.NewUsers
		sumWeight += m.WeightKg
		sumCarbon += m.CarbonKg
	}

	var mismatches []string
	if sumOrders != sqlOrders {
		mismatches = append(mismatches, fmt.Sprintf("订单数：明细合计 %d ≠ 聚合 %d", sumOrders, sqlOrders))
	}
	if sumVerified != sqlVerified {
		mismatches = append(mismatches, fmt.Sprintf("核证订单数：明细合计 %d ≠ 聚合 %d", sumVerified, sqlVerified))
	}
	if sumNewUsers != int64(sqlNewUsers) {
		mismatches = append(mismatches, fmt.Sprintf("新增用户数：逐月合计 %d ≠ 名单长度 %d", sumNewUsers, sqlNewUsers))
	}
	if math.Abs(sumWeight-sqlWeight) > crossFootTolerance {
		mismatches = append(mismatches, fmt.Sprintf("回收重量：明细合计 %.2f ≠ 聚合 %.2f kg", sumWeight, sqlWeight))
	}
	if math.Abs(sumCarbon-sqlCarbon) > crossFootTolerance {
		mismatches = append(mismatches, fmt.Sprintf("减碳量：明细合计 %.2f ≠ 聚合 %.2f kg", sumCarbon, sqlCarbon))
	}

	f.Statistic = float64(len(mismatches))
	if len(mismatches) == 0 {
		f.Level = dataintegrity.LevelOK
		f.Summary = "申报书数据页的 5 项核心指标与举证数据包完全勾稽一致。"
		f.Detail = "订单数、核证订单数、新增用户数、回收重量、减碳量分别经" +
			"「明细逐月累加」与「数据库聚合」两条独立路径计算，结果一致。" +
			"可放心将两份材料同时提交，评委交叉核对不会出现矛盾。"
		return f
	}

	f.Level = dataintegrity.LevelWarn
	f.Summary = fmt.Sprintf("发现 %d 项跨页数字不一致，禁止在核对前提交。", len(mismatches))
	f.Detail = "不一致明细：" + strings.Join(mismatches, "；") +
		"。评委会同时翻阅申报书与佐证材料包，页与页之间对不上是被判数据造假的头号原因。" +
		"常见成因：统计周期端点开闭区间不一致、时区差异导致跨月订单归属不同、" +
		"或某一侧遗漏了状态过滤。请先修复再导出。"
	return f
}

// buildNarrative drafts the 项目简介 data paragraph. It deliberately stops at
// the facts: vision, model and social value are the team's to write, and an
// auto-generated "我们致力于改变世界" reads exactly as hollow as it is.
func buildNarrative(sheet *ApplicationSheet, matrix *CoverageMatrix) string {
	get := func(key string) float64 {
		for _, m := range sheet.Metrics {
			if m.Key == key {
				return m.Value
			}
		}
		return 0
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf(
		"塑链是一个面向校园与社区的塑料循环经济数字化平台，通过「AI 材质识别 + 回收核证 + 碳普惠激励 + 链上存证」闭环，"+
			"把分散的塑料废弃物转化为可计量、可追溯、可交易的再生资源。"+
			"截至 %s，平台累计注册用户 %.0f 人，建成回收点 %.0f 个",
		sheet.End, get("total_users"), get("recovery_points")))

	if matrix != nil {
		b.WriteString(fmt.Sprintf("，覆盖 %d 个省级行政区、%d 个地级市，其中校园场景 %d 个、社区场景 %d 个、下沉至县域及乡镇 %d 个",
			matrix.Summary.ProvinceCount, matrix.Summary.CityCount,
			matrix.Summary.CampusPoints, matrix.Summary.CommunityPoints, matrix.Summary.SinkingPoints))
	}

	b.WriteString(fmt.Sprintf(
		"。统计周期（%s 至 %s）内完成回收订单 %.0f 单，其中经核证 %.0f 单，"+
			"核证回收塑料 %.2f 公斤，减碳 %.2f 千克二氧化碳当量，参与回收用户 %.0f 人，"+
			"发放绿色激励积分 %.0f 分，生成链上存证 %.0f 条。"+
			"平台累计核证回收塑料 %.2f 公斤、减碳 %.2f 千克二氧化碳当量。",
		sheet.Start, sheet.End,
		get("window_orders"), get("window_verified"),
		get("window_weight"), get("window_carbon"),
		get("window_contributors"), get("points_issued"), get("cert_records"),
		get("cumulative_weight"), get("cumulative_carbon")))

	b.WriteString("\n\n【说明】以上为系统按真实业务数据自动生成的事实性描述草稿，" +
		"每一个数字均可在《赛事举证数据包》中逐条回溯核对。" +
		"请团队在此基础上补充商业模式、技术壁垒、社会价值与愿景等主观陈述，" +
		"切勿直接提交本草稿。")
	return b.String()
}

func applicationNotes() []string {
	return []string{
		"统计口径：所有重量与减碳量仅统计状态为「已核证(VERIFIED)」的订单，待核验与被驳回订单一律不计入，与举证数据包完全一致。",
		"减碳量口径：由回收重量乘以材质对应的碳减排因子得出，因子版本与出处见举证数据包《方法学说明.md》。",
		"月度趋势表包含统计周期内的每一个自然月，无业务的月份如实显示为 0，不做隐藏或平滑。",
		"区域覆盖指标以回收点的结构化行政区划字段为唯一真源；历史点位若仅有自由文本地址，则以地址解析兜底，解析失败者如实计为「未识别」并公示识别率。",
		"数据可信度体检仅作自查提示，不修改任何数据，也不构成对数据真伪的判定。",
		"本页所有数字生成自同一次数据库查询快照，导出时间见页首；跨日重新导出可能因业务持续发生而变化，提交前请确保申报书与佐证材料包为同一次导出。",
	}
}

func metric(key, label string, value float64, unit, source, formula, crossRef string) MetricItem {
	display := formatMetric(value, unit)
	return MetricItem{
		Key: key, Label: label, Value: value, Display: display,
		Unit: unit, Source: source, Formula: formula, CrossRef: crossRef,
	}
}

// formatMetric renders counts as integers and measurements with two decimals,
// so the form never shows "1240.00 人".
func formatMetric(v float64, unit string) string {
	switch unit {
	case "kg", "kgCO2e", "%":
		return fmt.Sprintf("%.2f %s", v, unit)
	default:
		return fmt.Sprintf("%.0f %s", v, unit)
	}
}
