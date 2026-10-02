package service

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// ExternalEvidenceService reconciles externally-sourced supporting material
// (试点报告 / 单位盖章证明 / 媒体报道 / 用户反馈) against the platform's own
// figures.
//
// # Why this is not a document-management module
//
// Paperless-ngx, Papra and Warracker already solve upload / OCR / tagging /
// retention far better than we could, and re-implementing them would be pure
// wheel reinvention. The gap none of them fill is the question that actually
// decides a defence:
//
//	「你这份盖章证明上写的数字，和你系统导出的数字对得上吗？」
//
// 挑战杯章程第二十五条 lists 伪造证明材料 as a *severe* violation; 第二十六条
// keeps a 30-day challenge window open AFTER the award, and a confirmed
// finding strips the prize and recomputes the school's team score. A stamped
// certificate claiming 5 吨 sitting next to an evidence package exporting
// 3.2 吨 is therefore not a rounding annoyance — it is the single most
// expensive kind of mistake a team can ship.
//
// So this service does one thing: for every numeric claim printed on an
// external document, it recomputes the platform's own figure for exactly the
// scope the document speaks about, and reports agreement or divergence
// *before* submission.
//
// # Reconciliation baselines are the exported pages, on purpose
//
// Point-scoped claims reconcile against CoverageService (evidence-package
// sheet 六); platform-wide claims reconcile against the order repository
// (sheet 一). Both are the *same* aggregations the package already prints, so
// a judge cross-checking a stamped letter against the workbook can never find
// the two disagreeing. Introducing a third, private calculation here would
// recreate exactly the inconsistency this module exists to prevent.
type ExternalEvidenceService struct {
	repo     *repository.ExternalEvidenceRepository
	coverage *CoverageService
	orders   *repository.RecyclingOrderRepository
}

func NewExternalEvidenceService(
	repo *repository.ExternalEvidenceRepository,
	coverage *CoverageService,
	orders *repository.RecyclingOrderRepository,
) *ExternalEvidenceService {
	return &ExternalEvidenceService{repo: repo, coverage: coverage, orders: orders}
}

// Finding severities.
const (
	EvLevelBlocker = "BLOCKER"
	EvLevelWarn    = "WARN"
	EvLevelInfo    = "INFO"
)

// Reconciliation outcomes.
//
// Note that 无法核对 (Unverifiable) and 定性佐证 (Qualitative) are distinct.
// A 媒体报道 that praises the project without citing a figure is perfectly
// legitimate evidence that simply has nothing to reconcile; filing it under
// "无法核对" would flag honest material as suspect and train the team to
// ignore the column. A claim that *does* carry a number but whose scope
// cannot be mapped is a genuine problem and gets its own bucket.
const (
	ReconMatch        = "MATCH"        // 一致
	ReconOverstated   = "OVERSTATED"   // 材料数字高于平台 —— 危险
	ReconUnderstated  = "UNDERSTATED"  // 材料数字低于平台 —— 保守
	ReconUnverifiable = "UNVERIFIABLE" // 有数字但无法核对
	ReconQualitative  = "QUALITATIVE"  // 无数字声称
)

// evidenceRelTolerance is the relative gap below which a claim and the
// platform figure are treated as agreeing. Stamped documents round ("约 3.2
// 吨"), so demanding bit-exactness would drown the ledger in false alarms and
// the real divergences would be lost in the noise.
const evidenceRelTolerance = 0.02

// evidenceEpoch is the open lower bound used when a document says "累计" with
// no start date. It is disclosed in the formula text rather than applied
// silently — an undisclosed assumption about the period is precisely the kind
// of thing that turns a reconciliation into a second unverifiable claim.
var evidenceEpoch = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// EvFinding is one rule hit against one record.
type EvFinding struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Rule    string `json:"rule"`
	Fix     string `json:"fix"`
}

