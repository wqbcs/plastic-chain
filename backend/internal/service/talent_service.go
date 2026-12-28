package service

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
)

// ===== S6 育人成效与团队效能数据页 =====
//
// 为什么做这个（赛事调研结论）
// ---------------------------
// 2025/2026 版「互联网+」评审细则里，个人成长/教育维度约占 30 分，团队维度
// 15–25 分，两者相加接近总分一半 —— 比商业维度还高。而这两个维度里有一条
// PPT 天生答不好、系统却能答的题：
//
//	「团队与项目关系的真实性、紧密性；团队成员对项目的各项投入情况」
//
// 这是造假重灾区：成员名单常常是凑的，答辩官一句"这位同学具体做了什么"
// 就露馅。平台自 R14 起在 audit_logs 里逐条记录了每一次管理端操作
// （actor + action + 时间 + TraceID），这批数据一直躺着没被用过 —— 它恰好
// 是「真实投入」最硬的物证。
//
// 设计立场：这是一份「投入证据表」，不是「贡献度排行榜」
// -------------------------------------------------
// 三条不可越过的红线，代码里逐一落实：
//
//  1. 无平台记录 ≠ 没投入。做线下调研、社区宣讲、答辩准备的成员在
//     audit_logs 里是零。系统必须如实写「无平台操作记录」并提示可能承担
//     线下工作，绝不能输出任何暗示其未投入的措辞。
//  2. 不排名、不打分。一旦排名，团队就会为了名次去刷操作，数据立刻失真，
//     而且答辩现场被问到"为什么他分低"会非常难堪。只列事实。
//  3. 未登记的学科不参与多样性计算。把「未登记」当成一个学科类别，会让
//     一支资料填一半的队伍看起来"跨学科程度很高" —— 这是最隐蔽的一种
//     数据造假。正确做法是缩小分母并显式声明排除人数。

// MemberProfile is one roster row with whatever verifiable footprint the
// platform can honestly attach to it.
type MemberProfile struct {
	Name        string `json:"name"`
	College     string `json:"college"`
	Major       string `json:"major"`
	Grade       string `json:"grade"`
	ProjectRole string `json:"project_role"`
	IsAdvisor   bool   `json:"is_advisor"`

	// LinkStatus is LINKED / UNLINKED — whether a platform account is bound.
	// Kept separate from the footprint counters so the report can distinguish
	// "we cannot observe this member" from "we observed zero activity".
	LinkStatus string `json:"link_status"`

	AdminOps        int `json:"admin_ops"`
	RecyclingOrders int `json:"recycling_orders"`

	// ActiveDays is the union of admin-operation days and recycling days,
	// counted in UTC+8 calendar days. Union rather than sum: a member who did
	// both on the same day worked one day, not two.
	ActiveDays int `json:"active_days"`

	FirstSeen string `json:"first_seen"`
	LastSeen  string `json:"last_seen"`

	// SpanDays is the inclusive distance between first and last activity.
	// Together with ActiveDays it separates "worked steadily for 3 months"
	// (span 90 / active 40) from "showed up twice in one week before the
	// deadline" (span 5 / active 2) — a distinction reviewers actively probe.
	SpanDays int `json:"span_days"`

	// Evidence is the plain-language verdict shown to a reviewer.
	Evidence string `json:"evidence"`

	// Note carries the offline contribution the team declared. Printed as-is.
	Note string `json:"note"`
}

// CategoryCount is one bucket of the structure breakdown.
type CategoryCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// StructureReport describes the shape of the team.
type StructureReport struct {
	TotalMembers int `json:"total_members"`
	Students     int `json:"students"`
	Advisors     int `json:"advisors"`

	Colleges []CategoryCount `json:"colleges"`
	Majors   []CategoryCount `json:"majors"`
	Grades   []CategoryCount `json:"grades"`
	Roles    []CategoryCount `json:"roles"`

	// UnregisteredCollege/Major count roster rows with the field left blank.
	// Surfaced prominently because they are the single easiest thing for a
	// team to fix before submitting, and they weaken every derived index.
	UnregisteredCollege int `json:"unregistered_college"`
	UnregisteredMajor   int `json:"unregistered_major"`

	// RoleCoverage lists the division-of-labour slots that are filled.
	RoleCoverage []string `json:"role_coverage"`
}

