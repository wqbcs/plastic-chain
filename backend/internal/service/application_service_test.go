package service

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/dataintegrity"
	"gorm.io/gorm"
)

// The application-sheet fixture spans three calendar months on purpose:
//
//	2026-03  active   (2 VERIFIED + 1 PENDING)
//	2026-04  DEAD     (no activity at all)
//	2026-05  active   (1 VERIFIED)
//
// The dead middle month is the whole point: a builder that silently drops
// empty months would turn a stop-start pilot into a smooth growth curve, which
// is precisely the cosmetic distortion S1 is meant to prevent.
var (
	appMar  = time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	appMay  = time.Date(2026, 5, 20, 9, 0, 0, 0, time.UTC)
	appJan  = time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC) // outside the window
	appWinS = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	appWinE = time.Date(2026, 5, 31, 23, 59, 59, 0, time.UTC)
)

func seedApplicationData(t *testing.T, db *gorm.DB) {
	t.Helper()

	users := []model.User{
		{OpenID: "app_u1", InviteCode: "AIC1", CreatedAt: appMar},
		{OpenID: "app_u2", InviteCode: "AIC2", CreatedAt: appMar},
		{OpenID: "app_u3", InviteCode: "AIC3", CreatedAt: appMay},
		{OpenID: "app_u4", InviteCode: "AIC4", CreatedAt: appJan}, // pre-window
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("seed users: %v", err)
	}

	points := []model.RecoveryPoint{
		{
			Name: "浙江大学紫金港校区回收点", Address: "浙江省杭州市西湖区余杭塘路866号",
			Lat: 30.3, Lng: 120.0, ManagerUserID: 1, Status: "ACTIVE",
			ProvinceCode: "330000", Province: "浙江省", City: "杭州市",
			SceneType: "校园", UrbanRural: "城区",
		},
		{
			Name: "青田临江路回收点", Address: "浙江省丽水市青田县鹤城街道临江路12号",
			Lat: 28.1, Lng: 120.2, ManagerUserID: 1, Status: "ACTIVE",
		},
	}
	if err := db.Create(&points).Error; err != nil {
		t.Fatalf("seed points: %v", err)
	}

	orders := []model.RecyclingOrder{
		// 2026-03 — two verified plus a pending one that must never reach the
		// weight/carbon figures.
		{UserId: 1, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 10, CarbonReductionKg: 5, Status: "VERIFIED", CreatedAt: appMar},
		{UserId: 2, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 6, CarbonReductionKg: 3, Status: "VERIFIED", CreatedAt: appMar},
		{UserId: 2, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 99, CarbonReductionKg: 99, Status: "PENDING_VERIFY", CreatedAt: appMar},
		// 2026-04 — nothing. Deliberately empty.
		// 2026-05
		{UserId: 3, RecoveryPointID: 2, MaterialType: "HDPE", WeightKg: 4, CarbonReductionKg: 2, Status: "VERIFIED", CreatedAt: appMay},
		// Outside the window — must be invisible to every figure.
		{UserId: 1, RecoveryPointID: 1, MaterialType: "PP", WeightKg: 100, CarbonReductionKg: 50, Status: "VERIFIED", CreatedAt: appJan},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatalf("seed orders: %v", err)
	}
}

func newApplicationService(t *testing.T, db *gorm.DB, withCoverage bool) *ApplicationService {
	t.Helper()
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	var cov *CoverageService
	if withCoverage {
		cov = NewCoverageService(recoveryRepo)
	}
	return NewApplicationService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewUserRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewCertRecordRepository(db),
		recoveryRepo,
		cov,
	)
}

func findMetric(t *testing.T, sheet *ApplicationSheet, key string) MetricItem {
	t.Helper()
	for _, m := range sheet.Metrics {
		if m.Key == key {
			return m
		}
	}
	t.Fatalf("metric %q not found", key)
	return MetricItem{}
}