// EvidenceRecord is one external document plus its reconciliation snapshot.
//
// The snapshot fields (PlatformValue / Formula / CrossRef / ComputedAt) exist
// because 第二十六条's challenge window opens *after* the award, by which
// time the live platform figure will have moved on. Without a recorded
// figure, formula and timestamp, a team facing a challenge in week 4 cannot
// reproduce what it published in week 0 — and "the number changed because we
// kept recycling" is an explanation nobody gets to finish giving.
type EvidenceRecord struct {
	ID        uint64 `json:"id"`
	Kind      string `json:"kind"`
	KindLabel string `json:"kind_label"`
	Title     string `json:"title"`
	Issuer    string `json:"issuer"`
	IssuedAt  string `json:"issued_at"`

	ClaimMetric      string  `json:"claim_metric"`
	ClaimMetricLabel string  `json:"claim_metric_label"`
	ClaimValue       float64 `json:"claim_value"`
	ClaimUnit        string  `json:"claim_unit"`
	ClaimDisplay     string  `json:"claim_display"`

	ScopeLabel string `json:"scope_label"`

	// --- reconciliation snapshot -----------------------------------------
	Outcome         string    `json:"outcome"`
	OutcomeLabel    string    `json:"outcome_label"`
	PlatformValue   float64   `json:"platform_value"`
	PlatformDisplay string    `json:"platform_display"`
	DeltaPct        float64   `json:"delta_pct"` // (claim-platform)/platform，正=高报
	Formula         string    `json:"formula"`
	CrossRef        string    `json:"cross_ref"`
	ComputedAt      time.Time `json:"computed_at"`

	Attachment string      `json:"attachment"`
	PublicURL  string      `json:"public_url"`
	Exportable bool        `json:"exportable"`
	Findings   []EvFinding `json:"findings"`
	Verdict    string      `json:"verdict"`
	Note       string      `json:"note"`
}

// ReconTally counts outcomes.
//
// There is deliberately NO combined "已通过" or "有偏差" field. Two omissions,
// two different failure modes:
//
//   - Folding 无法核对 into a pass turns the riskiest rows invisible: an
//     unverifiable claim is the one most likely to detonate under questioning,
//     precisely because nobody checked it.
//   - Folding 高报 and 低报 into one "偏差" count destroys the only signal that
//     matters. Understating is conservative and survives scrutiny; overstating
//     is what 第二十五条 calls 伪造证明材料. They are not the same number.
type ReconTally struct {
	Matched      int `json:"matched"`
	Overstated   int `json:"overstated"`
	Understated  int `json:"understated"`
	Unverifiable int `json:"unverifiable"`
	Qualitative  int `json:"qualitative"`
	Blocked      int `json:"blocked"`
	Confidential int `json:"confidential"`
}

// KindCount is a per-kind counter rendered in a deterministic order.
type KindCount struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// ExternalEvidenceLedger is the full S4 payload.
type ExternalEvidenceLedger struct {
	GeneratedAt         time.Time        `json:"generated_at"`
	Records             []EvidenceRecord `json:"records"`
	Tally               ReconTally       `json:"tally"`
	ByKind              []KindCount      `json:"by_kind"`
	DeclarableStatement string           `json:"declarable_statement"`
	ActionItems         []string         `json:"action_items"`
	Notes               []string         `json:"notes"`
	Caveats             []string         `json:"caveats"`
	RuleRefs            []string         `json:"rule_refs"`
}

var evidenceKindLabels = map[string]string{
	model.EvidenceKindPilotReport:      "试点/落地报告",
	model.EvidenceKindOrgCertificate:   "合作单位盖章证明",
	model.EvidenceKindMediaReport:      "媒体报道",
	model.EvidenceKindUserTestimony:    "用户/受益人反馈",
	model.EvidenceKindPartnerAgreement: "合作协议/意向书",
	model.EvidenceKindAward:            "外部获奖/表彰",
	model.EvidenceKindOther:            "其他",
}

var evidenceMetricLabels = map[string]string{
	model.EvidenceMetricWeightKg:       "核证回收重量",
	model.EvidenceMetricCarbonKg:       "核证减碳量",
	model.EvidenceMetricVerifiedOrders: "核证订单数",
	model.EvidenceMetricOrders:         "订单总数",
	model.EvidenceMetricParticipants:   "参与用户数(去重)",
	model.EvidenceMetricPoints:         "回收点数量",
}

var reconLabels = map[string]string{
	ReconMatch:        "一致",
	ReconOverstated:   "材料数字高于平台",
	ReconUnderstated:  "材料数字低于平台",
	ReconUnverifiable: "无法核对",
	ReconQualitative:  "定性佐证（无数字声称）",
}

const (
	ruleCharterArt25 = "《挑战杯》章程第二十五条：不得弄虚作假，包括伪造证明材料"
	ruleCharterArt26 = "《挑战杯》章程第二十六条：获奖后保留 30 天质疑投诉期，经核查取消奖励并重算学校团体总分"
	ruleDataSource   = "评审通行要求：数据须注明来源与口径，无来源数据视为编造"
)

