package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"gorm.io/gorm"
)

// Two fixtures, because the whole point of S5 is that the same code must
// behave differently at pilot scale and at real scale.
//
//	pilot  — 3 verified orders, 2 points: every derived figure is too thin to
//	         project, and the page has to say so instead of shipping a headline.
//	scaled — 40 verified orders, 12 points: the gates open and the cards appear.
//
// A test suite that only exercised one of them would be certifying half a
// feature.

func newPitchService(t *testing.T, db *gorm.DB) *PitchService {
	t.Helper()
	return NewPitchService(newApplicationService(t, db, true))
}

func pilotPitchSheet(t *testing.T) *PitchSheet {
	t.Helper()
	db := newEvidenceTestDB(t)
	seedApplicationData(t, db)
	s, err := newPitchService(t, db).BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("build pilot pitch sheet: %v", err)
	}
	return s
}

// seedScaledData grows the fixture past every gate: 40 verified orders spread
// over 12 recovery points. The weights are varied rather than uniform so the
// aggregate is not trivially reconstructible from a single multiplication.
func seedScaledData(t *testing.T, db *gorm.DB) {
	t.Helper()

	users := make([]model.User, 0, 40)
	for i := 1; i <= 40; i++ {
		users = append(users, model.User{
			OpenID:     fmt.Sprintf("scaled_u%d", i),
			InviteCode: fmt.Sprintf("SIC%03d", i),
			CreatedAt:  appMar,
		})
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("seed scaled users: %v", err)
	}

	points := make([]model.RecoveryPoint, 0, 12)
	for i := 1; i <= 12; i++ {
		p := model.RecoveryPoint{
			Name:    fmt.Sprintf("规模期回收点%02d", i),
			Address: "浙江省杭州市西湖区余杭塘路866号",
			Lat:     30.3, Lng: 120.0, ManagerUserID: 1, Status: "ACTIVE",
			ProvinceCode: "330000", Province: "浙江省", City: "杭州市",
			SceneType: "校园", UrbanRural: "城区",
		}
		// A minority of sinking points keeps 下沉点位占比 a real, non-trivial
		// fraction rather than 0% or 100%.
		if i > 9 {
			p.City = "丽水市"
			p.UrbanRural = "县域"
		}
		points = append(points, p)
	}
	if err := db.Create(&points).Error; err != nil {
		t.Fatalf("seed scaled points: %v", err)
	}

	orders := make([]model.RecyclingOrder, 0, 40)
	for i := 1; i <= 40; i++ {
		orders = append(orders, model.RecyclingOrder{
			UserId:            uint64(i),
			RecoveryPointID:   uint64(i%12 + 1),
			MaterialType:      "PET",
			WeightKg:          float64(2 + i%5),
			CarbonReductionKg: float64(1 + i%3),
			Status:            "VERIFIED",
			CreatedAt:         appMar,
		})
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatalf("seed scaled orders: %v", err)
	}
}

func scaledPitchSheet(t *testing.T) *PitchSheet {
	t.Helper()
	db := newEvidenceTestDB(t)
	seedScaledData(t, db)
	s, err := newPitchService(t, db).BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("build scaled pitch sheet: %v", err)
	}
	return s
}

func pitchCard(t *testing.T, s *PitchSheet, key string) PitchCard {
	t.Helper()
	for _, c := range s.Cards {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("card %q not on the page; cards = %+v", key, s.Cards)
	return PitchCard{}
}

func pitchWithheld(s *PitchSheet, key string) (WithheldCard, bool) {
	for _, w := range s.Withheld {
		if w.Key == key {
			return w, true
		}
	}
	return WithheldCard{}, false
}

// The single most important property of this page: it is a view, not a second
// calculation. If a pitch figure could drift from the submitted paperwork, the
// page would be actively dangerous.
func TestPitchFiguresAreLiftedVerbatimFromTheApplicationSheet(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedScaledData(t, db)

	app, err := newApplicationService(t, db, true).BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("build application sheet: %v", err)
	}
	pitch, err := newPitchService(t, db).BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("build pitch sheet: %v", err)
	}

	for _, c := range pitch.Cards {
		m := findMetric(t, app, c.Key)
		if c.Headline != m.Display {
			t.Errorf("card %s headline = %q but application sheet says %q — the pitch page must never recompute",
				c.Key, c.Headline, m.Display)
		}
		if c.Source != m.Source {
			t.Errorf("card %s source = %q, want %q", c.Key, c.Source, m.Source)
		}
	}
	if len(pitch.Cards) == 0 {
		t.Fatal("scaled fixture produced no cards at all")
	}
}

