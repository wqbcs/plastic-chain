package service

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// PitchService builds the 路演数据页 — the single slide a team puts on screen
// during a pitch.
//
// It deliberately computes nothing. Every figure is lifted verbatim from
// ApplicationService.BuildSheet, which is the same source the 申报书数据页 and
// the evidence package draw from. A pitch slide that disagrees with the
// submitted paperwork is the worst possible failure mode here, and the only
// reliable way to prevent it is to have no second implementation to disagree
// with.
//
// What this service adds is the judgement the existing tooling does not make.
// The open-source pitch generators surveyed before building this (PitchPal,
// moefc32/pitch-deck-generator, the draft-pitch skill) all take an unverified
// description and make it sound better; draft-pitch is candid enough to ship
// check-grounding.py and check-overpromise.py to police its own output. 塑链
// has the opposite problem: the numbers are real, and the risk is putting a
// real number on screen that the team cannot defend when a judge follows up.
//
// So this page answers one question per figure: 「这个数字敢不敢上台？」
type PitchService struct {
	app *ApplicationService
}

func NewPitchService(app *ApplicationService) *PitchService {
	return &PitchService{app: app}
}

// maxCards caps the page at one screen. Six figures is the practical ceiling
// for something read from the back of a room in the ninety seconds a data
// slide gets. The cap is enforced by dropping the lowest-ranked cards, and
// every drop is reported in Omitted — a slide that silently loses a metric
// leaves the team unaware of what they stopped claiming.
const maxCards = 6

// sampleFloor is the number of verified orders below which a derived figure
// (weight, carbon) is not put on screen. At n≈30 a single anomalous record
// moves the aggregate by roughly 3%; below that, one bad row can visibly move
// the headline, and "这个数字有多少单支撑？" is the first question a judge asks.
const sampleFloor = 30

// rateDenominatorFloor is the smallest denominator a percentage may be built
// on. With fewer than ten units each one is worth ten or more percentage
// points, so "下沉点位占比 50%" can mean "one of our two points". The
// percentage is not wrong, it is unreadable — and on stage it reads as spin.
const rateDenominatorFloor = 10

// PitchCard is one figure on the slide, plus the thing that actually keeps a
// team safe: the answer to the question that figure invites.
type PitchCard struct {
	Key       string `json:"key"`
	Headline  string `json:"headline"`
	Label     string `json:"label"`
	Qualifier string `json:"qualifier"`
	Rebuttal  string `json:"rebuttal"`
	Source    string `json:"source"`
	Rank      int    `json:"rank"`
}

// WithheldCard is a real figure that was deliberately kept off the slide.
// It is not an error and the number is not hidden — it stays in the 申报书
// data page. It simply should not be the thing on screen.
type WithheldCard struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
	Advice string `json:"advice"`
}

// PitchSheet is the whole one-pager.
type PitchSheet struct {
	Contest     string         `json:"contest"`
	Start       string         `json:"start"`
	End         string         `json:"end"`
	GeneratedAt string         `json:"generated_at"`
	Cards       []PitchCard    `json:"cards"`
	Withheld    []WithheldCard `json:"withheld"`
	Omitted     []WithheldCard `json:"omitted"`
	Caveats     []string       `json:"caveats"`
	Limits      []string       `json:"limits"`
}

// cardSpec is the editorial layer: which metrics are worth a card, in what
// order, and what question each one invites.
//
// rank is the pitch ordering, which is not the application-form ordering.
// A form is read for completeness; a slide is read for impact, and the
// cumulative outcome figures land harder than the registration counts.
type cardSpec struct {
	key       string
	rank      int
	rebuttal  string
	needsBulk bool // gated by sampleFloor
	isRate    bool // gated by rateDenominatorFloor
}