// BuildLedger reconciles every stored external document.
func (s *ExternalEvidenceService) BuildLedger() (*ExternalEvidenceLedger, error) {
	rows, err := s.repo.ListAll()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	ledger := &ExternalEvidenceLedger{
		GeneratedAt: now,
		Records:     make([]EvidenceRecord, 0, len(rows)),
		Notes:       evidenceNotes(),
		Caveats:     evidenceCaveats(),
		RuleRefs:    []string{ruleCharterArt25, ruleCharterArt26, ruleDataSource},
	}

	// Coverage matrices are expensive (full per-point aggregation), and
	// several documents typically quote the same period. Cache per window.
	matrixCache := map[string]*CoverageMatrix{}
	kindCounts := map[string]int{}
	actions := map[string]bool{}

	for _, row := range rows {
		rec := s.evaluate(row, now, matrixCache)
		ledger.Records = append(ledger.Records, rec)
		kindCounts[rec.Kind]++

		switch rec.Outcome {
		case ReconMatch:
			ledger.Tally.Matched++
		case ReconOverstated:
			ledger.Tally.Overstated++
		case ReconUnderstated:
			ledger.Tally.Understated++
		case ReconUnverifiable:
			ledger.Tally.Unverifiable++
		case ReconQualitative:
			ledger.Tally.Qualitative++
		}
		if hasEvLevel(rec.Findings, EvLevelBlocker) {
			ledger.Tally.Blocked++
		}
		if !rec.Exportable {
			ledger.Tally.Confidential++
		}
		for _, f := range rec.Findings {
			if f.Level != EvLevelInfo && f.Fix != "" {
				actions[fmt.Sprintf("[%s] %s：%s", f.Code, rec.Title, f.Fix)] = true
			}
		}
	}

	ledger.ByKind = sortedKindCounts(kindCounts)
	ledger.DeclarableStatement = buildEvidenceStatement(ledger)

	ledger.ActionItems = make([]string, 0, len(actions))
	for a := range actions {
		ledger.ActionItems = append(ledger.ActionItems, a)
	}
	sort.Strings(ledger.ActionItems)

	return ledger, nil
}

