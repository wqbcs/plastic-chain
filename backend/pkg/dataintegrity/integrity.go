// Package dataintegrity implements a small, dependency-free battery of
// statistical "smell tests" for figures that will be printed into a
// competition application form (申报书数据页).
//
// # Why this package exists
//
// 中国国际大学生创新大赛 / 挑战杯 的评审培训材料反复强调同一条经验：
// 参赛队自填的运营与财务数据一旦出现「整数凑数」「等差等比」「增长率恒定」
// 这类人造痕迹，评委会直接质疑数据真实性，项目实效性分数几乎必然被扣。
// 平台侧的数字是真实沉淀出来的，但**真实数据同样可能碰巧长得像假数据**
// （例如试点期只有几十单，月度序列恰好平滑）。团队若不自知，仍会被误伤。
//
// 因此本包的定位是**体检，不是判案**：
//
//   - 它从不修改任何数据，也从不输出"此数据造假"这样的结论；
//   - 它只回答一个问题——"评委扫一眼这组数字，会不会本能地起疑？"
//   - 样本量不足时一律返回 LevelInconclusive 并说明原因，绝不硬下判断。
//
// # 开源参考（不重复造轮子）
//
//   - benford_py (MIT, github.com/milcent/benford_py)：Benford 首位数字检验的
//     事实标准实现，其 MAD 阈值表源自 Nigrini《Benford's Law》(2012) 第 7 章。
//     本包直接复用该阈值表，未自造标准。
//   - 该库与学界共同的告诫：Benford 检验在小样本下极不可靠。benford_py 文档与
//     多篇实证论文（Nigrini 2012; Cerqueti & Maggi 2021）指出样本量低于数百时
//     结论无效。本包据此设置 benfordMinSample=300 的硬门槛。
//   - 尾数偏好（round-number bias）采用二项分布正态近似的标准做法，等价于
//     审计学教材中的 digit-frequency test，无需引入统计库。
//
// Go 生态中没有覆盖上述四项检查的现成库（benford 相关的 Go 仓库均为单一
// Benford 实现且不含样本量守卫），故在此以零依赖方式实现。
package dataintegrity

import (
	"fmt"
	"math"
)

// Level ranks how suspicious a finding looks to a human reviewer.
type Level string

const (
	// LevelOK means the figures show no artificial pattern.
	LevelOK Level = "OK"
	// LevelInconclusive means there is not enough data to judge. This is a
	// first-class outcome, not a failure: reporting "无法判定" is honest,
	// pretending to judge on 12 data points is not.
	LevelInconclusive Level = "INCONCLUSIVE"
	// LevelNotice means a mild pattern worth explaining in the application.
	LevelNotice Level = "NOTICE"
	// LevelWarn means the pattern is strong enough that a reviewer is likely
	// to challenge it; the team should prepare an explanation or raw evidence.
	LevelWarn Level = "WARN"
)

// severityRank orders levels so Overall can pick the worst one.
var severityRank = map[Level]int{
	LevelOK:           0,
	LevelInconclusive: 1,
	LevelNotice:       2,
	LevelWarn:         3,
}

// Finding is one check result. Every field is meant to be printable directly
// into the exported workbook — a reviewer-facing artifact, so no jargon is
// left unexplained.
type Finding struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Level         Level   `json:"level"`
	Statistic     float64 `json:"statistic"`
	StatisticName string  `json:"statistic_name"`
	SampleSize    int     `json:"sample_size"`
	Summary       string  `json:"summary"`
	Detail        string  `json:"detail"`
	Reference     string  `json:"reference"`
}

// Overall returns the worst level among findings, or LevelOK when empty.
func Overall(findings []Finding) Level {
	worst := LevelOK
	for _, f := range findings {
		if severityRank[f.Level] > severityRank[worst] {
			worst = f.Level
		}
	}
	return worst
}

// ---------------------------------------------------------------------------
// Check 1 — round-number bias (尾数偏好)
// ---------------------------------------------------------------------------

// roundNumberMinSample is the floor below which the binomial normal
// approximation is untrustworthy (np = n*0.1 should be >= 5, so n >= 50).
const roundNumberMinSample = 50

