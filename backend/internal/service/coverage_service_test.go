package service

import (
	"strings"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/region"
	"gorm.io/gorm"
)

// seedCoverageData plants a deliberately awkward fleet of stations:
//   - #1 fully structured (Zhejiang / Hangzhou / campus / urban)
//   - #2 structured-free, must be recovered from the free-text address (乡镇)
//   - #3 structured-free, another province+city (广度)
//   - #4 unparseable address — must land in 未识别 and drag the recognition rate
//   - #5 zero orders in the window — must still count as coverage
func seedCoverageData(t *testing.T, db *gorm.DB, in, out time.Time) {
	t.Helper()

	points := []model.RecoveryPoint{
		{
			Name: "浙江大学紫金港校区回收点", Address: "浙江省杭州市西湖区余杭塘路866号",
			Lat: 30.3, Lng: 120.0, ManagerUserID: 1, Status: "ACTIVE",
			ProvinceCode: "330000", Province: "浙江省", City: "杭州市",
			SceneType: region.SceneCampus, UrbanRural: region.LevelUrban,
		},
		{
			Name: "良渚文化村回收点", Address: "浙江省杭州市余杭区良渚镇文化村1号",
			Lat: 30.4, Lng: 120.1, ManagerUserID: 1, Status: "ACTIVE",
		},
		{
			Name: "洛江万安社区回收点", Address: "福建泉州市洛江区万安街道万安社区",
			Lat: 24.9, Lng: 118.6, ManagerUserID: 1, Status: "ACTIVE",
		},
		{
			Name: "线上预约回收", Address: "线上",
			Lat: 0, Lng: 0, ManagerUserID: 1, Status: "ACTIVE",
		},
		{
			Name: "青田临江路回收点", Address: "浙江省丽水市青田县鹤城街道临江路12号",
			Lat: 28.1, Lng: 120.2, ManagerUserID: 1, Status: "INACTIVE",
		},
	}
	if err := db.Create(&points).Error; err != nil {
		t.Fatalf("seed points: %v", err)
	}

	orders := []model.RecyclingOrder{
		// point 1: two VERIFIED from distinct users + one PENDING (counted in
		// Orders, excluded from weight/carbon).
		{UserId: 1, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 10, CarbonReductionKg: 5, Status: "VERIFIED", CreatedAt: in},
		{UserId: 2, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 6, CarbonReductionKg: 3, Status: "VERIFIED", CreatedAt: in},
		{UserId: 2, RecoveryPointID: 1, MaterialType: "PET", WeightKg: 99, CarbonReductionKg: 99, Status: "PENDING_VERIFY", CreatedAt: in},
		// point 2 (乡镇): one VERIFIED
		{UserId: 1, RecoveryPointID: 2, MaterialType: "HDPE", WeightKg: 4, CarbonReductionKg: 2, Status: "VERIFIED", CreatedAt: in},
		// point 3: one VERIFIED
		{UserId: 3, RecoveryPointID: 3, MaterialType: "PP", WeightKg: 8, CarbonReductionKg: 4, Status: "VERIFIED", CreatedAt: in},
		// point 4 (未识别): one VERIFIED
		{UserId: 3, RecoveryPointID: 4, MaterialType: "PP", WeightKg: 2, CarbonReductionKg: 1, Status: "VERIFIED", CreatedAt: in},
		// point 5: an order OUTSIDE the window — must be excluded entirely.
		{UserId: 1, RecoveryPointID: 5, MaterialType: "PET", WeightKg: 50, CarbonReductionKg: 50, Status: "VERIFIED", CreatedAt: out},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatalf("seed orders: %v", err)
	}
}

func newCoverageSvc(t *testing.T) (*CoverageService, time.Time, time.Time) {
	t.Helper()
	db := newEvidenceTestDB(t)
	start := time.Now().AddDate(0, 0, -30)
	end := time.Now()
	seedCoverageData(t, db, start.Add(24*time.Hour), start.AddDate(0, 0, -10))
	return NewCoverageService(repository.NewRecoveryPointRepository(db)), start, end
}

// TestCoverageMatrix_RepoErrorPropagates pins the recovery-point stats failure
// contract: with a closed SQL handle CoverageStats fails and BuildMatrix must
// return the error and a nil matrix.
func TestCoverageMatrix_RepoErrorPropagates(t *testing.T) {
	db := newEvidenceTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := NewCoverageService(repository.NewRecoveryPointRepository(db))
	matrix, err := svc.BuildMatrix(time.Now().AddDate(0, 0, -30), time.Now())
	if err == nil {
		t.Fatal("expected coverage repo error to propagate, got nil err")
	}
	if matrix != nil {
		t.Fatal("expected nil matrix on failure")
	}
}