// evaluate reconciles one document and runs every paperwork rule against it.
func (s *ExternalEvidenceService) evaluate(
	row model.ExternalEvidence, now time.Time, cache map[string]*CoverageMatrix,
) EvidenceRecord {
	rec := EvidenceRecord{
		ID:               row.ID,
		Kind:             firstNonEmpty(row.Kind, model.EvidenceKindOther),
		KindLabel:        evLabel(evidenceKindLabels, row.Kind, "其他"),
		Title:            firstNonEmpty(row.Title, "(未命名材料)"),
		Issuer:           row.Issuer,
		IssuedAt:         formatDatePtr(row.IssuedAt),
		ClaimMetric:      row.ClaimMetric,
		ClaimMetricLabel: evLabel(evidenceMetricLabels, row.ClaimMetric, ""),
		ClaimValue:       row.ClaimValue,
		ClaimUnit:        row.ClaimUnit,
		PublicURL:        row.PublicURL,
		Exportable:       !row.Confidential,
		Note:             row.Note,
		ComputedAt:       now,
		Findings:         []EvFinding{},
	}

	rec.Attachment = row.ScanFile
	if row.Confidential {
		// The row stays visible; only the path is withheld. Dropping the row
		// would hide from the audit exactly the material most likely to be
		// challenged.
		rec.Attachment = "（涉密/含个人信息，另行提供）"
	}

	// ---- artefact-level paperwork rules ---------------------------------
	if strings.TrimSpace(row.Issuer) == "" {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W04",
			Message: "未记录出具方（盖章单位 / 媒体名称）",
			Rule:    ruleDataSource,
			Fix:     "补录出具方；无署名的证明材料在评审中不被采信",
		})
	}
	if strings.TrimSpace(row.ScanFile) == "" && !row.Confidential {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W01",
			Message: "未上传扫描件/原件",
			Rule:    ruleDataSource,
			Fix:     "补传扫描件，佐证材料清单里只有条目没有文件等于没有佐证",
		})
	}
	if row.Confidential {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W05",
			Message: "标记为涉密/含个人信息，不随导出包分发",
			Rule:    "个人信息保护 + 评审材料公开范围",
			Fix:     "确认现场答辩时能出示原件；导出包内仅保留条目与结论",
		})
	}
	if row.Kind == model.EvidenceKindMediaReport &&
		strings.TrimSpace(row.PublicURL) == "" && strings.TrimSpace(row.ScanFile) == "" {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B04",
			Message: "媒体报道既无可访问链接也无版面扫描件，无法证明其存在",
			Rule:    ruleCharterArt25,
			Fix:     "补链接或报道版面扫描件，否则从佐证清单中移除",
		})
	}
	if row.IssuedAt != nil && row.IssuedAt.After(now) {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B06",
			Message: "出具日期在未来",
			Rule:    ruleCharterArt25,
			Fix:     "修正出具日期；未来日期是录入错误或伪造，两种解释都要在提交前解决",
		})
	}

	// ---- scope + reconciliation -----------------------------------------
	if strings.TrimSpace(row.ClaimMetric) == "" {
		rec.Outcome = ReconQualitative
		rec.OutcomeLabel = reconLabels[ReconQualitative]
		rec.Formula = "本材料未声称任何数字，无需勾稽"
		rec.CrossRef = "—"
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelInfo, Code: "EV-I01",
			Message: "定性佐证，无数字可核对（这不是缺陷）",
			Rule:    ruleDataSource,
		})
		rec.Verdict = evidenceVerdict(rec)
		return rec
	}

	rec.ClaimDisplay = formatClaim(row.ClaimValue, row.ClaimUnit)
	start, end, scopeLabel, scopeErr := resolveScopeWindow(row, now)
	rec.ScopeLabel = scopeLabel

	if scopeErr != nil {
		rec.Outcome = ReconUnverifiable
		rec.OutcomeLabel = reconLabels[ReconUnverifiable]
		rec.Formula = "口径区间不可用：" + scopeErr.Error()
		rec.CrossRef = "—"
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B05",
			Message: "统计区间不合法：" + scopeErr.Error(),
			Rule:    ruleDataSource,
			Fix:     "修正材料所声称的统计起止日期",
		})
		rec.Verdict = evidenceVerdict(rec)
		return rec
	}
	if end.After(now) {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B06",
			Message: "所声称的统计区间延伸到未来",
			Rule:    ruleCharterArt25,
			Fix:     "把区间末端收到出具日期或今天之前",
		})
	}
	// A document cannot report on a period that had not finished when it was
	// stamped. This catches back-dated certificates, which is the exact shape
	// of 伪造证明材料 that 第二十五条 names.
	if row.IssuedAt != nil && row.ScopeEnd != nil && row.IssuedAt.Before(*row.ScopeEnd) {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B02",
			Message: fmt.Sprintf("出具日期 %s 早于所声称统计区间末端 %s，材料不可能覆盖尚未发生的期间",
				formatDatePtr(row.IssuedAt), formatDatePtr(row.ScopeEnd)),
			Rule: ruleCharterArt25,
			Fix:  "核对原件日期；若确为倒签，请出具方重新出具",
		})
	}
	if row.ScopeStart == nil && row.ScopeEnd == nil &&
		strings.TrimSpace(row.ScopePointIDs) == "" && strings.TrimSpace(row.ScopeNote) == "" {
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B03",
			Message: "声称了数字但没有任何口径范围（时间/点位/说明全空）",
			Rule:    ruleDataSource,
			Fix:     "补录统计区间或适用点位；无来源、无口径的数字在评审中按编造处理",
		})
	}

	// A stamped document with no issue date defeats EV-B02 outright: back-dating
	// can only be detected by comparing 出具日期 against the claimed period, so a
	// team that trips B02 could silence it by clearing the date field. A rule
	// that can be switched off by deleting a value is not a rule, so the missing
	// date is itself reportable.
	//
	// When the period end is missing too, the damage is worse than a lost check.
	// resolveScopeWindow falls back to `now`, and platform cumulative figures
	// only ever grow — so the later we pretend the document was issued, the
	// larger the baseline it gets measured against. Left alone, omitting the
	// date is the cheapest way to launder an overstatement into a match. This
	// mirrors EV-W03: where the engine does not know, it says 无法核对 instead
	// of picking the reading that flatters the claimant.
	if row.IssuedAt == nil {
		if row.ScopeEnd == nil {
			rec.Outcome = ReconUnverifiable
			rec.OutcomeLabel = reconLabels[ReconUnverifiable]
			rec.Formula = "既无出具日期也无统计区间末端，勾稽区间只能顺延至今天，属臆测，拒绝据此下一致/不一致结论"
			rec.CrossRef = "—"
			rec.Findings = append(rec.Findings, EvFinding{
				Level: EvLevelWarn, Code: "EV-W06",
				Message: "未记录出具日期，也未声称统计区间末端，无法确定材料所指期间",
				Rule:    ruleDataSource,
				Fix:     "补录出具日期（或统计截止日）；平台累计值只增不减，放任区间顺延至今天会把高报洗成一致",
			})
			rec.Verdict = evidenceVerdict(rec)
			return rec
		}
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W06",
			Message: "未记录出具日期，无法校验材料是否倒签（EV-B02 在本条上失效）",
			Rule:    ruleDataSource,
			Fix:     "补录出具日期；证明材料不写日期本身即为形式瑕疵，答辩时无法自证出具时点",
		})
	}

	factor, unitOK := normalizeUnit(row.ClaimMetric, row.ClaimUnit)
	if !unitOK {
		rec.Outcome = ReconUnverifiable
		rec.OutcomeLabel = reconLabels[ReconUnverifiable]
		rec.Formula = fmt.Sprintf("单位 %q 无法识别，拒绝按默认单位臆测换算", row.ClaimUnit)
		rec.CrossRef = "—"
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W03",
			Message: fmt.Sprintf("单位缺失或无法识别：%q", row.ClaimUnit),
			Rule:    ruleDataSource,
			Fix:     "补录单位（kg / 吨 / 项 / 人 / 个）；按默认单位猜测会造出一个假的一致结论",
		})
		rec.Verdict = evidenceVerdict(rec)
		return rec
	}
	claimInBase := row.ClaimValue * factor

	platform, formula, crossRef, reason := s.platformFigure(row, start, end, cache)
	rec.Formula = formula
	rec.CrossRef = crossRef
	if reason != "" {
		rec.Outcome = ReconUnverifiable
		rec.OutcomeLabel = reconLabels[ReconUnverifiable]
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W07",
			Message: reason,
			Rule:    ruleDataSource,
			Fix:     "改用平台可核算的口径重新表述，或在答辩材料中标注该数字来自线下统计",
		})
		rec.Verdict = evidenceVerdict(rec)
		return rec
	}

	rec.PlatformValue = platform
	rec.PlatformDisplay = formatBaseValue(row.ClaimMetric, platform)
	rec.Outcome, rec.DeltaPct = compareClaim(claimInBase, platform)
	rec.OutcomeLabel = reconLabels[rec.Outcome]

	switch rec.Outcome {
	case ReconOverstated:
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelBlocker, Code: "EV-B01",
			Message: fmt.Sprintf("材料声称 %s，平台同口径为 %s，高报 %.1f%%",
				rec.ClaimDisplay, rec.PlatformDisplay, rec.DeltaPct*100),
			Rule: ruleCharterArt25,
			Fix:  "要么请出具方按平台口径重新出具，要么在材料中改写为可核算的表述；不要带着这个差额进答辩",
		})
	case ReconUnderstated:
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelWarn, Code: "EV-W02",
			Message: fmt.Sprintf("材料声称 %s，平台同口径为 %s，低报 %.1f%%",
				rec.ClaimDisplay, rec.PlatformDisplay, -rec.DeltaPct*100),
			Rule: ruleDataSource,
			Fix:  "口径保守不扣分，但需能解释差异来源（如材料只统计了部分点位），否则仍会被追问",
		})
	case ReconMatch:
		rec.Findings = append(rec.Findings, EvFinding{
			Level: EvLevelInfo, Code: "EV-I02",
			Message: fmt.Sprintf("与平台同口径一致（偏差 %.1f%%，容差 %.0f%%）",
				rec.DeltaPct*100, evidenceRelTolerance*100),
			Rule: ruleCharterArt26,
		})
	}

	rec.Verdict = evidenceVerdict(rec)
	return rec
}