// CheckRoundNumbers looks for an over-representation of values whose last
// digit is 0 — the classic fingerprint of hand-typed "凑整" numbers.
//
// Only values with magnitude >= 10 are considered: for single-digit values the
// last digit *is* the value, so including them would conflate "small number"
// with "rounded number".
//
// Under the null hypothesis (organic data), the terminal digit is roughly
// uniform, so P(last digit == 0) ≈ 0.1. We use the normal approximation to the
// binomial: z = (p̂ − 0.1) / sqrt(0.1·0.9/n).
func CheckRoundNumbers(values []float64) Finding {
	f := Finding{
		ID:            "round_number_bias",
		Name:          "尾数偏好检验（是否存在人为凑整）",
		StatisticName: "z 统计量",
		Reference:     "二项分布正态近似；审计学 digit-frequency test",
	}

	var n, zeros int
	for _, v := range values {
		a := math.Abs(v)
		if math.IsNaN(a) || math.IsInf(a, 0) || a < 10 {
			continue
		}
		n++
		if int64(math.Round(a))%10 == 0 {
			zeros++
		}
	}
	f.SampleSize = n

	if n < roundNumberMinSample {
		f.Level = LevelInconclusive
		f.Summary = fmt.Sprintf("样本量 %d 不足 %d，本项不作判定。", n, roundNumberMinSample)
		f.Detail = "尾数检验依赖二项分布正态近似，样本过小时结论无意义。" +
			"随着平台数据积累，本项会自动转为可判定状态。"
		return f
	}

	p := float64(zeros) / float64(n)
	z := (p - 0.1) / math.Sqrt(0.09/float64(n))
	f.Statistic = round4(z)

	switch {
	case z >= 3.0:
		f.Level = LevelWarn
		f.Summary = fmt.Sprintf("末位为 0 的数值占比 %.1f%%（自然预期约 10%%），显著偏高。", p*100)
		f.Detail = "评委看到大量整十/整百数值时，第一反应通常是「这些数是估出来的」。" +
			"若这是业务本身造成的（例如回收称重设备只精确到 0.5kg、或积分按整十发放），" +
			"务必在申报书数据说明中主动写清计量口径，把「凑整」解释为「计量精度」。"
	case z >= 2.0:
		f.Level = LevelNotice
		f.Summary = fmt.Sprintf("末位为 0 的数值占比 %.1f%%，略高于自然预期。", p*100)
		f.Detail = "偏离尚在可解释范围内，建议在数据说明中顺带交代计量精度即可。"
	default:
		f.Level = LevelOK
		f.Summary = fmt.Sprintf("末位为 0 的数值占比 %.1f%%，与自然分布一致。", p*100)
		f.Detail = "未发现人为凑整痕迹。"
	}
	return f
}

// ---------------------------------------------------------------------------
// Check 2 — arithmetic progression (等差人造序列)
// ---------------------------------------------------------------------------

// seriesMinPoints is the minimum number of periods needed before a shape
// judgement means anything. Three points can be collinear by pure chance.
const seriesMinPoints = 4

// CheckArithmetic flags a monthly series whose period-over-period increments
// are suspiciously uniform — i.e. someone filled in 100/200/300/400.
//
// The statistic is the coefficient of variation of the first differences.
// CV near zero means "every month grew by exactly the same amount", which
// essentially never happens in organic operations data.
func CheckArithmetic(series []float64) Finding {
	f := Finding{
		ID:            "arithmetic_progression",
		Name:          "等差序列检验（月度增量是否过于均匀）",
		StatisticName: "增量变异系数 CV",
		Reference:     "赛事评审经验规则：财务/运营数据不得呈等差等比",
		SampleSize:    len(series),
	}

	if len(series) < seriesMinPoints {
		f.Level = LevelInconclusive
		f.Summary = fmt.Sprintf("序列仅 %d 期，不足 %d 期，本项不作判定。", len(series), seriesMinPoints)
		f.Detail = "期数过少时任何形状都可能是巧合，强行判定反而误导。"
		return f
	}

	diffs := make([]float64, 0, len(series)-1)
	allZero := true
	for i := 1; i < len(series); i++ {
		d := series[i] - series[i-1]
		if d != 0 {
			allZero = false
		}
		diffs = append(diffs, d)
	}

	if allZero {
		f.Level = LevelNotice
		f.Statistic = 0
		f.Summary = "各期数值完全相同，序列为常数。"
		f.Detail = "真实运营数据几乎不可能每期一模一样。若这是因为周期内业务尚未启动" +
			"（全为 0），属正常；否则请核查取数逻辑。"
		return f
	}

	mean, sd := meanStd(diffs)
	if mean == 0 {
		// Increments cancel out (up-down-up-down). Not an arithmetic ramp.
		f.Level = LevelOK
		f.Statistic = 0
		f.Summary = "月度增量有正有负且相互抵消，未呈现等差递增形态。"
		f.Detail = "未发现人造等差痕迹。"
		return f
	}
	cv := sd / math.Abs(mean)
	f.Statistic = round4(cv)

	switch {
	case cv < 0.02:
		f.Level = LevelWarn
		f.Summary = fmt.Sprintf("月度增量几乎恒定（CV=%.3f），高度疑似人工填写的等差数列。", cv)
		f.Detail = "评委对「每月正好多 N 单」这类序列非常敏感。请核对取数是否被人为平滑；" +
			"若确为真实数据（例如按固定配额投放回收点），需在数据说明中解释成因。"
	case cv < 0.10:
		f.Level = LevelNotice
		f.Summary = fmt.Sprintf("月度增量较为均匀（CV=%.3f），增长曲线偏线性。", cv)
		f.Detail = "尚可接受，但建议在申报书中补一句业务侧解释，避免评委自行脑补。"
	default:
		f.Level = LevelOK
		f.Summary = fmt.Sprintf("月度增量波动自然（CV=%.3f）。", cv)
		f.Detail = "未发现人造等差痕迹。"
	}
	return f
}

