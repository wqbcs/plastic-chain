package ai

// 本文件是「先红后绿」证据链的第二阶段：实现已修复，原 *_RED 反向断言
// 转为正向断言（保留编号与意图），*_EXPOSES_VULN 漏洞存在性证明已删除。
//
// 修复前的事实（团长实测）：
//   · ai-inference/ 下不存在任何 .pt / .onnx / .engine 权重；
//   · ai-inference/app/engine.py::_mock_recognition 用 random.choice 选材质、
//     random.uniform(0.7, 0.99) 编造置信度 → 用户看到的"AI 置信度 87%"是随机数；
//   · 本包 RecognizeMaterial 同样是**纯模拟**：Confidence = 0.85 + 0.1*(tenantID%10)/10，
//     与输入图像毫无关系；ModelVersion 回落为占位串 "v1.0.0"；
//     PreprocessImage 直接 return []byte("mock_preprocessed_image_data")。
//
// 修复后（2026-10-02）：本包改为门面层，真实能力由 Recognizer 注入；
// 未注入即 fail-closed；结果强制携带 Engine + ModelVersion；
// LedgerEligible 是"能否计入碳账/积分"的唯一权威判定。
//
// 命名约定（已随修复更新）：
//    Test<编号>_<性质>  = 正向断言：实现必须满足该性质，违反即判负
//    （原 _RED 后缀表示"当时必须红"；转绿后保留编号以维持证据链可追溯）

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// ---------------------------------------------------------------------------
// 一、结果必须携带引擎来源（engine）
// ---------------------------------------------------------------------------

