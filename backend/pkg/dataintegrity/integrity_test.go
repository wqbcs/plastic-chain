package dataintegrity

import (
	"math"
	"math/rand"
	"testing"
)

// ---------------------------------------------------------------------------
// Overall
// ---------------------------------------------------------------------------

func TestOverallPicksWorstLevel(t *testing.T) {
	cases := []struct {
		name string
		in   []Finding
		want Level
	}{
		{"empty", nil, LevelOK},
		{"all ok", []Finding{{Level: LevelOK}, {Level: LevelOK}}, LevelOK},
		{"inconclusive beats ok", []Finding{{Level: LevelOK}, {Level: LevelInconclusive}}, LevelInconclusive},
		{"notice beats inconclusive", []Finding{{Level: LevelInconclusive}, {Level: LevelNotice}}, LevelNotice},
		{"warn beats all", []Finding{{Level: LevelWarn}, {Level: LevelOK}, {Level: LevelNotice}}, LevelWarn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Overall(tc.in); got != tc.want {
				t.Fatalf("Overall = %s, want %s", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Round-number bias
// ---------------------------------------------------------------------------

func TestRoundNumbersRefusesSmallSample(t *testing.T) {
	// 40 values, all blatantly rounded — still must NOT judge, because the
	// honest answer on a tiny sample is "cannot tell".
	vals := make([]float64, 0, 40)
	for i := 1; i <= 40; i++ {
		vals = append(vals, float64(i*10))
	}
	f := CheckRoundNumbers(vals)
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE (n=%d < %d)", f.Level, f.SampleSize, roundNumberMinSample)
	}
	if f.SampleSize != 40 {
		t.Fatalf("SampleSize = %d, want 40", f.SampleSize)
	}
}

func TestRoundNumbersCatchesHandTypedFigures(t *testing.T) {
	// 200 values, every single one a multiple of 10 → z is enormous.
	vals := make([]float64, 0, 200)
	for i := 1; i <= 200; i++ {
		vals = append(vals, float64(i*10))
	}
	f := CheckRoundNumbers(vals)
	if f.Level != LevelWarn {
		t.Fatalf("Level = %s, want WARN; summary=%q", f.Level, f.Summary)
	}
	if f.Statistic < 3 {
		t.Fatalf("z = %v, want >= 3", f.Statistic)
	}
}

func TestRoundNumbersAcceptsOrganicData(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	vals := make([]float64, 0, 500)
	for i := 0; i < 500; i++ {
		vals = append(vals, 10+rng.Float64()*990)
	}
	f := CheckRoundNumbers(vals)
	if f.Level != LevelOK {
		t.Fatalf("Level = %s, want OK; summary=%q stat=%v", f.Level, f.Summary, f.Statistic)
	}
}

func TestRoundNumbersIgnoresSingleDigitValues(t *testing.T) {
	// Values below 10 must be excluded: for them the "last digit" is the value
	// itself, which would poison the statistic.
	vals := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 0}
	f := CheckRoundNumbers(vals)
	if f.SampleSize != 0 {
		t.Fatalf("SampleSize = %d, want 0 (all values < 10)", f.SampleSize)
	}
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE", f.Level)
	}
}

func TestRoundNumbersSurvivesNaNAndInf(t *testing.T) {
	vals := []float64{math.NaN(), math.Inf(1), math.Inf(-1), 123, 456}
	f := CheckRoundNumbers(vals) // must not panic
	if f.SampleSize != 2 {
		t.Fatalf("SampleSize = %d, want 2 (NaN/Inf skipped)", f.SampleSize)
	}
}

// ---------------------------------------------------------------------------
// Arithmetic progression
// ---------------------------------------------------------------------------

func TestArithmeticRefusesShortSeries(t *testing.T) {
	f := CheckArithmetic([]float64{10, 20, 30})
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE for 3 points", f.Level)
	}
}

func TestArithmeticCatchesPerfectRamp(t *testing.T) {
	// The textbook "made-up" series: 100, 200, 300, 400, 500, 600.
	f := CheckArithmetic([]float64{100, 200, 300, 400, 500, 600})
	if f.Level != LevelWarn {
		t.Fatalf("Level = %s, want WARN; summary=%q", f.Level, f.Summary)
	}
	if f.Statistic != 0 {
		t.Fatalf("CV = %v, want 0 for a perfect ramp", f.Statistic)
	}
}

func TestArithmeticFlagsConstantSeries(t *testing.T) {
	f := CheckArithmetic([]float64{7, 7, 7, 7, 7})
	if f.Level != LevelNotice {
		t.Fatalf("Level = %s, want NOTICE for a constant series", f.Level)
	}
}

func TestArithmeticAllZeroSeriesIsNotAFalseAlarm(t *testing.T) {
	// A pilot project with no activity yet: all zeros. We label it NOTICE and
	// explicitly say "全为 0 属正常" rather than screaming fraud.
	f := CheckArithmetic([]float64{0, 0, 0, 0})
	if f.Level != LevelNotice {
		t.Fatalf("Level = %s, want NOTICE", f.Level)
	}
	if f.Detail == "" {
		t.Fatal("Detail must explain the all-zero case")
	}
}

func TestArithmeticAcceptsNoisyGrowth(t *testing.T) {
	// Real operations data: upward trend but lumpy.
	f := CheckArithmetic([]float64{18, 41, 37, 96, 88, 175})
	if f.Level != LevelOK {
		t.Fatalf("Level = %s, want OK; CV=%v summary=%q", f.Level, f.Statistic, f.Summary)
	}
}

func TestArithmeticHandlesCancellingIncrements(t *testing.T) {
	// Up-down-up-down: mean increment is 0. Must not divide by zero and must
	// not be reported as an arithmetic ramp.
	f := CheckArithmetic([]float64{50, 60, 50, 60, 50})
	if f.Level != LevelOK {
		t.Fatalf("Level = %s, want OK; summary=%q", f.Level, f.Summary)
	}
	if math.IsNaN(f.Statistic) || math.IsInf(f.Statistic, 0) {
		t.Fatalf("Statistic = %v, want finite", f.Statistic)
	}
}

// ---------------------------------------------------------------------------
// Geometric progression
// ---------------------------------------------------------------------------

func TestGeometricRefusesShortSeries(t *testing.T) {
	f := CheckGeometric([]float64{10, 20, 40})
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE", f.Level)
	}
}