// At pilot scale the derived figures rest on three orders. A judge's first
// question is always "这个数字有多少单支撑", and 3 is not an answer a team
// wants to give while the number is on screen behind them.
func TestThinSampleKeepsDerivedFiguresOffTheSlide(t *testing.T) {
	s := pilotPitchSheet(t)

	for _, key := range []string{"cumulative_weight", "cumulative_carbon"} {
		w, ok := pitchWithheld(s, key)
		if !ok {
			t.Errorf("%s was projected despite a 3-order sample; withheld = %+v", key, s.Withheld)
			continue
		}
		// "样本不足" without the count is advice nobody can act on.
		if !strings.Contains(w.Reason, "3") {
			t.Errorf("%s reason = %q, want it to name the actual sample size", key, w.Reason)
		}
		if !strings.Contains(w.Reason, fmt.Sprint(sampleFloor)) {
			t.Errorf("%s reason = %q, want it to name the threshold", key, w.Reason)
		}
		if w.Advice == "" {
			t.Errorf("%s was withheld with no advice on what to do instead", key)
		}
		if w.Value == "" {
			t.Errorf("%s withheld without its value — the number is not secret, it is just not a headline", key)
		}
	}
}

// The mirror image: once the evidence is there, the gate must actually open.
// A filter that never passes anything is indistinguishable from a broken one.
func TestGatesOpenOnceTheSampleIsRealAndCardsCarryTheirRebuttal(t *testing.T) {
	s := scaledPitchSheet(t)

	c := pitchCard(t, s, "cumulative_weight")
	if c.Headline == "" {
		t.Error("cumulative_weight card has no headline")
	}
	if c.Rebuttal == "" {
		t.Error("card shipped without the answer to the question it invites")
	}
	// The rebuttal has to point somewhere checkable, not just sound reassuring.
	if !strings.Contains(c.Rebuttal, "举证数据包") {
		t.Errorf("rebuttal = %q, want it to point at verifiable backing", c.Rebuttal)
	}
	if _, withheld := pitchWithheld(s, "cumulative_weight"); withheld {
		t.Error("cumulative_weight is both on the slide and withheld")
	}
}

// A percentage on a denominator of two says "one of our two points". It is
// arithmetically true and rhetorically indefensible.
func TestSmallDenominatorPercentageIsNotProjected(t *testing.T) {
	s := pilotPitchSheet(t)

	w, ok := pitchWithheld(s, "sinking_rate")
	if !ok {
		// Only meaningful if the metric exists at all in this fixture.
		for _, c := range s.Cards {
			if c.Key == "sinking_rate" {
				t.Fatalf("sinking_rate projected on a 2-point denominator; card = %+v", c)
			}
		}
		return
	}
	if !strings.Contains(w.Reason, "分母") {
		t.Errorf("reason = %q, want it to name the denominator problem", w.Reason)
	}
	if !strings.Contains(w.Advice, "绝对数量") {
		t.Errorf("advice = %q, want it to steer toward the absolute count", w.Advice)
	}
}

// Zero is the one number a team must never enlarge. Projecting "0 条" invites
// the exact conversation the slide exists to avoid.
func TestZeroIsNeverDressedAsAnAchievement(t *testing.T) {
	s := pilotPitchSheet(t)

	for _, c := range s.Cards {
		if strings.HasPrefix(strings.TrimSpace(c.Headline), "0 ") ||
			strings.TrimSpace(c.Headline) == "0" {
			t.Errorf("card %s projects a zero headline %q", c.Key, c.Headline)
		}
	}
	// And the zero must still be accounted for, not vanished.
	if len(s.Withheld) == 0 {
		t.Error("pilot fixture withheld nothing at all — the gates are not running")
	}
}

// One page means one page. But an invisible truncation is how a team discovers
// mid-pitch that the metric they rehearsed is not on the slide.
func TestPageCapIsEnforcedAndEveryDropIsReported(t *testing.T) {
	s := scaledPitchSheet(t)

	if len(s.Cards) > maxCards {
		t.Errorf("page carries %d cards, cap is %d", len(s.Cards), maxCards)
	}
	for _, o := range s.Omitted {
		if o.Reason == "" {
			t.Errorf("omitted %s with no reason", o.Key)
		}
		if !strings.Contains(o.Reason, "版面") {
			t.Errorf("omitted %s reason = %q, want it to distinguish a layout cut from a quality rejection",
				o.Key, o.Reason)
		}
	}
	// Nothing may be silently lost: every eligible metric ends up either on
	// the page or in one of the two disclosure lists.
	seen := map[string]bool{}
	for _, c := range s.Cards {
		seen[c.Key] = true
	}
	for _, w := range s.Withheld {
		if seen[w.Key] {
			t.Errorf("%s appears both on the page and in Withheld", w.Key)
		}
		seen[w.Key] = true
	}
	for _, o := range s.Omitted {
		if seen[o.Key] {
			t.Errorf("%s appears twice across page/withheld/omitted", o.Key)
		}
		seen[o.Key] = true
	}
}

