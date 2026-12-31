package service

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"gorm.io/gorm"
)

// newReconSvc builds the S7 gate over the same awkward fleet the S2 tests use.
// That fleet is deliberately *clean* — every order points at a real station —
// so any test that wants a residual has to plant one explicitly.
func newReconSvc(t *testing.T) (*ReconciliationService, *gorm.DB, time.Time, time.Time) {
	t.Helper()
	db := newEvidenceTestDB(t)
	start := time.Now().AddDate(0, 0, -30)
	end := time.Now()
	seedCoverageData(t, db, start.Add(24*time.Hour), start.AddDate(0, 0, -10))

	pointRepo := repository.NewRecoveryPointRepository(db)
	svc := NewReconciliationService(
		NewCoverageService(pointRepo),
		repository.NewRecyclingOrderRepository(db),
		pointRepo,
	)
	return svc, db, start, end
}

// plantUnattributed adds orders that no station can claim.
// pointID 0 = 用户没选点位；pointID 999 = 悬空引用。
func plantUnattributed(t *testing.T, db *gorm.DB, at time.Time, pointID uint64, weight, carbon float64, status string) {
	t.Helper()
	o := model.RecyclingOrder{
		UserId: 7, RecoveryPointID: pointID, MaterialType: "PET",
		WeightKg: weight, CarbonReductionKg: carbon, Status: status, CreatedAt: at,
	}
	if err := db.Create(&o).Error; err != nil {
		t.Fatalf("plant unattributed order: %v", err)
	}
}

func tieByMetric(t *testing.T, st *TieStatement, metric string) TieOut {
	t.Helper()
	for _, row := range st.TieOuts {
		if row.Metric == metric {
			return row
		}
	}
	t.Fatalf("tie-out %q not found; got %d rows", metric, len(st.TieOuts))
	return TieOut{}
}