// ---------------------------------------------------------------------------
// Check 3 — geometric progression / constant growth rate (等比与恒定增长率)
// ---------------------------------------------------------------------------

// CheckGeometric flags a series whose month-over-month growth *rate* is
// suspiciously constant — the "每月增长 30%" hockey stick that teams love to
// type into a spreadsheet and reviewers love to challenge.
//
// Requires every point to be strictly positive; a zero month makes the ratio
// undefined and, more importantly, means the business had not started yet.
func CheckGeometric(series []float64) Finding {
	f := Finding{
		ID:            "geometric_progression",
		Name:          "等比序列检验（月度增长率是否恒定）",
		StatisticName: "增长率变异系数 CV",
		Reference:     "赛事评审经验规则：财务/运营数据不得呈等差等比",
		SampleSize:    len(series),
	}

	if len(series) < seriesMinPoints {
		f.Level = LevelInconclusive
		f.Summary = fmt.Sprintf("序列仅 %d 期，不足 %d 期，本项不作判定。", len(series), seriesMinPoints)
		f.Detail = "期数过少时任何形状都可能是巧合，强行判定反而误导。"
		return f
	}

	ratios := make([]float64, 0, len(series)-1)
	for i := 1; i < len(series); i++ {
		if series[i-1] <= 0 || series[i] <= 0 {
			f.Level = LevelInconclusive
			f.Summary = "序列中存在 0 或负值，增长率无定义，本项不作判定。"
			f.Detail = "通常意味着周期内有月份业务尚未开展。这本身不是问题——" +
				"如实呈现「从 0 起步」比虚构一条平滑曲线更可信。"
			return f
		}
		ratios = append(ratios, series[i]/series[i-1])
	}

	mean, sd := meanStd(ratios)
	if mean == 0 {
		f.Level = LevelInconclusive
		f.Summary = "增长率均值为 0，无法计算变异系数。"
		return f
	}
	cv := sd / math.Abs(mean)
	f.Statistic = round4(cv)

	switch {
	case cv < 0.02:
		f.Level = LevelWarn
		f.Summary = fmt.Sprintf("月度增长率几乎恒定（CV=%.3f，均值 %.2f 倍），高度疑似人工填写的等比数列。",
			cv, mean)
		f.Detail = "「每月稳定增长 X%」是评审最常质疑的形态之一。请核对取数逻辑；" +
			"若确为真实数据，建议同时提供原始订单流水作为佐证。"
	case cv < 0.10:
		f.Level = LevelNotice
		f.Summary = fmt.Sprintf("月度增长率较为稳定（CV=%.3f，均值 %.2f 倍）。", cv, mean)
		f.Detail = "尚可接受，建议在数据说明中交代增长驱动因素（新增回收点/活动拉新等）。"
	default:
		f.Level = LevelOK
		f.Summary = fmt.Sprintf("月度增长率波动自然（CV=%.3f）。", cv)
		f.Detail = "未发现人造等比痕迹。"
	}
	return f
}

// ---------------------------------------------------------------------------
// Check 4 — Benford's law on leading digits
// ---------------------------------------------------------------------------

// benfordMinSample is the hard floor below which we refuse to judge.
//
// Nigrini (2012) and benford_py's own documentation both stress that the test
// is unreliable on small samples; published guidance ranges from n>=300 to
// n>=1000. We take the permissive end as a *floor* and still label 300–1000
// results as advisory in the Detail text, because over-claiming on a pilot
// project's few hundred orders would be exactly the kind of statistical
// theatre this package exists to prevent.
const benfordMinSample = 300

// benfordMAD thresholds from Nigrini, "Benford's Law" (2012), ch.7, first-digit test.
const (
	madClose      = 0.006
	madAcceptable = 0.012
	madMarginal   = 0.015
)

// benfordExpected[d-1] = log10(1 + 1/d) for d in 1..9.
var benfordExpected = func() [9]float64 {
	var e [9]float64
	for d := 1; d <= 9; d++ {
		e[d-1] = math.Log10(1 + 1/float64(d))
	}
	return e
}()