func TestCoverageMatrixSummary(t *testing.T) {
	svc, start, end := newCoverageSvc(t)
	m, err := svc.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	s := m.Summary

	if s.TotalPoints != 5 {
		t.Errorf("TotalPoints = %d, want 5", s.TotalPoints)
	}
	// 浙江省 + 福建省 = 2；"线上" 无法定位不计入省数。
	if s.ProvinceCount != 2 {
		t.Errorf("ProvinceCount = %d, want 2", s.ProvinceCount)
	}
	// 杭州市(x2 点位算一个市) + 泉州市 + 丽水市 = 3
	if s.CityCount != 3 {
		t.Errorf("CityCount = %d, want 3", s.CityCount)
	}
	if s.UnresolvedPoints != 1 || s.ResolvedPoints != 4 {
		t.Errorf("resolved/unresolved = %d/%d, want 4/1", s.ResolvedPoints, s.UnresolvedPoints)
	}
	if s.RecognitionRate != 0.8 {
		t.Errorf("RecognitionRate = %v, want 0.8", s.RecognitionRate)
	}
	// 下沉：良渚镇(乡镇) + 青田县(县域) = 2
	if s.TownshipPoints != 1 {
		t.Errorf("TownshipPoints = %d, want 1", s.TownshipPoints)
	}
	if s.CountyPoints != 1 {
		t.Errorf("CountyPoints = %d, want 1", s.CountyPoints)
	}
	if s.SinkingPoints != 2 || s.SinkingRate != 0.4 {
		t.Errorf("sinking = %d/%v, want 2/0.4", s.SinkingPoints, s.SinkingRate)
	}
	if s.CampusPoints != 1 {
		t.Errorf("CampusPoints = %d, want 1", s.CampusPoints)
	}
	if s.CommunityPoints != 1 {
		t.Errorf("CommunityPoints = %d, want 1", s.CommunityPoints)
	}
}

// TestCoverageIncludesZeroOrderPoints is the anti-fraud guard: a station with
// no orders in the window is still coverage. Dropping it would both understate
// 下沉广度 and make this sheet disagree with sheet 1's station count.
func TestCoverageIncludesZeroOrderPoints(t *testing.T) {
	svc, start, end := newCoverageSvc(t)
	m, err := svc.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	if len(m.Points) != 5 {
		t.Fatalf("Points rows = %d, want 5 (zero-order stations must be listed)", len(m.Points))
	}
	var p5 *PointCoverage
	for i := range m.Points {
		if m.Points[i].PointID == 5 {
			p5 = &m.Points[i]
		}
	}
	if p5 == nil {
		t.Fatal("station #5 missing from coverage detail")
	}
	if p5.Orders != 0 || p5.WeightKg != 0 {
		t.Errorf("station #5 = %d orders / %v kg, want 0/0 (its order is outside the window)",
			p5.Orders, p5.WeightKg)
	}
	// 但它仍要计入点位总数与县域下沉。
	if p5.UrbanRural != region.LevelCounty {
		t.Errorf("station #5 level = %q, want %q", p5.UrbanRural, region.LevelCounty)
	}
}

// TestCoverageOnlyCountsVerified locks the cross-footing contract with sheets
// 1 and 3: a PENDING order bumps the order count but never the weight/carbon.
func TestCoverageOnlyCountsVerified(t *testing.T) {
	svc, start, end := newCoverageSvc(t)
	m, err := svc.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	var p1 *PointCoverage
	for i := range m.Points {
		if m.Points[i].PointID == 1 {
			p1 = &m.Points[i]
		}
	}
	if p1 == nil {
		t.Fatal("station #1 missing")
	}
	if p1.Orders != 3 {
		t.Errorf("station #1 Orders = %d, want 3 (incl. PENDING)", p1.Orders)
	}
	if p1.Verified != 2 {
		t.Errorf("station #1 Verified = %d, want 2", p1.Verified)
	}
	if p1.WeightKg != 16 {
		t.Errorf("station #1 WeightKg = %v, want 16 (PENDING 99kg must be excluded)", p1.WeightKg)
	}
	if p1.CarbonKg != 8 {
		t.Errorf("station #1 CarbonKg = %v, want 8", p1.CarbonKg)
	}
}