func hasFinding(st *TieStatement, code string) bool {
	for _, f := range st.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// —— 1. 缺陷见证 ——————————————————————————————————————————————————
//
// 这条测试的作用不是校验 S7，而是把 S7 存在的理由钉在代码里：覆盖矩阵按点位
// 分组，天然看不见无归属订单，而平台累计照单全收。两侧默默差一截，页面上没有
// 任何提示。将来若有人"优化"掉对账层，这条测试会立刻说明代价是什么。
func TestPointGroupedMatrixCannotSeeUnattributedOrders(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	inWindow := start.Add(24 * time.Hour)
	plantUnattributed(t, db, inWindow, 0, 12.5, 6.25, "VERIFIED")

	matrix, err := svc.coverage.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	platformWeight, _, err := svc.recyclingRepo.VerifiedWeightCarbonByDateRange(start, end)
	if err != nil {
		t.Fatalf("VerifiedWeightCarbonByDateRange: %v", err)
	}

	gap := round2(platformWeight) - matrix.Summary.TotalWeightKg
	if math.Abs(gap-12.5) > 1e-9 {
		t.Fatalf("expected the matrix to be short by exactly the unattributed 12.5kg, got gap=%g "+
			"(matrix=%g platform=%g)", gap, matrix.Summary.TotalWeightKg, round2(platformWeight))
	}
	// 而矩阵自身完全自洽——这正是它难以察觉的原因。
	var provinceSum int
	for _, p := range matrix.Provinces {
		provinceSum += p.Points
	}
	if provinceSum != matrix.Summary.TotalPoints {
		t.Fatalf("matrix should still be internally consistent, got %d vs %d",
			provinceSum, matrix.Summary.TotalPoints)
	}
}

// —— 2. 干净平台必须直接相符，不能靠调节项凑 ——————————————————————
func TestCleanPlatformTiesOutWithoutAnyReconcilingItem(t *testing.T) {
	svc, _, start, end := newReconSvc(t)
	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	for _, row := range st.TieOuts {
		if row.Status != TieTied {
			t.Errorf("%s: want %s on a clean platform, got %s (residual=%g items=%d)",
				row.Metric, TieTied, row.Status, row.Residual, len(row.Items))
		}
		if len(row.Items) != 0 {
			t.Errorf("%s: a clean platform needs no reconciling item, got %d", row.Metric, len(row.Items))
		}
	}
	if st.Blocking {
		t.Errorf("clean platform must not block, verdict=%q", st.Verdict)
	}
	if !hasFinding(st, "RC-I01") {
		t.Errorf("clean platform should report RC-I01, got %+v", st.Findings)
	}
	if len(st.RepairList) != 0 {
		t.Errorf("clean platform should need no repair list, got %v", st.RepairList)
	}
}

// —— 3. 差额必须被具名解释，而且刚好轧平 ————————————————————————
func TestUnattributedOrdersBecomeNamedReconcilingItems(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	inWindow := start.Add(24 * time.Hour)
	plantUnattributed(t, db, inWindow, 0, 12.5, 6.25, "VERIFIED")

	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	weight := tieByMetric(t, st, "核证回收量")
	if weight.Status != TieReconciled {
		t.Fatalf("want %s, got %s (residual=%g)", TieReconciled, weight.Status, weight.Residual)
	}
	if len(weight.Items) != 1 {
		t.Fatalf("want exactly 1 named item, got %d: %+v", len(weight.Items), weight.Items)
	}
	if weight.Items[0].Value != 12.5 {
		t.Errorf("named item should carry the whole gap, got %g", weight.Items[0].Value)
	}
	if math.Abs(weight.Residual) > weight.Slack {
		t.Errorf("residual %g should be inside slack %g once the item is named",
			weight.Residual, weight.Slack)
	}
	if weight.Items[0].Fix == "" {
		t.Error("a reconciling item without a Fix is an admission the gap is permanent")
	}
	// 「调节后相符」不等于「相符」：结论必须带附加条件，不能报成一切正常。
	if st.Blocking {
		t.Errorf("a fully explained gap should not block, verdict=%q", st.Verdict)
	}
	if !strings.Contains(st.Verdict, "调节项") {
		t.Errorf("verdict must warn that the item has to be shown alongside the subtotal, got %q", st.Verdict)
	}
	if !hasFinding(st, "RC-W01") {
		t.Errorf("want RC-W01, got %+v", st.Findings)
	}
}

// —— 4. 两种成因不能合并：修法完全不同 ————————————————————————
func TestUnsetAndDanglingStayApartBecauseTheirFixesDiffer(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	inWindow := start.Add(24 * time.Hour)
	plantUnattributed(t, db, inWindow, 0, 3, 1.5, "VERIFIED")
	plantUnattributed(t, db, inWindow, 999, 4, 2, "VERIFIED")

	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	weight := tieByMetric(t, st, "核证回收量")
	if len(weight.Items) != 2 {
		t.Fatalf("the two causes must stay separate, got %d items: %+v", len(weight.Items), weight.Items)
	}
	fixes := map[string]bool{}
	for _, it := range weight.Items {
		fixes[it.Fix] = true
	}
	if len(fixes) != 2 {
		t.Error("merging the two causes would hand the operator one fix for two different problems")
	}
	if !hasFinding(st, "RC-W01") || !hasFinding(st, "RC-W02") {
		t.Errorf("want both RC-W01 and RC-W02, got %+v", st.Findings)
	}
	// 悬空引用是举证空洞，Fix 必须指向数据完整性而非产品流程。
	for _, f := range st.Findings {
		if f.Code == "RC-W02" && !strings.Contains(f.Fix, "外键") {
			t.Errorf("RC-W02 fix should point at referential integrity, got %q", f.Fix)
		}
	}
}

// —— 5. 无法归因的残差 = plug = 阻断 ————————————————————————————
//
// 直接测判定内核：会计上为轧平硬填的无解释差额叫 plug，plug 本身就是造假信号。
func TestUnexplainedResidualIsABlockerNotAPlug(t *testing.T) {
	row := buildTieOut(tieSpec{
		metric: "核证回收量", unit: "kg", scope: ScopeCrossSheet,
		leftLabel: "左", rightLabel: "右",
		left: 380, right: 420, // 差 40kg，且没有任何调节项能解释
	})
	if row.Status != TieBroken {
		t.Fatalf("want %s, got %s", TieBroken, row.Status)
	}
	if row.Residual != 40 {
		t.Errorf("residual should be reported in full, got %g", row.Residual)
	}
	findings := tieFindings([]TieOut{row}, nil)
	if len(findings) != 1 || findings[0].Code != "RC-B01" {
		t.Fatalf("want a single RC-B01, got %+v", findings)
	}
	if findings[0].Level != TieLevelBlocker {
		t.Errorf("an unexplained difference must block, got level %q", findings[0].Level)
	}
	verdict, blocking := tieVerdict(findings)
	if !blocking {
		t.Errorf("verdict %q should be blocking", verdict)
	}
}

// —— 6. 容差只吸收表示误差，不吸收业务差异 ————————————————————————
func TestToleranceAbsorbsRoundingButNotTheSmallestRealOrder(t *testing.T) {
	rounding := buildTieOut(tieSpec{
		metric: "核证回收量", unit: "kg", scope: ScopeCrossSheet,
		leftLabel: "左", rightLabel: "右", left: 100.00, right: 100.009,
	})
	if rounding.Status != TieTied {
		t.Errorf("a sub-half-cent gap is representation noise, got %s (slack=%g)",
			rounding.Status, rounding.Slack)
	}
	// 最小可能的真实业务量（1 分钱 / 0.01kg 量级）必须捅破容差，否则容差就成了
	// 藏东西的地方。
	business := buildTieOut(tieSpec{
		metric: "核证回收量", unit: "kg", scope: ScopeCrossSheet,
		leftLabel: "左", rightLabel: "右", left: 100.00, right: 100.02,
	})
	if business.Status != TieBroken {
		t.Errorf("a real 0.02kg difference must not be absorbed, got %s (slack=%g)",
			business.Status, business.Slack)
	}
}

// —— 7. 容差随项数增长，而不是写死常数 ——————————————————————————
func TestSlackScalesWithTermCountRatherThanBeingAMagicConstant(t *testing.T) {
	if slackFor(2) >= slackFor(5) {
		t.Fatalf("slack must grow with the number of rounded terms: %g vs %g",
			slackFor(2), slackFor(5))
	}
	if slackFor(0) != slackFor(1) {
		t.Errorf("degenerate term counts must clamp to one term, got %g vs %g",
			slackFor(0), slackFor(1))
	}
	// 每项半分钱，不多给。
	if got, want := slackFor(2), 0.01; math.Abs(got-want) > 1e-6 {
		t.Errorf("slackFor(2) = %g, want ~%g (half a cent per term)", got, want)
	}
}

// —— 8. 整数口径零容差 ————————————————————————————————————————
func TestIntegerMetricsGetNoToleranceAtAll(t *testing.T) {
	off := buildTieOut(tieSpec{
		metric: "核证订单数", unit: "单", scope: ScopeCrossSheet, exact: true,
		leftLabel: "左", rightLabel: "右", left: 100, right: 101,
	})
	if off.Status != TieBroken {
		t.Errorf("one missing order is one missing order, got %s (slack=%g)", off.Status, off.Slack)
	}
	if off.Slack != 0 {
		t.Errorf("integer metrics must carry zero slack, got %g", off.Slack)
	}
}

// —— 9. 零值调节项不能伪造出一次"调节" ————————————————————————
func TestZeroValuedItemsDoNotFakeAReconciliation(t *testing.T) {
	row := buildTieOut(tieSpec{
		metric: "核证减碳量", unit: "kgCO2e", scope: ScopeCrossSheet,
		leftLabel: "左", rightLabel: "右", left: 50, right: 50,
		items: []TieItem{{Name: "无归属订单 · 未指定回收点", Value: 0}},
	})
	if row.Status != TieTied {
		t.Errorf("an item worth nothing is not an item; want %s, got %s", TieTied, row.Status)
	}
	if len(row.Items) != 0 {
		t.Errorf("zero-valued items should be dropped, got %+v", row.Items)
	}
}

// —— 10. 残差保留符号：多了和少了成因完全不同 ————————————————————
func TestResidualKeepsItsSignBecauseTheCausesDiffer(t *testing.T) {
	short := buildTieOut(tieSpec{metric: "m", scope: ScopeCrossSheet, exact: true, left: 90, right: 100})
	over := buildTieOut(tieSpec{metric: "m", scope: ScopeCrossSheet, exact: true, left: 110, right: 100})
	if short.Residual <= 0 {
		t.Errorf("left short of right must read positive, got %g", short.Residual)
	}
	if over.Residual >= 0 {
		t.Errorf("left over right must read negative, got %g", over.Residual)
	}
}

// —— 11. 页内不一致是 bug，必须与跨页差异区分开 ————————————————————
func TestInternalInconsistencyIsADistinctBlockerBecauseItIsACodeBug(t *testing.T) {
	row := buildTieOut(tieSpec{
		metric: "省级分项点位数", unit: "个", scope: ScopeInternal, exact: true,
		leftLabel: "各省行合计", rightLabel: "本页点位总数", left: 4, right: 5,
	})
	findings := tieFindings([]TieOut{row}, nil)
	if len(findings) != 1 || findings[0].Code != "RC-B02" {
		t.Fatalf("internal drift must surface as RC-B02, got %+v", findings)
	}
	if !strings.Contains(findings[0].Fix, "缺陷") {
		t.Errorf("RC-B02 fix must send the reader to the code, not to the data: %q", findings[0].Fix)
	}
}

// —— 12. 一条阻断不能被九条相符平均掉 ————————————————————————
func TestOneBlockerSurvivesAmongManyPassingRows(t *testing.T) {
	rows := []TieOut{}
	for i := 0; i < 9; i++ {
		rows = append(rows, buildTieOut(tieSpec{metric: "ok", scope: ScopeCrossSheet, exact: true, left: 1, right: 1}))
	}
	rows = append(rows, buildTieOut(tieSpec{metric: "bad", scope: ScopeCrossSheet, exact: true, left: 1, right: 2}))

	findings := tieFindings(rows, nil)
	verdict, blocking := tieVerdict(findings)
	if !blocking {
		t.Fatalf("nine greens must not dilute one red, verdict=%q", verdict)
	}
	// 阻断项必须排在最前，读的人第一眼看到的就是它。
	if findings[0].Level != TieLevelBlocker {
		t.Errorf("blockers must sort first, got %+v", findings)
	}
}

// —— 13. 不出综合评分 / 总体误差率 ————————————————————————————
//
// 把量纲不同的几项误差揉成一个百分比，唯一的用途就是让难看的那项被平均掉。
func TestStatementExposesNoAggregateScore(t *testing.T) {
	ty := reflect.TypeOf(TieStatement{})
	for i := 0; i < ty.NumField(); i++ {
		name := ty.Field(i).Name
		if word, hit := looksLikeAggregate(name); hit {
			t.Errorf("TieStatement.%s looks like a synthesised aggregate (word %q); "+
				"a single number cannot represent nine differently-dimensioned tie-outs",
				name, word)
		}
	}
}

// aggregateWords 是"合成总指标"的词表，按**整词**匹配（先切驼峰再比），
// 绝不做子串扫描。
//
// 这是本项目第三次踩同一个坑：S3 的禁词断言误伤正常词、S5 的"举证包第一页"
// 被当成"第一"自夸、这里的 GeneratedAt 里藏着一个 rate。子串扫描对标识符和
// 自然语言都是结构性错误——正确的修法从来不是把黑名单再加长，而是先切词再
// 整词比对。
var aggregateWords = map[string]bool{
	"score": true, "total": true, "sum": true, "overall": true,
	"rate": true, "accuracy": true, "deviation": true, "grade": true,
}

// splitCamel 把 "GeneratedAt" 切成 ["generated","at"]，
// "RepairListCap" 切成 ["repair","list","cap"]，连续大写保持成一个词（"ID"）。
func splitCamel(s string) []string {
	runes := []rune(s)
	if len(runes) == 0 {
		return nil
	}
	isUpper := func(i int) bool { return i >= 0 && i < len(runes) && runes[i] >= 'A' && runes[i] <= 'Z' }
	isLower := func(i int) bool { return i >= 0 && i < len(runes) && runes[i] >= 'a' && runes[i] <= 'z' }

	var words []string
	start := 0
	for i := 1; i < len(runes); i++ {
		// 新词起点：小写后接大写（GeneratedAt），或大写串末尾接小写（IDCount）。
		if isUpper(i) && (isLower(i-1) || (isUpper(i-1) && isLower(i+1))) {
			words = append(words, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	return append(words, strings.ToLower(string(runes[start:])))
}

func looksLikeAggregate(field string) (string, bool) {
	for _, w := range splitCamel(field) {
		if aggregateWords[w] {
			return w, true
		}
	}
	return "", false
}

// —— 13b. 护栏的护栏 ——————————————————————————————————————
//
// 没有这条，将来有人把 splitCamel 改错、或往词表里写个打字错误，上面那条断言
// 就会静默失效——一条永远为真的断言比没有断言更危险，因为它还在制造
// "已经守住了"的错觉。
func TestAggregateDetectorSplitsWordsInsteadOfScanningSubstrings(t *testing.T) {
	mustFlag := []string{"TotalScore", "OverallRate", "Accuracy", "SumOfDiffs", "DeviationPct", "TieGrade"}
	for _, f := range mustFlag {
		if _, hit := looksLikeAggregate(f); !hit {
			t.Errorf("%s is a synthesised aggregate and must be caught", f)
		}
	}
	// 下面这些名字都嵌着禁词的**子串**，但没有一个是合成指标，必须全部放行。
	mustPass := []string{
		"GeneratedAt",  // Gene-rate-dAt
		"Ratification", // rate 的另一种嵌法
		"Summary",      // sum 的子串，但 summary 不是评分
		"Totality",     // total 的派生，不是合计字段
		"RepairListCap", "RepairListMore", "TieOuts", "Findings",
		"Verdict", "Blocking", "Limits", "Start", "End",
	}
	for _, f := range mustPass {
		if w, hit := looksLikeAggregate(f); hit {
			t.Errorf("%s was flagged on word %q — the detector is scanning substrings again", f, w)
		}
	}
}

// —— 14. 修复清单要能落到具体单号 ————————————————————————————
func TestRepairListNamesTheActualOrdersNotJustATotal(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	inWindow := start.Add(24 * time.Hour)
	plantUnattributed(t, db, inWindow, 0, 1, 0.5, "VERIFIED")
	plantUnattributed(t, db, inWindow, 999, 2, 1, "PENDING_VERIFY")

	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	if len(st.RepairList) != 2 {
		t.Fatalf("want 2 repairable orders, got %v", st.RepairList)
	}
	if st.RepairListMore {
		t.Error("two orders is well under the cap; nothing should be flagged as truncated")
	}
}

// —— 15. 命中上限要如实说，不能静默截断 ————————————————————————
func TestRepairListCapIsDisclosedRatherThanSilentlyTruncated(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	inWindow := start.Add(24 * time.Hour)
	for i := 0; i < repairListCap+5; i++ {
		plantUnattributed(t, db, inWindow, 0, 0.1, 0.05, "VERIFIED")
	}
	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	if len(st.RepairList) != repairListCap {
		t.Errorf("repair list should stop at the cap, got %d", len(st.RepairList))
	}
	if !st.RepairListMore {
		t.Error("hitting the cap must be disclosed, otherwise the reader thinks that is all of them")
	}
	if st.RepairListCap != repairListCap {
		t.Errorf("the cap itself must be published, got %d", st.RepairListCap)
	}
}

// —— 16. 只报告，不修数 ————————————————————————————————————
func TestReconcilerNeverEditsTheNumbersItChecks(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	plantUnattributed(t, db, start.Add(24*time.Hour), 0, 9, 4.5, "VERIFIED")

	before, err := svc.coverage.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	if _, err := svc.BuildStatement(start, end); err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	after, err := svc.coverage.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	if before.Summary != after.Summary {
		t.Errorf("reconciling must not move the published figures:\nbefore=%+v\nafter =%+v",
			before.Summary, after.Summary)
	}
}

// TestReconciliationStatement_RepoErrorPropagates pins the coverage-matrix
// failure contract: with a closed SQL handle BuildMatrix fails and BuildStatement
// must return the wrapped error and a nil statement, not an empty tie statement.
func TestReconciliationStatement_RepoErrorPropagates(t *testing.T) {
	db := newEvidenceTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	pointRepo := repository.NewRecoveryPointRepository(db)
	svc := NewReconciliationService(
		NewCoverageService(pointRepo),
		repository.NewRecyclingOrderRepository(db),
		pointRepo,
	)
	stmt, err := svc.BuildStatement(time.Now().AddDate(0, 0, -30), time.Now())
	if err == nil {
		t.Fatal("expected coverage matrix error to propagate, got nil err")
	}
	if stmt != nil {
		t.Fatalf("expected nil statement on failure, got %+v", stmt)
	}
}

// —— 17. 控制总额只取整一次，而不是逐行取整后相加 ————————————————
//
// 逐行取整再相加，误差随行数线性累积；对账时就只能靠放宽容差掩盖，等于把表示
// 误差和业务差异混成一锅。这条测试用三笔"各自会被取整抹成 0"的小额订单证明
// 两种算法确实不等价。
func TestControlTotalRoundsOnceInsteadOfPerRow(t *testing.T) {
	db := newEvidenceTestDB(t)
	start := time.Now().AddDate(0, 0, -30)
	end := time.Now()
	at := start.Add(24 * time.Hour)

	points := []model.RecoveryPoint{
		{Name: "甲", Address: "浙江省杭州市西湖区", Lat: 30, Lng: 120, ManagerUserID: 1, Status: "ACTIVE"},
		{Name: "乙", Address: "浙江省杭州市余杭区", Lat: 30, Lng: 120, ManagerUserID: 1, Status: "ACTIVE"},
		{Name: "丙", Address: "浙江省杭州市滨江区", Lat: 30, Lng: 120, ManagerUserID: 1, Status: "ACTIVE"},
	}
	if err := db.Create(&points).Error; err != nil {
		t.Fatalf("seed points: %v", err)
	}
	for i := uint64(1); i <= 3; i++ {
		o := model.RecyclingOrder{
			UserId: 1, RecoveryPointID: i, MaterialType: "PET",
			WeightKg: 0.004, CarbonReductionKg: 0.004, Status: "VERIFIED", CreatedAt: at,
		}
		if err := db.Create(&o).Error; err != nil {
			t.Fatalf("seed order: %v", err)
		}
	}

	pointRepo := repository.NewRecoveryPointRepository(db)
	m, err := NewCoverageService(pointRepo).BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	var perRow float64
	for _, p := range m.Points {
		perRow += p.WeightKg // 每行都已 round2 → 各自变成 0
	}
	if perRow != 0 {
		t.Fatalf("precondition broken: per-row rounding should have erased these, got %g", perRow)
	}
	if m.Summary.TotalWeightKg != 0.01 {
		t.Errorf("control total must sum raw then round once (0.012 -> 0.01), got %g",
			m.Summary.TotalWeightKg)
	}

	// 而对账用控制总额去比，才轧得平。
	svc := NewReconciliationService(NewCoverageService(pointRepo),
		repository.NewRecyclingOrderRepository(db), pointRepo)
	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	if got := tieByMetric(t, st, "核证回收量"); got.Status != TieTied {
		t.Errorf("control total should tie out exactly, got %s (residual=%g)", got.Status, got.Residual)
	}
}

// —— 18. 窗口必须生效：窗外的无归属订单不能被拖进来 ————————————
func TestOutOfWindowUnattributedOrdersAreNotDraggedIn(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	plantUnattributed(t, db, start.AddDate(0, 0, -5), 0, 500, 250, "VERIFIED") // 窗口之前

	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	if got := tieByMetric(t, st, "核证回收量"); got.Status != TieTied {
		t.Errorf("an order outside the window belongs to neither side; want %s, got %s (items=%+v)",
			TieTied, got.Status, got.Items)
	}
	if len(st.RepairList) != 0 {
		t.Errorf("out-of-window orders must not appear on this window's repair list, got %v", st.RepairList)
	}
	if st.Start != start.Format("2006-01-02") || st.End != end.Format("2006-01-02") {
		t.Errorf("header must state the window it reconciled, got %s ~ %s", st.Start, st.End)
	}
}

// —— 19. 明写不能证明什么 ————————————————————————————————————
func TestStatementStatesWhatItCannotProve(t *testing.T) {
	svc, _, start, end := newReconSvc(t)
	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	if len(st.Limits) == 0 {
		t.Fatal("a reconciliation that claims nothing about truthfulness must say so")
	}
	joined := strings.Join(st.Limits, "\n")
	for _, must := range []string{"不证明这些数字本身为真", "不做放宽", "只报告不修数"} {
		if !strings.Contains(joined, must) {
			t.Errorf("limits should carry %q, got:\n%s", must, joined)
		}
	}
}

// —— 20. 每一行都写清楚怎么轧的 ————————————————————————————
func TestEveryTieOutCarriesAReproducibleFormula(t *testing.T) {
	svc, db, start, end := newReconSvc(t)
	plantUnattributed(t, db, start.Add(24*time.Hour), 0, 5, 2.5, "VERIFIED")

	st, err := svc.BuildStatement(start, end)
	if err != nil {
		t.Fatalf("BuildStatement: %v", err)
	}
	for _, row := range st.TieOuts {
		if row.Formula == "" {
			t.Errorf("%s: a tie-out nobody can re-compute by hand is not evidence", row.Metric)
		}
		if row.LeftLabel == "" || row.RightLabel == "" {
			t.Errorf("%s: both sides must be named, otherwise the reader cannot tell "+
				"whether the two figures were computed independently", row.Metric)
		}
		if row.Scope != ScopeCrossSheet && row.Scope != ScopeInternal {
			t.Errorf("%s: unknown scope %q", row.Metric, row.Scope)
		}
	}
}
