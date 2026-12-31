package service

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The talent fixture models a realistic — deliberately *imperfect* — roster:
//
//	张三  技术  计算机学院/软件工程  linked, heavy admin activity
//	李四  运营  管理学院/工商管理    linked, C-end recycling only
//	王五  设计  设计学院/工业设计    linked, ZERO activity in window
//	赵六  调研  (学院未登记)/(专业未登记)  UNLINKED entirely
//	陈教授 指导  计算机学院/软件工程  advisor, linked, some admin activity
//
// The last two are the interesting ones. A report that quietly turns 王五 and
// 赵六 into "0 contribution" rows would be actively harmful at a defence, and
// a diversity index that counts 赵六's blank 学院 as its own discipline would
// inflate the interdisciplinary claim. Both are asserted against below.

var (
	talWinS = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	talWinE = time.Date(2026, 5, 31, 23, 59, 59, 0, time.UTC)
	talIn   = time.Date(2026, 3, 10, 2, 0, 0, 0, time.UTC) // 2026-03-10 10:00 UTC+8
	talIn2  = time.Date(2026, 4, 15, 2, 0, 0, 0, time.UTC)
	talOut  = time.Date(2026, 1, 5, 2, 0, 0, 0, time.UTC) // before the window
)

func newTalentTestDB(t *testing.T) *gorm.DB {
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
		&model.AuditLog{},
		&model.ProjectMember{},
		// The last three are only needed by the evidence-package end-to-end
		// test further down; migrating them here keeps one fixture instead of
		// two near-identical ones.
		&model.CertRecord{},
		&model.PointsTransaction{},
		&model.CarbonEquivalence{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func newTalentService(db *gorm.DB) *TalentService {
	return NewTalentService(
		repository.NewProjectMemberRepository(db),
		repository.NewAuditLogRepository(db),
		repository.NewRecyclingOrderRepository(db),
		repository.NewUserRepository(db),
	)
}

func uptr(v uint64) *uint64 { return &v }

func seedTalentData(t *testing.T, db *gorm.DB) {
	t.Helper()

	users := []model.User{
		{OpenID: "tal_u1", InviteCode: "TC1", CreatedAt: talIn},
		{OpenID: "tal_u2", InviteCode: "TC2", CreatedAt: talIn},
		{OpenID: "tal_u3", InviteCode: "TC3", CreatedAt: talIn2},
		{OpenID: "tal_u4", InviteCode: "TC4", CreatedAt: talIn2},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("seed users: %v", err)
	}

	members := []model.ProjectMember{
		{Name: "张三", College: "计算机学院", Major: "软件工程", Grade: "大三",
			ProjectRole: "TECH", UserID: uptr(1), Status: "ACTIVE", JoinedAt: talOut},
		{Name: "李四", College: "管理学院", Major: "工商管理", Grade: "大二",
			ProjectRole: "OPERATION", UserID: uptr(2), Status: "ACTIVE", JoinedAt: talOut},
		{Name: "王五", College: "设计学院", Major: "工业设计", Grade: "大三",
			ProjectRole: "DESIGN", UserID: uptr(3), Status: "ACTIVE", JoinedAt: talOut},
		{Name: "赵六", ProjectRole: "RESEARCH", Status: "ACTIVE", JoinedAt: talOut,
			Note: "负责线下社区调研与访谈，未使用平台后台"},
		{Name: "陈教授", College: "计算机学院", Major: "软件工程",
			ProjectRole: "ADVISOR", IsAdvisor: true, UserID: uptr(4), Status: "ACTIVE", JoinedAt: talOut},
		// An INACTIVE member must never surface in the report.
		{Name: "退出成员", College: "外国语学院", Major: "英语",
			ProjectRole: "BIZ", Status: "INACTIVE", JoinedAt: talOut},
	}
	if err := db.Create(&members).Error; err != nil {
		t.Fatalf("seed members: %v", err)
	}

	// 张三: 3 admin ops across 2 distinct UTC+8 days + 1 recycling order on
	// the SAME day as one of them (tests the union, not the sum).
	logs := []model.AuditLog{
		{ActorType: "admin", ActorID: 1, Action: "order.verify", Resource: "order", CreatedAt: talIn},
		{ActorType: "admin", ActorID: 1, Action: "order.verify", Resource: "order", CreatedAt: talIn.Add(2 * time.Hour)},
		{ActorType: "admin", ActorID: 1, Action: "point.update", Resource: "point", CreatedAt: talIn2},
		// 陈教授
		{ActorType: "admin", ActorID: 4, Action: "config.update", Resource: "config", CreatedAt: talIn2},
		// Out-of-window op for 张三 — must be excluded.
		{ActorType: "admin", ActorID: 1, Action: "order.verify", Resource: "order", CreatedAt: talOut},
		// An actor who is NOT on the roster — must not leak into the report.
		{ActorType: "admin", ActorID: 999, Action: "order.verify", Resource: "order", CreatedAt: talIn},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatalf("seed audit logs: %v", err)
	}

	point := model.RecoveryPoint{
		Name: "紫金港回收点", Address: "浙江省杭州市西湖区余杭塘路866号",
		Lat: 30.3, Lng: 120.0, ManagerUserID: 1, Status: "ACTIVE",
	}
	if err := db.Create(&point).Error; err != nil {
		t.Fatalf("seed point: %v", err)
	}

	orders := []model.RecyclingOrder{
		// 张三 recycles on a day he also did admin work → union must be 2, not 3.
		{UserId: 1, RecoveryPointID: 1, VerifyCode: "TV1", Status: "VERIFIED",
			WeightKg: 3, CarbonReductionKg: 6, CreatedAt: talIn},
		// 李四: two recycling orders on two distinct days, no admin activity.
		{UserId: 2, RecoveryPointID: 1, VerifyCode: "TV2", Status: "VERIFIED",
			WeightKg: 2, CarbonReductionKg: 4, CreatedAt: talIn},
		{UserId: 2, RecoveryPointID: 1, VerifyCode: "TV3", Status: "PENDING",
			WeightKg: 1, CarbonReductionKg: 2, CreatedAt: talIn2},
		// Out-of-window order for 李四 — excluded.
		{UserId: 2, RecoveryPointID: 1, VerifyCode: "TV4", Status: "VERIFIED",
			WeightKg: 9, CarbonReductionKg: 18, CreatedAt: talOut},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatalf("seed orders: %v", err)
	}
}

func buildTalentReport(t *testing.T) *TalentReport {
	t.Helper()
	db := newTalentTestDB(t)
	seedTalentData(t, db)
	rep, err := newTalentService(db).BuildReport(talWinS, talWinE)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	return rep
}

func findMember(t *testing.T, rep *TalentReport, name string) MemberProfile {
	t.Helper()
	for _, m := range rep.Roster {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("member %q missing from roster", name)
	return MemberProfile{}
}

// ---------------------------------------------------------------- roster ---

func TestTalentRosterExcludesInactiveMembers(t *testing.T) {
	rep := buildTalentReport(t)
	if len(rep.Roster) != 5 {
		t.Fatalf("roster size = %d, want 5 (INACTIVE member must be dropped)", len(rep.Roster))
	}
	for _, m := range rep.Roster {
		if m.Name == "退出成员" {
			t.Fatal("INACTIVE member leaked into the roster")
		}
	}
}

func TestTalentActiveDaysAreUnionNotSum(t *testing.T) {
	rep := buildTalentReport(t)
	z := findMember(t, rep, "张三")

	if z.AdminOps != 3 {
		t.Errorf("张三 admin ops = %d, want 3 (out-of-window op must be excluded)", z.AdminOps)
	}
	if z.RecyclingOrders != 1 {
		t.Errorf("张三 recycling orders = %d, want 1", z.RecyclingOrders)
	}
	// 4 events, but only 2 distinct UTC+8 days (2026-03-10 ×3, 2026-04-15 ×1).
	if z.ActiveDays != 2 {
		t.Errorf("张三 active days = %d, want 2 — same-day events must collapse", z.ActiveDays)
	}
	if z.FirstSeen != "2026-03-10" || z.LastSeen != "2026-04-15" {
		t.Errorf("张三 window = %s~%s, want 2026-03-10~2026-04-15", z.FirstSeen, z.LastSeen)
	}
	// Inclusive span: 03-10 → 04-15 is 36 elapsed days, 37 inclusive.
	if z.SpanDays != 37 {
		t.Errorf("张三 span = %d days, want 37 (inclusive)", z.SpanDays)
	}
}

func TestTalentSingleDayActivitySpansOneDay(t *testing.T) {
	rep := buildTalentReport(t)
	// 陈教授 has exactly one op → span must be 1, never 0.
	adv := findMember(t, rep, "陈教授")
	if adv.SpanDays != 1 {
		t.Errorf("single-day span = %d, want 1 (first==last is one day of work)", adv.SpanDays)
	}
	if adv.ActiveDays != 1 {
		t.Errorf("single-day active days = %d, want 1", adv.ActiveDays)
	}
}

func TestTalentCEndOnlyMemberIsCredited(t *testing.T) {
	rep := buildTalentReport(t)
	l := findMember(t, rep, "李四")
	if l.AdminOps != 0 {
		t.Errorf("李四 admin ops = %d, want 0", l.AdminOps)
	}
	// Both VERIFIED and PENDING count as participation: the member did the
	// work either way; verification is the *platform's* pending action.
	if l.RecyclingOrders != 2 {
		t.Errorf("李四 recycling orders = %d, want 2 (out-of-window excluded)", l.RecyclingOrders)
	}
	if l.ActiveDays != 2 {
		t.Errorf("李四 active days = %d, want 2", l.ActiveDays)
	}
}

// This is the honesty contract, and the single most important test in the file.
func TestTalentSilentMembersAreNeverCalledUncommitted(t *testing.T) {
	rep := buildTalentReport(t)

	// Forbidden phrasings: anything a reviewer could read as "this person
	// did nothing". The whole point of S6 is to avoid manufacturing that
	// accusation out of an absence of telemetry.
	forbidden := []string{"未投入", "无贡献", "未参与", "不活跃", "贡献度低"}

	silent := findMember(t, rep, "王五") // LINKED but zero activity
	if silent.LinkStatus != "LINKED" {
		t.Errorf("王五 link status = %s, want LINKED", silent.LinkStatus)
	}
	if silent.ActiveDays != 0 || silent.AdminOps != 0 || silent.RecyclingOrders != 0 {
		t.Errorf("王五 should have no footprint, got %+v", silent)
	}
	if !strings.Contains(silent.Evidence, "不代表未参与") {
		t.Errorf("王五 evidence must state that absence is not non-participation, got %q", silent.Evidence)
	}

	unlinked := findMember(t, rep, "赵六")
	if unlinked.LinkStatus != "UNLINKED" {
		t.Errorf("赵六 link status = %s, want UNLINKED", unlinked.LinkStatus)
	}
	if !strings.Contains(unlinked.Evidence, "未关联平台账号") {
		t.Errorf("赵六 evidence must name the real cause, got %q", unlinked.Evidence)
	}
	if unlinked.Note == "" {
		t.Error("赵六's declared offline contribution must survive into the report")
	}

	// The sanctioned negations must be stripped before scanning: "不代表未参与"
	// is the disclaimer that makes the row honest, and a naive substring hunt
	// flags the very sentence it is meant to protect. Whatever survives the
	// strip is a bare accusation.
	sanctioned := []string{"不代表未参与", "不代表未投入", "并非未参与"}
	for _, m := range rep.Roster {
		probe := m.Evidence
		for _, ok := range sanctioned {
			probe = strings.ReplaceAll(probe, ok, "")
		}
		for _, bad := range forbidden {
			if strings.Contains(probe, bad) {
				t.Errorf("member %q evidence contains a bare accusatory phrase %q: %s", m.Name, bad, m.Evidence)
			}
		}
	}
}

func TestTalentRosterIsNotRanked(t *testing.T) {
	rep := buildTalentReport(t)
	// Roster order must follow the repository's stable roster order
	// (students by join date, advisors last) — NOT activity volume. If this
	// ever sorts by AdminOps the report silently becomes a leaderboard.
	if rep.Roster[len(rep.Roster)-1].Name != "陈教授" {
		t.Errorf("advisor must sort last, got %q", rep.Roster[len(rep.Roster)-1].Name)
	}
	// 王五 (0 ops) must still appear *before* the advisor and not be demoted.
	idxSilent, idxHeavy := -1, -1
	for i, m := range rep.Roster {
		switch m.Name {
		case "王五":
			idxSilent = i
		case "张三":
			idxHeavy = i
		}
	}
	if idxHeavy > idxSilent {
		t.Error("roster appears sorted by activity — it must not be a ranking")
	}
}

func TestTalentIgnoresActivityFromNonMembers(t *testing.T) {
	rep := buildTalentReport(t)
	total := 0
	for _, m := range rep.Roster {
		total += m.AdminOps
	}
	// 3 (张三, in-window) + 1 (陈教授) = 4. Actor 999 is not on the roster.
	if total != 4 {
		t.Errorf("total admin ops = %d, want 4 — non-roster actor 999 must not leak in", total)
	}
}

// ------------------------------------------------------------- structure ---

func TestTalentStructureCountsAndUnregistered(t *testing.T) {
	rep := buildTalentReport(t)
	st := rep.Structure

	if st.TotalMembers != 5 {
		t.Errorf("total = %d, want 5", st.TotalMembers)
	}
	if st.Students != 4 || st.Advisors != 1 {
		t.Errorf("students/advisors = %d/%d, want 4/1", st.Students, st.Advisors)
	}
	if st.UnregisteredCollege != 1 || st.UnregisteredMajor != 1 {
		t.Errorf("unregistered college/major = %d/%d, want 1/1",
			st.UnregisteredCollege, st.UnregisteredMajor)
	}
	// 计算机学院 ×2, 管理学院 ×1, 设计学院 ×1, 未登记 ×1
	if len(st.Colleges) != 4 {
		t.Fatalf("college buckets = %d, want 4: %+v", len(st.Colleges), st.Colleges)
	}
	if st.Colleges[0].Name != "计算机学院" || st.Colleges[0].Count != 2 {
		t.Errorf("largest college bucket = %+v, want 计算机学院 ×2", st.Colleges[0])
	}
	if last := st.Colleges[len(st.Colleges)-1]; last.Name != unregisteredLabel {
		t.Errorf("未登记 must be pinned last, got %q", last.Name)
	}
}

func TestTalentRoleCoverageExcludesUnregistered(t *testing.T) {
	rep := buildTalentReport(t)
	for _, r := range rep.Structure.RoleCoverage {
		if r == unregisteredLabel {
			t.Fatal("未登记 must not count as a covered division-of-labour slot")
		}
	}
	if len(rep.Structure.RoleCoverage) != 5 {
		t.Errorf("role coverage = %v, want 5 distinct roles", rep.Structure.RoleCoverage)
	}
}

func TestSortedCountsIsDeterministic(t *testing.T) {
	in := map[string]int{"B": 2, "A": 2, unregisteredLabel: 9, "C": 5}
	got := sortedCounts(in)
	want := []string{"C", "A", "B", unregisteredLabel}
	for i, w := range want {
		if got[i].Name != w {
			t.Fatalf("position %d = %q, want %q (full: %+v)", i, got[i].Name, w, got)
		}
	}
	// 未登记 is pinned last *despite* having the largest count — otherwise a
	// mostly-unfilled roster would headline with its own missing data.
	if got[len(got)-1].Count != 9 {
		t.Error("未登记 bucket lost its count while being pinned last")
	}
}

// ------------------------------------------------------------- diversity ---

func TestDiversityExcludesUnregisteredFromDenominator(t *testing.T) {
	rep := buildTalentReport(t)
	var college DiversityIndex
	for _, d := range rep.Diversity {
		if d.Dimension == "学院分布" {
			college = d
		}
	}
	if college.SampleSize != 4 {
		t.Errorf("sample size = %d, want 4 — 赵六's blank 学院 must be excluded", college.SampleSize)
	}
	if college.ExcludedUnregistered != 1 {
		t.Errorf("excluded = %d, want 1", college.ExcludedUnregistered)
	}
	// Counts: 计算机 ×2, 管理 ×1, 设计 ×1, N=4
	// D = 1 - [2*1 + 0 + 0] / (4*3) = 1 - 2/12 = 0.8333
	if math.Abs(college.Value-0.8333) > 0.0001 {
		t.Errorf("Gini-Simpson = %.4f, want 0.8333", college.Value)
	}
	if !strings.Contains(college.Interpretation, "未登记") {
		t.Error("interpretation must disclose that members were excluded")
	}
	if !strings.Contains(college.Method, "Simpson") {
		t.Errorf("method must cite its source, got %q", college.Method)
	}
}

func TestDiversityGuardsSmallSample(t *testing.T) {
	cases := []struct {
		name    string
		members []model.ProjectMember
	}{
		{"empty roster", nil},
		{"single member", []model.ProjectMember{{Name: "独苗", College: "计算机学院"}}},
		{"two members but only one registered", []model.ProjectMember{
			{Name: "A", College: "计算机学院"},
			{Name: "B"}, // blank → excluded → N=1
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idx := diversityOf("学院分布", tc.members, func(m *model.ProjectMember) string { return m.College })
			if idx.Level != "INCONCLUSIVE" {
				t.Errorf("level = %s, want INCONCLUSIVE", idx.Level)
			}
			if idx.Value != -1 {
				t.Errorf("value = %v, want -1 sentinel (never a fabricated 0)", idx.Value)
			}
			if !strings.Contains(idx.Interpretation, "无定义") {
				t.Errorf("must explain why no judgement is made, got %q", idx.Interpretation)
			}
		})
	}
}

func TestDiversityBoundaryValues(t *testing.T) {
	same := []model.ProjectMember{
		{College: "计算机学院"}, {College: "计算机学院"}, {College: "计算机学院"},
	}
	idx := diversityOf("学院分布", same, func(m *model.ProjectMember) string { return m.College })
	if idx.Level != "OK" || idx.Value != 0 {
		t.Errorf("homogeneous roster: level=%s value=%v, want OK/0", idx.Level, idx.Value)
	}
	if strings.Contains(idx.Interpretation, "不足") || strings.Contains(idx.Interpretation, "缺陷") {
		t.Errorf("a single-discipline team is legitimate, not a defect: %q", idx.Interpretation)
	}
	if !strings.Contains(idx.Interpretation, "完全正当") {
		t.Errorf("must explicitly bless single-discipline teams, got %q", idx.Interpretation)
	}

	allDifferent := []model.ProjectMember{
		{College: "A"}, {College: "B"}, {College: "C"}, {College: "D"},
	}
	idx = diversityOf("学院分布", allDifferent, func(m *model.ProjectMember) string { return m.College })
	if idx.Value != 1 {
		t.Errorf("fully heterogeneous roster = %v, want exactly 1", idx.Value)
	}
}

func TestDiversityNeverExceedsUnitInterval(t *testing.T) {
	// Property check across a range of shapes: the index is a probability and
	// must never escape [0,1], no matter how lopsided the buckets are.
	shapes := [][]int{{1, 1}, {5, 1}, {1, 1, 1, 1, 1, 1}, {10, 10}, {3, 2, 1}, {50, 1, 1}}
	for _, shape := range shapes {
		var members []model.ProjectMember
		for cat, n := range shape {
			for i := 0; i < n; i++ {
				members = append(members, model.ProjectMember{College: string(rune('A' + cat))})
			}
		}
		idx := diversityOf("学院分布", members, func(m *model.ProjectMember) string { return m.College })
		if idx.Level != "OK" {
			t.Fatalf("shape %v unexpectedly inconclusive", shape)
		}
		if idx.Value < 0 || idx.Value > 1 {
			t.Errorf("shape %v produced %v, outside [0,1]", shape, idx.Value)
		}
		if math.IsNaN(idx.Value) || math.IsInf(idx.Value, 0) {
			t.Errorf("shape %v produced a non-finite index", shape)
		}
	}
}

func TestDiversityTrimsWhitespaceBeforeBucketing(t *testing.T) {
	// "计算机学院" and " 计算机学院 " are the same college; a report that
	// treats them as two would invent interdisciplinarity out of a typo.
	members := []model.ProjectMember{
		{College: "计算机学院"}, {College: " 计算机学院 "}, {College: "\t计算机学院"},
	}
	idx := diversityOf("学院分布", members, func(m *model.ProjectMember) string { return m.College })
	if idx.Categories != 1 || idx.Value != 0 {
		t.Errorf("whitespace variants split into %d categories (value %v), want 1/0",
			idx.Categories, idx.Value)
	}
}

// ------------------------------------------------------------ engagement ---

func TestTalentEngagementReach(t *testing.T) {
	rep := buildTalentReport(t)
	e := rep.Engagement

	if e.CoreStudents != 4 || e.CoreAdvisors != 1 {
		t.Errorf("core students/advisors = %d/%d, want 4/1", e.CoreStudents, e.CoreAdvisors)
	}
	if e.NewPlatformUsers != 4 {
		t.Errorf("new users = %d, want 4", e.NewPlatformUsers)
	}
	// In-window orders: 张三 ×1, 李四 ×2 → 3 orders from 2 distinct users.
	if e.ParticipationOrders != 3 {
		t.Errorf("participation orders = %d, want 3", e.ParticipationOrders)
	}
	if e.ParticipatingUsers != 2 {
		t.Errorf("participating users = %d, want 2", e.ParticipatingUsers)
	}
	// 张三 + 李四 + 陈教授 observed; 王五 + 赵六 silent.
	if e.ObservedMembers != 3 || e.SilentMembers != 2 {
		t.Errorf("observed/silent = %d/%d, want 3/2", e.ObservedMembers, e.SilentMembers)
	}
	if e.ObservedMembers+e.SilentMembers != len(rep.Roster) {
		t.Error("observed + silent must partition the roster exactly")
	}
}

// ----------------------------------------------------------- report meta ---

func TestTalentReportDeclaresBasisAndLimits(t *testing.T) {
	rep := buildTalentReport(t)
	if len(rep.Notes) == 0 {
		t.Fatal("report must state its accounting basis")
	}
	if len(rep.Caveats) == 0 {
		t.Fatal("report must state what it cannot prove — omitting this is how good data reads as dishonest")
	}
	joined := strings.Join(rep.Caveats, "\n")
	for _, must := range []string{"不是贡献度排行榜", "无记录不等于未投入", "线下"} {
		if !strings.Contains(joined, must) {
			t.Errorf("caveats missing %q:\n%s", must, joined)
		}
	}
	basis := strings.Join(rep.Notes, "\n")
	if !strings.Contains(basis, "UTC+8") {
		t.Error("notes must pin the timezone used for day bucketing")
	}
	if !strings.Contains(basis, "独立的表") {
		t.Error("notes must clarify that the core team is not the C-end gamification team")
	}
}

// TestTalentReport_RepoErrorPropagates pins the roster-load failure contract:
// with a closed SQL handle, the first memberRepo query fails and BuildReport
// must return the wrapped error and a nil report, not a half-built roster.
func TestTalentReport_RepoErrorPropagates(t *testing.T) {
	db := newTalentTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := newTalentService(db)
	report, err := svc.BuildReport(talWinS, talWinE)
	if err == nil {
		t.Fatal("expected roster load error to propagate, got nil err")
	}
	if report != nil {
		t.Fatalf("expected nil report on failure, got roster %d", len(report.Roster))
	}
}

func TestTalentReversedWindowIsNormalised(t *testing.T) {
	db := newTalentTestDB(t)
	seedTalentData(t, db)
	svc := newTalentService(db)

	forward, err := svc.BuildReport(talWinS, talWinE)
	if err != nil {
		t.Fatalf("forward: %v", err)
	}
	reversed, err := svc.BuildReport(talWinE, talWinS)
	if err != nil {
		t.Fatalf("reversed: %v", err)
	}
	if forward.Start != reversed.Start || forward.End != reversed.End {
		t.Errorf("reversed window not normalised: %s~%s vs %s~%s",
			forward.Start, forward.End, reversed.Start, reversed.End)
	}
	if forward.Engagement.ParticipationOrders != reversed.Engagement.ParticipationOrders {
		t.Error("reversed window produced different figures")
	}
}

func TestTalentEmptyRosterDoesNotPanic(t *testing.T) {
	db := newTalentTestDB(t)
	rep, err := newTalentService(db).BuildReport(talWinS, talWinE)
	if err != nil {
		t.Fatalf("empty roster: %v", err)
	}
	if len(rep.Roster) != 0 || rep.Structure.TotalMembers != 0 {
		t.Error("empty roster must produce an empty report, not fabricated rows")
	}
	for _, d := range rep.Diversity {
		if d.Level != "INCONCLUSIVE" {
			t.Errorf("%s on empty roster = %s, want INCONCLUSIVE", d.Dimension, d.Level)
		}
	}
	// The caveats must still be there — an empty report is the case where a
	// reader most needs to know what the numbers mean.
	if len(rep.Caveats) == 0 {
		t.Error("caveats dropped on empty roster")
	}
}

func TestTalentWindowFiltersActivityAtBothEnds(t *testing.T) {
	db := newTalentTestDB(t)
	seedTalentData(t, db)
	// A window that contains only the March activity.
	narrow := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	narrowEnd := time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC)

	rep, err := newTalentService(db).BuildReport(narrow, narrowEnd)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	z := findMember(t, rep, "张三")
	if z.AdminOps != 2 {
		t.Errorf("张三 admin ops in March = %d, want 2 (April op excluded)", z.AdminOps)
	}
	if z.ActiveDays != 1 {
		t.Errorf("张三 active days in March = %d, want 1", z.ActiveDays)
	}
	adv := findMember(t, rep, "陈教授")
	if adv.AdminOps != 0 {
		t.Errorf("陈教授 only acted in April; March ops = %d, want 0", adv.AdminOps)
	}
	if !strings.Contains(adv.Evidence, "不代表未参与") {
		t.Errorf("out-of-window member must get the honest wording, got %q", adv.Evidence)
	}
}

// ------------------------------------------------ evidence-package sheet ---

// newEvidenceWithTalent wires a full evidence service against the talent
// fixture, so the sheet-九 assertions run through the real export path rather
// than a hand-rolled stub.
func newEvidenceWithTalent(db *gorm.DB, withTalent bool) *EvidenceService {
	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)
	if withTalent {
		svc = svc.WithTalent(newTalentService(db))
	}
	return svc
}

func TestEvidencePackageCarriesTalentSheet(t *testing.T) {
	db := newTalentTestDB(t)
	seedTalentData(t, db)

	pkg, err := newEvidenceWithTalent(db, true).BuildPackage(talWinS, talWinE, "互联网+")
	if err != nil {
		t.Fatalf("BuildPackage: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}

	var names []string
	var xlsx []byte
	var talentMD string
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		switch f.Name {
		case "赛事举证数据包.xlsx":
			xlsx = data
		case "育人成效与团队效能说明.md":
			talentMD = string(data)
		}
	}

	if talentMD == "" {
		t.Fatalf("育人成效说明 missing from package; got %v", names)
	}
	// The companion note must carry the limits, not just the numbers.
	for _, must := range []string{"不是贡献度排行榜", "Simpson", "audit_logs", "线下"} {
		if !strings.Contains(talentMD, must) {
			t.Errorf("talent markdown missing %q", must)
		}
	}

	if xlsx == nil {
		t.Fatal("workbook missing from package")
	}
	wb, err := excelize.OpenReader(bytes.NewReader(xlsx))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer func() { _ = wb.Close() }()

	const sheet = "九、育人成效与团队效能"
	if idx, _ := wb.GetSheetIndex(sheet); idx < 0 {
		t.Fatalf("sheet %q missing; sheets: %v", sheet, wb.GetSheetList())
	}
	rows, err := wb.GetRows(sheet)
	if err != nil {
		t.Fatalf("read sheet: %v", err)
	}
	flat := ""
	for _, r := range rows {
		flat += strings.Join(r, "|") + "\n"
	}

	// Every ACTIVE member must appear — including the two the platform cannot
	// observe. Dropping them would turn a 5-person team into a 3-person one.
	for _, name := range []string{"张三", "李四", "王五", "赵六", "陈教授"} {
		if !strings.Contains(flat, name) {
			t.Errorf("member %q missing from sheet 九", name)
		}
	}
	if strings.Contains(flat, "退出成员") {
		t.Error("INACTIVE member leaked into the exported sheet")
	}
	// The offline-contribution declaration must survive into the export.
	if !strings.Contains(flat, "线下社区调研") {
		t.Error("赵六's declared offline work did not reach the sheet")
	}
	// Diversity must be printed with its provenance, not as a bare number.
	if !strings.Contains(flat, "交叉度") {
		t.Error("diversity index missing from sheet 九")
	}
}

func TestEvidencePackageOmitsTalentSheetWhenUnwired(t *testing.T) {
	db := newTalentTestDB(t)
	seedTalentData(t, db)

	pkg, err := newEvidenceWithTalent(db, false).BuildPackage(talWinS, talWinE, "互联网+")
	if err != nil {
		t.Fatalf("BuildPackage: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "育人成效与团队效能说明.md" {
			t.Fatal("talent note present despite the collaborator being nil")
		}
		if f.Name != "赛事举证数据包.xlsx" {
			continue
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		wb, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("open workbook: %v", err)
		}
		defer func() { _ = wb.Close() }()
		for _, s := range wb.GetSheetList() {
			if strings.Contains(s, "育人成效") {
				t.Fatalf("empty talent sheet %q exported — nil must omit, not blank-fill", s)
			}
		}
	}
}

func TestRoundTo4(t *testing.T) {
	cases := map[float64]float64{
		0.833333333: 0.8333,
		0.99999:     1.0,
		0:           0,
		1:           1,
	}
	for in, want := range cases {
		if got := roundTo4(in); got != want {
			t.Errorf("roundTo4(%v) = %v, want %v", in, got, want)
		}
	}
}
