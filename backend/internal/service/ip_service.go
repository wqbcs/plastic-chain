package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// IPService builds the S3 「知识产权佐证合规台账」 — the 创新维度 (20–30% 权重)
// counterpart of the S1 data sheet.
//
// # Why a linter and not another IP manager
//
// Open-source IP portfolio managers are a solved problem: phpIP (GPL, Laravel,
// full docketing + renewal fee engine, built for patent law firms) and
// thinkphp_fastadmin_ipr (AGPL, enterprise trademark/patent/copyright library)
// both do storage, lifecycle and deadline tracking far better than anything
// worth rewriting here. Rebuilding either would be pure wheel-reinvention.
//
// But both are organised around **annuities and deadlines** — the thing a firm
// loses money on. A student team loses *points* on something neither tool has
// ever heard of: 参赛资格及形式审查. So this service borrows their stage
// vocabulary and implements the part that does not exist anywhere:
// a mechanical check of each record against the published review rules.
//
// # The rules, and where they come from
//
// 省级资格及形式审查细则 (wording near-identical across provinces; quoted from
// 第十七届"挑战杯"广东大学生课外学术科技作品竞赛遴选通知, 六.1(2)):
//
//	专利(软著)已授权或通过审核的应提供正式证书。已受理未授权的应提供受理通知书
//	和校内审查材料（需有学校科研管理部门的审核证明）或代理公司的相关证明材料
//	（如发明专利请求书等），以便审核确认申请人中是否有参赛学生成员。
//	已转让的专利作品不得参赛。
//
// 挑战杯章程 第十八条:
//
//	作品鉴定证书、专利证书及发表的有关作品上的署名均应为第一作者
//	（个人作品第一作者须为申报者本人；指导教师可为第二作者或通讯作者）
//
// # The one number this service refuses to produce
//
// There is no 「知识产权合计 N 项」 anywhere in the output, and that omission is
// the most important design decision in the file.
//
// Merging 已授权 with 已受理 into a single headline is the single most common
// way teams inflate 创新维度 — it reads well on a slide and collapses the
// instant a judge asks "这 5 项里几项拿到证书了?". Once the merged number is
// available in an export, someone will paste it into a slide. So it is never
// computed. Counts are emitted per stage, and the ready-to-paste sentence in
// DeclarableStatement keeps the stages in separate clauses on purpose.
type IPService struct {
	ipRepo     *repository.IntellectualPropertyRepository
	memberRepo *repository.ProjectMemberRepository
}

// NewIPService wires the ledger builder. memberRepo may be nil, in which case
// signatories are reported exactly as declared instead of being cross-checked
// against the roster.
func NewIPService(
	ipRepo *repository.IntellectualPropertyRepository,
	memberRepo *repository.ProjectMemberRepository,
) *IPService {
	return &IPService{ipRepo: ipRepo, memberRepo: memberRepo}
}

// Finding severity levels.
const (
	// IPLevelBlocker marks a defect that disqualifies the record as competition
	// evidence. Submitting it anyway risks 资格质疑, which under 挑战杯章程 第十八条
	// costs the *school* double a 一等奖 in team points — not just this project.
	IPLevelBlocker = "BLOCKER"
	// IPLevelWarn marks missing paperwork: the claim is legitimate, the folder
	// is incomplete. Fixable before the deadline.
	IPLevelWarn = "WARN"
	// IPLevelInfo is neutral context, e.g. a rejected application kept on file.
	IPLevelInfo = "INFO"
)

// IPFinding is one rule result attached to one record.
type IPFinding struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Rule cites the source document, so a team member who disagrees can go
	// read it instead of arguing with the tool.
	Rule string `json:"rule"`
	// Fix says what to do about it. A linter that only complains gets ignored.
	Fix string `json:"fix"`
}

// IPSignatory is one 发明人/著作权人 in signature order.
type IPSignatory struct {
	Ordinal   int    `json:"ordinal"`
	Name      string `json:"name"`
	IsStudent bool   `json:"is_student"`
	// Source is ROSTER when the person was matched to project_members (and the
	// student flag therefore comes from the roster, not from this record), or
	// DECLARED when it is a self-entered outside collaborator.
	Source string `json:"source"`
}