func TestGeometricCatchesHockeyStick(t *testing.T) {
	// "每月增长 30%" — exactly what reviewers challenge.
	series := []float64{100}
	for i := 0; i < 6; i++ {
		series = append(series, series[len(series)-1]*1.3)
	}
	f := CheckGeometric(series)
	if f.Level != LevelWarn {
		t.Fatalf("Level = %s, want WARN; CV=%v", f.Level, f.Statistic)
	}
}

func TestGeometricInconclusiveOnZeroMonth(t *testing.T) {
	// A month with zero activity makes the ratio undefined. Reporting
	// "无法判定 + 从 0 起步是可信的" is the honest outcome.
	f := CheckGeometric([]float64{0, 12, 30, 55, 80})
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE", f.Level)
	}
	if f.Detail == "" {
		t.Fatal("Detail must explain why a zero month is fine")
	}
}

func TestGeometricAcceptsNoisyGrowth(t *testing.T) {
	f := CheckGeometric([]float64{20, 55, 48, 130, 96, 240})
	if f.Level != LevelOK {
		t.Fatalf("Level = %s, want OK; CV=%v", f.Level, f.Statistic)
	}
}

// ---------------------------------------------------------------------------
// Benford
// ---------------------------------------------------------------------------

func TestBenfordRefusesSmallSampleButStillReportsDistribution(t *testing.T) {
	vals := make([]float64, 0, 100)
	for i := 1; i <= 100; i++ {
		vals = append(vals, float64(i))
	}
	f, dist := CheckBenford(vals)
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE (n=%d < %d)", f.Level, f.SampleSize, benfordMinSample)
	}
	if len(dist) != 9 {
		t.Fatalf("len(dist) = %d, want 9 — distribution must be reported even when inconclusive", len(dist))
	}
	total := 0
	for _, d := range dist {
		total += d.Count
	}
	if total != 100 {
		t.Fatalf("distribution counts sum to %d, want 100", total)
	}
}

