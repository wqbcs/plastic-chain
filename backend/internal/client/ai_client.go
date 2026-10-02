// Package client provides thin HTTP clients for external services consumed by
// the plastic-chain backend. The primary client here talks to the AI
// material-recognition inference service.
package client

import (
	"bytes"
	"context"
	"encoding/json"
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
}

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
// unreachable, returns a non-2xx status, reports success=false, or yields no
// results, an error is returned so the caller can surface the failure instead
// of guessing.
func (c *Client) Recognize(ctx context.Context, imageBase64 string, userID uint64) (string, float64, error) {
	if c == nil || c.BaseURL == "" {
		return "", 0, fmt.Errorf("ai service base url is not configured")
	}

	payload, err := json.Marshal(recognitionRequest{
		ImageBase64: imageBase64,
		UserID:      userID,
		ImageFormat: "jpg",
	})
	if err != nil {
		return "", 0, fmt.Errorf("marshal recognition request: %w", err)
	}

	endpoint := c.BaseURL + "/api/v1/inference/recognize"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", 0, fmt.Errorf("build recognition request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{Timeout: c.Timeout}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("ai service request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, fmt.Errorf("read ai service response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var er errorResponse
		if jsonErr := json.Unmarshal(body, &er); jsonErr == nil && er.Message != "" {
			return "", 0, fmt.Errorf("ai service: %s (code %v)", er.Message, er.ErrorCode)
		}
		return "", 0, fmt.Errorf("ai service returned status %d", resp.StatusCode)
	}

	var out ImageRecognitionResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", 0, fmt.Errorf("decode ai service response: %w", err)
	}
	if !out.Success || len(out.Results) == 0 {
		return "", 0, fmt.Errorf("ai service returned no result")
	}
	return out.Results[0].MaterialType, out.Results[0].Confidence, nil
}