// DiversityIndex is one Gini–Simpson diversity measurement.
type DiversityIndex struct {
	Dimension string `json:"dimension"`

	// Value is the unbiased Gini–Simpson index in [0,1]; -1 when undefined.
	Value float64 `json:"value"`

	// Level is OK / INCONCLUSIVE. Never a pass/fail judgement — a
	// single-discipline team is a legitimate team, not a defect.
	Level string `json:"level"`

	SampleSize int `json:"sample_size"`
	Categories int `json:"categories"`

	// ExcludedUnregistered is how many members were dropped for having the
	// field blank. Disclosed because it directly moves the number.
	ExcludedUnregistered int `json:"excluded_unregistered"`

	Interpretation string `json:"interpretation"`
	Method         string `json:"method"`
}

// EngagementSummary is the 育人覆盖面 — how many people the platform actually
// reached in the window, as opposed to how many built it.
type EngagementSummary struct {
	CoreStudents        int   `json:"core_students"`
	CoreAdvisors        int   `json:"core_advisors"`
	NewPlatformUsers    int64 `json:"new_platform_users"`
	ParticipatingUsers  int64 `json:"participating_users"`
	ParticipationOrders int64 `json:"participation_orders"`

	// ObservedMembers / SilentMembers split the roster by whether the platform
	// could see anything at all. Printed as a pair so nobody reads
	// SilentMembers alone as a slacker count.
	ObservedMembers int `json:"observed_members"`
	SilentMembers   int `json:"silent_members"`
}

// TalentReport is the full 育人成效与团队效能 payload.
type TalentReport struct {
	Start       string `json:"start"`
	End         string `json:"end"`
	GeneratedAt string `json:"generated_at"`

	Roster     []MemberProfile   `json:"roster"`
	Structure  StructureReport   `json:"structure"`
	Diversity  []DiversityIndex  `json:"diversity"`
	Engagement EngagementSummary `json:"engagement"`

	// Notes state the accounting basis. Caveats state what the numbers
	// cannot prove. Both are printed into the export; hiding the second list
	// is exactly how a good dataset gets read as a dishonest one.
	Notes   []string `json:"notes"`
	Caveats []string `json:"caveats"`
}

// TalentService assembles the 育人成效与团队效能 report.
type TalentService struct {
	memberRepo    *repository.ProjectMemberRepository
	auditRepo     *repository.AuditLogRepository
	recyclingRepo *repository.RecyclingOrderRepository
	userRepo      *repository.UserRepository
}

func NewTalentService(
	memberRepo *repository.ProjectMemberRepository,
	auditRepo *repository.AuditLogRepository,
	recyclingRepo *repository.RecyclingOrderRepository,
	userRepo *repository.UserRepository,
) *TalentService {
	return &TalentService{
		memberRepo:    memberRepo,
		auditRepo:     auditRepo,
		recyclingRepo: recyclingRepo,
		userRepo:      userRepo,
	}
}

const (
	// unregisteredLabel is the single canonical wording for a blank field.
	// One constant, because a report that says「未登记」in one table and
	// 「未填写」in the next looks like two systems bolted together.
	unregisteredLabel = "未登记"

	// diversityMinSample is the smallest roster on which the unbiased
	// Gini–Simpson index is defined at all: its denominator is N(N-1).
	diversityMinSample = 2
)

// BuildReport assembles the report for [start, end].
func (s *TalentService) BuildReport(start, end time.Time) (*TalentReport, error) {
	if end.Before(start) {
		start, end = end, start
	}

	members, err := s.memberRepo.ListActive()
	if err != nil {
		return nil, fmt.Errorf("load project roster: %w", err)
	}

	// Collect the linked platform accounts once. Members without an account
	// contribute nothing to these queries — and the repositories return empty
	// rather than fanning out to the whole table on an empty slice.
	linkedIDs := make([]uint64, 0, len(members))
	for i := range members {
		if members[i].UserID != nil && *members[i].UserID != 0 {
			linkedIDs = append(linkedIDs, *members[i].UserID)
		}
	}

	adminRows, err := s.auditRepo.ActivityByActors(linkedIDs, start, end)
	if err != nil {
		return nil, fmt.Errorf("load admin activity: %w", err)
	}
	recycleRows, err := s.recyclingRepo.ActivityByUsers(linkedIDs, start, end)
	if err != nil {
		return nil, fmt.Errorf("load recycling activity: %w", err)
	}

	footprints := buildFootprints(adminRows, recycleRows)

	report := &TalentReport{
		Start:       start.In(period.BusinessZone).Format("2006-01-02"),
		End:         end.In(period.BusinessZone).Format("2006-01-02"),
		GeneratedAt: time.Now().In(period.BusinessZone).Format("2006-01-02 15:04:05"),
		Notes:       talentNotes(),
		Caveats:     talentCaveats(),
	}

	report.Roster = buildRoster(members, footprints)
	report.Structure = buildStructure(members)
	report.Diversity = buildDiversity(members)

	engagement, err := s.buildEngagement(members, report.Roster, start, end)
	if err != nil {
		return nil, err
	}
	report.Engagement = engagement

	return report, nil
}