// platformFigure recomputes the platform's own number for the claimed scope.
//
// The returned reason (non-empty) means "this scope/metric combination cannot
// be computed honestly" — the caller turns that into 无法核对 rather than
// substituting a number that looks close enough.
func (s *ExternalEvidenceService) platformFigure(
	row model.ExternalEvidence, start, end time.Time, cache map[string]*CoverageMatrix,
) (value float64, formula, crossRef, reason string) {
	pointIDs, hasScope := parsePointIDs(row.ScopePointIDs)
	window := fmt.Sprintf("%s ~ %s", start.Format("2006-01-02"), end.Format("2006-01-02"))
	if row.ScopeStart == nil {
		window += "（起始未声明，按平台数据起点 " + evidenceEpoch.Format("2006-01-02") + " 取全量）"
	}

	if !hasScope {
		// Platform-wide: reconcile against the same repository calls that
		// produce sheet 一, so the two can never disagree.
		switch row.ClaimMetric {
		case model.EvidenceMetricWeightKg, model.EvidenceMetricCarbonKg:
			w, c, err := s.orders.VerifiedWeightCarbonByDateRange(start, end)
			if err != nil {
				return 0, "", "", "平台聚合失败：" + err.Error()
			}
			v := w
			name := "核证回收重量(kg)"
			if row.ClaimMetric == model.EvidenceMetricCarbonKg {
				v, name = c, "核证减碳量(kg)"
			}
			return v, fmt.Sprintf("SUM(%s) WHERE status=VERIFIED AND %s", name, window),
				"第一页「项目概况与核心指标」", ""
		case model.EvidenceMetricVerifiedOrders:
			n, err := s.orders.VerifiedCountByDateRange(start, end)
			if err != nil {
				return 0, "", "", "平台聚合失败：" + err.Error()
			}
			return float64(n), fmt.Sprintf("COUNT(订单) WHERE status=VERIFIED AND %s", window),
				"第一页「项目概况与核心指标」", ""
		case model.EvidenceMetricOrders:
			n, err := s.orders.CountByDateRange(start, end)
			if err != nil {
				return 0, "", "", "平台聚合失败：" + err.Error()
			}
			return float64(n), fmt.Sprintf("COUNT(订单) WHERE %s", window),
				"第一页「项目概况与核心指标」", ""
		case model.EvidenceMetricParticipants:
			n, err := s.orders.DistinctContributorsByDateRange(start, end)
			if err != nil {
				return 0, "", "", "平台聚合失败：" + err.Error()
			}
			return float64(n), fmt.Sprintf("COUNT(DISTINCT user_id) WHERE %s", window),
				"第一页「项目概况与核心指标」", ""
		case model.EvidenceMetricPoints:
			m, err := s.matrix(start, end, cache)
			if err != nil {
				return 0, "", "", "平台聚合失败：" + err.Error()
			}
			return float64(m.Summary.TotalPoints),
				"COUNT(回收点)（点位存量口径，与统计区间无关）",
				"第六页「区域覆盖与下沉实效」", ""
		}
		return 0, "", "", fmt.Sprintf("指标 %q 不在平台可核算范围内", row.ClaimMetric)
	}

	// Point-scoped.
	if row.ClaimMetric == model.EvidenceMetricParticipants {
		// Per-point contributor counts are de-duplicated inside each point,
		// so summing them double-counts anyone who used two stations. There
		// is no honest point-scoped participant figure available, and
		// printing the inflated sum would hand a judge a number that is
		// literally larger than the truth.
		return 0, "点位级参与人数不可加总（跨点位用户会被重复计数）", "—",
			"点位范围下的「参与用户数」无法去重核算，平台拒绝给出会高估的加总值"
	}
	if row.ClaimMetric == model.EvidenceMetricPoints {
		// Comparing "we operate 12 stations" against a list of 12 declared
		// station ids is circular — it checks our own data entry, not the
		// document.
		return 0, "以点位清单核对点位数量属于自证循环", "—",
			"该材料以点位清单界定范围，再用点位数量与之比对没有证明力，请改用重量/订单/减碳口径"
	}

	m, err := s.matrix(start, end, cache)
	if err != nil {
		return 0, "", "", "平台聚合失败：" + err.Error()
	}
	index := map[uint64]PointCoverage{}
	for _, p := range m.Points {
		index[p.PointID] = p
	}
	var missing []string
	var sum float64
	for _, id := range pointIDs {
		p, ok := index[id]
		if !ok {
			missing = append(missing, strconv.FormatUint(id, 10))
			continue
		}
		switch row.ClaimMetric {
		case model.EvidenceMetricWeightKg:
			sum += p.WeightKg
		case model.EvidenceMetricCarbonKg:
			sum += p.CarbonKg
		case model.EvidenceMetricVerifiedOrders:
			sum += float64(p.Verified)
		case model.EvidenceMetricOrders:
			sum += float64(p.Orders)
		default:
			return 0, "", "", fmt.Sprintf("指标 %q 不支持点位级核算", row.ClaimMetric)
		}
	}
	if len(missing) > 0 {
		// A partial baseline compared against a full claim always looks like
		// overstatement. Reporting 无法核对 keeps the team hunting the real
		// problem (a bad station id) instead of arguing with a phantom gap.
		return 0, "", "—", fmt.Sprintf(
			"口径引用的点位 %s 在平台不存在，基线不完整，比对结果不可信",
			strings.Join(missing, "、"))
	}
	return sum, fmt.Sprintf("SUM(%s) OVER 点位[%s] WHERE %s",
			evLabel(evidenceMetricLabels, row.ClaimMetric, row.ClaimMetric),
			joinIDs(pointIDs), window),
		"第六页「区域覆盖与下沉实效」· 回收点明细", ""
}