func findFinding(t *testing.T, sheet *ApplicationSheet, id string) dataintegrity.Finding {
	t.Helper()
	for _, f := range sheet.Integrity.Findings {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("finding %q not found", id)
	return dataintegrity.Finding{}
}

// ---------------------------------------------------------------------------

func TestApplicationSheetCoreFigures(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "中国国际大学生创新大赛")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}

	// 4 orders in window (3 in March incl. the pending one, 1 in May).
	if got := findMetric(t, sheet, "window_orders").Value; got != 4 {
		t.Errorf("window_orders = %v, want 4", got)
	}
	if got := findMetric(t, sheet, "window_verified").Value; got != 3 {
		t.Errorf("window_verified = %v, want 3", got)
	}
	// The 99kg PENDING order and the 100kg out-of-window order are both excluded.
	if got := findMetric(t, sheet, "window_weight").Value; got != 20 {
		t.Errorf("window_weight = %v, want 20 (10+6+4)", got)
	}
	if got := findMetric(t, sheet, "window_carbon").Value; got != 10 {
		t.Errorf("window_carbon = %v, want 10 (5+3+2)", got)
	}
	if got := findMetric(t, sheet, "window_new_users").Value; got != 3 {
		t.Errorf("window_new_users = %v, want 3 (u4 registered pre-window)", got)
	}
	// Cumulative includes the out-of-window verified order.
	if got := findMetric(t, sheet, "cumulative_weight").Value; got != 120 {
		t.Errorf("cumulative_weight = %v, want 120 (20 in-window + 100 historic)", got)
	}
	if got := findMetric(t, sheet, "total_users").Value; got != 4 {
		t.Errorf("total_users = %v, want 4", got)
	}
}

func TestApplicationMonthlyKeepsDeadMonths(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, false)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}

	if len(sheet.Monthly) != 3 {
		t.Fatalf("len(Monthly) = %d, want 3 (2026-03/04/05)", len(sheet.Monthly))
	}
	want := []MonthPoint{
		{Month: "2026-03", Orders: 3, Verified: 2, WeightKg: 16, CarbonKg: 8, NewUsers: 2},
		{Month: "2026-04", Orders: 0, Verified: 0, WeightKg: 0, CarbonKg: 0, NewUsers: 0},
		{Month: "2026-05", Orders: 1, Verified: 1, WeightKg: 4, CarbonKg: 2, NewUsers: 1},
	}
	for i, w := range want {
		if sheet.Monthly[i] != w {
			t.Errorf("Monthly[%d] = %+v, want %+v", i, sheet.Monthly[i], w)
		}
	}
}

func TestApplicationCrossFootPassesOnConsistentData(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}

	f := findFinding(t, sheet, "cross_foot")
	if f.Level != dataintegrity.LevelOK {
		t.Fatalf("cross_foot = %s (%s); the monthly table must reconcile with the SQL aggregates",
			f.Level, f.Detail)
	}
	if f.Statistic != 0 {
		t.Errorf("mismatch count = %v, want 0", f.Statistic)
	}
}

// TestApplicationCrossFootDetectsDrift is the reason the cross-foot check
// exists. If the two export paths ever diverge — different window boundaries,
// a timezone shift, a forgotten status filter — the sheet must shout, not
// quietly pick one of the two numbers.
func TestApplicationCrossFootDetectsDrift(t *testing.T) {
	svc := &ApplicationService{}
	monthly := []MonthPoint{
		{Month: "2026-03", Orders: 3, Verified: 2, WeightKg: 16, CarbonKg: 8, NewUsers: 2},
		{Month: "2026-04", Orders: 1, Verified: 1, WeightKg: 4, CarbonKg: 2, NewUsers: 1},
	}

	cases := []struct {
		name                   string
		sqlOrders, sqlVerified int64
		sqlWeight, sqlCarbon   float64
		sqlNewUsers            int
		wantMismatches         float64
	}{
		{"all aligned", 4, 3, 20, 10, 3, 0},
		{"order count drift", 5, 3, 20, 10, 3, 1},
		{"verified count drift", 4, 9, 20, 10, 3, 1},
		{"weight drift", 4, 3, 21.5, 10, 3, 1},
		{"carbon drift", 4, 3, 20, 11, 3, 1},
		{"new user drift", 4, 3, 20, 10, 7, 1},
		{"everything drifted", 9, 9, 99, 99, 9, 5},
		// Sub-tolerance float noise must NOT be reported as a defect.
		{"float noise within tolerance", 4, 3, 20.005, 10, 3, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := svc.crossFoot(monthly, tc.sqlOrders, tc.sqlVerified, tc.sqlWeight, tc.sqlCarbon, tc.sqlNewUsers)
			if f.Statistic != tc.wantMismatches {
				t.Fatalf("mismatches = %v, want %v (detail: %s)", f.Statistic, tc.wantMismatches, f.Detail)
			}
			wantLevel := dataintegrity.LevelOK
			if tc.wantMismatches > 0 {
				wantLevel = dataintegrity.LevelWarn
			}
			if f.Level != wantLevel {
				t.Fatalf("Level = %s, want %s", f.Level, wantLevel)
			}
		})
	}
}