// footprint is the per-account activity accumulator.
type footprint struct {
	adminOps    int
	recycleOps  int
	activeDays  map[string]struct{}
	first, last time.Time
}

// buildFootprints folds both activity streams into one map keyed by account.
//
// Day bucketing happens here (Go side) rather than in SQL: DATE()/strftime()
// /DATE_FORMAT() are mutually incompatible across the SQLite used in tests
// and the MySQL used in production, and a report that silently returns
// different numbers per backend is worse than no report.
func buildFootprints(
	adminRows []repository.ActorActivity,
	recycleRows []repository.UserRecyclingActivity,
) map[uint64]*footprint {
	out := make(map[uint64]*footprint)

	touch := func(id uint64, at time.Time) *footprint {
		fp, ok := out[id]
		if !ok {
			fp = &footprint{activeDays: make(map[string]struct{})}
			out[id] = fp
		}
		local := at.In(period.BusinessZone)
		fp.activeDays[local.Format("2006-01-02")] = struct{}{}
		if fp.first.IsZero() || local.Before(fp.first) {
			fp.first = local
		}
		if fp.last.IsZero() || local.After(fp.last) {
			fp.last = local
		}
		return fp
	}

	for _, row := range adminRows {
		touch(row.ActorID, row.CreatedAt).adminOps++
	}
	for _, row := range recycleRows {
		touch(row.UserID, row.CreatedAt).recycleOps++
	}
	return out
}

// buildRoster renders each member with the evidence the platform can back up.
func buildRoster(members []model.ProjectMember, footprints map[uint64]*footprint) []MemberProfile {
	roster := make([]MemberProfile, 0, len(members))
	for i := range members {
		m := &members[i]
		p := MemberProfile{
			Name:        m.Name,
			College:     orUnregistered(m.College),
			Major:       orUnregistered(m.Major),
			Grade:       orUnregistered(m.Grade),
			ProjectRole: orUnregistered(m.ProjectRole),
			IsAdvisor:   m.IsAdvisor,
			Note:        m.Note,
			LinkStatus:  "UNLINKED",
		}

		if m.UserID == nil || *m.UserID == 0 {
			// No account: the platform is blind here, and says so. This is a
			// data-completeness gap, never a contribution verdict.
			p.Evidence = "未关联平台账号 — 系统无法核验其平台侧操作；该成员的投入可能全部发生在线下（调研、宣讲、答辩准备等），请以线下佐证材料为准。"
			roster = append(roster, p)
			continue
		}

		p.LinkStatus = "LINKED"
		fp, ok := footprints[*m.UserID]
		if !ok || (fp.adminOps == 0 && fp.recycleOps == 0) {
			p.Evidence = "统计窗口内无平台操作记录 — 不代表未参与，可能承担线下工作或其贡献发生在窗口之外。"
			roster = append(roster, p)
			continue
		}

		p.AdminOps = fp.adminOps
		p.RecyclingOrders = fp.recycleOps
		p.ActiveDays = len(fp.activeDays)
		p.FirstSeen = fp.first.Format("2006-01-02")
		p.LastSeen = fp.last.Format("2006-01-02")
		// Inclusive span: first==last is one day of involvement, not zero.
		p.SpanDays = int(fp.last.Sub(fp.first).Hours()/24) + 1
		p.Evidence = fmt.Sprintf(
			"平台可核验：管理端操作 %d 次、回收记录 %d 条，活跃 %d 天，跨度 %d 天（%s ~ %s）。",
			p.AdminOps, p.RecyclingOrders, p.ActiveDays, p.SpanDays, p.FirstSeen, p.LastSeen,
		)
		roster = append(roster, p)
	}
	return roster
}

