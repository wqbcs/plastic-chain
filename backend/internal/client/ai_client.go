// Package client provides thin HTTP clients for external services consumed by
// the plastic-chain backend. The primary client here talks to the AI
// material-recognition inference service.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client is a minimal, concurrency-safe HTTP client for the AI
// material-recognition inference service.
type Client struct {
	// BaseURL is the root URL of the inference service (e.g.
	// "http://localhost:8000"), without a trailing slash.
	BaseURL string
	// Timeout is the per-request timeout applied to every call.
	Timeout time.Duration
}

// New constructs an AI client. timeoutSec is the per-request timeout in
// seconds; a non-positive value falls back to the default of 3 seconds.
func New(baseURL string, timeoutSec int) *Client {
	if timeoutSec <= 0 {
		timeoutSec = 3
	}
	return &Client{
		BaseURL: baseURL,
		Timeout: time.Duration(timeoutSec) * time.Second,
	}
}

// recognitionRequest is the JSON body sent to the inference service.
type recognitionRequest struct {
	ImageBase64 string `json:"image_base64"`
	UserID      uint64 `json:"user_id"`
	ImageFormat string `json:"image_format"`
}

// recognitionResult is a single inferred material together with its confidence.
type recognitionResult struct {
	MaterialType string  `json:"material_type"`
	Confidence   float64 `json:"confidence"`
}

// ImageRecognitionResponse is the success envelope returned by the inference
// service. It is exported so callers and tests can construct fixtures.
type ImageRecognitionResponse struct {
	Success bool                `json:"success"`
	Message string              `json:"message"`
	Results []recognitionResult `json:"results"`
	// Engine 与 ModelVersion 是结果的溯源字段（ai-inference 1.1.0 起强制返回）。
	// 缺失或非真实推理引擎的结果一律不得被使用 —— 见 RecognizeDetailed。
	Engine       string `json:"engine"`
	ModelVersion string `json:"model_version"`
}

// EngineNanoDet 是迁移后的真实推理引擎（ADR-027 §9）；EngineYOLOv8 保留为
// 历史响应值，灰度期间旧容器仍可能回传。二者都算真实推理，mock/unavailable/
// 空值一律拒绝——不是"兼容更多值"，而是允许新旧引擎并存但不允许占位数据。
const (
	EngineNanoDet = "nanodet"
	EngineYOLOv8  = "yolov8"
)

// EngineRealInference 保留旧名，指向当前主力引擎，避免外部调用方编译中断。
const EngineRealInference = EngineNanoDet

// IsRealInferenceEngine 判断上游 engine 字段能否作为真实证据使用。
func IsRealInferenceEngine(engine string) bool {
	return engine == EngineNanoDet || engine == EngineYOLOv8
}

// Recognition is the provenance-carrying result of a recognition call.
type Recognition struct {
	Material     string
	Confidence   float64
	Engine       string
	ModelVersion string
}

// ErrNoProvenance is returned when the upstream response does not state which
// engine produced it. Without provenance the caller cannot distinguish a real
// inference from a placeholder, so the result must be discarded.
var ErrNoProvenance = errors.New("ai service response does not state its engine: result has no provenance")

// ErrNotRealInference is returned when the upstream explicitly reports that the
// result did not come from a real model (e.g. engine=mock).
var ErrNotRealInference = errors.New("ai service result was not produced by a real model")

// errorResponse is the failure envelope returned by the inference service.
type errorResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	ErrorCode int    `json:"error_code"`
}

// Recognize forwards the image to the AI service and returns the top material
// type and its confidence.
//
// It NEVER returns a fabricated result: in a recycling app a fake classification
// would mislead users about the material they are handling. If the service is
// unreachable, returns a non-2xx status, reports success=false, yields no
// results, or — critically — reports that the result did not come from a real
// model (engine != yolov8), an error is returned so the caller can surface the
// failure instead of guessing.
func (c *Client) Recognize(ctx context.Context, imageBase64 string, userID uint64) (string, float64, error) {
	rec, err := c.RecognizeDetailed(ctx, imageBase64, userID)
	if err != nil {
		return "", 0, err
	}
	return rec.Material, rec.Confidence, nil
}

// RecognizeDetailed is Recognize with provenance: it returns the engine and
// model version that produced the result, and refuses non-real results
// (fail-closed). Callers that need to record provenance (batch evidence,
// carbon ledger) must use this method.
func (c *Client) RecognizeDetailed(ctx context.Context, imageBase64 string, userID uint64) (*Recognition, error) {
	if c == nil || c.BaseURL == "" {
		return nil, fmt.Errorf("ai service base url is not configured")
	}

	payload, err := json.Marshal(recognitionRequest{
		ImageBase64: imageBase64,
		UserID:      userID,
		ImageFormat: "jpg",
	})
	if err != nil {
		return nil, fmt.Errorf("marshal recognition request: %w", err)
	}

	endpoint := c.BaseURL + "/api/v1/inference/recognize"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build recognition request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{Timeout: c.Timeout}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai service request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read ai service response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var er errorResponse
		if jsonErr := json.Unmarshal(body, &er); jsonErr == nil && er.Message != "" {
			return nil, fmt.Errorf("ai service: %s (code %v)", er.Message, er.ErrorCode)
		}
		return nil, fmt.Errorf("ai service returned status %d", resp.StatusCode)
	}

	var out ImageRecognitionResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode ai service response: %w", err)
	}
	if !out.Success || len(out.Results) == 0 {
		return nil, fmt.Errorf("ai service returned no result")
	}

	// ---- 溯源闸门（fail-closed）----
	// 上游若不说清是谁算的，就无法区分真实推理与占位数据 —— 一律拒绝。
	if out.Engine == "" {
		return nil, ErrNoProvenance
	}
	if !IsRealInferenceEngine(out.Engine) {
		return nil, fmt.Errorf("%w: engine=%q model_version=%q",
			ErrNotRealInference, out.Engine, out.ModelVersion)
	}
	if out.ModelVersion == "" {
		return nil, fmt.Errorf("%w: engine=%q reported no model_version", ErrNoProvenance, out.Engine)
	}

	return &Recognition{
		Material:     out.Results[0].MaterialType,
		Confidence:   out.Results[0].Confidence,
		Engine:       out.Engine,
		ModelVersion: out.ModelVersion,
	}, nil
}