func TestBenfordAcceptsBenfordDistributedData(t *testing.T) {
	// Generate data that follows Benford by construction: 10^U for U~Uniform(0,3).
	rng := rand.New(rand.NewSource(7))
	vals := make([]float64, 0, 5000)
	for i := 0; i < 5000; i++ {
		vals = append(vals, math.Pow(10, rng.Float64()*3))
	}
	f, _ := CheckBenford(vals)
	if f.Level != LevelOK {
		t.Fatalf("Level = %s, want OK; MAD=%v summary=%q", f.Level, f.Statistic, f.Summary)
	}
}

func TestBenfordFlagsUniformDigits(t *testing.T) {
	// Uniform leading digits (1..9 equally) deviate strongly from Benford.
	vals := make([]float64, 0, 900)
	for i := 0; i < 900; i++ {
		vals = append(vals, float64((i%9)+1)*100)
	}
	f, _ := CheckBenford(vals)
	if f.Level != LevelNotice {
		t.Fatalf("Level = %s, want NOTICE; MAD=%v", f.Level, f.Statistic)
	}
	// Critically: the wording must NOT accuse the team of fraud.
	if f.Detail == "" {
		t.Fatal("Detail must explain that deviation != fraud")
	}
}

func TestBenfordNeverEscalatesToWarn(t *testing.T) {
	// Deviating from Benford is legitimately common for bounded business data,
	// so this check must never produce a blocking WARN — that would create
	// exactly the kind of false accusation the package is designed to avoid.
	vals := make([]float64, 0, 1000)
	for i := 0; i < 1000; i++ {
		vals = append(vals, 900+float64(i%10)) // all leading digit 9
	}
	f, _ := CheckBenford(vals)
	if f.Level == LevelWarn {
		t.Fatalf("Benford must never return WARN, got %s (MAD=%v)", f.Level, f.Statistic)
	}
}

func TestLeadingDigit(t *testing.T) {
	cases := []struct {
		in   float64
		want int
		ok   bool
	}{
		{0, 0, false},
		{math.NaN(), 0, false},
		{math.Inf(1), 0, false},
		{1, 1, true},
		{9.99, 9, true},
		{123.4, 1, true},
		{-874, 8, true},
		{0.0032, 3, true},
		{1e300, 1, true},
		{1e-300, 1, true},
		{999999, 9, true},
	}
	for _, tc := range cases {
		got, ok := leadingDigit(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("leadingDigit(%v) = (%d,%v), want (%d,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestBenfordExpectedSumsToOne(t *testing.T) {
	sum := 0.0
	for _, e := range benfordExpected {
		sum += e
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatalf("benfordExpected sums to %v, want 1", sum)
	}
}

// ---------------------------------------------------------------------------
// Robustness: no check may panic or emit NaN on degenerate input
// ---------------------------------------------------------------------------

func TestNoCheckPanicsOnDegenerateInput(t *testing.T) {
	inputs := [][]float64{
		nil,
		{},
		{0},
		{math.NaN()},
		{math.Inf(1), math.Inf(-1)},
		{-1, -2, -3, -4, -5},
		{0, 0, 0, 0, 0, 0},
	}
	for i, in := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("input #%d panicked: %v", i, r)
				}
			}()
			findings := []Finding{
				CheckRoundNumbers(in),
				CheckArithmetic(in),
				CheckGeometric(in),
			}
			bf, dist := CheckBenford(in)
			findings = append(findings, bf)
			for _, f := range findings {
				if math.IsNaN(f.Statistic) || math.IsInf(f.Statistic, 0) {
					t.Fatalf("input #%d check %s produced non-finite statistic %v", i, f.ID, f.Statistic)
				}
				if f.Level == "" {
					t.Fatalf("input #%d check %s has empty level", i, f.ID)
				}
				if f.Summary == "" {
					t.Fatalf("input #%d check %s has empty summary", i, f.ID)
				}
			}
			if len(dist) != 9 {
				t.Fatalf("input #%d: distribution len %d, want 9", i, len(dist))
			}
		}()
	}
}