// buildStructure summarises the composition of the team.
func buildStructure(members []model.ProjectMember) StructureReport {
	st := StructureReport{TotalMembers: len(members)}

	colleges := map[string]int{}
	majors := map[string]int{}
	grades := map[string]int{}
	roles := map[string]int{}

	for i := range members {
		m := &members[i]
		if m.IsAdvisor {
			st.Advisors++
		} else {
			st.Students++
		}
		if strings.TrimSpace(m.College) == "" {
			st.UnregisteredCollege++
		}
		if strings.TrimSpace(m.Major) == "" {
			st.UnregisteredMajor++
		}
		colleges[orUnregistered(m.College)]++
		majors[orUnregistered(m.Major)]++
		grades[orUnregistered(m.Grade)]++
		roles[orUnregistered(m.ProjectRole)]++
	}

	st.Colleges = sortedCounts(colleges)
	st.Majors = sortedCounts(majors)
	st.Grades = sortedCounts(grades)
	st.Roles = sortedCounts(roles)

	for _, r := range st.Roles {
		if r.Name != unregisteredLabel {
			st.RoleCoverage = append(st.RoleCoverage, r.Name)
		}
	}
	return st
}

// buildDiversity computes the unbiased Gini–Simpson index per dimension.
func buildDiversity(members []model.ProjectMember) []DiversityIndex {
	return []DiversityIndex{
		diversityOf("学院分布", members, func(m *model.ProjectMember) string { return m.College }),
		diversityOf("专业分布", members, func(m *model.ProjectMember) string { return m.Major }),
	}
}

// diversityOf computes 1 - Σ nᵢ(nᵢ-1) / N(N-1) over the *registered* members.
//
// Why the unbiased (finite-population) form rather than the textbook
// 1 - Σpᵢ²: with N=5 the plug-in estimator is noticeably biased downward, and
// a 5–15 person roster is exactly the regime this report lives in. The
// hypergeometric form is the standard correction (Simpson 1949).
//
// Why blanks are excluded rather than bucketed: counting「未登记」as its own
// discipline makes a half-filled roster look *more* interdisciplinary than a
// fully-documented single-college team. That is a fabricated number produced
// by an honest omission, which is the worst kind — invisible to the team that
// created it.
func diversityOf(dimension string, members []model.ProjectMember, pick func(*model.ProjectMember) string) DiversityIndex {
	idx := DiversityIndex{
		Dimension: dimension,
		Value:     -1,
		Method:    "Gini–Simpson 无偏估计 D = 1 − Σnᵢ(nᵢ−1)/[N(N−1)]，出处 Simpson E.H. (1949) Measurement of Diversity, Nature 163:688。分母为已登记成员数。",
	}

	counts := map[string]int{}
	total := 0
	for i := range members {
		v := strings.TrimSpace(pick(&members[i]))
		if v == "" {
			idx.ExcludedUnregistered++
			continue
		}
		counts[v]++
		total++
	}
	idx.SampleSize = total
	idx.Categories = len(counts)

	if total < diversityMinSample {
		idx.Level = "INCONCLUSIVE"
		idx.Interpretation = fmt.Sprintf(
			"已登记%s的成员仅 %d 人，少于 %d 人时该指数在数学上无定义（分母 N(N−1)=0），不做判断。补全花名册后可自动得出。",
			dimension, total, diversityMinSample,
		)
		return idx
	}

	sum := 0.0
	for _, n := range counts {
		sum += float64(n) * float64(n-1)
	}
	d := 1 - sum/(float64(total)*float64(total-1))
	// Clamp away float dust so a single-category roster prints a clean 0.
	if d < 0 {
		d = 0
	}
	idx.Value = roundTo4(d)
	idx.Level = "OK"

	switch {
	case idx.Categories == 1:
		idx.Interpretation = fmt.Sprintf(
			"全部 %d 名已登记成员来自同一%s，交叉度 0。单一学科团队本身完全正当；若申报书主张跨学科，需要用实际分工而非本指数来支撑。",
			total, strings.TrimSuffix(dimension, "分布"),
		)
	case idx.Value >= 0.7:
		idx.Interpretation = fmt.Sprintf(
			"%d 名已登记成员分布在 %d 个%s，交叉度 %.4f（随机抽两人来自不同类别的概率）。可直接作为「多学科交叉」的量化支撑。",
			total, idx.Categories, strings.TrimSuffix(dimension, "分布"), idx.Value,
		)
	default:
		idx.Interpretation = fmt.Sprintf(
			"%d 名已登记成员分布在 %d 个%s，交叉度 %.4f。数值本身不分好坏，仅供申报书如实引用。",
			total, idx.Categories, strings.TrimSuffix(dimension, "分布"), idx.Value,
		)
	}
	if idx.ExcludedUnregistered > 0 {
		idx.Interpretation += fmt.Sprintf(
			"（另有 %d 人未登记该字段，已排除出分母；补全后数值会变化。）",
			idx.ExcludedUnregistered,
		)
	}
	return idx
}