// IPRecord is one ledger row plus its verdict.
type IPRecord struct {
	ID            uint64     `json:"id"`
	Title         string     `json:"title"`
	Kind          string     `json:"kind"`
	KindLabel     string     `json:"kind_label"`
	Stage         string     `json:"stage"`
	StageLabel    string     `json:"stage_label"`
	ApplicationNo string     `json:"application_no"`
	CertificateNo string     `json:"certificate_no"`
	FiledAt       *time.Time `json:"filed_at"`
	GrantedAt     *time.Time `json:"granted_at"`
	Applicant     string     `json:"applicant"`
	Transferred   bool       `json:"transferred"`
	RelatedModule string     `json:"related_module"`
	Note          string     `json:"note"`

	Signatories []IPSignatory `json:"signatories"`
	Findings    []IPFinding   `json:"findings"`

	// Citable means the record may be cited as competition evidence: its stage
	// is ACCEPTED or GRANTED and no BLOCKER applies.
	Citable bool `json:"citable"`
	// DocsComplete means the paper trail the rules require is on file. A
	// Citable record with DocsComplete=false is a legitimate claim with a
	// missing attachment — count it, but do not submit until it is fixed.
	DocsComplete bool   `json:"docs_complete"`
	Verdict      string `json:"verdict"`

	// VerifyChannel and VerifyKey tell a reviewer how to check the claim
	// themselves. Publishing them is a deliberate credibility play: a team that
	// hands over the lookup key is not a team that padded its list.
	VerifyChannel string `json:"verify_channel"`
	VerifyKey     string `json:"verify_key"`
}

// IPTally counts records per stage. Deliberately no grand total — see the
// IPService doc comment.
type IPTally struct {
	Granted   int `json:"granted"`
	Accepted  int `json:"accepted"`
	Filed     int `json:"filed"`
	Drafting  int `json:"drafting"`
	Closed    int `json:"closed"`
	Citable   int `json:"citable"`
	Blocked   int `json:"blocked"`
	MissingDo int `json:"missing_docs"`
}

// IPLedger is the whole S3 page.
type IPLedger struct {
	GeneratedAt time.Time `json:"generated_at"`

	Records []IPRecord      `json:"records"`
	Tally   IPTally         `json:"tally"`
	ByKind  []CategoryCount `json:"by_kind"`

	// DeclarableStatement is the sentence a team can paste into the 申报书,
	// already split by stage so it cannot be read as an inflated total.
	DeclarableStatement string `json:"declarable_statement"`
	// ActionItems is the deduplicated fix-list across all records.
	ActionItems []string `json:"action_items"`

	Notes    []string `json:"notes"`
	Caveats  []string `json:"caveats"`
	RuleRefs []string `json:"rule_refs"`
}

var ipKindLabels = map[string]string{
	model.IPKindSoftwareCopyright: "计算机软件著作权",
	model.IPKindInventionPatent:   "发明专利",
	model.IPKindUtilityModel:      "实用新型专利",
	model.IPKindDesignPatent:      "外观设计专利",
	model.IPKindTrademark:         "商标",
	model.IPKindOther:             "其他知识产权",
}

var ipStageLabels = map[string]string{
	model.IPStageDrafting:  "撰写中",
	model.IPStageFiled:     "已提交未受理",
	model.IPStageAccepted:  "已受理未授权",
	model.IPStageGranted:   "已授权",
	model.IPStageRejected:  "已驳回",
	model.IPStageWithdrawn: "已撤回",
}

// Official lookup portals. These are the registries a reviewer would use.
var ipVerifyChannels = map[string]string{
	model.IPKindSoftwareCopyright: "中国版权保护中心 · 软件著作权登记公告（www.ccopyright.com.cn）",
	model.IPKindInventionPatent:   "国家知识产权局 · 专利检索及分析系统（pss-system.cponline.cnipa.gov.cn）",
	model.IPKindUtilityModel:      "国家知识产权局 · 专利检索及分析系统（pss-system.cponline.cnipa.gov.cn）",
	model.IPKindDesignPatent:      "国家知识产权局 · 专利检索及分析系统（pss-system.cponline.cnipa.gov.cn）",
	model.IPKindTrademark:         "国家知识产权局商标局 · 中国商标网（sbj.cnipa.gov.cn）",
}

const ruleFormalReview = "省级资格及形式审查细则 六.1(2)（专利/软著佐证材料要求）"
const ruleFirstAuthor = "「挑战杯」全国大学生课外学术科技作品竞赛章程 第十八条（署名须为第一作者）"

