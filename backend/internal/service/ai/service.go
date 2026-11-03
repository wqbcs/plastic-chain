// Package ai provides AI-powered material recognition and enhancement capabilities.
//
// 诚实性契约（2026-10-02 重构）
// -----------------------------
// 本包历史上是一个**纯模拟器**：RecognizeMaterial 用 tenantID 做算术得出
// 「置信度 0.85 + 0.1*(tenantID%10)/10」，与输入图像毫无关系；ModelVersion
// 在任何模型都未注册时回落为占位串 "v1.0.0"；PreprocessImage 直接返回写死的
// mock 字节串。这些结果会进入碳账本与积分体系 —— 属事实性虚假陈述。
//
// 重构后本包不再自己"算"，而是作为**门面层**：
//   · 真实识别能力由 Recognizer 接口注入（无注入 = 无能力）；
//   · 未注册识别器时 RecognizeMaterial 直接返回 error（fail-closed），
//     绝不回落到任何占位推断；
//   · 每个结果携带 Engine 与 ModelVersion，ModelVersion 为空即判失败；
//   · LedgerEligible 是"该结果能否计入碳账/积分"的唯一权威判定。
package ai

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// MaterialCategory represents a recognized material category.
type MaterialCategory string

const (
	MaterialPE      MaterialCategory = "PE"
	MaterialPP      MaterialCategory = "PP"
	MaterialPET     MaterialCategory = "PET"
	MaterialPS      MaterialCategory = "PS"
	MaterialPVC     MaterialCategory = "PVC"
	MaterialABS     MaterialCategory = "ABS"
	MaterialPC      MaterialCategory = "PC"
	MaterialPA      MaterialCategory = "PA"
	MaterialPLA     MaterialCategory = "PLA"
	MaterialMixed   MaterialCategory = "MIXED"
	MaterialUnknown MaterialCategory = "UNKNOWN"
)

// MaterialClass represents a broader material class.
type MaterialClass string

const (
	ClassPolyolefin  MaterialClass = "POLYOLEFIN"
	ClassPET         MaterialClass = "PET"
	ClassPS          MaterialClass = "PS"
	ClassEngineering MaterialClass = "ENGINEERING"
	ClassBiopolymer  MaterialClass = "BIOPOLYMER"
	ClassOther       MaterialClass = "OTHER"
)

// Engine identifies what actually produced a recognition result.
//
// It is the single authoritative input to the "may this result be booked
// into the carbon ledger?" decision. Anything other than a real-inference
// engine (NanoDet now, YOLOv8 during gray rollout) must be treated as
// non-evidence.
type Engine string

const (
	// EngineNanoDet NanoDet-Plus-m@416 真实权重推理产出（ADR-027 §9 后的主力引擎）。
	EngineNanoDet Engine = "nanodet"
	// EngineYOLOv8 迁移前的真实权重引擎；灰度期旧容器仍会回传，仅作兼容。
	EngineYOLOv8 Engine = "yolov8"
	// EngineMock 无真实权重、在显式开关下产出的占位结果。
	EngineMock Engine = "mock"
	// EngineManual 人工标注/人工复核产出。
	EngineManual Engine = "manual"
	// EngineUnavailable 识别能力不可用（正常路径下不应作为结果返回）。
	EngineUnavailable Engine = "unavailable"
)

// IsRealInference 判断该引擎是否产出了真实权重推理结果（可进入碳账本）。
func (e Engine) IsRealInference() bool {
	return e == EngineNanoDet || e == EngineYOLOv8
}

// 诚实性相关哨兵错误。调用方必须能据此区分"能力缺失"与"输入错误"。
var (
	// ErrNoRecognizer 未注入真实识别器。此时不产出任何结果。
	ErrNoRecognizer = errors.New("ai: no recognizer registered; refusing to fabricate a recognition result")
	// ErrNoModelVersion 识别器未提供可追溯的模型版本。无法溯源即不可入账。
	ErrNoModelVersion = errors.New("ai: recognizer did not report a model_version; result is not traceable")
	// ErrPreprocessUnavailable 图像预处理尚未实现。
	ErrPreprocessUnavailable = errors.New("ai: image preprocessing is not implemented")
)