// Cumulative and windowed figures look identical at 48pt. Conflating them is
// the most common way a rehearsed pitch number stops matching the paperwork.
func TestEveryCardDeclaresWhetherItIsCumulativeOrWindowed(t *testing.T) {
	s := scaledPitchSheet(t)

	for _, c := range s.Cards {
		if c.Qualifier == "" {
			t.Errorf("card %s carries no period qualifier", c.Key)
		}
		if !strings.Contains(c.Qualifier, "累计") && !strings.Contains(c.Qualifier, "统计周期") {
			t.Errorf("card %s qualifier = %q, want it to state cumulative vs windowed", c.Key, c.Qualifier)
		}
	}
}

// Borrowed from draft-pitch's check-overpromise.py, which exists because the
// generators it ships with reach for superlatives unprompted. Ours must not
// produce them at all — there is no benchmark dataset behind "领先" and an
// unsupported superlative is a liability on stage, not an asset.
func TestPageNeverManufacturesSuperlatives(t *testing.T) {
	s := scaledPitchSheet(t)

	var corpus []string
	for _, c := range s.Cards {
		corpus = append(corpus, c.Label, c.Qualifier, c.Rebuttal, c.Headline)
	}
	for _, w := range append(append([]WithheldCard{}, s.Withheld...), s.Omitted...) {
		corpus = append(corpus, w.Label, w.Reason, w.Advice)
	}
	corpus = append(corpus, s.Caveats...)

	for _, text := range corpus {
		if term, ok := findSuperlative(text); ok {
			t.Errorf("generated copy contains unsupported superlative %q in %q", term, text)
		}
	}

	// The ban is a promise the page makes explicitly, so the promise itself
	// must survive refactoring. Limits are checked separately because that is
	// where the word legitimately appears — as the thing being refused.
	joined := strings.Join(s.Limits, "\n")
	if !strings.Contains(joined, "领先") || !strings.Contains(joined, "最高级") {
		t.Errorf("limits = %q, want an explicit statement that superlatives are withheld", joined)
	}
}

// A one-pager that lists only what it can prove, without saying what it cannot,
// is still overclaiming — just more quietly.
func TestPageStatesWhatItCannotProve(t *testing.T) {
	s := scaledPitchSheet(t)

	joined := strings.Join(s.Limits, "\n")
	for _, want := range []string{"不能证明", "技术先进性", "因果"} {
		if !strings.Contains(joined, want) {
			t.Errorf("limits missing %q; got %q", want, joined)
		}
	}
	caveats := strings.Join(s.Caveats, "\n")
	if !strings.Contains(caveats, "未做任何二次计算") {
		t.Errorf("caveats = %q, want the single-source guarantee stated on the page", caveats)
	}
	// The rebuttals are speaker notes. Projecting them defeats the one-page cap.
	if !strings.Contains(caveats, "不要投到屏幕上") {
		t.Errorf("caveats = %q, want the speaker-note warning", caveats)
	}
}

// An empty platform must produce an empty-but-honest page rather than a grid
// of zeros that reads like a failed product.
func TestEmptyPlatformYieldsNoCardsRatherThanZeroCards(t *testing.T) {
	db := newEvidenceTestDB(t)
	s, err := newPitchService(t, db).BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("build empty pitch sheet: %v", err)
	}

	if len(s.Cards) != 0 {
		t.Errorf("empty platform produced %d cards: %+v", len(s.Cards), s.Cards)
	}
	if len(s.Withheld) == 0 {
		t.Error("nothing withheld and nothing shown — the page silently vanished")
	}
	for _, w := range s.Withheld {
		if !strings.Contains(w.Reason, "0 不是成绩") && !strings.Contains(w.Reason, "样本") &&
			!strings.Contains(w.Reason, "分母") {
			t.Errorf("withheld %s with an unhelpful reason %q", w.Key, w.Reason)
		}
	}
}

// Guard against a future edit that "helpfully" adds a total. A pitch page with
// a merged headline number is exactly the artefact S3 and S4 refuse to emit,
// and the reasoning does not change just because the medium is a slide.
func TestPitchSheetExposesNoAggregateScore(t *testing.T) {
	s := scaledPitchSheet(t)

	for _, c := range s.Cards {
		for _, banned := range []string{"综合得分", "总分", "综合指数", "健康度"} {
			if strings.Contains(c.Label, banned) {
				t.Errorf("card %s label %q invents a composite score with no methodology behind it",
					c.Key, c.Label)
			}
		}
	}
}

// The withheld list is advice, and advice that repeats itself gets ignored.
func TestWithheldEntriesAreUniquePerMetric(t *testing.T) {
	s := pilotPitchSheet(t)

	seen := map[string]int{}
	for _, w := range s.Withheld {
		seen[w.Key]++
	}
	for k, n := range seen {
		if n > 1 {
			t.Errorf("metric %s withheld %d times", k, n)
		}
	}
}

