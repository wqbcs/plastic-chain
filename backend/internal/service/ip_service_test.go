package service

import (
	"archive/zip"
	"bytes"
	"io"
	"reflect"
	"regexp"
	"sort"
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

// The IP fixture is a deliberately *messy* ledger, because a clean one proves
// nothing. It contains one flawless 软著, one flawless 受理中 patent, and six
// records each carrying exactly one realistic defect a team would otherwise
// submit without noticing.

func newIPTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.ProjectMember{},
		&model.IntellectualProperty{},
		&model.IPInventor{},
		// Only the evidence-package end-to-end test at the bottom needs these;
		// migrating them here keeps one fixture instead of two near-identical
		// ones (same trade-off as newTalentTestDB).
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

func newIPService(db *gorm.DB) *IPService {
	return NewIPService(
		repository.NewIntellectualPropertyRepository(db),
		repository.NewProjectMemberRepository(db),
	)
}

func ptrTime(tm time.Time) *time.Time { return &tm }
func ptrU64(v uint64) *uint64         { return &v }

// seedIPRoster inserts 张三 (student) and 陈教授 (advisor) and returns their ids.
func seedIPRoster(t *testing.T, db *gorm.DB) (studentID, advisorID uint64) {
	t.Helper()
	student := model.ProjectMember{Name: "张三", College: "计算机学院", Status: "ACTIVE"}
	advisor := model.ProjectMember{Name: "陈教授", College: "计算机学院", IsAdvisor: true, Status: "ACTIVE"}
	if err := db.Create(&student).Error; err != nil {
		t.Fatalf("seed student: %v", err)
	}
	if err := db.Create(&advisor).Error; err != nil {
		t.Fatalf("seed advisor: %v", err)
	}
	return student.ID, advisor.ID
}

// addIP inserts one record plus its signature list.
func addIP(t *testing.T, db *gorm.DB, ip model.IntellectualProperty, sigs ...model.IPInventor) uint64 {
	t.Helper()
	if err := db.Create(&ip).Error; err != nil {
		t.Fatalf("seed ip %q: %v", ip.Title, err)
	}
	for i := range sigs {
		sigs[i].IPID = ip.ID
		if err := db.Create(&sigs[i]).Error; err != nil {
			t.Fatalf("seed inventor for %q: %v", ip.Title, err)
		}
	}
	return ip.ID
}

var (
	ipFiled   = time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	ipGranted = time.Date(2026, 4, 20, 0, 0, 0, 0, time.UTC)
)

// seedIPFixture builds the full messy ledger and returns the record ids by a
// short handle so tests can assert on a specific row.
func seedIPFixture(t *testing.T, db *gorm.DB) map[string]uint64 {
	t.Helper()
	studentID, advisorID := seedIPRoster(t, db)
	ids := map[string]uint64{}

	// A — flawless 软著.
	ids["ok_copyright"] = addIP(t, db, model.IntellectualProperty{
		Title: "塑链回收智能调度系统 V1.0", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, ApplicationNo: "2026SR000111",
		CertificateNo: "软著登字第 12345678 号",
		FiledAt:       ptrTime(ipFiled), GrantedAt: ptrTime(ipGranted),
		Applicant: "某某大学", CertificateScan: "ip/scan/a.pdf",
		RelatedModule: "回收调度",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
		model.IPInventor{Ordinal: 2, MemberID: ptrU64(advisorID)},
	)

	// B — flawless 受理中发明专利.
	ids["ok_patent"] = addIP(t, db, model.IntellectualProperty{
		Title: "基于视觉的废塑料材质识别方法", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610123456.7",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "ip/scan/b.pdf", SupportingDocs: "科研处审核证明 2026-03",
		RelatedModule: "AI材质识别",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	// C — claims GRANTED with no certificate at all.
	ids["no_cert"] = addIP(t, db, model.IntellectualProperty{
		Title: "一种废塑料分拣装置", Kind: model.IPKindUtilityModel,
		Stage: model.IPStageGranted, ApplicationNo: "202620222222.2",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "ip/scan/c.pdf", RelatedModule: "分拣",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	// D — 指导教师 signed first.
	ids["advisor_first"] = addIP(t, db, model.IntellectualProperty{
		Title: "塑料再生碳减排核算方法", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610333333.3",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "ip/scan/d.pdf", SupportingDocs: "代理机构请求书",
		RelatedModule: "碳普惠核算",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(advisorID)},
		model.IPInventor{Ordinal: 2, MemberID: ptrU64(studentID)},
	)

	// E — transferred away.
	ids["transferred"] = addIP(t, db, model.IntellectualProperty{
		Title: "塑链存证中间件 V1.0", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, CertificateNo: "软著登字第 22222222 号",
		FiledAt: ptrTime(ipFiled), GrantedAt: ptrTime(ipGranted),
		Applicant: "某某科技有限公司", Transferred: true,
		CertificateScan: "ip/scan/e.pdf", RelatedModule: "链上存证",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	// F — still being written.
	ids["drafting"] = addIP(t, db, model.IntellectualProperty{
		Title: "回收箱外观设计", Kind: model.IPKindDesignPatent,
		Stage: model.IPStageDrafting,
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	// G — rejected, kept on file.
	ids["rejected"] = addIP(t, db, model.IntellectualProperty{
		Title: "一种塑料裂解催化剂", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageRejected, ApplicationNo: "202610444444.4",
		FiledAt: ptrTime(ipFiled), Note: "缺乏创造性，已驳回",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	// H — legitimate but the folder is empty.
	ids["missing_docs"] = addIP(t, db, model.IntellectualProperty{
		Title: "塑链积分核算系统 V1.0", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageAccepted, ApplicationNo: "2026SR000999",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		RelatedModule: "积分核算",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	return ids
}

func buildIPLedger(t *testing.T, db *gorm.DB) *IPLedger {
	t.Helper()
	ledger, err := newIPService(db).BuildLedger()
	if err != nil {
		t.Fatalf("BuildLedger: %v", err)
	}
	return ledger
}

func recordByID(t *testing.T, ledger *IPLedger, id uint64) IPRecord {
	t.Helper()
	for _, r := range ledger.Records {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("record %d not found in ledger", id)
	return IPRecord{}
}

func hasCode(rec IPRecord, code string) bool {
	for _, f := range rec.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// --- Red line 1: 已授权 and 已受理 must never merge ------------------------

// TestIPTallyHasNoMergedTotalField is a structural guard on a *design*
// decision, not on behaviour. A merged 「知识产权合计 N 项」 is the standard way
// 创新维度 gets inflated, and the only reliable way to keep it out of the export
// is to never make it available. If someone later adds Total to IPTally
// because it "seems useful", this test tells them why it isn't.
// TestIPLedger_RepoErrorPropagates pins the IP records load failure contract:
// with a closed SQL handle ListAll fails and BuildLedger must return the wrapped
// error and a nil ledger, not an empty tally that looks valid.
func TestIPLedger_RepoErrorPropagates(t *testing.T) {
	db := newIPTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := newIPService(db)
	ledger, err := svc.BuildLedger()
	if err == nil {
		t.Fatal("expected IP repo error to propagate, got nil err")
	}
	if ledger != nil {
		t.Fatal("expected nil ledger on failure")
	}
}

func TestIPTallyHasNoMergedTotalField(t *testing.T) {
	typ := reflect.TypeOf(IPTally{})
	for i := 0; i < typ.NumField(); i++ {
		name := strings.ToLower(typ.Field(i).Name)
		if strings.Contains(name, "total") || strings.Contains(name, "sum") {
			t.Fatalf("IPTally must not expose a merged count, found field %q — "+
				"合并已授权与已受理是创新维度最常见的注水手法", typ.Field(i).Name)
		}
	}
}

func TestIPDeclarableStatementKeepsStagesInSeparateClauses(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)
	ledger := buildIPLedger(t, db)

	stmt := ledger.DeclarableStatement
	if !strings.Contains(stmt, "已授权：") {
		t.Fatalf("statement must carry an 已授权 clause, got %q", stmt)
	}
	if !strings.Contains(stmt, "已受理未授权：") {
		t.Fatalf("statement must carry an 已受理 clause, got %q", stmt)
	}
	if !strings.Contains(stmt, "；") {
		t.Fatalf("the two clauses must stay separated, got %q", stmt)
	}
	// Only the clean 软著 is a citable grant; the other two grants are blocked.
	if !strings.Contains(stmt, "已授权：计算机软件著作权 1 项") {
		t.Fatalf("granted clause should count only citable grants, got %q", stmt)
	}
}

func TestIPTallyCountsPerStage(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)
	ledger := buildIPLedger(t, db)

	// A, C, E are GRANTED; B, D, H are ACCEPTED; F drafting; G rejected.
	cases := []struct {
		name string
		got  int
		want int
	}{
		{"granted", ledger.Tally.Granted, 3},
		{"accepted", ledger.Tally.Accepted, 3},
		{"drafting", ledger.Tally.Drafting, 1},
		{"closed", ledger.Tally.Closed, 1},
		// Citable: A (clean grant), B (clean acceptance), H (acceptance with
		// missing paperwork — the claim itself is sound).
		{"citable", ledger.Tally.Citable, 3},
		// Blocked: C (no cert), D (advisor first), E (transferred).
		{"blocked", ledger.Tally.Blocked, 3},
		{"missing_docs", ledger.Tally.MissingDo, 1},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("tally.%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

// --- Red line 2: 第一作者 must be a student, verified against the roster ----

func TestIPAdvisorAsFirstAuthorIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	ids := seedIPFixture(t, db)
	rec := recordByID(t, buildIPLedger(t, db), ids["advisor_first"])

	if !hasCode(rec, "IP-B06") {
		t.Fatalf("advisor-first record must raise IP-B06, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Fatal("advisor-first record must not be citable")
	}
	if !strings.Contains(rec.Findings[0].Rule+rec.Verdict, "阻断") &&
		!strings.Contains(rec.Verdict, "阻断") {
		t.Fatalf("verdict should say the record is blocked, got %q", rec.Verdict)
	}
}

// TestIPRosterOverridesDeclaredStudentFlag is the anti-laundering guard. The
// record below *claims* the advisor is a student. If the ledger believed the
// claim, a team could route a teacher-first patent past the check simply by
// ticking a box on a different table.
func TestIPRosterOverridesDeclaredStudentFlag(t *testing.T) {
	db := newIPTestDB(t)
	_, advisorID := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "洗白测试", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610555555.5",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		// Lying on purpose: name and flag both say "student".
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(advisorID), Name: "张三", IsStudent: true},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if rec.Signatories[0].IsStudent {
		t.Fatal("roster must win over the declared student flag")
	}
	if rec.Signatories[0].Name != "陈教授" {
		t.Fatalf("roster must win over the declared name, got %q", rec.Signatories[0].Name)
	}
	if rec.Signatories[0].Source != "ROSTER" {
		t.Fatalf("source should be ROSTER, got %q", rec.Signatories[0].Source)
	}
	if !hasCode(rec, "IP-B06") {
		t.Fatal("laundered record must still be blocked")
	}
}

func TestIPOffRosterSignatoryIsMarkedDeclared(t *testing.T) {
	db := newIPTestDB(t)
	seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "外部合作方署名", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610666666.6",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, Name: "外校同学", IsStudent: true},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if rec.Signatories[0].Source != "DECLARED" {
		t.Fatalf("off-roster signatory must be labelled DECLARED, got %q", rec.Signatories[0].Source)
	}
	if !rec.Citable {
		t.Fatalf("a declared student first author is acceptable, findings=%+v", rec.Findings)
	}
}

func TestIPMissingSignatoriesIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "无署名记录", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, CertificateNo: "软著登字第 33333333 号",
		FiledAt: ptrTime(ipFiled), GrantedAt: ptrTime(ipGranted),
		Applicant: "某某大学", CertificateScan: "s.pdf", RelatedModule: "m",
	})

	rec := recordByID(t, buildIPLedger(t, db), id)
	if !hasCode(rec, "IP-B05") {
		t.Fatalf("missing signatories must raise IP-B05, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Fatal("a record nobody signed cannot be verified, so it cannot be citable")
	}
}

func TestIPDuplicateOrdinalIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	studentID, advisorID := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "署名顺序打架", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610777777.7",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(advisorID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if !hasCode(rec, "IP-B09") {
		t.Fatalf("duplicate ordinals must raise IP-B09, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Fatal("an ambiguous first author cannot be waved through")
	}
}

func TestIPSignatoriesAreSortedByOrdinal(t *testing.T) {
	db := newIPTestDB(t)
	studentID, advisorID := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "乱序录入", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610888888.8",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		// Inserted advisor-second-first: storage order must not decide the rule.
		model.IPInventor{Ordinal: 2, MemberID: ptrU64(advisorID)},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if rec.Signatories[0].Name != "张三" {
		t.Fatalf("ordinal 1 must sort first, got %q", rec.Signatories[0].Name)
	}
	if hasCode(rec, "IP-B06") {
		t.Fatal("student is genuinely first author; must not be blocked")
	}
}

// --- Red line 3: paperwork rules from the formal-review checklist ----------

func TestIPGrantedWithoutCertificateIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	ids := seedIPFixture(t, db)
	rec := recordByID(t, buildIPLedger(t, db), ids["no_cert"])

	if !hasCode(rec, "IP-B02") {
		t.Errorf("missing certificate number must raise IP-B02, findings=%+v", rec.Findings)
	}
	if !hasCode(rec, "IP-B03") {
		t.Errorf("missing grant date must raise IP-B03, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Error("a grant claim with no certificate is exactly what 资格审查 catches")
	}
	// The fix must be actionable, and must offer the honest alternative.
	var fix string
	for _, f := range rec.Findings {
		if f.Code == "IP-B02" {
			fix = f.Fix
		}
	}
	if !strings.Contains(fix, "已受理未授权") {
		t.Errorf("IP-B02 should suggest downgrading the stage, got fix=%q", fix)
	}
}

func TestIPAcceptedWithoutApplicationNoIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	studentID, _ := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "受理号缺失", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, FiledAt: ptrTime(ipFiled),
		Applicant: "某某大学", CertificateScan: "s.pdf",
		SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if !hasCode(rec, "IP-B04") {
		t.Fatalf("missing application number must raise IP-B04, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Fatal("without a lookup number the claim cannot be verified by a reviewer")
	}
}

func TestIPTransferredIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	ids := seedIPFixture(t, db)
	rec := recordByID(t, buildIPLedger(t, db), ids["transferred"])

	if !hasCode(rec, "IP-B01") {
		t.Fatalf("transferred IP must raise IP-B01, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Fatal("已转让的专利作品不得参赛")
	}
}

// TestIPMissingDocsStillCounts draws the line between "claim is false" and
// "folder is incomplete". Blocking a legitimate acceptance because a scan has
// not been filed yet would push teams to stop recording reality — the failure
// mode this whole subsystem exists to avoid.
func TestIPMissingDocsStillCounts(t *testing.T) {
	db := newIPTestDB(t)
	ids := seedIPFixture(t, db)
	rec := recordByID(t, buildIPLedger(t, db), ids["missing_docs"])

	if !rec.Citable {
		t.Fatalf("a sound claim with missing attachments still counts, findings=%+v", rec.Findings)
	}
	if rec.DocsComplete {
		t.Fatal("docs are not complete and must not be reported as such")
	}
	if !hasCode(rec, "IP-W02") || !hasCode(rec, "IP-W03") {
		t.Errorf("missing paperwork must be warned about, findings=%+v", rec.Findings)
	}
	if !strings.Contains(rec.Verdict, "补件") {
		t.Errorf("verdict should tell the team to fix the folder, got %q", rec.Verdict)
	}
}

func TestIPInconsistentDatesAreBlocked(t *testing.T) {
	db := newIPTestDB(t)
	studentID, _ := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "授权早于申请", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, CertificateNo: "软著登字第 44444444 号",
		FiledAt:   ptrTime(ipGranted), // filed AFTER granted
		GrantedAt: ptrTime(ipFiled),
		Applicant: "某某大学", CertificateScan: "s.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if !hasCode(rec, "IP-B07") {
		t.Fatalf("granted-before-filed must raise IP-B07, findings=%+v", rec.Findings)
	}
	if rec.Citable {
		t.Fatal("self-contradictory dates read as fabrication and must block")
	}
}

func TestIPFutureFilingDateIsBlocked(t *testing.T) {
	db := newIPTestDB(t)
	studentID, _ := seedIPRoster(t, db)
	future := time.Now().AddDate(0, 0, 30)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "申请日在未来", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202610999999.9",
		FiledAt: ptrTime(future), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if !hasCode(rec, "IP-B08") {
		t.Fatalf("future filing date must raise IP-B08, findings=%+v", rec.Findings)
	}
}

func TestIPCertificateWithoutGrantedStageWarns(t *testing.T) {
	db := newIPTestDB(t)
	studentID, _ := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "状态没跟上", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageAccepted, ApplicationNo: "2026SR001234",
		CertificateNo: "软著登字第 55555555 号",
		FiledAt:       ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if !hasCode(rec, "IP-W04") {
		t.Fatalf("certificate present but stage not GRANTED must warn, findings=%+v", rec.Findings)
	}
	// A stale stage is a bookkeeping lag, not a lie — it must not block.
	if !rec.Citable {
		t.Fatal("a stale stage should warn, not disqualify")
	}
}

// --- Honesty about failures and limits -------------------------------------

func TestIPRejectedRecordsAreKeptButNotCounted(t *testing.T) {
	db := newIPTestDB(t)
	ids := seedIPFixture(t, db)
	ledger := buildIPLedger(t, db)
	rec := recordByID(t, ledger, ids["rejected"])

	if rec.Citable {
		t.Error("a rejected application is not evidence")
	}
	if !hasCode(rec, "IP-I01") {
		t.Errorf("rejected records should carry an INFO note, findings=%+v", rec.Findings)
	}
	// It must still be visible: deleting failures makes the ledger unauditable
	// and leaves the team unable to answer "那个专利后来怎么样了?".
	if rec.Title == "" {
		t.Error("rejected record must remain in the ledger")
	}
	for _, c := range ledger.ByKind {
		if c.Name == "发明专利" && c.Count > 1 {
			t.Errorf("ByKind counts citable records only, got 发明专利=%d", c.Count)
		}
	}
}

func TestIPVerificationChannelIsPublished(t *testing.T) {
	db := newIPTestDB(t)
	ids := seedIPFixture(t, db)
	ledger := buildIPLedger(t, db)

	sw := recordByID(t, ledger, ids["ok_copyright"])
	if !strings.Contains(sw.VerifyChannel, "版权保护中心") {
		t.Errorf("软著 should point at 中国版权保护中心, got %q", sw.VerifyChannel)
	}
	if sw.VerifyKey != "软著登字第 12345678 号" {
		t.Errorf("granted record should expose the certificate number, got %q", sw.VerifyKey)
	}

	pt := recordByID(t, ledger, ids["ok_patent"])
	if !strings.Contains(pt.VerifyChannel, "cnipa") {
		t.Errorf("专利 should point at CNIPA, got %q", pt.VerifyChannel)
	}
	if pt.VerifyKey != "202610123456.7" {
		t.Errorf("accepted record should fall back to the application number, got %q", pt.VerifyKey)
	}
}

func TestIPLedgerDeclaresRulesAndCaveats(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)
	ledger := buildIPLedger(t, db)

	if len(ledger.RuleRefs) == 0 {
		t.Fatal("the ledger must cite the rules it enforces")
	}
	joined := strings.Join(ledger.Caveats, "\n")
	if !strings.Contains(joined, "合计") {
		t.Errorf("caveats must explain why no merged total is offered, got %q", joined)
	}
	if !strings.Contains(joined, "无法验证证书真伪") {
		t.Errorf("caveats must state the tool's limits, got %q", joined)
	}
}

func TestIPActionItemsAreDedupedAndSorted(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)
	ledger := buildIPLedger(t, db)

	if len(ledger.ActionItems) == 0 {
		t.Fatal("a messy ledger must produce a fix list")
	}
	if !sort.StringsAreSorted(ledger.ActionItems) {
		t.Errorf("action items must be sorted for stable diffs: %v", ledger.ActionItems)
	}
	seen := map[string]bool{}
	for _, a := range ledger.ActionItems {
		if seen[a] {
			t.Errorf("duplicate action item: %q", a)
		}
		seen[a] = true
	}
	// INFO-level findings carry no fix and must not pollute the list.
	for _, a := range ledger.ActionItems {
		if strings.HasPrefix(a, "【"+IPLevelInfo+"】") {
			t.Errorf("INFO findings must not become action items: %q", a)
		}
	}
}

func TestIPEmptyLedgerDoesNotPanic(t *testing.T) {
	db := newIPTestDB(t)
	ledger := buildIPLedger(t, db)

	if len(ledger.Records) != 0 {
		t.Fatalf("expected empty ledger, got %d records", len(ledger.Records))
	}
	if ledger.DeclarableStatement != "暂无可作为佐证提交的知识产权成果。" {
		t.Errorf("empty ledger must say so plainly, got %q", ledger.DeclarableStatement)
	}
	if ledger.Tally.Citable != 0 {
		t.Errorf("empty ledger has nothing citable, got %d", ledger.Tally.Citable)
	}
}

func TestIPLedgerWithoutRosterFallsBackToDeclared(t *testing.T) {
	db := newIPTestDB(t)
	studentID, _ := seedIPRoster(t, db)
	addIP(t, db, model.IntellectualProperty{
		Title: "无花名册", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, CertificateNo: "软著登字第 66666666 号",
		FiledAt: ptrTime(ipFiled), GrantedAt: ptrTime(ipGranted),
		Applicant: "某某大学", CertificateScan: "s.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID), Name: "张三", IsStudent: true},
	)

	svc := NewIPService(repository.NewIntellectualPropertyRepository(db), nil)
	ledger, err := svc.BuildLedger()
	if err != nil {
		t.Fatalf("BuildLedger without roster: %v", err)
	}
	rec := ledger.Records[0]
	if rec.Signatories[0].Source != "DECLARED" {
		t.Fatalf("without a roster every signatory is DECLARED, got %q", rec.Signatories[0].Source)
	}
	if !rec.Citable {
		t.Fatalf("declared data must still be usable, findings=%+v", rec.Findings)
	}
}

func TestIPLedgerOrderIsStable(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)

	first := buildIPLedger(t, db)
	second := buildIPLedger(t, db)
	if len(first.Records) != len(second.Records) {
		t.Fatalf("record count drifted: %d vs %d", len(first.Records), len(second.Records))
	}
	for i := range first.Records {
		if first.Records[i].ID != second.Records[i].ID {
			t.Fatalf("row %d moved between builds: %d vs %d",
				i, first.Records[i].ID, second.Records[i].ID)
		}
	}
}

func TestIPUnknownKindDoesNotLoseTheRecord(t *testing.T) {
	db := newIPTestDB(t)
	studentID, _ := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "集成电路布图设计", Kind: "LAYOUT_DESIGN",
		Stage: model.IPStageGranted, CertificateNo: "BS.000001",
		FiledAt: ptrTime(ipFiled), GrantedAt: ptrTime(ipGranted),
		Applicant: "某某大学", CertificateScan: "s.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(studentID)},
	)

	rec := recordByID(t, buildIPLedger(t, db), id)
	if rec.KindLabel != "其他知识产权" {
		t.Errorf("unknown kinds fall back to a readable label, got %q", rec.KindLabel)
	}
	if !rec.Citable {
		t.Errorf("an unknown kind is not a defect, findings=%+v", rec.Findings)
	}
	// No official channel is claimed for a kind we do not know how to look up —
	// inventing a plausible-looking URL would be worse than leaving it blank.
	if rec.VerifyChannel != "" {
		t.Errorf("unknown kind must not fabricate a lookup channel, got %q", rec.VerifyChannel)
	}
}

func TestReplaceInventorsSwapsTheWholeList(t *testing.T) {
	db := newIPTestDB(t)
	studentID, advisorID := seedIPRoster(t, db)
	id := addIP(t, db, model.IntellectualProperty{
		Title: "换署名", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, ApplicationNo: "202611000000.0",
		FiledAt: ptrTime(ipFiled), Applicant: "某某大学",
		CertificateScan: "s.pdf", SupportingDocs: "d.pdf", RelatedModule: "m",
	},
		model.IPInventor{Ordinal: 1, MemberID: ptrU64(advisorID)},
	)

	repo := repository.NewIntellectualPropertyRepository(db)
	if err := repo.ReplaceInventors(id, []model.IPInventor{
		{Ordinal: 1, MemberID: ptrU64(studentID)},
		{Ordinal: 2, MemberID: ptrU64(advisorID)},
	}); err != nil {
		t.Fatalf("ReplaceInventors: %v", err)
	}

	rec := recordByID(t, buildIPLedger(t, db), id)
	if len(rec.Signatories) != 2 {
		t.Fatalf("expected 2 signatories after replace, got %d", len(rec.Signatories))
	}
	if rec.Signatories[0].Name != "张三" {
		t.Fatalf("replacement must take effect, got %q", rec.Signatories[0].Name)
	}
	if hasCode(rec, "IP-B06") {
		t.Fatal("after fixing the order the blocker must clear")
	}
}

func TestInventorsByIPIDsRejectsEmptyFanOut(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)

	repo := repository.NewIntellectualPropertyRepository(db)
	got, err := repo.InventorsByIPIDs(nil)
	if err != nil {
		t.Fatalf("InventorsByIPIDs(nil): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("an empty id list must not fan out to the whole table, got %d groups", len(got))
	}
}

// ------------------------------------------------ evidence-package sheet ---

// newEvidenceWithIP wires a full evidence service against the IP fixture so
// the sheet-十 assertions run through the real export path rather than a
// hand-rolled stub. A rendering bug that only shows up inside BuildPackage is
// exactly the kind of thing nobody notices until the ZIP is already emailed.
func newEvidenceWithIP(db *gorm.DB, withIP bool) *EvidenceService {
	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)
	if withIP {
		svc = svc.WithIP(newIPService(db))
	}
	return svc
}

// readIPPackage builds the package and returns the flattened sheet-十 text
// plus the companion markdown.
func readIPPackage(t *testing.T, db *gorm.DB) (flat, md string, sheets []string) {
	t.Helper()
	pkg, err := newEvidenceWithIP(db, true).BuildPackage(ipFiled, ipGranted, "挑战杯")
	if err != nil {
		t.Fatalf("BuildPackage: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	var xlsx []byte
	for _, f := range zr.File {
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
		case "知识产权佐证说明.md":
			md = string(data)
		}
	}
	if xlsx == nil {
		t.Fatal("workbook missing from package")
	}
	wb, err := excelize.OpenReader(bytes.NewReader(xlsx))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	t.Cleanup(func() { _ = wb.Close() })

	sheets = wb.GetSheetList()
	const sheet = "十、知识产权佐证台账"
	if idx, _ := wb.GetSheetIndex(sheet); idx < 0 {
		t.Fatalf("sheet %q missing; sheets: %v", sheet, sheets)
	}
	rows, err := wb.GetRows(sheet)
	if err != nil {
		t.Fatalf("read sheet: %v", err)
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Join(r, "|"))
		b.WriteString("\n")
	}
	return b.String(), md, sheets
}

func TestEvidencePackageCarriesIPSheet(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)

	flat, md, _ := readIPPackage(t, db)

	if md == "" {
		t.Fatal("知识产权佐证说明.md missing from the package")
	}
	// The companion note must carry the rules and the limits, not just a table
	// dump — a judge reading only the note should still know what it can and
	// cannot prove.
	for _, must := range []string{"形式审查", "第一作者", "已转让", "不能证明", "证书真伪"} {
		if !strings.Contains(md, must) {
			t.Errorf("ip markdown missing %q", must)
		}
	}

	// Every record must appear, including the flawed ones.
	for _, title := range []string{
		"塑链回收智能调度系统 V1.0",
		"基于视觉的废塑料材质识别方法",
		"一种废塑料分拣装置",
		"塑料再生碳减排核算方法",
		"塑链存证中间件 V1.0",
	} {
		if !strings.Contains(flat, title) {
			t.Errorf("record %q missing from sheet 十", title)
		}
	}

	// Blockers must be printed next to the record they belong to. Exporting a
	// clean-looking row for a transferred patent is worse than not exporting
	// it at all.
	for _, code := range []string{"IP-B01", "IP-B02", "IP-B06"} {
		if !strings.Contains(flat, code) {
			t.Errorf("finding code %q did not reach sheet 十", code)
		}
	}

	// The official verification channel is the whole point of the "可自查"
	// promise; if it does not survive the export the promise is empty.
	if !strings.Contains(flat, "中国版权保护中心") || !strings.Contains(flat, "国家知识产权局") {
		t.Error("official verification channels missing from sheet 十")
	}

	// Signature order must be readable as an ordered list, otherwise the
	// 第一作者 rule cannot be checked by a human reading the export.
	if !strings.Contains(flat, "1.张三(学生)") {
		t.Errorf("ordered signatories missing from sheet 十:\n%s", flat)
	}

	// 口径 / 依据 / 边界 三段声明必须随表走。
	for _, must := range []string{"【口径声明】", "【校验依据】", "【本页不能证明什么】"} {
		if !strings.Contains(flat, must) {
			t.Errorf("declaration block %q missing from sheet 十", must)
		}
	}
}

// TestEvidencePackageIPSheetNeverPrintsAMergedTotal is the export-side half of
// the red line guarded structurally by TestIPTallyHasNoMergedTotalField.
//
// The failure mode is specific and very common: a team sees "知识产权 8 项" in
// an export, pastes it onto a slide, and a judge asks "这 8 项里几项拿到证书".
// The only safe answer is to never produce that number in the first place.
func TestEvidencePackageIPSheetNeverPrintsAMergedTotal(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)

	flat, md, _ := readIPPackage(t, db)

	// The ban is on the *number*, not on the words. Both artefacts explicitly
	// explain why no merged figure is given ("为什么不给「知识产权合计 N 项」"),
	// so a naive substring ban would forbid the explanation along with the
	// thing it explains. What must never appear is a merged label carrying an
	// actual digit.
	merged := regexp.MustCompile(`(知识产权合计|知识产权总数|成果合计|累计知识产权|共获得知识产权)[^\n|]{0,8}\d`)
	if m := merged.FindString(flat); m != "" {
		t.Errorf("sheet 十 leaked a merged headline figure: %q", m)
	}
	if m := merged.FindString(md); m != "" {
		t.Errorf("ip markdown leaked a merged headline figure: %q", m)
	}

	// …and the refusal must be stated out loud. A silent omission looks like
	// an oversight; a declared one is a defensible methodology choice, and it
	// is what stops a teammate from "helpfully" adding the total back later.
	if !strings.Contains(md, "知识产权合计") {
		t.Error("markdown must explain why no merged total is given")
	}
	if !strings.Contains(flat, "合并计数") {
		t.Error("sheet 十 must carry the no-merged-total caveat in its 口径声明")
	}

	// And the per-stage breakdown must actually be there — absence of a total
	// only helps if the honest version is present.
	for _, must := range []string{"已授权", "已受理未授权", "已提交未受理", "撰写中", "已驳回或撤回"} {
		if !strings.Contains(flat, must) {
			t.Errorf("per-stage tally missing %q from sheet 十", must)
		}
	}
}

func TestEvidencePackageOmitsIPSheetWhenUnwired(t *testing.T) {
	db := newIPTestDB(t)
	seedIPFixture(t, db)

	pkg, err := newEvidenceWithIP(db, false).BuildPackage(ipFiled, ipGranted, "挑战杯")
	if err != nil {
		t.Fatalf("BuildPackage: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "知识产权佐证说明.md" {
			t.Fatal("ip note present despite the collaborator being nil")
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
			if strings.Contains(s, "知识产权佐证") {
				t.Fatalf("sheet %q rendered without an IP service", s)
			}
		}
	}
}

// TestEvidencePackageIPSheetSurvivesAnEmptyLedger guards the deliberate
// asymmetry with the talent sheet: an empty roster is a fixture bug, but an
// empty IP ledger is a *defensible statement* ("我们暂无已授权成果")。So the
// sheet is still written, with zeros, instead of silently vanishing and
// leaving a judge to wonder whether the team is hiding something.
func TestEvidencePackageIPSheetSurvivesAnEmptyLedger(t *testing.T) {
	db := newIPTestDB(t)

	flat, md, _ := readIPPackage(t, db)
	if md == "" {
		t.Fatal("empty ledger must still ship its companion note")
	}
	if !strings.Contains(flat, "已授权 0 项") {
		t.Errorf("empty ledger should state zero explicitly, got:\n%s", flat)
	}
}