func TestEveryFindingIsSelfDescribing(t *testing.T) {
	// A workbook cell showing a bare number helps nobody; every finding must
	// carry a name, a statistic label and a reference the team can cite.
	vals := make([]float64, 0, 600)
	for i := 1; i <= 600; i++ {
		vals = append(vals, float64(i)*1.37)
	}
	bf, _ := CheckBenford(vals)
	all := []Finding{
		CheckRoundNumbers(vals),
		CheckArithmetic(vals),
		CheckGeometric(vals),
		bf,
	}
	for _, f := range all {
		if f.ID == "" || f.Name == "" || f.StatisticName == "" || f.Reference == "" {
			t.Fatalf("finding %+v is missing descriptive metadata", f)
		}
		if _, ok := severityRank[f.Level]; !ok {
			t.Fatalf("finding %s has unknown level %q", f.ID, f.Level)
		}
	}
}

// ---------------------------------------------------------------------------
// Threshold-band / negative-input gaps (P0-01 adversarial coverage)
// ---------------------------------------------------------------------------

// TestRoundNumbersNoticeBand locks the middle z band [2.0, 3.0): a mild
// over-representation of terminal zeros must land on NOTICE, neither the
// blocking WARN nor the clean OK. n=300, 41 values end in 0 (z≈2.12).
func TestRoundNumbersNoticeBand(t *testing.T) {
	vals := make([]float64, 0, 300)
	for i := 1; i <= 41; i++ { // 41 values ending in 0
		vals = append(vals, float64(10*i))
	}
	for i := 1; i <= 259; i++ { // 259 values ending in 1 (never 0)
		vals = append(vals, float64(10*i+1))
	}
	f := CheckRoundNumbers(vals)
	if f.SampleSize != 300 {
		t.Fatalf("SampleSize = %d, want 300", f.SampleSize)
	}
	if f.Level != LevelNotice {
		t.Fatalf("Level = %s, want NOTICE (z=%v, summary=%q)", f.Level, f.Statistic, f.Summary)
	}
	if f.Statistic < 2.0 || f.Statistic >= 3.0 {
		t.Fatalf("z = %v, want in [2.0, 3.0) Notice band", f.Statistic)
	}
}

// TestArithmeticNoticeBand locks the CV band [0.02, 0.10): a mildly uniform
// ramp must be NOTICE, not a WARN (near-perfect) nor OK (noisy).
// Increments [10,11,10,11,10] → mean 10.4, sd ≈0.490, CV ≈0.047.
func TestArithmeticNoticeBand(t *testing.T) {
	f := CheckArithmetic([]float64{0, 10, 21, 31, 42, 52})
	if f.Level != LevelNotice {
		t.Fatalf("Level = %s, want NOTICE; CV=%v summary=%q", f.Level, f.Statistic, f.Summary)
	}
	if f.Statistic < 0.02 || f.Statistic >= 0.10 {
		t.Fatalf("CV = %v, want in [0.02, 0.10) Notice band", f.Statistic)
	}
}

// TestGeometricInconclusiveOnNegativeMonth guards the negative-value branch: a
// negative reading makes the growth ratio undefined, so the honest outcome is
// INCONCLUSIVE rather than a computed (or divided) verdict.
func TestGeometricInconclusiveOnNegativeMonth(t *testing.T) {
	f := CheckGeometric([]float64{-10, 20, 30, 40})
	if f.Level != LevelInconclusive {
		t.Fatalf("Level = %s, want INCONCLUSIVE on a negative reading", f.Level)
	}
	if f.Detail == "" {
		t.Fatal("Detail must explain why the negative reading is undefined")
	}
}