// TestCoverageStructuredBeatsParsing proves the single-source-of-truth rule:
// the structured columns win, and the parser is only a fallback.
func TestCoverageStructuredBeatsParsing(t *testing.T) {
	db := newEvidenceTestDB(t)
	// 结构化字段刻意与地址矛盾：地址写江苏，结构化列写浙江。
	// 结构化列是运营核实过的，必须赢。
	rp := model.RecoveryPoint{
		Name: "冲突点位", Address: "江苏省南京市玄武区中山路1号",
		Lat: 32, Lng: 118, ManagerUserID: 1, Status: "ACTIVE",
		ProvinceCode: "330000", Province: "浙江省", City: "杭州市",
		SceneType: region.ScenePark, UrbanRural: region.LevelUrban,
	}
	if err := db.Create(&rp).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc := NewCoverageService(repository.NewRecoveryPointRepository(db))
	m, err := svc.BuildMatrix(time.Now().AddDate(0, 0, -30), time.Now())
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	if len(m.Points) != 1 {
		t.Fatalf("Points = %d, want 1", len(m.Points))
	}
	p := m.Points[0]
	if p.Province != "浙江省" || p.City != "杭州市" {
		t.Errorf("got %s/%s, want 浙江省/杭州市 (structured columns must win)", p.Province, p.City)
	}
	if p.Source != sourceStructured {
		t.Errorf("Source = %q, want %q", p.Source, sourceStructured)
	}
	if p.Scene != region.ScenePark {
		t.Errorf("Scene = %q, want %q", p.Scene, region.ScenePark)
	}
}

func TestCoverageMarksParsedSource(t *testing.T) {
	svc, start, end := newCoverageSvc(t)
	m, err := svc.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	want := map[uint64]string{
		1: sourceStructured,
		2: sourceParsed,
		3: sourceParsed,
		4: sourceUnknown,
		5: sourceParsed,
	}
	for _, p := range m.Points {
		if got := p.Source; got != want[p.PointID] {
			t.Errorf("station #%d Source = %q, want %q", p.PointID, got, want[p.PointID])
		}
	}
}

// TestCoverageDeterministicOrder guards against map-iteration randomness: an
// export whose row order changes between runs is impossible to diff or review.
func TestCoverageDeterministicOrder(t *testing.T) {
	svc, start, end := newCoverageSvc(t)
	var first []string
	for i := 0; i < 5; i++ {
		m, err := svc.BuildMatrix(start, end)
		if err != nil {
			t.Fatalf("BuildMatrix: %v", err)
		}
		var got []string
		for _, p := range m.Provinces {
			got = append(got, p.Province+":"+strings.Join(p.Cities, ","))
		}
		for _, b := range m.Scenes {
			got = append(got, "scene:"+b.Bucket)
		}
		for _, b := range m.Levels {
			got = append(got, "level:"+b.Bucket)
		}
		if i == 0 {
			first = got
			continue
		}
		if strings.Join(got, "|") != strings.Join(first, "|") {
			t.Fatalf("run %d order differs:\n got %v\nwant %v", i, got, first)
		}
	}
}

// TestCoverageTotalsAreConserved is the cross-footing check judges perform:
// the per-province station counts must add back up to the platform total,
// including the 未识别 bucket. A matrix that silently drops rows is worse than
// no matrix at all.
func TestCoverageTotalsAreConserved(t *testing.T) {
	svc, start, end := newCoverageSvc(t)
	m, err := svc.BuildMatrix(start, end)
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	sumPoints, sumOrders := 0, int64(0)
	for _, p := range m.Provinces {
		sumPoints += p.Points
		sumOrders += p.Orders
	}
	if sumPoints != m.Summary.TotalPoints {
		t.Errorf("province rows sum to %d points, want %d", sumPoints, m.Summary.TotalPoints)
	}
	scenePoints, levelPoints := 0, 0
	for _, b := range m.Scenes {
		scenePoints += b.Points
	}
	for _, b := range m.Levels {
		levelPoints += b.Points
	}
	if scenePoints != m.Summary.TotalPoints {
		t.Errorf("scene buckets sum to %d points, want %d", scenePoints, m.Summary.TotalPoints)
	}
	if levelPoints != m.Summary.TotalPoints {
		t.Errorf("level buckets sum to %d points, want %d", levelPoints, m.Summary.TotalPoints)
	}
	var detailOrders int64
	for _, p := range m.Points {
		detailOrders += p.Orders
	}
	if detailOrders != sumOrders {
		t.Errorf("detail orders %d != province orders %d", detailOrders, sumOrders)
	}
}

// TestCoverageEmptyFleet makes sure the zero-station case yields zeros rather
// than a divide-by-zero or a NaN leaking into the workbook.
func TestCoverageEmptyFleet(t *testing.T) {
	db := newEvidenceTestDB(t)
	svc := NewCoverageService(repository.NewRecoveryPointRepository(db))
	m, err := svc.BuildMatrix(time.Now().AddDate(0, 0, -30), time.Now())
	if err != nil {
		t.Fatalf("BuildMatrix: %v", err)
	}
	if m.Summary.TotalPoints != 0 || m.Summary.RecognitionRate != 0 || m.Summary.SinkingRate != 0 {
		t.Errorf("empty fleet summary = %+v, want zeros", m.Summary)
	}
	if len(m.Provinces) != 0 || len(m.Points) != 0 {
		t.Errorf("empty fleet should produce no rows, got %d provinces / %d points",
			len(m.Provinces), len(m.Points))
	}
}