// RawRecognition is what a real Recognizer returns for one image.
// It carries observations only — provenance is supplied separately by the
// Recognizer itself (Engine / ModelVersion), never by the caller.
type RawRecognition struct {
	PrimaryClass    MaterialClass
	PrimaryCategory MaterialCategory
	// Confidence must lie in [0, 1]; out-of-range values are rejected.
	Confidence      float64
	SubCategories   []SubCategoryResult
	RecycledContent float64
	Color           string
	Texture         string
	Contaminants    []string
	ProcessingNotes string
}

// Recognizer is the minimal abstraction of a *real* recognition capability.
//
// Implementations must report their own identity (Engine, ModelVersion).
// An implementation that cannot produce a real result must return an error —
// it must never return EngineMock unless the caller explicitly enabled mock
// mode, and it must never fabricate a confidence value.
type Recognizer interface {
	// Engine returns who will produce the result.
	Engine() Engine
	// ModelVersion returns a traceable model identity, e.g.
	// "yolov8n@ul8.1.0-sha256:0f3a9c". Empty string is rejected.
	ModelVersion() string
	// Recognize performs the actual recognition. imageRef may be a URL or a
	// base64 payload, depending on the implementation.
	Recognize(ctx context.Context, imageRef string, tenantID uint64) (RawRecognition, error)
}

// EngineStatus reports whether the recognition capability is actually usable.
// It is the trust gate callers use before booking anything.
type EngineStatus struct {
	Name         Engine `json:"name"`
	ModelVersion string `json:"model_version"`
	// Loaded 真实能力是否已就绪。false 时任何识别请求都会失败。
	Loaded bool `json:"loaded"`
	// Error 能力不可用的原因（可为空）。
	Error string `json:"error,omitempty"`
}

// RecognitionResult represents the output of AI material recognition.
type RecognitionResult struct {
	ID              uint64             `json:"id"`
	ImageURL        string             `json:"image_url"`
	PrimaryClass    MaterialClass      `json:"primary_class"`
	PrimaryCategory MaterialCategory   `json:"primary_category"`
	Confidence      float64            `json:"confidence"` // 0.0-1.0
	SubCategories   []SubCategoryResult `json:"sub_categories,omitempty"`
	RecycledContent float64            `json:"recycled_content_pct,omitempty"`
	Color           string             `json:"color,omitempty"`
	Texture         string             `json:"texture,omitempty"`
	Contaminants    []string           `json:"contaminants,omitempty"`
	ProcessingNotes string             `json:"processing_notes,omitempty"`
	// Engine 结果由谁产出。缺失或非 yolov8 一律不得计入碳账本。
	Engine       Engine `json:"engine"`
	ModelVersion string `json:"model_version"`
	ProcessedAt  time.Time `json:"processed_at"`
	TenantID     uint64    `json:"tenant_id"`
}

// SubCategoryResult represents a sub-category recognition.
type SubCategoryResult struct {
	Category   MaterialCategory `json:"category"`
	Percentage float64          `json:"percentage"`
	Confidence float64          `json:"confidence"`
}

// TrainingSample represents a sample used for model training.
type TrainingSample struct {
	ID          uint64        `json:"id"`
	ImageURL    string        `json:"image_url"`
	GroundTruth MaterialClass `json:"ground_truth"`
	LabeledBy   string        `json:"labeled_by"`
	Accuracy    float64       `json:"accuracy"` // human-verified accuracy
	AddedAt     time.Time     `json:"added_at"`
	TenantID    uint64        `json:"tenant_id"`
}

// ModelPerformance tracks model accuracy metrics.
type ModelPerformance struct {
	TenantID           uint64                  `json:"tenant_id"`
	ModelVersion       string                  `json:"model_version"`
	TotalPredictions   int                     `json:"total_predictions"`
	CorrectPredictions int                     `json:"correct_predictions"`
	Accuracy           float64                 `json:"accuracy"`
	F1Score            float64                 `json:"f1_score"`
	Precision          float64                 `json:"precision"`
	Recall             float64                 `json:"recall"`
	ClassMetrics       map[string]ClassMetric  `json:"class_metrics"`
	LastUpdated        time.Time               `json:"last_updated"`
}