// BuildLedger loads every record, runs the rules and assembles the page.
func (s *IPService) BuildLedger() (*IPLedger, error) {
	records, err := s.ipRepo.ListAll()
	if err != nil {
		return nil, fmt.Errorf("加载知识产权台账失败: %w", err)
	}

	ids := make([]uint64, 0, len(records))
	for i := range records {
		ids = append(ids, records[i].ID)
	}
	inventors, err := s.ipRepo.InventorsByIPIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("加载知识产权署名失败: %w", err)
	}

	roster, err := s.resolveRoster(inventors)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	ledger := &IPLedger{
		GeneratedAt: now,
		Records:     make([]IPRecord, 0, len(records)),
		Notes:       ipNotes(),
		Caveats:     ipCaveats(),
		RuleRefs:    []string{ruleFormalReview, ruleFirstAuthor},
	}

	kindBuckets := map[string]int{}
	actions := map[string]bool{}

	for i := range records {
		rec := s.evaluate(&records[i], inventors[records[i].ID], roster, now)
		ledger.Records = append(ledger.Records, rec)

		switch rec.Stage {
		case model.IPStageGranted:
			ledger.Tally.Granted++
		case model.IPStageAccepted:
			ledger.Tally.Accepted++
		case model.IPStageFiled:
			ledger.Tally.Filed++
		case model.IPStageDrafting:
			ledger.Tally.Drafting++
		case model.IPStageRejected, model.IPStageWithdrawn:
			ledger.Tally.Closed++
		}
		if rec.Citable {
			ledger.Tally.Citable++
			kindBuckets[rec.KindLabel]++
			if !rec.DocsComplete {
				ledger.Tally.MissingDo++
			}
		}
		if hasLevel(rec.Findings, IPLevelBlocker) {
			ledger.Tally.Blocked++
		}
		for _, f := range rec.Findings {
			if f.Level == IPLevelInfo || f.Fix == "" {
				continue
			}
			actions[fmt.Sprintf("【%s】《%s》：%s", f.Level, rec.Title, f.Fix)] = true
		}
	}

	ledger.ByKind = sortedCounts(kindBuckets)
	ledger.DeclarableStatement = buildDeclarableStatement(ledger.Records)

	ledger.ActionItems = make([]string, 0, len(actions))
	for a := range actions {
		ledger.ActionItems = append(ledger.ActionItems, a)
	}
	sort.Strings(ledger.ActionItems)

	return ledger, nil
}

// resolveRoster pulls the project members referenced by any signatory, so the
// student flag can come from the roster instead of from a self-declaration.
func (s *IPService) resolveRoster(inventors map[uint64][]model.IPInventor) (map[uint64]model.ProjectMember, error) {
	if s.memberRepo == nil {
		return map[uint64]model.ProjectMember{}, nil
	}
	seen := map[uint64]bool{}
	ids := make([]uint64, 0)
	for _, list := range inventors {
		for _, inv := range list {
			if inv.MemberID != nil && !seen[*inv.MemberID] {
				seen[*inv.MemberID] = true
				ids = append(ids, *inv.MemberID)
			}
		}
	}
	roster, err := s.memberRepo.ListByIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("加载署名成员失败: %w", err)
	}
	return roster, nil
}