// matrix memoises coverage aggregation per window.
func (s *ExternalEvidenceService) matrix(
	start, end time.Time, cache map[string]*CoverageMatrix,
) (*CoverageMatrix, error) {
	key := start.Format("20060102") + "_" + end.Format("20060102")
	if m, ok := cache[key]; ok {
		return m, nil
	}
	m, err := s.coverage.BuildMatrix(start, end)
	if err != nil {
		return nil, err
	}
	cache[key] = m
	return m, nil
}

// ---------------------------------------------------------------- helpers --

// resolveScopeWindow derives the comparison period from whatever the document
// declares, defaulting the open ends in a way the formula text discloses.
func resolveScopeWindow(row model.ExternalEvidence, now time.Time) (time.Time, time.Time, string, error) {
	start := evidenceEpoch
	if row.ScopeStart != nil {
		start = *row.ScopeStart
	}
	end := now
	switch {
	case row.ScopeEnd != nil:
		end = *row.ScopeEnd
	case row.IssuedAt != nil:
		end = *row.IssuedAt
	}
	if end.Before(start) {
		return start, end, "", fmt.Errorf("区间末端 %s 早于起点 %s",
			end.Format("2006-01-02"), start.Format("2006-01-02"))
	}

	label := fmt.Sprintf("%s ~ %s", start.Format("2006-01-02"), end.Format("2006-01-02"))
	if row.ScopeStart == nil {
		label = "累计至 " + end.Format("2006-01-02")
	}
	if ids, ok := parsePointIDs(row.ScopePointIDs); ok {
		label += fmt.Sprintf("；限定点位 %s", joinIDs(ids))
	} else {
		label += "；全平台"
	}
	if n := strings.TrimSpace(row.ScopeNote); n != "" {
		label += "（" + n + "）"
	}
	return start, end, label, nil
}