// buildEngagement measures reach: how many people the platform touched.
func (s *TalentService) buildEngagement(
	members []model.ProjectMember,
	roster []MemberProfile,
	start, end time.Time,
) (EngagementSummary, error) {
	var e EngagementSummary
	for i := range members {
		if members[i].IsAdvisor {
			e.CoreAdvisors++
		} else {
			e.CoreStudents++
		}
	}
	for i := range roster {
		if roster[i].AdminOps > 0 || roster[i].RecyclingOrders > 0 {
			e.ObservedMembers++
		} else {
			e.SilentMembers++
		}
	}

	regs, err := s.userRepo.RegistrationTimestamps(start, end)
	if err != nil {
		return e, fmt.Errorf("load registrations: %w", err)
	}
	e.NewPlatformUsers = int64(len(regs))

	participants, err := s.recyclingRepo.DistinctContributorsByDateRange(start, end)
	if err != nil {
		return e, fmt.Errorf("count participants: %w", err)
	}
	e.ParticipatingUsers = participants

	orders, err := s.recyclingRepo.CountByDateRange(start, end)
	if err != nil {
		return e, fmt.Errorf("count orders: %w", err)
	}
	e.ParticipationOrders = orders

	return e, nil
}

func talentNotes() []string {
	return []string{
		"核算口径：花名册取 project_members 表中 status=ACTIVE 的记录；投入证据取统计窗口内 audit_logs（管理端操作）与 recycling_orders（C 端回收）两条流水，均按 UTC+8 自然日去重。",
		"活跃天数为两条流水的并集，同日多次操作计 1 天；跨度为首末活动的闭区间天数（首末同日记为 1 天）。",
		"参赛核心团队与 C 端游戏化战队（班级/宿舍排行榜）是两张独立的表，不会相互串入。",
		"多样性指数仅在已登记该字段的成员上计算，未登记者排除出分母并单独披露人数。",
	}
}

func talentCaveats() []string {
	return []string{
		"本页是「投入证据表」，不是贡献度排行榜，不对成员排名或打分。",
		"平台仅能观测发生在系统内的行为。线下调研、社区宣讲、答辩准备、方案撰写等工作不会出现在这里，无记录不等于未投入。",
		"未关联平台账号的成员，系统对其平台侧行为完全不可见，须以线下佐证材料为准。",
		"若某成员的操作记录高度集中在临近截止的少数几天，本页会如实呈现（跨度 vs 活跃天数），请据实说明原因而非修饰数据。",
	}
}

// roundTo4 trims float dust so the exported index is stable across runs.
// Four decimals is deliberate: enough to distinguish 0.7333 from 0.7500 on a
// 5-person roster, few enough that nobody mistakes it for high precision.
func roundTo4(v float64) float64 { return math.Round(v*10000) / 10000 }

// orUnregistered normalises a blank field to the single canonical label.
func orUnregistered(v string) string {
	if strings.TrimSpace(v) == "" {
		return unregisteredLabel
	}
	return strings.TrimSpace(v)
}

// sortedCounts renders a count map deterministically: biggest bucket first,
// ties broken by name, and「未登记」always pinned last so it reads as a
// residual rather than a category.
func sortedCounts(m map[string]int) []CategoryCount {
	out := make([]CategoryCount, 0, len(m))
	for name, count := range m {
		out = append(out, CategoryCount{Name: name, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		iUnreg := out[i].Name == unregisteredLabel
		jUnreg := out[j].Name == unregisteredLabel
		if iUnreg != jUnreg {
			return jUnreg
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}
