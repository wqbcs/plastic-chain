package service

import (
	"archive/zip"
	"bytes"
	"io"
	"reflect"
	"regexp"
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

// The S4 fixture is deliberately adversarial. A ledger where every stamped
// document happens to agree with the platform proves only that the fixture
// was written by the same person as the assertion. What matters is whether
// the engine catches the documents a team would otherwise submit without
// noticing — the back-dated certificate, the 吨/kg unit slip, the 媒体报道
// nobody can find, the point-scoped 参与人数 that double-counts.

// Fixed dates keep the scope windows deterministic. Orders land inside
// [evWinStart, evWinEnd]; the out-of-window order must never contribute.
var (
	evWinStart  = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	evWinEnd    = time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	evOrderAt   = time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	evOutsideAt = time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	evIssuedAt  = time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC)
)

// Platform truth for the fixture, derived from seedCoverageData:
//
//	point 1: verified 16kg / 8kg carbon / 2 verified / 3 orders
//	point 2: 4kg / 2kg / 1 / 1
//	point 3: 8kg / 4kg / 1 / 1
//	point 4: 2kg / 1kg / 1 / 1
//	point 5: only an out-of-window order → contributes nothing
//
// platform-wide in-window: 30kg 核证重量, 15kg 减碳, 5 核证订单, 6 订单总数,
// 3 去重贡献者, 5 回收点.
const (
	evPlatformWeightKg = 30.0
	evPointOneWeightKg = 16.0
)

func newEvReconTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.ExternalEvidence{},
		&model.User{},
		&model.RecoveryPoint{},
		&model.RecyclingOrder{},
		&model.CertRecord{},
		&model.PointsTransaction{},
		&model.CarbonEquivalence{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seedCoverageData(t, db, evOrderAt, evOutsideAt)
	return db
}

func newEvReconService(db *gorm.DB) *ExternalEvidenceService {
	return NewExternalEvidenceService(
		repository.NewExternalEvidenceRepository(db),
		NewCoverageService(repository.NewRecoveryPointRepository(db)),
		repository.NewRecyclingOrderRepository(db),
	)
}