// parsePointIDs reads the comma-separated scope list. Garbage entries are
// dropped rather than silently widening the scope to the whole platform,
// which would compare a unit's certificate against national totals.
func parsePointIDs(raw string) ([]uint64, bool) {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == ';' || r == '；'
	})
	out := make([]uint64, 0, len(fields))
	seen := map[uint64]bool{}
	for _, f := range fields {
		id, err := strconv.ParseUint(strings.TrimSpace(f), 10, 64)
		if err != nil || id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, len(out) > 0
}

func joinIDs(ids []uint64) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatUint(id, 10))
	}
	return strings.Join(parts, ",")
}

// normalizeUnit converts a declared unit into the platform's base unit.
//
// An unrecognised unit returns false rather than defaulting to ×1: assuming
// "5" means 5kg when the certificate said 5吨 would manufacture a 200×
// discrepancy or, worse, a false "一致" verdict.
func normalizeUnit(metric, unit string) (float64, bool) {
	u := strings.ToLower(strings.TrimSpace(unit))
	switch metric {
	case model.EvidenceMetricWeightKg, model.EvidenceMetricCarbonKg:
		switch u {
		case "kg", "千克", "公斤":
			return 1, true
		case "t", "吨", "tonne", "ton":
			return 1000, true
		case "g", "克":
			return 0.001, true
		default:
			return 0, false
		}
	default:
		switch u {
		case "", "项", "个", "单", "笔", "人", "人次", "次":
			return 1, true
		default:
			return 0, false
		}
	}
}

// compareClaim returns the outcome and the signed relative delta.
func compareClaim(claim, platform float64) (string, float64) {
	if platform == 0 {
		if claim == 0 {
			return ReconMatch, 0
		}
		// No denominator: report the direction, not a meaningless ratio.
		if claim > 0 {
			return ReconOverstated, 1
		}
		return ReconUnderstated, -1
	}
	delta := (claim - platform) / platform
	if delta > evidenceRelTolerance {
		return ReconOverstated, delta
	}
	if delta < -evidenceRelTolerance {
		return ReconUnderstated, delta
	}
	return ReconMatch, delta
}

func formatClaim(v float64, unit string) string {
	return strings.TrimSpace(fmt.Sprintf("%s %s", trimFloat(v), unit))
}

func formatBaseValue(metric string, v float64) string {
	switch metric {
	case model.EvidenceMetricWeightKg, model.EvidenceMetricCarbonKg:
		return trimFloat(v) + " kg"
	default:
		return trimFloat(v)
	}
}

func trimFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

