package service

import (
	"archive/zip"
	"bytes"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// newEvidenceTestDB opens an in-memory sqlite DB, migrates the tables the
// EvidenceService reads, and returns the *gorm.DB plus a cleanup func.
func newEvidenceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.RecoveryPoint{},
		&model.RecyclingOrder{},
		&model.CertRecord{},
		&model.PointsTransaction{},
		&model.CarbonEquivalence{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func seedEvidenceData(t *testing.T, db *gorm.DB, inStart, inEnd, out time.Time) {
	t.Helper()
	ctx := db

	// 2 users (one of them a contributor)
	users := []model.User{
		{OpenID: "openid_1", InviteCode: "IC1", Role: "admin"},
		{OpenID: "openid_2", InviteCode: "IC2"},
	}
	if err := ctx.Create(&users).Error; err != nil {
		t.Fatalf("seed users: %v", err)
	}

	// 1 recovery point
	rp := model.RecoveryPoint{Name: "校园1号回收点", Address: "A", Lat: 30.0, Lng: 120.0, ManagerUserID: 1, Status: "ACTIVE"}
	if err := ctx.Create(&rp).Error; err != nil {
		t.Fatalf("seed rp: %v", err)
	}

	conf := 0.92
	// Two VERIFIED orders inside the window (distinct contributors).
	inOrders := []model.RecyclingOrder{
		{
			UserId: 1, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 10,
			CarbonReductionKg: 5, CarbonScore: 5, AIConfidence: &conf,
			Status: "VERIFIED", CreatedAt: inStart.Add(24 * time.Hour),
		},
		{
			UserId: 2, RecoveryPointID: 1, MaterialType: "HDPE", WeightKg: 20,
			CarbonReductionKg: 8, CarbonScore: 8, AIConfidence: &conf,
			Status: "VERIFIED", CreatedAt: inEnd.Add(-24 * time.Hour),
		},
	}
	if err := ctx.Create(&inOrders).Error; err != nil {
		t.Fatalf("seed in orders: %v", err)
	}
	// One out-of-window order (must NOT be counted by windowed queries).
	outOrder := model.RecyclingOrder{
		UserId: 1, RecoveryPointID: 1, MaterialType: "PP", WeightKg: 999,
		CarbonReductionKg: 999, CarbonScore: 999, Status: "VERIFIED", CreatedAt: out,
	}
	if err := ctx.Create(&outOrder).Error; err != nil {
		t.Fatalf("seed out order: %v", err)
	}
	// One pending (non-verified) order inside window (must NOT count as verified).
	pending := model.RecyclingOrder{
		UserId: 1, RecoveryPointID: 1, MaterialType: "PVC", WeightKg: 50,
		CarbonReductionKg: 50, CarbonScore: 50, Status: "PENDING_VERIFY", CreatedAt: inStart.Add(2 * time.Hour),
	}
	if err := ctx.Create(&pending).Error; err != nil {
		t.Fatalf("seed pending: %v", err)
	}

	// 2 EARN points transactions inside the window.
	pts := []model.PointsTransaction{
		{UserID: 1, Amount: 100, Type: "EARN", SourceType: "RECYCLE", SourceID: "s1", CreatedAt: inStart.Add(3 * time.Hour)},
		{UserID: 2, Amount: 200, Type: "EARN", SourceType: "RECYCLE", SourceID: "s2", CreatedAt: inEnd.Add(-3 * time.Hour)},
	}
	if err := ctx.Create(&pts).Error; err != nil {
		t.Fatalf("seed points: %v", err)
	}

	// 1 cert inside the window.
	cert := model.CertRecord{
		CertNo: "CERT-20260701-000001", SubjectType: "USER", SubjectID: 1,
		SubjectName: "测试用户", CarbonKg: 13, PayloadHash: "abc",
		VerifyUrl: "https://verify/abc", IssuedAt: inStart.Add(4 * time.Hour),
	}
	if err := ctx.Create(&cert).Error; err != nil {
		t.Fatalf("seed cert: %v", err)
	}

	// Equivalence with positive factor (drives sheet-3 rows).
	equiv := model.CarbonEquivalence{
		Name: "等效种树", Unit: "棵", Factor: 18.3, SourceName: "LCA-DB",
		SourceURL: "https://lca", Version: "v1",
	}
	if err := ctx.Create(&equiv).Error; err != nil {
		t.Fatalf("seed equiv: %v", err)
	}
}

func TestEvidenceService_BuildPackage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	inStart := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	inEnd := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	out := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	db := newEvidenceTestDB(t)
	seedEvidenceData(t, db, inStart, inEnd, out)

	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)

	pkg, err := svc.BuildPackage(inStart, inEnd, "互联网+")
	if err != nil {
		t.Fatalf("BuildPackage: %v", err)
	}

	// --- filename + non-empty payload ---
	if pkg.Filename == "" || len(pkg.Bytes) == 0 {
		t.Fatal("empty package")
	}

	// --- ZIP contains the 3 expected entries ---
	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	wantZIP := map[string]bool{
		"赛事举证数据包.xlsx": false,
		"方法学说明.md":     false,
		"佐证材料清单.md":    false,
	}
	for _, f := range zr.File {
		if _, ok := wantZIP[f.Name]; ok {
			wantZIP[f.Name] = true
		}
	}
	for name, found := range wantZIP {
		if !found {
			t.Errorf("zip missing entry %q", name)
		}
	}

	// --- workbook has 5 sheets ---
	var xlsxBytes []byte
	for _, f := range zr.File {
		if f.Name == "赛事举证数据包.xlsx" {
			rc, _ := f.Open()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			_ = rc.Close()
			xlsxBytes = buf.Bytes()
		}
	}
	if len(xlsxBytes) == 0 {
		t.Fatal("xlsx not found in zip")
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) != 5 {
		t.Errorf("expected 5 sheets, got %d: %v", len(sheets), sheets)
	}

	// --- overview sheet contains the right aggregated values ---
	rows, err := f.GetRows("一、项目概况与核心指标")
	if err != nil {
		t.Fatalf("get overview rows: %v", err)
	}
	overview := map[string]string{}
	for _, r := range rows {
		if len(r) >= 2 {
			overview[r[0]] = r[1]
		}
	}
	checks := map[string]string{
		"平台累计注册用户数":        "2",
		"累计回收点数量":          "1",
		"周期内核证回收重量(kg)":    "30",
		"周期内核证减碳量(kgCO2e)": "13",
		"周期内回收订单数(提交)":     "3",
		"周期内已核证订单数":        "2",
		"周期内参与回收用户数(去重)":   "2",
		"周期内发放激励积分(分)":     "300",
		"周期内链上存证数量":        "1",
	}
	for k, want := range checks {
		if got := overview[k]; got != want {
			t.Errorf("overview[%q] = %q, want %q", k, got, want)
		}
	}
}