// seedEvidenceDocs plants one document per failure mode plus two clean ones.
func seedEvidenceDocs(t *testing.T, db *gorm.DB) {
	t.Helper()
	future := time.Now().AddDate(0, 0, 30)
	backDated := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	docs := []model.ExternalEvidence{
		{ // 1 — clean, point-scoped, matches exactly
			Kind: model.EvidenceKindOrgCertificate, Title: "浙大紫金港回收量证明",
			Issuer: "浙江大学后勤集团", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 16, ClaimUnit: "kg",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd, ScopePointIDs: "1",
			ScanFile: "/evidence/zju.pdf",
		},
		{ // 2 — 吨 slipped in where the platform counts kg: 3吨 vs 30kg
			Kind: model.EvidenceKindPilotReport, Title: "校园试点阶段报告",
			Issuer: "校团委", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 3, ClaimUnit: "吨",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd,
			ScanFile: "/evidence/pilot.pdf",
		},
		{ // 3 — conservative: 20kg claimed against 30kg
			Kind: model.EvidenceKindPilotReport, Title: "社区试点小结",
			Issuer: "街道办", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 20, ClaimUnit: "kg",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd,
			ScanFile: "/evidence/community.pdf",
		},
		{ // 4 — honest qualitative coverage, nothing to reconcile
			Kind: model.EvidenceKindMediaReport, Title: "本地日报专题报道",
			Issuer: "杭州日报", IssuedAt: &evIssuedAt,
			PublicURL: "https://example.com/report", ScanFile: "/evidence/paper.jpg",
		},
		{ // 5 — media with neither link nor scan: unprovable
			Kind: model.EvidenceKindMediaReport, Title: "某电视台采访",
			Issuer: "某电视台", IssuedAt: &evIssuedAt,
		},
		{ // 6 — stamped before the period it reports on
			Kind: model.EvidenceKindOrgCertificate, Title: "倒签的单位证明",
			Issuer: "某合作单位", IssuedAt: &backDated,
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 30, ClaimUnit: "kg",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd,
			ScanFile: "/evidence/backdated.pdf",
		},
		{ // 7 — unit nobody can convert
			Kind: model.EvidenceKindOrgCertificate, Title: "按车计量的回收证明",
			Issuer: "环卫所", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 4, ClaimUnit: "车",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd,
			ScanFile: "/evidence/truck.pdf",
		},
		{ // 8 — point-scoped participants: not summable without double-counting
			Kind: model.EvidenceKindOrgCertificate, Title: "两个点位的参与人数证明",
			Issuer: "校学工部", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricParticipants, ClaimValue: 5, ClaimUnit: "人",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd, ScopePointIDs: "1,2",
			ScanFile: "/evidence/participants.pdf",
		},
		{ // 9 — counting the stations that define the scope: circular
			Kind: model.EvidenceKindOrgCertificate, Title: "点位数量证明",
			Issuer: "校后勤", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricPoints, ClaimValue: 2, ClaimUnit: "个",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd, ScopePointIDs: "1,2",
			ScanFile: "/evidence/points.pdf",
		},
		{ // 10 — carries a phone number, must not travel in the ZIP
			Kind: model.EvidenceKindUserTestimony, Title: "受益居民手写证明",
			Issuer: "王女士", IssuedAt: &evIssuedAt,
			ScanFile: "/evidence/testimony.jpg", Confidential: true,
		},
		{ // 11 — a number with no scope whatsoever
			Kind: model.EvidenceKindOther, Title: "无口径的数字材料",
			Issuer: "某机构", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricVerifiedOrders, ClaimValue: 100, ClaimUnit: "单",
			ScanFile: "/evidence/nostatement.pdf",
		},
		{ // 12 — issued in the future
			Kind: model.EvidenceKindAward, Title: "未来日期的表彰",
			Issuer: "某协会", IssuedAt: &future,
			ScanFile: "/evidence/award.pdf",
		},
		{ // 13 — references a station that does not exist
			Kind: model.EvidenceKindOrgCertificate, Title: "引用了不存在点位的证明",
			Issuer: "某单位", IssuedAt: &evIssuedAt,
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 10, ClaimUnit: "kg",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd, ScopePointIDs: "1,999",
			ScanFile: "/evidence/ghost.pdf",
		},
		{ // 14 — unsigned and unscanned partner agreement
			Kind: model.EvidenceKindPartnerAgreement, Title: "未署名的合作意向书",
			IssuedAt: &evIssuedAt,
		},
		{ // 15 — undated, open-ended, and the number happens to be right.
			// This is the trap: 30kg IS the platform's in-window figure, so a
			// window defaulted to "today" would stamp it 一致 and hand the team
			// an unearned green row. The period was never declared, so the
			// engine must refuse rather than accept a flattering coincidence.
			Kind: model.EvidenceKindOrgCertificate, Title: "无出具日期的回收量证明",
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 30, ClaimUnit: "kg",
			ScopeStart: &evWinStart,
			Issuer:     "某无日期单位", ScanFile: "/evidence/undated.pdf",
		},
		{ // 16 — doc 6 with the date deleted. If clearing 出具日期 made the
			// back-dating blocker disappear without a trace, EV-B02 would be
			// opt-out. The period is declared here, so reconciliation proceeds
			// normally — but the missing date must still surface.
			Kind: model.EvidenceKindOrgCertificate, Title: "抹掉日期的单位证明",
			ClaimMetric: model.EvidenceMetricWeightKg, ClaimValue: 30, ClaimUnit: "kg",
			ScopeStart: &evWinStart, ScopeEnd: &evWinEnd,
			Issuer: "某合作单位", ScanFile: "/evidence/dateless.pdf",
		},
	}
	if err := db.Create(&docs).Error; err != nil {
		t.Fatalf("seed evidence docs: %v", err)
	}
}

func buildEvLedger(t *testing.T) *ExternalEvidenceLedger {
	t.Helper()
	db := newEvReconTestDB(t)
	seedEvidenceDocs(t, db)
	l, err := newEvReconService(db).BuildLedger()
	if err != nil {
		t.Fatalf("BuildLedger: %v", err)
	}
	return l
}

func evRecord(t *testing.T, l *ExternalEvidenceLedger, title string) EvidenceRecord {
	t.Helper()
	for _, r := range l.Records {
		if r.Title == title {
			return r
		}
	}
	t.Fatalf("record %q not found", title)
	return EvidenceRecord{}
}