// evidenceVerdict turns the findings into the one line a reader acts on.
func evidenceVerdict(rec EvidenceRecord) string {
	if hasEvLevel(rec.Findings, EvLevelBlocker) {
		return "阻断：提交前必须处理，否则构成资格风险"
	}
	switch rec.Outcome {
	case ReconMatch:
		return "可提交：与平台同口径一致"
	case ReconUnderstated:
		return "可提交：口径保守，需能解释差异来源"
	case ReconQualitative:
		return "可提交：定性佐证，不涉及数字勾稽"
	case ReconUnverifiable:
		return "谨慎使用：平台无法核对该数字，答辩时需自行说明来源"
	}
	if hasEvLevel(rec.Findings, EvLevelWarn) {
		return "可提交：材料待补齐"
	}
	return "可提交"
}

func hasEvLevel(fs []EvFinding, level string) bool {
	for _, f := range fs {
		if f.Level == level {
			return true
		}
	}
	return false
}

func evLabel(m map[string]string, key, fallback string) string {
	if v, ok := m[key]; ok {
		return v
	}
	if strings.TrimSpace(key) == "" {
		return fallback
	}
	return key
}

func sortedKindCounts(counts map[string]int) []KindCount {
	out := make([]KindCount, 0, len(counts))
	for k, n := range counts {
		out = append(out, KindCount{Kind: k, Label: evLabel(evidenceKindLabels, k, "其他"), Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// buildEvidenceStatement drafts the sentence a team can paste into the
// application form — including the unflattering parts.
//
// A statement that only counts the good rows is how a team ends up asserting
// "12 份佐证材料" and then discovering on stage that three of them contradict
// the workbook. The blocked and unverifiable counts stay in the sentence.
func buildEvidenceStatement(l *ExternalEvidenceLedger) string {
	total := len(l.Records)
	if total == 0 {
		return "暂未归集外部佐证材料。"
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("已归集外部佐证材料 %d 件", total))
	if len(l.ByKind) > 0 {
		parts := make([]string, 0, len(l.ByKind))
		for _, k := range l.ByKind {
			parts = append(parts, fmt.Sprintf("%s %d 件", k.Label, k.Count))
		}
		b.WriteString("（" + strings.Join(parts, "、") + "）")
	}
	b.WriteString("；")
	b.WriteString(fmt.Sprintf("其中含数字声称并与平台同口径核对一致 %d 件", l.Tally.Matched))
	if l.Tally.Understated > 0 {
		b.WriteString(fmt.Sprintf("，口径保守（低于平台数据）%d 件", l.Tally.Understated))
	}
	if l.Tally.Qualitative > 0 {
		b.WriteString(fmt.Sprintf("，定性佐证 %d 件", l.Tally.Qualitative))
	}
	if l.Tally.Unverifiable > 0 {
		b.WriteString(fmt.Sprintf("，平台无法核对 %d 件", l.Tally.Unverifiable))
	}
	if l.Tally.Blocked > 0 {
		b.WriteString(fmt.Sprintf("；另有 %d 件存在阻断项，提交前须处理", l.Tally.Blocked))
	}
	b.WriteString("。")
	return b.String()
}

func evidenceNotes() []string {
	return []string{
		"「平台同口径」指用材料自己声称的时间区间与点位范围，重新跑一遍平台聚合，而不是拿平台总量去比。",
		"点位级核对复用第六页的逐点聚合，全平台核对复用第一页的口径；本页不引入第三套算法，因此三页之间不可能互相打架。",
		"容差取 ±2%：盖章文件普遍取整（“约 3.2 吨”），零容差会把真正的偏差淹没在噪声里。",
		"每条核对都记录了平台数值、计算口径与核对时间。章程第二十六条的质疑期在获奖后 30 天开启，届时平台数字早已变化，没有快照就无法自证。",
		"高报与低报分开计数：低报是保守，高报是章程第二十五条点名的风险，二者不可合并成一个“偏差”数。",
	}
}

func evidenceCaveats() []string {
	return []string{
		"本页不能证明材料上的公章、签字或版面真实——只能证明材料所声称的数字与平台数据是否自洽。",
		"「无法核对」不等于「有问题」，也不等于「已通过」：它是一个独立结论，表示平台没有能力验证这个数字，答辩时必须由团队自行说明来源。",
		"平台绝不会用自己的数值改写材料上的数字。盖章文件白纸黑字写的是什么就是什么；发现偏差的正确处理是请出具方重新出具，而不是在导出物里悄悄对齐。",
		"标记为涉密/含个人信息的材料只在本页列出条目与结论，文件不随导出包分发。",
	}
}