func TestEvidenceService_BuildPackage_DefaultContest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	inStart := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	inEnd := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	out := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	db := newEvidenceTestDB(t)
	seedEvidenceData(t, db, inStart, inEnd, out)

	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)

	// Empty contest name must fall back to "未命名赛事" and still succeed.
	pkg, err := svc.BuildPackage(inStart, inEnd, "")
	if err != nil {
		t.Fatalf("BuildPackage (default contest): %v", err)
	}
	if pkg.Filename == "" || len(pkg.Bytes) == 0 {
		t.Fatal("empty package for default contest")
	}
}

// ---------------------------------------------------------------------------
// S1 申报书数据页 —— 端到端装配测试
//
// 上面两个用例走的是 application == nil 的分支（只有 5 页）。真正有风险的是
// 「装上以后」那条路径：写第七/八页、往 ZIP 里塞填写指引。更关键的是，S1 存在的
// 全部理由就是「申报书里的数字必须和证据包第一页一模一样」——这条承诺如果只靠
// 人肉 review，迟早会在某次重构里悄悄断掉。所以这里把它钉成断言。
// ---------------------------------------------------------------------------

// numericPrefix pulls the leading number out of cells like "30.00 kg" / "2 人".
// Returns ok=false when the cell does not start with a number at all.
func numericPrefix(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	end := 0
	for end < len(s) {
		c := s[end]
		if (c >= '0' && c <= '9') || c == '.' || (end == 0 && (c == '-' || c == '+')) {
			end++
			continue
		}
		break
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s[:end]), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func buildFullEvidencePackage(t *testing.T) (*zip.Reader, *excelize.File) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	inStart := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	inEnd := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	out := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	db := newEvidenceTestDB(t)
	seedEvidenceData(t, db, inStart, inEnd, out)

	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	certRepo := repository.NewCertRecordRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)

	coverage := NewCoverageService(recoveryRepo)
	application := NewApplicationService(
		recyclingRepo, userRepo, pointsRepo, certRepo, recoveryRepo, coverage)

	svc := NewEvidenceService(
		recyclingRepo, certRepo, pointsRepo, recoveryRepo, userRepo, carbonRepo).
		WithCoverage(coverage).
		WithApplication(application)

	pkg, err := svc.BuildPackage(inStart, inEnd, "挑战杯")
	if err != nil {
		t.Fatalf("BuildPackage (fully wired): %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	var xlsxBytes []byte
	for _, f := range zr.File {
		if f.Name == "赛事举证数据包.xlsx" {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open xlsx entry: %v", err)
			}
			var buf bytes.Buffer
			if _, err := buf.ReadFrom(rc); err != nil {
				t.Fatalf("read xlsx entry: %v", err)
			}
			_ = rc.Close()
			xlsxBytes = buf.Bytes()
		}
	}
	if len(xlsxBytes) == 0 {
		t.Fatal("xlsx not found in zip")
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return zr, f
}

func TestEvidencePackage_WiringAddsApplicationSheets(t *testing.T) {
	zr, f := buildFullEvidencePackage(t)

	sheets := f.GetSheetList()
	if len(sheets) != 8 {
		t.Fatalf("fully-wired workbook should carry 8 sheets, got %d: %v",
			len(sheets), sheets)
	}
	for _, want := range []string{
		"一、项目概况与核心指标",
		"六、区域覆盖与下沉实效",
		"七、申报书数据页",
		"八、数据可信度体检",
	} {
		found := false
		for _, s := range sheets {
			if s == want {
				found = true
			}
		}
		if !found {
			t.Errorf("missing sheet %q; got %v", want, sheets)
		}
	}

	wantZIP := map[string]bool{
		"赛事举证数据包.xlsx":  false,
		"方法学说明.md":      false,
		"区域覆盖说明.md":     false,
		"申报书数据页填写指引.md": false,
		"佐证材料清单.md":     false,
	}
	for _, e := range zr.File {
		if _, ok := wantZIP[e.Name]; ok {
			wantZIP[e.Name] = true
		}
	}
	for name, found := range wantZIP {
		if !found {
			t.Errorf("zip missing entry %q", name)
		}
	}
}

// TestApplicationSheetAgreesWithOverviewSheet is the single most important
// assertion in S1: 第七页填报值 == 第一页核心指标。评委翻两页发现对不上，
// 前面所有工作直接归零，所以这条必须由机器守着。
func TestApplicationSheetAgreesWithOverviewSheet(t *testing.T) {
	_, f := buildFullEvidencePackage(t)

	overviewRows, err := f.GetRows("一、项目概况与核心指标")
	if err != nil {
		t.Fatalf("read overview: %v", err)
	}
	overview := map[string]string{}
	for _, r := range overviewRows {
		if len(r) >= 2 {
			overview[r[0]] = r[1]
		}
	}

	appRows, err := f.GetRows("七、申报书数据页")
	if err != nil {
		t.Fatalf("read application sheet: %v", err)
	}
	appSheet := map[string]string{}
	for _, r := range appRows {
		if len(r) >= 2 {
			appSheet[r[0]] = r[1]
		}
	}

	// left = 第七页标签, right = 第一页标签（两页用词不同，但数值必须同源）
	pairs := []struct{ app, overview string }{
		{"平台累计注册用户数", "平台累计注册用户数"},
		{"累计建成回收点数", "累计回收点数量"},
		{"周期内回收订单数", "周期内回收订单数(提交)"},
		{"周期内已核证订单数", "周期内已核证订单数"},
		{"周期内核证回收塑料量", "周期内核证回收重量(kg)"},
		{"周期内核证减碳量", "周期内核证减碳量(kgCO2e)"},
		{"周期内参与回收用户数(去重)", "周期内参与回收用户数(去重)"},
		{"周期内发放绿色激励积分", "周期内发放激励积分(分)"},
		{"周期内链上存证数量", "周期内链上存证数量"},
	}
	for _, p := range pairs {
		rawApp, ok := appSheet[p.app]
		if !ok {
			t.Errorf("application sheet missing metric %q", p.app)
			continue
		}
		rawOv, ok := overview[p.overview]
		if !ok {
			t.Errorf("overview sheet missing metric %q", p.overview)
			continue
		}
		gotApp, ok1 := numericPrefix(rawApp)
		gotOv, ok2 := numericPrefix(rawOv)
		if !ok1 || !ok2 {
			t.Errorf("non-numeric cell: app[%q]=%q overview[%q]=%q",
				p.app, rawApp, p.overview, rawOv)
			continue
		}
		if math.Abs(gotApp-gotOv) > 0.01 {
			t.Errorf("cross-page drift on %q: 申报书页=%v 概况页=%v (raw %q vs %q)",
				p.app, gotApp, gotOv, rawApp, rawOv)
		}
	}
}

// TestIntegritySheetIsSelfExplanatory guards the health-check sheet: every
// finding must carry a verdict, a method citation and a human summary. A
// bare "WARN" with no explanation is worse than no check at all — the team
// would have no idea what to do about it five minutes before the deadline.
func TestIntegritySheetIsSelfExplanatory(t *testing.T) {
	_, f := buildFullEvidencePackage(t)

	rows, err := f.GetRows("八、数据可信度体检")
	if err != nil {
		t.Fatalf("read integrity sheet: %v", err)
	}
	if len(rows) < 2 {
		t.Fatal("integrity sheet has no findings")
	}
	header := rows[0]
	for i, want := range []string{"检查项", "结论", "统计量", "取值", "样本量"} {
		if i >= len(header) || header[i] != want {
			t.Fatalf("integrity header[%d] = %q, want %q (header=%v)",
				i, safeIdx(header, i), want, header)
		}
	}

	valid := map[string]bool{"OK": true, "NOTICE": true, "WARN": true, "INCONCLUSIVE": true}
	findings := 0
	for _, r := range rows[1:] {
		if len(r) == 0 || strings.TrimSpace(r[0]) == "" {
			break // trailing Benford block starts here
		}
		findings++
		if len(r) < 8 {
			t.Errorf("finding %q has %d columns, want 8", r[0], len(r))
			continue
		}
		if !valid[r[1]] {
			t.Errorf("finding %q has invalid level %q", r[0], r[1])
		}
		if strings.TrimSpace(r[5]) == "" {
			t.Errorf("finding %q has no one-line summary", r[0])
		}
		if strings.TrimSpace(r[7]) == "" {
			t.Errorf("finding %q cites no method source", r[0])
		}
	}
	// crossFoot + round-number + arithmetic + geometric + benford = 5
	if findings < 5 {
		t.Errorf("expected the full 5-check battery, got %d findings", findings)
	}

	verdict, err := f.GetCellValue("八、数据可信度体检", "J1")
	if err != nil || !strings.Contains(verdict, "【总体结论】") {
		t.Errorf("J1 should carry the overall verdict, got %q (err=%v)", verdict, err)
	}
}

// TestEvidenceService_BuildPackage_DBClosedPropagates pins the failure contract
// for the aggregate KPI phase: when the first repository query fails (here the
// underlying SQL handle is closed, as it would be after a DB drop/网络断连),
// BuildPackage must return the error and a nil package — it must not swallow the
// failure, fall back to zeros, or emit a half-filled workbook.
func TestEvidenceService_BuildPackage_DBClosedPropagates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	inStart := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	inEnd := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)

	db := newEvidenceTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)

	pkg, err := svc.BuildPackage(inStart, inEnd, "互联网+")
	if err == nil {
		t.Fatal("expected aggregate query error to propagate, got nil err")
	}
	if pkg != nil {
		t.Fatalf("expected nil package on failure, got %d bytes", len(pkg.Bytes))
	}
}

// TestEvidenceService_BuildPackage_MissingRecoveryPointTablePropagates targets the
// second aggregate branch: user count succeeds, then the recovery-point count
// query hits an unmigrated table. The error must still propagate rather than
// being treated as "zero points".
func TestEvidenceService_BuildPackage_MissingRecoveryPointTablePropagates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	inStart := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	inEnd := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)

	// Migrate every table BuildPackage reads except RecoveryPoint, so the first
	// aggregate (user CountAll) succeeds and the second (recovery CountAll) fails.
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.RecyclingOrder{},
		&model.CertRecord{},
		&model.PointsTransaction{},
		&model.CarbonEquivalence{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)

	pkg, err := svc.BuildPackage(inStart, inEnd, "挑战杯")
	if err == nil {
		t.Fatal("expected recovery-point count error to propagate, got nil err")
	}
	if pkg != nil {
		t.Fatalf("expected nil package on failure, got %d bytes", len(pkg.Bytes))
	}
}

func safeIdx(s []string, i int) string {
	if i < len(s) {
		return s[i]
	}
	return "<missing>"
}