func TestApplicationEveryMetricIsTraceable(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}
	if len(sheet.Metrics) == 0 {
		t.Fatal("no metrics produced")
	}
	seen := map[string]bool{}
	for _, m := range sheet.Metrics {
		if m.Key == "" || m.Label == "" || m.Unit == "" {
			t.Errorf("metric %+v missing identity fields", m)
		}
		// The whole premise of S1: any number can be defended when questioned.
		if m.Source == "" || m.Formula == "" || m.CrossRef == "" {
			t.Errorf("metric %q is not traceable (source=%q formula=%q crossref=%q)",
				m.Key, m.Source, m.Formula, m.CrossRef)
		}
		if m.Display == "" {
			t.Errorf("metric %q has no display string", m.Key)
		}
		if math.IsNaN(m.Value) || math.IsInf(m.Value, 0) {
			t.Errorf("metric %q value is not finite: %v", m.Key, m.Value)
		}
		if seen[m.Key] {
			t.Errorf("duplicate metric key %q", m.Key)
		}
		seen[m.Key] = true
	}
}

func TestApplicationCoverageMetricsAreOptional(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)

	withCov, err := newApplicationService(t, db, true).BuildSheet(appWinS, appWinE, "红旅")
	if err != nil {
		t.Fatalf("BuildSheet(with coverage): %v", err)
	}
	withoutCov, err := newApplicationService(t, db, false).BuildSheet(appWinS, appWinE, "红旅")
	if err != nil {
		t.Fatalf("BuildSheet(no coverage): %v", err)
	}

	has := func(s *ApplicationSheet, key string) bool {
		for _, m := range s.Metrics {
			if m.Key == key {
				return true
			}
		}
		return false
	}
	if !has(withCov, "province_count") || !has(withCov, "sinking_points") {
		t.Error("coverage metrics missing when CoverageService is wired")
	}
	// Without the collaborator we omit the rows entirely rather than exporting
	// a fabricated "覆盖 0 省".
	if has(withoutCov, "province_count") || has(withoutCov, "sinking_points") {
		t.Error("coverage metrics must be omitted, not zero-filled, when unavailable")
	}
	if got := findMetric(t, withCov, "province_count").Value; got != 1 {
		t.Errorf("province_count = %v, want 1 (both points in 浙江省)", got)
	}
	if got := findMetric(t, withCov, "sinking_points").Value; got != 1 {
		t.Errorf("sinking_points = %v, want 1 (青田县 resolved as 县域)", got)
	}
}

func TestApplicationNarrativeIsFactualAndFlaggedAsDraft(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "中国国际大学生创新大赛")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}

	for _, want := range []string{"20.00", "10.00", "2026-05-31"} {
		if !strings.Contains(sheet.Narrative, want) {
			t.Errorf("narrative missing real figure %q:\n%s", want, sheet.Narrative)
		}
	}
	// An auto-generated paragraph must never be presentable as final copy.
	if !strings.Contains(sheet.Narrative, "草稿") {
		t.Error("narrative must label itself a draft so nobody submits it verbatim")
	}
	if !strings.Contains(sheet.Narrative, "回溯") {
		t.Error("narrative must tell the reader the figures are traceable")
	}
}

func TestApplicationIntegrityAlwaysRunsFullBattery(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}

	wantIDs := []string{"cross_foot", "round_number_bias", "arithmetic_progression",
		"geometric_progression", "benford_first_digit"}
	for _, id := range wantIDs {
		f := findFinding(t, sheet, id)
		if f.Level == "" || f.Summary == "" {
			t.Errorf("finding %q is not self-describing: %+v", id, f)
		}
	}
	if len(sheet.Integrity.Benford) != 9 {
		t.Errorf("benford distribution has %d rows, want 9", len(sheet.Integrity.Benford))
	}
	if sheet.Integrity.Disclaimer == "" {
		t.Error("integrity report must carry a disclaimer — a health check is not a verdict")
	}
	if sheet.Integrity.Overall == "" {
		t.Error("integrity report must summarise an overall level")
	}
}

// A four-order pilot cannot support Benford or round-number conclusions. The
// sheet must say "无法判定" rather than manufacture statistical authority.
func TestApplicationSmallSampleStaysInconclusive(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}
	for _, id := range []string{"round_number_bias", "benford_first_digit"} {
		if f := findFinding(t, sheet, id); f.Level != dataintegrity.LevelInconclusive {
			t.Errorf("%s = %s, want INCONCLUSIVE on a 3-order sample (summary: %s)",
				id, f.Level, f.Summary)
		}
	}
}