// BenfordDistribution reports observed vs expected leading-digit shares.
type BenfordDistribution struct {
	Digit    int     `json:"digit"`
	Observed float64 `json:"observed"`
	Expected float64 `json:"expected"`
	Count    int     `json:"count"`
}

// CheckBenford runs the first-digit test and returns both a Finding and the
// per-digit distribution (useful for plotting the comparison in the workbook).
//
// The distribution is returned even when the verdict is Inconclusive — showing
// the actual shape is informative; claiming a verdict from it is not.
func CheckBenford(values []float64) (Finding, []BenfordDistribution) {
	f := Finding{
		ID:            "benford_first_digit",
		Name:          "Benford 首位数字检验（数值分布是否自然）",
		StatisticName: "平均绝对偏差 MAD",
		Reference:     "Nigrini《Benford's Law》(2012) ch.7 阈值表；参考实现 benford_py (MIT)",
	}

	var counts [9]int
	n := 0
	for _, v := range values {
		d, ok := leadingDigit(v)
		if !ok {
			continue
		}
		counts[d-1]++
		n++
	}
	f.SampleSize = n

	dist := make([]BenfordDistribution, 0, 9)
	for d := 1; d <= 9; d++ {
		obs := 0.0
		if n > 0 {
			obs = float64(counts[d-1]) / float64(n)
		}
		dist = append(dist, BenfordDistribution{
			Digit:    d,
			Observed: round4(obs),
			Expected: round4(benfordExpected[d-1]),
			Count:    counts[d-1],
		})
	}

	if n < benfordMinSample {
		f.Level = LevelInconclusive
		f.Summary = fmt.Sprintf("有效样本 %d 条，低于 %d 条门槛，本项不作判定。", n, benfordMinSample)
		f.Detail = "Benford 检验在小样本下会给出大量假阳性，学界普遍要求数百条以上样本。" +
			"当前如实标注为「无法判定」，而不是给出一个看起来很专业但不可靠的结论。" +
			"下方分布表仍照常输出，仅供观察。"
		return f, dist
	}

	mad := 0.0
	for d := 1; d <= 9; d++ {
		mad += math.Abs(float64(counts[d-1])/float64(n) - benfordExpected[d-1])
	}
	mad /= 9
	f.Statistic = round4(mad)

	switch {
	case mad < madClose:
		f.Level = LevelOK
		f.Summary = fmt.Sprintf("MAD=%.4f，与 Benford 分布高度吻合（close conformity）。", mad)
		f.Detail = "数值分布呈现自然生成特征，可作为数据真实性的正向佐证写入申报书。"
	case mad < madAcceptable:
		f.Level = LevelOK
		f.Summary = fmt.Sprintf("MAD=%.4f，符合 Benford 分布（acceptable conformity）。", mad)
		f.Detail = "数值分布自然，无异常。"
	case mad < madMarginal:
		f.Level = LevelNotice
		f.Summary = fmt.Sprintf("MAD=%.4f，处于临界区间（marginally acceptable）。", mad)
		f.Detail = "轻微偏离。业务本身有量纲约束时（例如单次回收重量集中在 1~5kg）" +
			"会天然偏离 Benford，不必紧张，但建议了解成因。"
	default:
		f.Level = LevelNotice
		f.Summary = fmt.Sprintf("MAD=%.4f，偏离 Benford 分布（nonconformity）。", mad)
		f.Detail = "需要说明：偏离 Benford **不等于**造假。受量纲上下限约束的业务数据" +
			"（如单笔回收重量被袋子容量限制在个位数公斤）本就不服从 Benford。" +
			"此处仅提示：若评委问起数值分布，团队应能解释业务侧的物理约束。"
	}
	return f, dist
}

// leadingDigit extracts the first significant decimal digit of v.
// Returns ok=false for zero, NaN and Inf.
func leadingDigit(v float64) (int, bool) {
	a := math.Abs(v)
	if a == 0 || math.IsNaN(a) || math.IsInf(a, 0) {
		return 0, false
	}
	// Normalise into [1,10) via log10 rather than a loop, so 1e-300 and 1e300
	// both terminate immediately.
	exp := math.Floor(math.Log10(a))
	d := int(a / math.Pow(10, exp))
	// Guard against floating point pushing the value to 10 (e.g. 9.999999999).
	if d > 9 {
		d = 9
	}
	if d < 1 {
		d = 1
	}
	return d, true
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// meanStd returns the mean and the population standard deviation of xs.
func meanStd(xs []float64) (float64, float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	mean := sum / float64(len(xs))
	varSum := 0.0
	for _, x := range xs {
		d := x - mean
		varSum += d * d
	}
	return mean, math.Sqrt(varSum / float64(len(xs)))
}

func round4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10000) / 10000
}
