package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
)

func confidencePtr(v float64) *float64 { return &v }

func realOrder() *model.RecyclingOrder {
	return &model.RecyclingOrder{
		UserId:           1,
		MaterialType:     "PET",
		WeightKg:         3.0,
		AIConfidence:     confidencePtr(0.92),
		PointAttribution: model.AttributionVerifier,
		DataSource:       model.DataSourceReal,
	}
}

func TestScanOrderFraud_CleanOrderOK(t *testing.T) {
	rep := ScanOrderFraud(realOrder(), OrderSignals{}, DefaultFraudThresholds())

	assert.Equal(t, FraudLevelOK, rep.Level)
	assert.Equal(t, 0, rep.RiskScore)
	assert.Empty(t, rep.Flags)
}

func TestScanOrderFraud_NilOrderOK(t *testing.T) {
	rep := ScanOrderFraud(nil, OrderSignals{}, DefaultFraudThresholds())

	assert.Equal(t, FraudLevelOK, rep.Level)
	assert.Equal(t, 0, rep.RiskScore)
	assert.Empty(t, rep.Flags)
}

func TestScanOrderFraud_WeightOutlierRISK(t *testing.T) {
	o := realOrder()
	o.WeightKg = 25.0

	rep := ScanOrderFraud(o, OrderSignals{}, DefaultFraudThresholds())

	assert.Equal(t, FraudLevelRisk, rep.Level)
	assert.Equal(t, 60, rep.RiskScore)
	assert.Contains(t, flagCodes(rep), FraudWeightOutlier)
}

func TestScanOrderFraud_LowAIConfidenceWATCH(t *testing.T) {
	o := realOrder()
	o.AIConfidence = confidencePtr(0.41)

	rep := ScanOrderFraud(o, OrderSignals{}, DefaultFraudThresholds())

	assert.Equal(t, FraudLevelWatch, rep.Level)
	assert.Equal(t, 20, rep.RiskScore)
	assert.Contains(t, flagCodes(rep), FraudLowAIConfidence)
}

func TestScanOrderFraud_DeclaredHeavyWATCH(t *testing.T) {
	o := realOrder()
	o.PointAttribution = model.AttributionDeclared
	o.WeightKg = 6.0

	rep := ScanOrderFraud(o, OrderSignals{}, DefaultFraudThresholds())

	assert.Equal(t, FraudLevelWatch, rep.Level)
	assert.Equal(t, 15, rep.RiskScore)
	assert.Contains(t, flagCodes(rep), FraudDeclaredOnly)
}

func TestScanOrderFraud_RapidBurstWATCH(t *testing.T) {
	o := realOrder()

	rep := ScanOrderFraud(o, OrderSignals{RecentOrderCount: 5}, DefaultFraudThresholds())

	assert.Equal(t, FraudLevelWatch, rep.Level)
	assert.Equal(t, 25, rep.RiskScore)
	assert.Contains(t, flagCodes(rep), FraudRapidBurst)
}

func TestScanOrderFraud_MultipleFlagsAccumulateAndCap100(t *testing.T) {
	o := realOrder()
	o.WeightKg = 30.0                                  // +60 离群（同时 ≥5kg，也满足 declared 重单）
	o.AIConfidence = confidencePtr(0.30)                // +20 低置信
	o.PointAttribution = model.AttributionDeclared     // +15 弱证据

	rep := ScanOrderFraud(o, OrderSignals{RecentOrderCount: 6}, DefaultFraudThresholds())

	// 60 + 20 + 15 + 25 = 120，封顶 100
	assert.Equal(t, 100, rep.RiskScore)
	assert.Equal(t, FraudLevelRisk, rep.Level)
	assert.ElementsMatch(t, flagCodes(rep), []string{
		FraudWeightOutlier, FraudLowAIConfidence, FraudDeclaredOnly, FraudRapidBurst,
	})
}

func TestScanOrderFraud_DemoSourceNotScored(t *testing.T) {
	o := realOrder()
	o.DataSource = model.DataSourceDemo
	o.WeightKg = 30.0 // 即便重量离群，演示数据也不参与作弊打分

	rep := ScanOrderFraud(o, OrderSignals{RecentOrderCount: 9}, DefaultFraudThresholds())

	assert.Equal(t, 0, rep.RiskScore)
	assert.Equal(t, FraudLevelOK, rep.Level)
	assert.Equal(t, []string{FraudDemoSource}, flagCodes(rep))
}

func TestScanOrderFraud_CustomThresholdsOverrideDefaults(t *testing.T) {
	th := FraudThresholds{
		MaxWeightKg:        10,
		MinAIConfidence:    0.8,
		DeclaredHeavyKg:    2,
		BurstMaxCount:      3,
		BurstWindowSeconds: 300,
	}
	o := realOrder()
	o.WeightKg = 4.0

	rep := ScanOrderFraud(o, OrderSignals{RecentOrderCount: 3}, th)

	assert.Equal(t, 25, rep.RiskScore)
	assert.Contains(t, flagCodes(rep), FraudRapidBurst)
}

func flagCodes(rep FraudReport) []string {
	codes := make([]string, 0, len(rep.Flags))
	for _, f := range rep.Flags {
		codes = append(codes, f.Code)
	}
	return codes
}