func evHasCode(r EvidenceRecord, code string) bool {
	for _, f := range r.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------ reconciliation

func TestReconMatchesAPointScopedCertificate(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "浙大紫金港回收量证明")

	if r.Outcome != ReconMatch {
		t.Errorf("Outcome = %s, want %s (findings: %+v)", r.Outcome, ReconMatch, r.Findings)
	}
	if r.PlatformValue != evPointOneWeightKg {
		t.Errorf("PlatformValue = %v, want %v", r.PlatformValue, evPointOneWeightKg)
	}
	// The point-scoped baseline must come from the same aggregation sheet 六
	// prints, otherwise the workbook can contradict itself.
	if !strings.Contains(r.CrossRef, "第六页") {
		t.Errorf("CrossRef = %q, want a pointer to 第六页", r.CrossRef)
	}
	if r.ComputedAt.IsZero() {
		t.Error("ComputedAt is zero — without a snapshot the 30-day challenge window cannot be answered")
	}
	if !strings.Contains(r.Formula, "点位[1]") {
		t.Errorf("Formula = %q, want the point list disclosed", r.Formula)
	}
}

// A 吨/kg slip is the single most common way a stamped document ends up
// claiming 100× the truth. It must be a BLOCKER, not a rounding note.
func TestReconFlagsOverstatementAsBlocker(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "校园试点阶段报告")

	if r.Outcome != ReconOverstated {
		t.Fatalf("Outcome = %s, want %s", r.Outcome, ReconOverstated)
	}
	if !evHasCode(r, "EV-B01") {
		t.Errorf("missing EV-B01; findings = %+v", r.Findings)
	}
	if !hasEvLevel(r.Findings, EvLevelBlocker) {
		t.Error("overstatement must be a BLOCKER — 章程第二十五条 calls it 伪造证明材料")
	}
	if r.PlatformValue != evPlatformWeightKg {
		t.Errorf("PlatformValue = %v, want %v", r.PlatformValue, evPlatformWeightKg)
	}
	// 3 吨 must have been converted to 3000 kg before comparison.
	if r.DeltaPct < 90 {
		t.Errorf("DeltaPct = %v, want ~99 (3000kg vs 30kg) — unit conversion likely skipped", r.DeltaPct)
	}
	if !strings.Contains(r.Verdict, "阻断") {
		t.Errorf("Verdict = %q, want it to read as blocking", r.Verdict)
	}
}

// Understating is conservative and survives scrutiny. Treating it with the
// same severity as overstatement would train the team to ignore the column.
func TestReconTreatsUnderstatementAsWarnNotBlocker(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "社区试点小结")

	if r.Outcome != ReconUnderstated {
		t.Fatalf("Outcome = %s, want %s", r.Outcome, ReconUnderstated)
	}
	if hasEvLevel(r.Findings, EvLevelBlocker) {
		t.Errorf("understatement must not block; findings = %+v", r.Findings)
	}
	if !evHasCode(r, "EV-W02") {
		t.Errorf("missing EV-W02; findings = %+v", r.Findings)
	}
	if !strings.Contains(r.Verdict, "可提交") {
		t.Errorf("Verdict = %q, want it to allow submission", r.Verdict)
	}
}

// 定性佐证 and 无法核对 are different things. A media report with no figures
// is legitimate evidence, and filing it under "无法核对" would flag honest
// material as suspect.
func TestQualitativeEvidenceIsNotFiledAsUnverifiable(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "本地日报专题报道")

	if r.Outcome != ReconQualitative {
		t.Errorf("Outcome = %s, want %s", r.Outcome, ReconQualitative)
	}
	if hasEvLevel(r.Findings, EvLevelBlocker) || hasEvLevel(r.Findings, EvLevelWarn) {
		t.Errorf("clean qualitative evidence must raise nothing above INFO; got %+v", r.Findings)
	}
	if !evHasCode(r, "EV-I01") {
		t.Errorf("missing EV-I01; findings = %+v", r.Findings)
	}
}

func TestUnprovableMediaReportBlocks(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "某电视台采访")

	if !evHasCode(r, "EV-B04") {
		t.Errorf("missing EV-B04; findings = %+v", r.Findings)
	}
	if !hasEvLevel(r.Findings, EvLevelBlocker) {
		t.Error("a media report with no link and no scan cannot be proved to exist")
	}
}

// A document cannot report on a period that had not finished when it was
// stamped — this is the exact shape of 伪造证明材料.
func TestBackDatedCertificateBlocks(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "倒签的单位证明")

	if !evHasCode(r, "EV-B02") {
		t.Errorf("missing EV-B02; findings = %+v", r.Findings)
	}
	if !hasEvLevel(r.Findings, EvLevelBlocker) {
		t.Error("back-dated certificate must block")
	}
	// This document's number happens to agree with the platform. A numeric
	// match must not launder the paperwork defect — a certificate stamped
	// before the period it reports on is still 伪造证明材料 however accurate
	// its figure turns out to be.
	if r.Outcome != ReconMatch {
		t.Fatalf("fixture drift: Outcome = %s, want %s", r.Outcome, ReconMatch)
	}
	if !strings.Contains(r.Verdict, "阻断") {
		t.Errorf("Verdict = %q — a matching number must not override a blocker", r.Verdict)
	}
}