// ClassMetric tracks performance for a single material class.
type ClassMetric struct {
	TP int `json:"tp"` // true positives
	TN int `json:"tn"` // true negatives
	FP int `json:"fp"` // false positives
	FN int `json:"fn"` // false negatives
}

// ImagePreprocessor handles image preprocessing for AI recognition.
type ImagePreprocessor struct {
	Enabled        bool    `json:"enabled"`
	ResizeWidth    int     `json:"resize_width"`
	ResizeHeight   int     `json:"resize_height"`
	Normalize      bool    `json:"normalize"`
	ContrastLimit  float64 `json:"contrast_limit"`
	NoiseReduction bool    `json:"noise_reduction"`
}

// Service defines the AI material recognition interface.
type Service interface {
	// Recognition
	RecognizeMaterial(imageURL string, tenantID uint64) (*RecognitionResult, error)
	GetRecognition(id uint64) (*RecognitionResult, error)
	ListRecognitions(tenantID uint64, page, pageSize int) ([]*RecognitionResult, int, error)

	// Capability + trust gate
	RegisterRecognizer(r Recognizer)
	EngineStatus() EngineStatus
	LedgerEligible(r *RecognitionResult) bool

	// Preprocessing
	SetPreprocessor(pre *ImagePreprocessor)
	GetPreprocessor() *ImagePreprocessor
	PreprocessImage(imageURL string) ([]byte, error)

	// Training samples
	AddTrainingSample(sample *TrainingSample) (*TrainingSample, error)
	GetTrainingSample(id uint64) (*TrainingSample, error)
	ListTrainingSamples(tenantID uint64, page, pageSize int) ([]*TrainingSample, int, error)
	SubmitGroundTruth(id uint64, groundTruth MaterialClass, confidence float64) error

	// Model performance
	GetModelPerformance(tenantID uint64) (*ModelPerformance, error)
	UpdateModelMetrics(tenantID uint64, version string, predictions []PredictionRecord) error

	// Utility
	ClassifyMaterial(category MaterialCategory) (MaterialClass, bool)
	CalculateRecycledContent(primary MaterialCategory, subCategories []SubCategoryResult) float64
	GetMaterialConfidenceThreshold(tenantID uint64) float64
}

// PredictionRecord records a single prediction for metrics tracking.
type PredictionRecord struct {
	PredictedClass MaterialClass `json:"predicted_class"`
	ActualClass    MaterialClass `json:"actual_class"`
	Confidence     float64       `json:"confidence"`
	IsCorrect      bool          `json:"is_correct"`
}

type service struct {
	mu           sync.RWMutex
	recognitions map[uint64]*RecognitionResult
	trainings    map[uint64]*TrainingSample
	nextRecogID  uint64
	nextTrainID  uint64

	recognizer   Recognizer
	preprocessor *ImagePreprocessor
	modelVersions       map[uint64]string            // tenantID -> current version
	performance         map[uint64]*ModelPerformance // tenantID -> performance
	confidenceThreshold map[uint64]float64           // tenantID -> threshold
}

// NewService creates a new in-memory AI service.
//
// The returned service has **no** recognition capability until
// RegisterRecognizer is called — that is deliberate: an unregistered service
// must fail closed rather than invent results.
func NewService() Service {
	return &service{
		recognitions: make(map[uint64]*RecognitionResult),
		trainings:    make(map[uint64]*TrainingSample),
		preprocessor: &ImagePreprocessor{
			Enabled:        true,
			ResizeWidth:    224,
			ResizeHeight:   224,
			Normalize:      true,
			ContrastLimit:  1.2,
			NoiseReduction: true,
		},
		modelVersions:       make(map[uint64]string),
		performance:         make(map[uint64]*ModelPerformance),
		confidenceThreshold: make(map[uint64]float64),
	}
}

// --- Capability + trust gate ---