var pitchSpecs = []cardSpec{
	{
		key: "cumulative_weight", rank: 1, needsBulk: true,
		rebuttal: "追问「这些重量怎么核实」：仅统计状态为已核证的订单，逐单有回收点核验记录，" +
			"并已上链存证；明细见举证数据包第一页，口径与申报书完全一致。",
	},
	{
		key: "cumulative_carbon", rank: 2, needsBulk: true,
		rebuttal: "追问「减碳因子哪来的」：因子并非自拟，版本号与出处见举证数据包《方法学说明.md》，" +
			"回收量×对应材质因子，计算过程可逐单复算。",
	},
	{
		key: "province_count", rank: 3,
		rebuttal: "追问「是不是每省只有一个点」：按省/市/场景的完整分布见举证数据包第六页覆盖矩阵，" +
			"该页同时给出校园、社区、下沉县域的点位构成，不回避集中度。",
	},
	{
		key: "window_contributors", rank: 4,
		rebuttal: "追问「注册量和真实参与差多少」：本数字已按用户去重，统计的是周期内真实发生过回收行为的人，" +
			"不是注册数；注册数在申报书数据页另行列示。",
	},
	{
		key: "recovery_points", rank: 5,
		rebuttal: "追问「点位是不是只挂了个牌」：每个点位的核证订单数与回收量见覆盖矩阵，" +
			"零订单点位在该页如实显示为 0，未做隐藏。",
	},
	{
		key: "cert_records", rank: 6,
		rebuttal: "追问「上链是不是噱头」：存证记录与订单一一对应，可现场抽取任意一单核对哈希；" +
			"链上存证不改变业务口径，仅提供不可篡改的时间戳。",
	},
	{
		key: "sinking_rate", rank: 7, isRate: true,
		rebuttal: "追问「分母多大」：分母为全部回收点数，与「累计建成回收点数」同源；" +
			"分省分市明细见覆盖矩阵，避免以小分母放大占比。",
	},
	{
		key: "total_users", rank: 8,
		rebuttal: "追问「有多少是活跃的」：注册量不等于参与量，周期内去重参与用户数在本页另行列示；" +
			"两个数字刻意同时给出，不用注册量替代活跃度。",
	},
}

// BuildSheet assembles the pitch page for [start, end].
func (s *PitchService) BuildSheet(start, end time.Time, contest string) (*PitchSheet, error) {
	app, err := s.app.BuildSheet(start, end, contest)
	if err != nil {
		return nil, err
	}

	byKey := make(map[string]MetricItem, len(app.Metrics))
	for _, m := range app.Metrics {
		byKey[m.Key] = m
	}

	sheet := &PitchSheet{
		Contest:     app.Contest,
		Start:       app.Start,
		End:         app.End,
		GeneratedAt: app.GeneratedAt,
		Cards:       []PitchCard{},
		Withheld:    []WithheldCard{},
		Omitted:     []WithheldCard{},
	}

	// The sample that supports the derived figures. window_verified is the
	// count of orders that actually passed verification — the only honest
	// denominator for "how much evidence is behind this number".
	verified := byKey["window_verified"].Value
	points := byKey["recovery_points"].Value

	eligible := make([]PitchCard, 0, len(pitchSpecs))
	for _, spec := range pitchSpecs {
		m, ok := byKey[spec.key]
		if !ok {
			// Absent rather than zero: the coverage metrics are omitted
			// entirely when no coverage service is wired. Inventing a card
			// for a metric that was never computed is exactly the fabrication
			// ApplicationService avoids by leaving it out.
			continue
		}

		if reason, advice, blocked := gate(spec, m, verified, points); blocked {
			sheet.Withheld = append(sheet.Withheld, WithheldCard{
				Key: m.Key, Label: m.Label, Value: m.Display,
				Reason: reason, Advice: advice,
			})
			continue
		}

		eligible = append(eligible, PitchCard{
			Key:       m.Key,
			Headline:  m.Display,
			Label:     m.Label,
			Qualifier: qualifier(m, app.Start, app.End),
			Rebuttal:  spec.rebuttal,
			Source:    m.Source,
			Rank:      spec.rank,
		})
	}

	sort.SliceStable(eligible, func(i, j int) bool { return eligible[i].Rank < eligible[j].Rank })

	for i, c := range eligible {
		if i < maxCards {
			sheet.Cards = append(sheet.Cards, c)
			continue
		}
		// Over the cap. The figure is fine; there is simply no room. Saying so
		// is the difference between a deliberate edit and an invisible loss.
		sheet.Omitted = append(sheet.Omitted, WithheldCard{
			Key: c.Key, Label: c.Label, Value: c.Headline,
			Reason: fmt.Sprintf("一页最多 %d 张卡片，本条排序第 %d 位，未进入版面", maxCards, i+1),
			Advice: "该数字并无问题，如需上台请替换掉前面某一张，或放入备用页应对追问",
		})
	}

	sheet.Caveats = pitchCaveats(app)
	sheet.Limits = pitchLimits()
	return sheet, nil
}