// Guessing ×1 for an unrecognised unit is how a reconciler manufactures a
// false "一致" verdict.
func TestUnknownUnitYieldsUnverifiableNotAGuess(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "按车计量的回收证明")

	if r.Outcome != ReconUnverifiable {
		t.Errorf("Outcome = %s, want %s", r.Outcome, ReconUnverifiable)
	}
	if !evHasCode(r, "EV-W03") {
		t.Errorf("missing EV-W03; findings = %+v", r.Findings)
	}
	if r.PlatformValue != 0 {
		t.Errorf("PlatformValue = %v, want 0 — no baseline may be published for an unconvertible claim", r.PlatformValue)
	}
	if !strings.Contains(r.Formula, "拒绝") {
		t.Errorf("Formula = %q, want it to state the refusal to guess", r.Formula)
	}
}

// The same refusal, applied to time instead of units. An undated document with
// no declared period end leaves the engine free to pick the window, and every
// available choice is biased the same way: platform cumulative figures only
// grow, so a later assumed end always makes an inflated claim look better.
//
// The fixture makes the temptation explicit — 30kg IS the platform's figure, so
// a defaulted window would have produced a clean 一致 row. Accepting it would
// mean the engine rewards deleting a field.
func TestUndatedOpenEndedClaimIsNotReconciledAgainstAGuessedWindow(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "无出具日期的回收量证明")

	if r.Outcome != ReconUnverifiable {
		t.Errorf("Outcome = %s, want %s — the period was never declared, so a matching number is a coincidence, not a reconciliation",
			r.Outcome, ReconUnverifiable)
	}
	if r.Outcome == ReconMatch {
		t.Error("an undated claim was stamped 一致; omitting 出具日期 must never be the cheapest route to a green row")
	}
	if !evHasCode(r, "EV-W06") {
		t.Errorf("missing EV-W06; findings = %+v", r.Findings)
	}
	if r.PlatformValue != 0 {
		t.Errorf("PlatformValue = %v, want 0 — publishing a baseline implies a window the document never claimed", r.PlatformValue)
	}
	// The reader has to be told which of the two figures is missing, otherwise
	// 无法核对 reads as a platform defect rather than a paperwork one.
	if !strings.Contains(r.Formula, "出具日期") {
		t.Errorf("Formula = %q, want it to name the missing field", r.Formula)
	}
}

// A rule that can be switched off by clearing a field is not a rule. Doc 16 is
// doc 6 (the back-dated certificate) with 出具日期 deleted: the period is still
// declared, so the numbers still reconcile, but the deletion must leave a mark
// rather than buying a silently clean row.
func TestDeletingTheIssueDateDoesNotBuySilence(t *testing.T) {
	l := buildEvLedger(t)
	dateless := evRecord(t, l, "抹掉日期的单位证明")

	if dateless.Outcome != ReconMatch {
		t.Errorf("Outcome = %s, want %s — the period is declared here, so the figures are comparable",
			dateless.Outcome, ReconMatch)
	}
	if !evHasCode(dateless, "EV-W06") {
		t.Errorf("clearing 出具日期 produced no finding at all; findings = %+v", dateless.Findings)
	}
	// EV-B02 relies on 出具日期. Losing the blocker is unavoidable — silently
	// losing it is not, and the warning has to say so in as many words.
	var w06 string
	for _, f := range dateless.Findings {
		if f.Code == "EV-W06" {
			w06 = f.Message
		}
	}
	if !strings.Contains(w06, "倒签") {
		t.Errorf("EV-W06 message = %q, want it to disclose that the back-dating check is disabled", w06)
	}

	// Contrast: the dated twin still trips the blocker. If this ever goes quiet
	// the test above would keep passing while protecting nothing.
	dated := evRecord(t, l, "倒签的单位证明")
	if !evHasCode(dated, "EV-B02") {
		t.Errorf("control record lost EV-B02; findings = %+v", dated.Findings)
	}
}