// Ranking is editorial, but it must be deterministic: two exports of the same
// data that order the slide differently make the team re-rehearse for nothing.
func TestCardOrderIsDeterministicAndRankAscending(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedScaledData(t, db)
	svc := newPitchService(t, db)

	first, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	second, err := svc.BuildSheet(appWinS, appWinE, "挑战杯")
	if err != nil {
		t.Fatalf("second build: %v", err)
	}

	if len(first.Cards) != len(second.Cards) {
		t.Fatalf("card count drifted between builds: %d vs %d", len(first.Cards), len(second.Cards))
	}
	for i := range first.Cards {
		if first.Cards[i].Key != second.Cards[i].Key {
			t.Errorf("card %d: %s then %s — ordering is not stable",
				i, first.Cards[i].Key, second.Cards[i].Key)
		}
		if i > 0 && first.Cards[i-1].Rank > first.Cards[i].Rank {
			t.Errorf("cards out of rank order at %d: %d before %d",
				i, first.Cards[i-1].Rank, first.Cards[i].Rank)
		}
	}
}

// Windowing must still work: a pitch page is generated per contest window, and
// a builder that ignored the dates would quietly quote lifetime figures under
// a windowed heading.
func TestWindowIsHonouredInTheHeader(t *testing.T) {
	db := newEvidenceTestDB(t)
	seedScaledData(t, db)

	narrow := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	s, err := newPitchService(t, db).BuildSheet(narrow, appWinE, "互联网+")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if s.Contest != "互联网+" {
		t.Errorf("Contest = %q, want 互联网+", s.Contest)
	}
	if s.Start == "" || s.End == "" || s.GeneratedAt == "" {
		t.Errorf("header incomplete: start=%q end=%q generated=%q", s.Start, s.End, s.GeneratedAt)
	}
	for _, c := range s.Cards {
		if strings.Contains(c.Qualifier, "统计周期") && !strings.Contains(c.Qualifier, s.Start) {
			t.Errorf("card %s claims a window but does not name it: %q", c.Key, c.Qualifier)
		}
	}
}

// findSuperlative looks for marketing superlatives, not for substrings.
//
// The naive version of this check (strings.Contains over a banned list) fires
// on 「举证数据包第一页」 — a page reference, not a boast. Deleting the
// assertion would give up the protection; rewording the copy to dodge it would
// let a test degrade the product. The third option is to make the assertion
// mean what it was always supposed to mean: flag 第一 when it modifies the
// project, not when it counts something.
//
// So each banned term carries the continuations that make it a neutral
// reference. Anything else is treated as a claim.
var superlativeExemptions = map[string][]string{
	// counters and ordinals
	"第一": {"页", "章", "节", "条", "列", "行", "步", "位", "期", "季", "阶段", "批", "轮", "版", "作者", "时间"},
	// engineering vocabulary that legitimately uses the word
	"唯一": {"真源", "标识", "来源", "键", "索引", "约束"},
	"最大": {"值", "长度", "深度", "并发", "连接", "重试", "条数", "宽度"},
	// these have no neutral reading in judge-facing copy
	"领先":   nil,
	"首个":   nil,
	"颠覆":   nil,
	"革命性":  nil,
	"填补空白": nil,
}

func findSuperlative(text string) (string, bool) {
	for term, exempt := range superlativeExemptions {
		for idx := 0; ; {
			at := strings.Index(text[idx:], term)
			if at < 0 {
				break
			}
			pos := idx + at
			rest := text[pos+len(term):]
			benign := false
			for _, e := range exempt {
				if strings.HasPrefix(rest, e) {
					benign = true
					break
				}
			}
			if !benign {
				return term, true
			}
			idx = pos + len(term)
		}
	}
	return "", false
}

// The linter itself needs a test, or a future exemption typo turns the guard
// above into a permanent pass.
func TestSuperlativeDetectorSeparatesBoastsFromReferences(t *testing.T) {
	boasts := []string{
		"全国领先的回收平台",
		"首个校园塑料回收系统",
		"行业唯一",
		"覆盖规模最大",
		"第一的市场份额",
		"颠覆传统回收模式",
	}
	for _, s := range boasts {
		if _, ok := findSuperlative(s); !ok {
			t.Errorf("%q slipped through the superlative check", s)
		}
	}

	references := []string{
		"明细见举证数据包第一页，口径与申报书完全一致",
		"覆盖矩阵是区域数据的唯一真源",
		"第一作者须为学生",
		"最大长度限制为 4096 字节",
		"分省明细见第六页第一列",
	}
	for _, s := range references {
		if term, ok := findSuperlative(s); ok {
			t.Errorf("%q was flagged as a superlative on %q — the check is too literal", s, term)
		}
	}
}

var _ = repository.NewUserRepository