// evaluate runs every rule against one record.
func (s *IPService) evaluate(
	ip *model.IntellectualProperty,
	rawInventors []model.IPInventor,
	roster map[uint64]model.ProjectMember,
	now time.Time,
) IPRecord {
	rec := IPRecord{
		ID:            ip.ID,
		Title:         strings.TrimSpace(ip.Title),
		Kind:          ip.Kind,
		KindLabel:     labelOr(ipKindLabels, ip.Kind, "其他知识产权"),
		Stage:         ip.Stage,
		StageLabel:    labelOr(ipStageLabels, ip.Stage, ip.Stage),
		ApplicationNo: strings.TrimSpace(ip.ApplicationNo),
		CertificateNo: strings.TrimSpace(ip.CertificateNo),
		FiledAt:       ip.FiledAt,
		GrantedAt:     ip.GrantedAt,
		Applicant:     strings.TrimSpace(ip.Applicant),
		Transferred:   ip.Transferred,
		RelatedModule: strings.TrimSpace(ip.RelatedModule),
		Note:          strings.TrimSpace(ip.Note),
		Signatories:   buildSignatories(rawInventors, roster),
	}
	rec.VerifyChannel = ipVerifyChannels[ip.Kind]
	rec.VerifyKey = firstNonEmpty(rec.CertificateNo, rec.ApplicationNo)

	add := func(level, code, msg, rule, fix string) {
		rec.Findings = append(rec.Findings, IPFinding{
			Level: level, Code: code, Message: msg, Rule: rule, Fix: fix,
		})
	}

	// ---- Stage-independent hard rules -------------------------------------

	if ip.Transferred {
		add(IPLevelBlocker, "IP-B01",
			"该成果已转让，按规则不得作为参赛作品佐证。",
			ruleFormalReview,
			"从佐证材料清单中移除；台账保留记录备查，但不得计入申报口径。")
	}

	if ip.FiledAt != nil && ip.FiledAt.After(now) {
		add(IPLevelBlocker, "IP-B08",
			"申请日晚于当前日期，数据自相矛盾。",
			"", "核对并更正申请日；若为计划提交，请把状态改回「撰写中」。")
	}
	if ip.GrantedAt != nil && ip.FiledAt != nil && ip.GrantedAt.Before(*ip.FiledAt) {
		add(IPLevelBlocker, "IP-B07",
			"授权日早于申请日，数据自相矛盾。",
			"", "核对证书与受理通知书上的日期并更正。")
	}

	// ---- Signature rules ---------------------------------------------------

	switch {
	case len(rec.Signatories) == 0:
		add(IPLevelBlocker, "IP-B05",
			"未登记发明人/著作权人，无法核验「申请人中是否有参赛学生成员」。",
			ruleFormalReview,
			"按证书或请求书上的署名顺序补录全部署名人，并标注学生身份。")
	case hasDuplicateOrdinal(rec.Signatories):
		add(IPLevelBlocker, "IP-B09",
			"署名顺序存在重复，无法判定第一作者。",
			ruleFirstAuthor,
			"按证书原件重新编排署名顺序，确保序号唯一。")
	case !rec.Signatories[0].IsStudent:
		add(IPLevelBlocker, "IP-B06",
			fmt.Sprintf("第一署名人「%s」非学生，不符合第一作者须为学生的要求。", rec.Signatories[0].Name),
			ruleFirstAuthor,
			"指导教师可列为第二作者或通讯作者；若署名顺序确实如此，该成果不宜作为本项目佐证。")
	}

	// ---- Stage-specific paperwork rules ------------------------------------

	docsComplete := true
	switch ip.Stage {
	case model.IPStageGranted:
		if rec.CertificateNo == "" {
			add(IPLevelBlocker, "IP-B02",
				"状态为已授权，但未登记证书号/登记号。",
				ruleFormalReview,
				"补录证书号；若尚未拿到证书，请把状态改为「已受理未授权」。")
		}
		if ip.GrantedAt == nil {
			add(IPLevelBlocker, "IP-B03",
				"状态为已授权，但未登记授权日/登记日。",
				ruleFormalReview, "按证书补录授权日。")
		}
		if ip.CertificateScan == "" {
			docsComplete = false
			add(IPLevelWarn, "IP-W01",
				"缺证书扫描件。",
				ruleFormalReview, "扫描证书正本并归档到佐证材料包。")
		}
	case model.IPStageAccepted:
		if rec.ApplicationNo == "" {
			add(IPLevelBlocker, "IP-B04",
				"状态为已受理，但未登记申请号/受理号。",
				ruleFormalReview,
				"按受理通知书补录申请号；无受理通知书则状态应为「已提交未受理」。")
		}
		if ip.CertificateScan == "" {
			docsComplete = false
			add(IPLevelWarn, "IP-W03",
				"缺受理通知书扫描件。",
				ruleFormalReview, "扫描受理通知书并归档到佐证材料包。")
		}
		if ip.SupportingDocs == "" {
			docsComplete = false
			add(IPLevelWarn, "IP-W02",
				"缺校内审查材料或代理机构证明，评委无法核验申请人中是否含参赛学生。",
				ruleFormalReview,
				"向科研管理部门申请审核证明，或向代理机构索取发明专利请求书等材料。")
		}
	case model.IPStageDrafting, model.IPStageFiled:
		add(IPLevelInfo, "IP-I02",
			"尚未取得受理，暂不可作为佐证材料提交。",
			ruleFormalReview, "")
	case model.IPStageRejected, model.IPStageWithdrawn:
		add(IPLevelInfo, "IP-I01",
			"该申请已结束，不计入对外口径；台账保留记录以备问询。",
			"", "")
	}

	if rec.CertificateNo != "" && ip.Stage != model.IPStageGranted {
		add(IPLevelWarn, "IP-W04",
			"已登记证书号，但状态不是「已授权」，两者不一致。",
			"", "确认是否已获授权并同步更新状态，避免申报口径与材料对不上。")
	}
	if rec.RelatedModule == "" && (ip.Stage == model.IPStageGranted || ip.Stage == model.IPStageAccepted) {
		add(IPLevelWarn, "IP-W05",
			"未关联平台功能模块，创新性难以自证。",
			"", "填写该成果对应的系统模块（如 AI材质识别 / 链上存证 / 碳普惠核算）。")
	}
	if rec.Applicant == "" && (ip.Stage == model.IPStageGranted || ip.Stage == model.IPStageAccepted) {
		add(IPLevelWarn, "IP-W06",
			"未登记申请人/著作权人，权利归属无法说明。",
			"", "补录权利人（学校 / 公司 / 个人），答辩常被追问归属。")
	}

	rec.DocsComplete = docsComplete
	stageCitable := ip.Stage == model.IPStageGranted || ip.Stage == model.IPStageAccepted
	rec.Citable = stageCitable && !hasLevel(rec.Findings, IPLevelBlocker)

	switch {
	case rec.Citable && rec.DocsComplete:
		rec.Verdict = "可作为佐证提交"
	case rec.Citable:
		rec.Verdict = "口径可计入，但材料不齐，提交前须补件"
	case stageCitable:
		rec.Verdict = "存在阻断项，暂不可作为佐证"
	default:
		rec.Verdict = "状态未达可佐证阶段"
	}
	return rec
}