// Per-point contributor counts de-duplicate inside each point, so summing
// them inflates the figure. Publishing the inflated sum would hand a judge a
// number literally larger than the truth.
func TestPointScopedParticipantsRefusesToSum(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "两个点位的参与人数证明")

	if r.Outcome != ReconUnverifiable {
		t.Errorf("Outcome = %s, want %s", r.Outcome, ReconUnverifiable)
	}
	if r.PlatformValue != 0 {
		t.Errorf("PlatformValue = %v, want 0 — a summed per-point head count double-counts", r.PlatformValue)
	}
	if !strings.Contains(r.Formula, "不可加总") {
		t.Errorf("Formula = %q, want the double-counting reason spelled out", r.Formula)
	}
}

func TestPointScopedPointCountIsRejectedAsCircular(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "点位数量证明")

	if r.Outcome != ReconUnverifiable {
		t.Errorf("Outcome = %s, want %s", r.Outcome, ReconUnverifiable)
	}
	if !strings.Contains(r.Formula, "自证循环") {
		t.Errorf("Formula = %q, want the circularity called out", r.Formula)
	}
}

// A partial baseline compared against a full claim always looks like
// overstatement. Reporting 无法核对 keeps the team hunting the real problem.
func TestMissingStationYieldsUnverifiableRatherThanAPhantomGap(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "引用了不存在点位的证明")

	if r.Outcome != ReconUnverifiable {
		t.Errorf("Outcome = %s, want %s (a partial baseline must not be compared)", r.Outcome, ReconUnverifiable)
	}
	if !evHasCode(r, "EV-W07") {
		t.Errorf("missing EV-W07; findings = %+v", r.Findings)
	}
}

func TestClaimWithNoScopeAtAllBlocks(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "无口径的数字材料")

	if !evHasCode(r, "EV-B03") {
		t.Errorf("missing EV-B03; findings = %+v", r.Findings)
	}
	if !hasEvLevel(r.Findings, EvLevelBlocker) {
		t.Error("无来源、无口径的数字 must block — 评审按编造处理")
	}
}

func TestFutureIssueDateBlocks(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "未来日期的表彰")

	if !evHasCode(r, "EV-B06") {
		t.Errorf("missing EV-B06; findings = %+v", r.Findings)
	}
}

func TestUnsignedMaterialIsFlagged(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "未署名的合作意向书")

	if !evHasCode(r, "EV-W04") {
		t.Errorf("missing EV-W04 (no issuer); findings = %+v", r.Findings)
	}
	if !evHasCode(r, "EV-W01") {
		t.Errorf("missing EV-W01 (no scan); findings = %+v", r.Findings)
	}
}

// Hiding a confidential row would defeat the audit; exporting its path would
// leak personal data. The row stays, the path does not.
func TestConfidentialMaterialKeepsItsRowButNotItsPath(t *testing.T) {
	r := evRecord(t, buildEvLedger(t), "受益居民手写证明")

	if r.Exportable {
		t.Error("confidential material must not be marked exportable")
	}
	if strings.Contains(r.Attachment, "/evidence/") {
		t.Errorf("Attachment = %q, must not leak the file path", r.Attachment)
	}
	if !strings.Contains(r.Attachment, "另行提供") {
		t.Errorf("Attachment = %q, want the 另行提供 placeholder", r.Attachment)
	}
	if !evHasCode(r, "EV-W05") {
		t.Errorf("missing EV-W05; findings = %+v", r.Findings)
	}
}

// ------------------------------------------------------------------- ledger

// The red line mirroring S3: merging 高报 and 低报 into one "偏差" count
// destroys the only signal that matters, and folding 无法核对 into a pass
// hides the riskiest rows.
func TestReconTallyExposesNoMergedDeviationField(t *testing.T) {
	forbidden := []string{"Total", "Deviation", "Passed", "Issues", "Sum"}
	typ := reflect.TypeOf(ReconTally{})
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Name
		for _, bad := range forbidden {
			if strings.Contains(name, bad) {
				t.Errorf("ReconTally.%s reintroduces a merged bucket; "+
					"高报/低报/无法核对 must stay separate", name)
			}
		}
	}
}