// TestR01_ResultExposesEngineSource 结果必须带 engine 字段，
// 否则下游（碳账、积分、批次证据链）无法执行 fail-closed。
func TestR01_ResultExposesEngineSource(t *testing.T) {
	res := &RecognitionResult{Engine: EngineYOLOv8}
	if res.Engine == "" {
		t.Fatal("P0：RecognitionResult.Engine 为空 —— 下游无法区分真实推理与占位推断")
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if _, ok := m["engine"]; !ok {
		t.Fatalf("P0：RecognitionResult 的 JSON 输出不含 engine 键。实际键集合：%v", keysOf(m))
	}
}

func keysOf(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// ---------------------------------------------------------------------------
// 二、无真实识别器时必须 fail-closed（不再编造）
// ---------------------------------------------------------------------------

// TestR02_NoRecognizerMeansNoResult 未注册识别器时不得产出任何结果。
// 这是"置信度必须与输入相关"这条要求在无法真算时的正确落地方式：
// 宁可不可用，不可编造。
func TestR02_NoRecognizerMeansNoResult(t *testing.T) {
	svc := NewService()
	if _, err := svc.RecognizeMaterial("https://cdn.test/x.jpg", 7); err == nil {
		t.Fatal("P0：未注册识别器时仍返回了识别结果 —— 等于在编造材质与置信度")
	} else if !errors.Is(err, ErrNoRecognizer) {
		t.Fatalf("P0：期望 ErrNoRecognizer，实际 %v", err)
	}
}

// TestR03_ConfidenceMustDependOnInput 置信度必须由输入决定（经真实识别器）。
// 用两个不同的桩识别器输入验证：门面层不得对结果做任何"平滑/兜底"。
func TestR03_ConfidenceMustDependOnInput(t *testing.T) {
	svc := NewService()
	svc.RegisterRecognizer(&stubRecognizer{
		engine:       EngineYOLOv8,
		modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		// 按 imageRef 的最后一个字符给出不同置信度：输入不同 → 输出必须不同
		confidenceFor: func(ref string) float64 {
			return 0.5 + float64(len(ref)%40)/100.0
		},
	})

	a := "https://cdn.test/plastic-bottle-001.jpg"
	b := "https://cdn.test/blurred-dark-photo-999.jpg"
	r1, err := svc.RecognizeMaterial(a, 7)
	if err != nil {
		t.Fatalf("RecognizeMaterial#1: %v", err)
	}
	r2, err := svc.RecognizeMaterial(b, 7)
	if err != nil {
		t.Fatalf("RecognizeMaterial#2: %v", err)
	}
	if r1.Confidence == r2.Confidence {
		t.Errorf("P0：置信度与输入无关（两张不同图均为 %.4f）—— 门面层仍在兜底编造",
			r1.Confidence)
	}
	if r1.Engine != EngineYOLOv8 || r2.Engine != EngineYOLOv8 {
		t.Errorf("P0：真实识别器产出的结果 engine 不是 yolov8（%q/%q）", r1.Engine, r2.Engine)
	}
}

// TestR04_ModelVersionMustNotBePlaceholder 无模型身份即判失败，绝不使用占位串。
func TestR04_ModelVersionMustNotBePlaceholder(t *testing.T) {
	svc := NewService()
	svc.RegisterRecognizer(&stubRecognizer{
		engine:       EngineYOLOv8,
		modelVersion: "", // 无法溯源
	})
	if _, err := svc.RecognizeMaterial("https://cdn.test/x.jpg", 1); !errors.Is(err, ErrNoModelVersion) {
		t.Fatalf("P0：识别器未提供 model_version 时仍返回了结果（err=%v）—— 等于对外宣称一个不存在的模型", err)
	}
}

// ---------------------------------------------------------------------------
// 三、能否入账的闸门必须存在且有效
// ---------------------------------------------------------------------------

// TestR05_LedgerGateBlocksNonRealEngine 非真实引擎产出的结果一律不得入账。
func TestR05_LedgerGateBlocksNonRealEngine(t *testing.T) {
	svc := NewService()

	cases := []struct {
		name     string
		result   *RecognitionResult
		eligible bool
	}{
		{"真实引擎+达标置信度", &RecognitionResult{Engine: EngineYOLOv8, ModelVersion: "v@sha", Confidence: 0.95}, true},
		{"mock 引擎", &RecognitionResult{Engine: EngineMock, ModelVersion: "mock@0.0.0", Confidence: 0.99}, false},
		{"人工标注", &RecognitionResult{Engine: EngineManual, ModelVersion: "human", Confidence: 1.0}, false},
		{"缺失模型版本", &RecognitionResult{Engine: EngineYOLOv8, ModelVersion: "", Confidence: 0.99}, false},
		{"置信度低于阈值", &RecognitionResult{Engine: EngineYOLOv8, ModelVersion: "v@sha", Confidence: 0.10}, false},
		{"nil 结果", nil, false},
	}
	for _, tc := range cases {
		if got := svc.LedgerEligible(tc.result); got != tc.eligible {
			t.Errorf("P0：%s 的入账判定为 %v，期望 %v", tc.name, got, tc.eligible)
		}
	}
}

// TestR06_EngineStatusReportsTruthfully 能力状态必须如实反映是否可用。
func TestR06_EngineStatusReportsTruthfully(t *testing.T) {
	svc := NewService()
	if st := svc.EngineStatus(); st.Loaded || st.Name != EngineUnavailable {
		t.Fatalf("P0：未注册识别器时 EngineStatus 报 Loaded=%v Name=%q —— 状态在撒谎", st.Loaded, st.Name)
	}

	svc.RegisterRecognizer(&stubRecognizer{engine: EngineMock, modelVersion: "mock@0.0.0-untrained"})
	if st := svc.EngineStatus(); st.Loaded {
		t.Fatalf("P0：mock 识别器被报为已就绪（Name=%q）—— 会导致占位结果入账", st.Name)
	}

	svc.RegisterRecognizer(&stubRecognizer{engine: EngineYOLOv8, modelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c"})
	if st := svc.EngineStatus(); !st.Loaded {
		t.Fatalf("P0：真实识别器未被报为已就绪（Name=%q Version=%q）", st.Name, st.ModelVersion)
	}
}

// ---------------------------------------------------------------------------
// 四、预处理不得返回 mock 字节
// ---------------------------------------------------------------------------

// TestR07_PreprocessMustNotReturnMockBytes 未实现就报错，不得返回占位字节。
func TestR07_PreprocessMustNotReturnMockBytes(t *testing.T) {
	svc := NewService()
	out, err := svc.PreprocessImage("https://cdn.test/x.jpg")
	if err == nil {
		t.Fatalf("P0：PreprocessImage 返回了字节 %q —— 未实现的能力不得给出占位数据", string(out))
	}
	if !errors.Is(err, ErrPreprocessUnavailable) {
		t.Fatalf("P0：期望 ErrPreprocessUnavailable，实际 %v", err)
	}
	if string(out) == "mock_preprocessed_image_data" {
		t.Fatal("P0：PreprocessImage 仍返回写死的 mock 字节串 —— 会把占位数据固化进批次证据链")
	}
}

// ---------------------------------------------------------------------------
// 测试替身
// ---------------------------------------------------------------------------

// stubRecognizer 是一个**诚实的**测试替身：它声明自己的引擎身份，
// 并且按输入计算置信度（不做任何与输入无关的兜底）。
type stubRecognizer struct {
	engine        Engine
	modelVersion  string
	confidenceFor func(imageRef string) float64
}

func (s *stubRecognizer) Engine() Engine        { return s.engine }
func (s *stubRecognizer) ModelVersion() string  { return s.modelVersion }

func (s *stubRecognizer) Recognize(ctx context.Context, imageRef string, tenantID uint64) (RawRecognition, error) {
	conf := 0.9
	if s.confidenceFor != nil {
		conf = s.confidenceFor(imageRef)
	}
	return RawRecognition{
		PrimaryClass:    ClassPET,
		PrimaryCategory: MaterialPET,
		Confidence:      conf,
	}, nil
}