// RegisterRecognizer injects the real recognition capability. Passing nil
// disables recognition (fail-closed).
func (s *service) RegisterRecognizer(r Recognizer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recognizer = r
}

// EngineStatus reports whether recognition is actually usable right now.
func (s *service) EngineStatus() EngineStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.recognizer == nil {
		return EngineStatus{
			Name:   EngineUnavailable,
			Loaded: false,
			Error:  "no recognizer registered",
		}
	}
	name := s.recognizer.Engine()
	return EngineStatus{
		Name:         name,
		ModelVersion: s.recognizer.ModelVersion(),
		Loaded:       name.IsRealInference() && s.recognizer.ModelVersion() != "",
	}
}

// LedgerEligible answers "may this result be booked into the carbon ledger /
// points system?". It is the single place that decision is made.
//
// Three independent conditions must all hold:
//  1. the result came from a real model (Engine == nanodet / yolov8);
//  2. the model identity is traceable (ModelVersion non-empty);
//  3. confidence clears the tenant threshold.
func (s *service) LedgerEligible(r *RecognitionResult) bool {
	if r == nil {
		return false
	}
	if !r.Engine.IsRealInference() {
		return false
	}
	if r.ModelVersion == "" {
		return false
	}
	return r.Confidence >= s.GetMaterialConfidenceThreshold(r.TenantID)
}

// --- Recognition ---

// RecognizeMaterial runs the injected recognizer and records the result.
//
// It never fabricates: without a registered recognizer it returns
// ErrNoRecognizer, and a recognizer that cannot state its model identity is
// rejected with ErrNoModelVersion.
func (s *service) RecognizeMaterial(imageURL string, tenantID uint64) (*RecognitionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.recognizer == nil {
		return nil, ErrNoRecognizer
	}

	raw, err := s.recognizer.Recognize(context.Background(), imageURL, tenantID)
	if err != nil {
		return nil, err
	}

	modelVersion := s.recognizer.ModelVersion()
	if modelVersion == "" {
		return nil, ErrNoModelVersion
	}
	if raw.Confidence < 0 || raw.Confidence > 1 {
		return nil, fmt.Errorf("ai: recognizer returned out-of-range confidence %v", raw.Confidence)
	}

	id := s.nextRecogID + 1
	s.nextRecogID++

	primaryClass := raw.PrimaryClass
	if primaryClass == "" {
		if c, ok := s.classifyMaterial(raw.PrimaryCategory); ok {
			primaryClass = c
		} else {
			primaryClass = ClassOther
		}
	}

	result := &RecognitionResult{
		ID:              id,
		ImageURL:        imageURL,
		PrimaryClass:    primaryClass,
		PrimaryCategory: raw.PrimaryCategory,
		Confidence:      raw.Confidence,
		SubCategories:   raw.SubCategories,
		RecycledContent: raw.RecycledContent,
		Color:           raw.Color,
		Texture:         raw.Texture,
		Contaminants:    raw.Contaminants,
		ProcessingNotes: raw.ProcessingNotes,
		Engine:          s.recognizer.Engine(),
		ModelVersion:    modelVersion,
		ProcessedAt:     time.Now().UTC(),
		TenantID:        tenantID,
	}

	s.recognitions[id] = result
	s.modelVersions[tenantID] = modelVersion
	return result, nil
}

func (s *service) GetRecognition(id uint64) (*RecognitionResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.recognitions[id]
	if !ok {
		return nil, fmt.Errorf("recognition %d not found", id)
	}
	cp := *rec
	return &cp, nil
}