func TestLedgerTallyCountsEachOutcomeSeparately(t *testing.T) {
	l := buildEvLedger(t)

	// 紫金港证明（点位级一致）+ 倒签证明（数字一致，但文书倒签另行阻断）
	// + 抹掉日期的证明（区间已声称，数字一致，仅带 EV-W06 告警）。
	// 倒签那条落在 Matched 是正确的：核对结论描述的是数字，阻断结论描述的
	// 是文书，二者刻意不互相覆盖。
	if l.Tally.Matched != 3 {
		t.Errorf("Matched = %d, want 3", l.Tally.Matched)
	}
	// 校园试点（3吨 vs 30kg）+ 无口径材料（声称 100 单，累计口径下平台 6 单）。
	if l.Tally.Overstated != 2 {
		t.Errorf("Overstated = %d, want 2", l.Tally.Overstated)
	}
	if l.Tally.Understated != 1 {
		t.Errorf("Understated = %d, want 1", l.Tally.Understated)
	}
	// 日报报道 / 电视台采访 / 手写证明 / 未来表彰 / 未署名意向书 = 5，均无数字声称。
	if l.Tally.Qualitative != 5 {
		t.Errorf("Qualitative = %d, want 5", l.Tally.Qualitative)
	}
	// 车 / 参与人数 / 点位数 / 幽灵点位 / 无出具日期且无区间末端 = 5
	if l.Tally.Unverifiable != 5 {
		t.Errorf("Unverifiable = %d, want 5", l.Tally.Unverifiable)
	}
	if l.Tally.Confidential != 1 {
		t.Errorf("Confidential = %d, want 1", l.Tally.Confidential)
	}
	// 校园试点(B01) / 电视台(B04) / 倒签(B02) / 无口径(B03+B01) / 未来日期(B06) = 5
	if l.Tally.Blocked != 5 {
		t.Errorf("Blocked = %d, want 5", l.Tally.Blocked)
	}
	// The five buckets must account for every record — a row that falls
	// through all of them would be silently missing from the summary.
	sum := l.Tally.Matched + l.Tally.Overstated + l.Tally.Understated +
		l.Tally.Unverifiable + l.Tally.Qualitative
	if sum != len(l.Records) {
		t.Errorf("outcome buckets sum to %d but there are %d records — a row is unaccounted for",
			sum, len(l.Records))
	}
}

// A statement that counts only the flattering rows is how a team asserts
// "12 份佐证材料" and then discovers on stage that three contradict the
// workbook.
func TestDeclarableStatementKeepsTheUnflatteringNumbers(t *testing.T) {
	l := buildEvLedger(t)
	s := l.DeclarableStatement

	for _, want := range []string{"无法核对", "阻断项"} {
		if !strings.Contains(s, want) {
			t.Errorf("DeclarableStatement omits %q: %s", want, s)
		}
	}
	if strings.Contains(s, "全部一致") {
		t.Errorf("DeclarableStatement overclaims: %s", s)
	}
}

func TestActionItemsAreDedupedSortedAndActionable(t *testing.T) {
	l := buildEvLedger(t)

	if len(l.ActionItems) == 0 {
		t.Fatal("a ledger this broken must produce action items")
	}
	seen := map[string]bool{}
	for i, a := range l.ActionItems {
		if seen[a] {
			t.Errorf("duplicate action item: %s", a)
		}
		seen[a] = true
		if i > 0 && l.ActionItems[i-1] > a {
			t.Errorf("action items not sorted at %d: %q > %q", i, l.ActionItems[i-1], a)
		}
		if !strings.Contains(a, "：") {
			t.Errorf("action item lacks a fix clause: %s", a)
		}
	}
	// INFO-level findings are observations, not chores.
	for _, a := range l.ActionItems {
		if strings.Contains(a, "EV-I0") {
			t.Errorf("INFO finding leaked into the todo list: %s", a)
		}
	}
}

func TestLedgerDisclosesItsOwnLimits(t *testing.T) {
	l := buildEvLedger(t)

	if len(l.RuleRefs) < 3 {
		t.Errorf("RuleRefs = %v, want the charter articles cited", l.RuleRefs)
	}
	joinedRefs := strings.Join(l.RuleRefs, " ")
	for _, want := range []string{"第二十五条", "第二十六条"} {
		if !strings.Contains(joinedRefs, want) {
			t.Errorf("RuleRefs missing %s: %v", want, l.RuleRefs)
		}
	}
	joinedCaveats := strings.Join(l.Caveats, " ")
	// The engine must not be read as authenticating seals.
	if !strings.Contains(joinedCaveats, "公章") {
		t.Errorf("Caveats must state that seals cannot be verified: %v", l.Caveats)
	}
	if !strings.Contains(joinedCaveats, "无法核对") {
		t.Errorf("Caveats must explain that 无法核对 ≠ 已通过: %v", l.Caveats)
	}
}

