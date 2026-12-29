package service

import (
	"fmt"

	"github.com/plastic-chain/backend/internal/model"
)

// 反作弊风险规则码（SP-8）。显式字符串而非枚举整数：这些值会直接进举证数据包
// 与后台风险列表，答辩现场读到 "WEIGHT_OUTLIER" 能直接懂，读到 3 不能。
const (
	FraudWeightOutlier   = "WEIGHT_OUTLIER"
	FraudLowAIConfidence = "LOW_AI_CONFIDENCE"
	FraudDeclaredOnly    = "DECLARED_ONLY"
	FraudRapidBurst      = "RAPID_BURST"
	FraudDemoSource      = "DEMO_SOURCE"
)

// 风险等级（显式字符串，落库与后台展示同口径）。
const (
	FraudLevelOK    = "OK"
	FraudLevelWatch = "WATCH"
	FraudLevelRisk  = "RISK"
)

// FraudThresholds 反作弊阈值。缺省由 DefaultFraudThresholds 给出；
// 接线层可从 SysConfig 读取后覆盖（热配置，读取失败回退缺省，绝不 panic）。
type FraudThresholds struct {
	MaxWeightKg        float64 // 单单重量绝对上限（kg），超出判重量离群
	MinAIConfidence    float64 // AI 识别置信度下限，低于此值标弱证据
	DeclaredHeavyKg    float64 // 纯客户端声称点位且重量超此值，证据强度偏弱
	BurstMaxCount      int     // 同用户在短窗口内订单数达到此值判短时多单
	BurstWindowSeconds int     // 短时窗口（秒，仅作语义字段；窗口聚合由仓储层限定）
}

// DefaultFraudThresholds 返回内置缺省阈值。
func DefaultFraudThresholds() FraudThresholds {
	return FraudThresholds{
		MaxWeightKg:        20,
		MinAIConfidence:    0.6,
		DeclaredHeavyKg:    5,
		BurstMaxCount:      5,
		BurstWindowSeconds: 600,
	}
}

// FraudFlag 命中的单条规则。
type FraudFlag struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// FraudReport 单条回收单的可信度扫描结论。
type FraudReport struct {
	RiskScore int         `json:"risk_score"` // 0–100，分数越高越可疑
	Level     string      `json:"risk_level"`
	Flags     []FraudFlag `json:"flags"`
}

// OrderSignals 是扫描器之外预先汇总好的聚合信号，避免扫描器直接访问仓储。
type OrderSignals struct {
	RecentOrderCount int // 同用户在当前短窗口内的订单数
}

// ScanOrderFraud 对一条回收单打反作弊规则，产出风险分、等级与命中规则。
// 纯函数：不访问仓储、不落库、不发网络请求，便于单测与在多个调用点复用。
func ScanOrderFraud(o *model.RecyclingOrder, sig OrderSignals, th FraudThresholds) FraudReport {
	report := FraudReport{Level: FraudLevelOK, Flags: []FraudFlag{}}
	if o == nil {
		return report
	}

	// 演示/测试数据不计入对外口径，也不参与作弊打分；只打来源标记。
	if !o.IsRealSource() {
		report.Flags = append(report.Flags, FraudFlag{
			Code:   FraudDemoSource,
			Detail: "演示/测试数据，不计入对外口径",
		})
		return report
	}

	score := 0

	if o.WeightKg >= th.MaxWeightKg {
		score += 60
		report.Flags = append(report.Flags, FraudFlag{
			Code:   FraudWeightOutlier,
			Detail: fmt.Sprintf("单单重量 %.2f kg 超过上限 %.1f kg", o.WeightKg, th.MaxWeightKg),
		})
	}

	if o.AIConfidence != nil && *o.AIConfidence < th.MinAIConfidence {
		score += 20
		report.Flags = append(report.Flags, FraudFlag{
			Code:   FraudLowAIConfidence,
			Detail: fmt.Sprintf("AI 识别置信度 %.2f 低于 %.2f", *o.AIConfidence, th.MinAIConfidence),
		})
	}

	if o.PointAttribution == model.AttributionDeclared && o.WeightKg >= th.DeclaredHeavyKg {
		score += 15
		report.Flags = append(report.Flags, FraudFlag{
			Code:   FraudDeclaredOnly,
			Detail: "仅客户端声称点位且重量偏高，证据强度偏弱",
		})
	}

	if th.BurstMaxCount > 0 && sig.RecentOrderCount >= th.BurstMaxCount {
		score += 25
		report.Flags = append(report.Flags, FraudFlag{
			Code:   FraudRapidBurst,
			Detail: fmt.Sprintf("窗口内已提交 %d 单，疑似短时多单", sig.RecentOrderCount),
		})
	}

	if score > 100 {
		score = 100
	}
	report.RiskScore = score
	switch {
	case score >= 40:
		report.Level = FraudLevelRisk
	case score > 0:
		report.Level = FraudLevelWatch
	default:
		report.Level = FraudLevelOK
	}
	return report
}