func TestApplicationEmptyWindowProducesNoNaN(t *testing.T) {
	db := newEvidenceTestDB(t)
	svc := newApplicationService(t, db, true)

	sheet, err := svc.BuildSheet(appWinS, appWinE, "")
	if err != nil {
		t.Fatalf("BuildSheet on empty DB: %v", err)
	}
	if sheet.Contest != "未命名赛事" {
		t.Errorf("Contest = %q, want the placeholder", sheet.Contest)
	}
	for _, m := range sheet.Metrics {
		if m.Value != 0 {
			t.Errorf("metric %q = %v on an empty database, want 0", m.Key, m.Value)
		}
	}
	// Empty is still internally consistent: 0 == 0.
	if f := findFinding(t, sheet, "cross_foot"); f.Level != dataintegrity.LevelOK {
		t.Errorf("cross_foot on empty data = %s, want OK", f.Level)
	}
	if len(sheet.Monthly) != 3 {
		t.Errorf("Monthly has %d rows on an empty DB, want 3 zero-filled months", len(sheet.Monthly))
	}
}

// TestApplicationSheet_RepoErrorPropagates pins the aggregate-failure contract:
// when the first repository query fails (closed SQL handle here, mirroring a DB
// drop / connectivity loss), BuildSheet must return the error and a nil sheet —
// no zero-filled sheet, no half-built aggregate.
func TestApplicationSheet_RepoErrorPropagates(t *testing.T) {
	db := newEvidenceTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := newApplicationService(t, db, false)
	sheet, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err == nil {
		t.Fatal("expected aggregate query error to propagate, got nil err")
	}
	if sheet != nil {
		t.Fatalf("expected nil sheet on failure, got %d metrics", len(sheet.Metrics))
	}
}

func TestApplicationReversedWindowIsNormalised(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	svc := newApplicationService(t, db, true)

	// Caller passes the bounds backwards; the sheet must still be correct
	// rather than returning an empty window.
	sheet, err := svc.BuildSheet(appWinE, appWinS, "挑战杯")
	if err != nil {
		t.Fatalf("BuildSheet: %v", err)
	}
	if sheet.Start != "2026-03-01" || sheet.End != "2026-05-31" {
		t.Fatalf("window = %s ~ %s, want 2026-03-01 ~ 2026-05-31", sheet.Start, sheet.End)
	}
	if got := findMetric(t, sheet, "window_verified").Value; got != 3 {
		t.Errorf("window_verified = %v, want 3", got)
	}
}

func TestApplicationNotesDeclareTheAccountingBasis(t *testing.T) {
	notes := applicationNotes()
	if len(notes) < 5 {
		t.Fatalf("only %d notes; the accounting basis must be spelled out", len(notes))
	}
	joined := strings.Join(notes, "\n")
	for _, must := range []string{"VERIFIED", "碳减排因子", "未识别", "0"} {
		if !strings.Contains(joined, must) {
			t.Errorf("notes must mention %q:\n%s", must, joined)
		}
	}
}

func TestMonthKeysCoversInclusiveRange(t *testing.T) {
	cases := []struct {
		name       string
		start, end time.Time
		want       []string
	}{
		{
			"same month",
			time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC),
			[]string{"2026-03"},
		},
		{
			"across year boundary",
			time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC),
			[]string{"2025-11", "2025-12", "2026-01", "2026-02"},
		},
		{
			"end on the 1st still counts",
			time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			[]string{"2026-01", "2026-02"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := monthKeys(tc.start, tc.end)
			if len(got) != len(tc.want) {
				t.Fatalf("monthKeys = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("monthKeys = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// monthKeys must not loop forever when AddDate lands on a shorter month
// (the classic Jan-31 → Mar-03 trap). We normalise to the 1st, so this is a
// regression guard rather than a live bug.
func TestMonthKeysTerminatesOnMonthEndDates(t *testing.T) {
	done := make(chan []string, 1)
	go func() {
		done <- monthKeys(
			time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		)
	}()
	select {
	case keys := <-done:
		if len(keys) != 12 {
			t.Fatalf("got %d months, want 12: %v", len(keys), keys)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("monthKeys did not terminate")
	}
}

func TestFormatMetricUnitAwareness(t *testing.T) {
	cases := []struct {
		v    float64
		unit string
		want string
	}{
		{1240, "人", "1240 人"},
		{12, "个", "12 个"},
		{20.456, "kg", "20.46 kg"},
		{10.5, "kgCO2e", "10.50 kgCO2e"},
		{33.333, "%", "33.33 %"},
	}
	for _, tc := range cases {
		if got := formatMetric(tc.v, tc.unit); got != tc.want {
			t.Errorf("formatMetric(%v,%q) = %q, want %q", tc.v, tc.unit, got, tc.want)
		}
	}
}