// gate decides whether a real figure is safe to put on screen. Every rejection
// names the number that triggered it, because "样本不足" without the count is
// advice a team cannot act on.
func gate(spec cardSpec, m MetricItem, verified, points float64) (reason, advice string, blocked bool) {
	// A zero is never an achievement. Rendering "0 kg" as a headline card is
	// worse than leaving the slot empty: it draws the eye to the one figure
	// the team least wants discussed.
	if m.Value == 0 {
		return "数值为 0，0 不是成绩，放上台只会把注意力引到最不利的一格",
			"待该指标产生真实数据后再上台；申报书数据页仍会如实列出 0，不隐瞒", true
	}
	if m.Value < 0 {
		// Should be unreachable. If it ever fires, something upstream is
		// broken and the last place that should surface is a projector.
		return fmt.Sprintf("数值为负（%s），疑似数据缺陷", m.Display),
			"先排查数据来源，负值指标在修复前不得进入任何对外材料", true
	}
	if spec.needsBulk && verified < sampleFloor {
		return fmt.Sprintf("支撑样本仅 %.0f 单已核证订单，低于 %d 单门槛", verified, sampleFloor),
			fmt.Sprintf("台上「这个数字有多少单支撑」是必问项；样本达到 %d 单前，"+
				"建议改用「试点期内」限定表述，或直接讲单点位案例", sampleFloor), true
	}
	if spec.isRate && points < rateDenominatorFloor {
		return fmt.Sprintf("占比分母仅 %.0f 个点位，低于 %d 个门槛，每个点位价值超过 %.0f 个百分点",
				points, rateDenominatorFloor, 100/max1(points)),
			"分母过小的占比在台上会被当作粉饰；建议直接讲绝对数量（几个点位），比百分比更可信", true
	}
	return "", "", false
}

// qualifier keeps the headline honest without shrinking the font. A cumulative
// figure and a windowed figure look identical on a slide, and conflating them
// is the most common way a pitch number stops matching the paperwork.
func qualifier(m MetricItem, start, end string) string {
	if strings.HasPrefix(m.Key, "cumulative_") || m.Key == "total_users" ||
		m.Key == "recovery_points" || strings.HasSuffix(m.Key, "_count") ||
		m.Key == "sinking_rate" {
		return "平台累计（截至 " + end + "）"
	}
	return "统计周期 " + start + " ~ " + end
}

func pitchCaveats(app *ApplicationSheet) []string {
	out := []string{
		"本页所有数字直接取自申报书数据页，未做任何二次计算——路演口径与申报材料口径永远一致。",
		"重量与减碳量仅统计已核证订单，待核验与被驳回订单一律不计入。",
		"每张卡片附「被追问时怎么答」，是给讲述人看的，不要投到屏幕上。",
	}
	// The integrity check already ran upstream; surfacing its verdict here
	// stops a team from projecting a figure the self-check had reservations
	// about without knowing it.
	if app.Integrity.Overall != "" {
		out = append(out, "数据可信度自查结论："+app.Integrity.Overall+
			"（详见申报书数据页，本页不重复体检）。")
	}
	return out
}

func pitchLimits() []string {
	return []string{
		"本页不能证明什么：不证明技术先进性、不证明商业模式可持续、不证明社会影响的因果关系，" +
			"它只证明这些运营数字来自同一套可复算的口径。",
		"本页刻意不生成「领先」「首个」「最大」「唯一」一类表述——" +
			"无同业基准数据支撑的最高级说法，在答辩现场是负资产。",
		"被扣下的指标（Withheld）不是坏数据，它们仍完整保留在申报书数据页；" +
			"扣下的只是「把它放大投到屏幕上」这个动作。",
	}
}

// max1 guards the percentage-per-unit hint against a zero denominator.
func max1(v float64) float64 {
	if v < 1 {
		return 1
	}
	return v
}