// buildSignatories normalises the signature list, preferring roster facts over
// self-declared ones.
func buildSignatories(raw []model.IPInventor, roster map[uint64]model.ProjectMember) []IPSignatory {
	out := make([]IPSignatory, 0, len(raw))
	for _, inv := range raw {
		sig := IPSignatory{
			Ordinal:   inv.Ordinal,
			Name:      strings.TrimSpace(inv.Name),
			IsStudent: inv.IsStudent,
			Source:    "DECLARED",
		}
		if inv.MemberID != nil {
			if m, ok := roster[*inv.MemberID]; ok {
				// The roster is authoritative: a record claiming 张三 is a
				// student while the roster has them as 指导教师 must not be able
				// to launder itself through the IP table.
				sig.Name = m.Name
				sig.IsStudent = m.IsStudent()
				sig.Source = "ROSTER"
			}
		}
		if sig.Name == "" {
			sig.Name = unregisteredLabel
		}
		out = append(out, sig)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Ordinal < out[j].Ordinal })
	return out
}

// buildDeclarableStatement renders the paste-ready sentence, keeping 已授权 and
// 已受理 in separate clauses so the two can never be read as one total.
func buildDeclarableStatement(records []IPRecord) string {
	granted := map[string]int{}
	accepted := map[string]int{}
	for _, r := range records {
		if !r.Citable {
			continue
		}
		switch r.Stage {
		case model.IPStageGranted:
			granted[r.KindLabel]++
		case model.IPStageAccepted:
			accepted[r.KindLabel]++
		}
	}
	var clauses []string
	if part := renderKindClause(granted); part != "" {
		clauses = append(clauses, "已授权："+part)
	}
	if part := renderKindClause(accepted); part != "" {
		clauses = append(clauses, "已受理未授权："+part+"（附受理通知书）")
	}
	if len(clauses) == 0 {
		return "暂无可作为佐证提交的知识产权成果。"
	}
	return strings.Join(clauses, "；") + "。"
}

func renderKindClause(buckets map[string]int) string {
	counts := sortedCounts(buckets)
	parts := make([]string, 0, len(counts))
	for _, c := range counts {
		parts = append(parts, fmt.Sprintf("%s %d 项", c.Name, c.Count))
	}
	return strings.Join(parts, "、")
}

func hasLevel(findings []IPFinding, level string) bool {
	for _, f := range findings {
		if f.Level == level {
			return true
		}
	}
	return false
}

func hasDuplicateOrdinal(sigs []IPSignatory) bool {
	seen := map[int]bool{}
	for _, s := range sigs {
		if seen[s.Ordinal] {
			return true
		}
		seen[s.Ordinal] = true
	}
	return false
}

func labelOr(m map[string]string, key, fallback string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func ipNotes() []string {
	return []string{
		"口径：本页按状态分列计数，已授权与已受理分开呈现。",
		"「可作为佐证提交」= 状态已达受理及以上，且不存在阻断项（BLOCKER）。",
		"每条记录附官方可核验渠道与查询号，评委可自行核验。",
		"驳回/撤回的申请保留在台账中，不计入对外口径，供答辩问询时如实说明。",
	}
}

func ipCaveats() []string {
	return []string{
		"本页刻意不提供「知识产权合计 N 项」口径：把已授权与已受理合并计数是创新维度最常见的注水手法，一经追问逐项状态即失分。",
		"校验依据为公开的资格及形式审查细则与竞赛章程，具体以当年当地组委会文件为准；规则更新时须同步校验逻辑。",
		"系统只能校验登记信息的自洽性与完整性，无法验证证书真伪；证书真实性由团队与学校科研管理部门负责。",
		"署名学生身份优先取自参赛成员花名册；花名册外的合作方署名按自填值呈现，并在表中标注为「自填」。",
	}
}