func (s *service) ListRecognitions(tenantID uint64, page, pageSize int) ([]*RecognitionResult, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*RecognitionResult
	for _, rec := range s.recognitions {
		if rec.TenantID != tenantID {
			continue
		}
		cp := *rec
		all = append(all, &cp)
	}

	total := len(all)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start >= total {
		return []*RecognitionResult{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

// --- Preprocessing ---

func (s *service) SetPreprocessor(pre *ImagePreprocessor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preprocessor = pre
}

func (s *service) GetPreprocessor() *ImagePreprocessor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s.preprocessor
	return &cp
}

// PreprocessImage is not implemented. It returns ErrPreprocessUnavailable
// instead of the historical hard-coded []byte("mock_preprocessed_image_data")
// — placeholder bytes must never enter the batch evidence chain.
func (s *service) PreprocessImage(imageURL string) ([]byte, error) {
	return nil, ErrPreprocessUnavailable
}

// --- Training Samples ---

func (s *service) AddTrainingSample(sample *TrainingSample) (*TrainingSample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sample.ID == 0 {
		sample.ID = s.nextTrainID + 1
		s.nextTrainID++
	}
	sample.AddedAt = time.Now().UTC()
	s.trainings[sample.ID] = sample
	cp := *sample
	return &cp, nil
}

func (s *service) GetTrainingSample(id uint64) (*TrainingSample, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sample, ok := s.trainings[id]
	if !ok {
		return nil, fmt.Errorf("training sample %d not found", id)
	}
	cp := *sample
	return &cp, nil
}

func (s *service) ListTrainingSamples(tenantID uint64, page, pageSize int) ([]*TrainingSample, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*TrainingSample
	for _, sample := range s.trainings {
		if sample.TenantID != tenantID {
			continue
		}
		cp := *sample
		all = append(all, &cp)
	}

	total := len(all)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start >= total {
		return []*TrainingSample{}, total, nil
	}
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}

func (s *service) SubmitGroundTruth(id uint64, groundTruth MaterialClass, confidence float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sample, ok := s.trainings[id]
	if !ok {
		return fmt.Errorf("training sample %d not found", id)
	}
	sample.GroundTruth = groundTruth
	sample.Accuracy = confidence
	return nil
}

// --- Model Performance ---

func (s *service) GetModelPerformance(tenantID uint64) (*ModelPerformance, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	perf, ok := s.performance[tenantID]
	if !ok {
		return nil, fmt.Errorf("performance data for tenant %d not found", tenantID)
	}
	cp := *perf
	return &cp, nil
}

func (s *service) UpdateModelMetrics(tenantID uint64, version string, predictions []PredictionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	perf, ok := s.performance[tenantID]
	if !ok {
		perf = &ModelPerformance{
			TenantID:     tenantID,
			ModelVersion: version,
			ClassMetrics: make(map[string]ClassMetric),
			LastUpdated:  time.Now().UTC(),
		}
		s.performance[tenantID] = perf
	}

	perf.ModelVersion = version
	perf.LastUpdated = time.Now().UTC()

	for _, pred := range predictions {
		perf.TotalPredictions++
		if pred.IsCorrect {
			perf.CorrectPredictions++
		}
		key := string(pred.PredictedClass)
		metric := perf.ClassMetrics[key]
		if pred.ActualClass == pred.PredictedClass {
			metric.TP++
		} else {
			metric.FP++
		}
		perf.ClassMetrics[key] = metric
	}

	if perf.TotalPredictions > 0 {
		perf.Accuracy = float64(perf.CorrectPredictions) / float64(perf.TotalPredictions)
	}
	return nil
}

// --- Utility ---

func (s *service) ClassifyMaterial(category MaterialCategory) (MaterialClass, bool) {
	return s.classifyMaterial(category)
}

func (s *service) classifyMaterial(category MaterialCategory) (MaterialClass, bool) {
	switch category {
	case MaterialPE, MaterialPP:
		return ClassPolyolefin, true
	case MaterialPET:
		return ClassPET, true
	case MaterialPS, MaterialPVC:
		return ClassPS, true
	case MaterialABS, MaterialPC, MaterialPA:
		return ClassEngineering, true
	case MaterialPLA:
		return ClassBiopolymer, true
	default:
		return ClassOther, false
	}
}

func (s *service) CalculateRecycledContent(primary MaterialCategory, subCategories []SubCategoryResult) float64 {
	total := 0.0
	for _, sub := range subCategories {
		total += sub.Percentage * sub.Confidence
	}
	return total / 100.0
}

func (s *service) GetMaterialConfidenceThreshold(tenantID uint64) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if threshold, ok := s.confidenceThreshold[tenantID]; ok {
		return threshold
	}
	return 0.75 // default threshold
}