func TestEmptyLedgerSaysSoInsteadOfClaimingSuccess(t *testing.T) {
	db := newEvReconTestDB(t)
	l, err := newEvReconService(db).BuildLedger()
	if err != nil {
		t.Fatalf("BuildLedger: %v", err)
	}
	if len(l.Records) != 0 {
		t.Fatalf("Records = %d, want 0", len(l.Records))
	}
	if !strings.Contains(l.DeclarableStatement, "暂未归集") {
		t.Errorf("DeclarableStatement = %q, want an honest empty statement", l.DeclarableStatement)
	}
}

// ------------------------------------------------------------------- units

func TestNormalizeUnitRefusesToGuess(t *testing.T) {
	cases := []struct {
		metric, unit string
		want         float64
		ok           bool
	}{
		{model.EvidenceMetricWeightKg, "kg", 1, true},
		{model.EvidenceMetricWeightKg, "吨", 1000, true},
		{model.EvidenceMetricWeightKg, "克", 0.001, true},
		{model.EvidenceMetricWeightKg, "", 0, false},  // blank ≠ kg
		{model.EvidenceMetricWeightKg, "车", 0, false}, // no fallback
		{model.EvidenceMetricCarbonKg, "t", 1000, true},
		{model.EvidenceMetricVerifiedOrders, "单", 1, true},
		{model.EvidenceMetricVerifiedOrders, "", 1, true}, // countables may omit
		{model.EvidenceMetricVerifiedOrders, "吨", 0, false},
	}
	for _, c := range cases {
		got, ok := normalizeUnit(c.metric, c.unit)
		if ok != c.ok || got != c.want {
			t.Errorf("normalizeUnit(%s, %q) = (%v, %v), want (%v, %v)",
				c.metric, c.unit, got, ok, c.want, c.ok)
		}
	}
}

func TestCompareClaimHonoursTolerance(t *testing.T) {
	cases := []struct {
		claim, platform float64
		want            string
	}{
		{100, 100, ReconMatch},
		{101, 100, ReconMatch}, // within ±2%
		{103, 100, ReconOverstated},
		{97, 100, ReconUnderstated},
		{0, 0, ReconMatch},
		{5, 0, ReconOverstated}, // no denominator, but direction is clear
	}
	for _, c := range cases {
		got, _ := compareClaim(c.claim, c.platform)
		if got != c.want {
			t.Errorf("compareClaim(%v, %v) = %s, want %s", c.claim, c.platform, got, c.want)
		}
	}
}

func TestParsePointIDsDropsGarbageWithoutWideningScope(t *testing.T) {
	ids, ok := parsePointIDs("3, 1，abc; 1 ；2")
	if !ok {
		t.Fatal("expected a scoped result")
	}
	if got := joinIDs(ids); got != "1,2,3" {
		t.Errorf("joinIDs = %q, want \"1,2,3\" (deduped + sorted)", got)
	}
	// All-garbage must NOT read as "platform-wide" — that would compare a
	// unit's certificate against national totals.
	if _, ok := parsePointIDs("abc, 0, -1"); ok {
		t.Error("all-garbage scope must not resolve to a point list")
	}
}

// ---------------------------------------------------------------------- e2e

func newEvidenceWithRecon(db *gorm.DB, withRecon bool) *EvidenceService {
	svc := NewEvidenceService(
		repository.NewRecyclingOrderRepository(db),
		repository.NewCertRecordRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
	)
	if withRecon {
		svc = svc.WithEvidence(newEvReconService(db))
	}
	return svc
}

func readReconPackage(t *testing.T, db *gorm.DB) (flat, md string, sheets []string) {
	t.Helper()
	pkg, err := newEvidenceWithRecon(db, true).BuildPackage(evWinStart, evWinEnd, "挑战杯")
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
		case "外部佐证核对说明.md":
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
	const sheet = "十一、外部佐证核对"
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

// TestExternalEvidenceLedger_RepoErrorPropagates pins the evidence records load
// failure contract: with a closed SQL handle ListAll fails and BuildLedger must
// return the wrapped error and a nil ledger.
func TestExternalEvidenceLedger_RepoErrorPropagates(t *testing.T) {
	db := newEvReconTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := newEvReconService(db)
	ledger, err := svc.BuildLedger()
	if err == nil {
		t.Fatal("expected evidence repo error to propagate, got nil err")
	}
	if ledger != nil {
		t.Fatal("expected nil ledger on failure")
	}
}

func TestEvidencePackageCarriesReconciliationSheet(t *testing.T) {
	db := newEvReconTestDB(t)
	seedEvidenceDocs(t, db)

	flat, md, _ := readReconPackage(t, db)

	if md == "" {
		t.Fatal("外部佐证核对说明.md missing from the package")
	}
	// Every seeded document must appear — silently dropping a broken row is
	// exactly the concealment the page exists to prevent.
	for _, title := range []string{
		"浙大紫金港回收量证明", "校园试点阶段报告", "社区试点小结",
		"本地日报专题报道", "某电视台采访", "倒签的单位证明",
		"按车计量的回收证明", "两个点位的参与人数证明", "点位数量证明",
		"受益居民手写证明", "无口径的数字材料", "未来日期的表彰",
		"引用了不存在点位的证明", "未署名的合作意向书",
	} {
		if !strings.Contains(flat, title) {
			t.Errorf("sheet 十一 missing record %q", title)
		}
	}
	// The claim, the platform figure and the verdict must all be printed —
	// a reconciliation that only prints the verdict cannot be audited.
	for _, want := range []string{"平台同口径数值", "偏差", "计算口径", "核对时间", "第六页"} {
		if !strings.Contains(flat, want) {
			t.Errorf("sheet 十一 missing column/content %q", want)
		}
	}
	// The declaration blocks.
	for _, want := range []string{"口径声明", "核对依据", "本页不能证明什么"} {
		if !strings.Contains(flat, want) {
			t.Errorf("sheet 十一 missing declaration block %q", want)
		}
	}
	if !strings.Contains(md, "第二十六条") {
		t.Error("companion note must cite the 30-day challenge window")
	}
}

// The S4 red line, mirroring S3's: the page must never print a merged
// "偏差 N 件" figure, because 低报 and 高报 are not the same risk. The
// *explanation* of why no merged figure exists must, however, be present —
// so the assertion forbids the label carrying a digit, not the words.
func TestReconSheetNeverPrintsAMergedDeviationCount(t *testing.T) {
	db := newEvReconTestDB(t)
	seedEvidenceDocs(t, db)

	flat, md, _ := readReconPackage(t, db)

	merged := regexp.MustCompile(`(偏差合计|偏差总数|不一致合计|合计偏差|共计偏差)[^\n|]{0,8}\d`)
	if m := merged.FindString(flat); m != "" {
		t.Errorf("sheet 十一 prints a merged deviation count: %q", m)
	}
	if m := merged.FindString(md); m != "" {
		t.Errorf("companion note prints a merged deviation count: %q", m)
	}
	// And the refusal must be explained rather than silently applied.
	if !strings.Contains(md, "为什么高报和低报要分开数") {
		t.Error("companion note must explain why the merged count is withheld")
	}
	if !strings.Contains(flat, "分结论计数") {
		t.Error("sheet 十一 must show the per-outcome breakdown")
	}
}

// Confidential material must be listed but its path withheld — the whole
// point of keeping the row.
func TestReconSheetListsConfidentialRowWithoutItsPath(t *testing.T) {
	db := newEvReconTestDB(t)
	seedEvidenceDocs(t, db)

	flat, _, _ := readReconPackage(t, db)

	if !strings.Contains(flat, "受益居民手写证明") {
		t.Error("confidential row must stay visible in the audit")
	}
	if strings.Contains(flat, "/evidence/testimony.jpg") {
		t.Error("confidential file path leaked into the export")
	}
}

func TestEvidencePackageOmitsReconSheetWhenUnwired(t *testing.T) {
	db := newEvReconTestDB(t)
	seedEvidenceDocs(t, db)

	pkg, err := newEvidenceWithRecon(db, false).BuildPackage(evWinStart, evWinEnd, "挑战杯")
	if err != nil {
		t.Fatalf("BuildPackage: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg.Bytes), int64(len(pkg.Bytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "外部佐证核对说明.md" {
			t.Error("companion note must not ship when the collaborator is nil")
		}
	}
}

// An empty ledger still exports: "尚未归集外部佐证" is defensible, silently
// dropping the page looks like concealment.
func TestReconSheetSurvivesAnEmptyLedger(t *testing.T) {
	db := newEvReconTestDB(t)

	flat, md, _ := readReconPackage(t, db)

	if !strings.Contains(flat, "材料名称") {
		t.Error("empty ledger must still render the header row")
	}
	if !strings.Contains(md, "暂未归集") {
		t.Errorf("companion note must state the ledger is empty: %s", md)
	}
}
