package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newTestClient spins up an httptest server with the supplied handler and
// returns a Client pointed at it. The server is closed automatically when the
// test finishes.
func newTestClient(t *testing.T, timeoutSec int, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(srv.URL, timeoutSec)
}

// Case A: a successful inference returns the material type and confidence.
func TestRecognizeSuccess(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/v1/inference/recognize" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if err := json.NewEncoder(w).Encode(ImageRecognitionResponse{
			Success:      true,
			Results:      []recognitionResult{{MaterialType: "PET", Confidence: 0.93}},
			Engine:       EngineRealInference,
			ModelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		}); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	})

	material, confidence, err := c.Recognize(context.Background(), "base64data", 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if material != "PET" {
		t.Errorf("expected material PET, got %q", material)
	}
	if confidence != 0.93 {
		t.Errorf("expected confidence 0.93, got %f", confidence)
	}
}

// Case A2: the provenance-carrying variant must expose engine + model_version.
func TestRecognizeDetailedReturnsProvenance(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ImageRecognitionResponse{
			Success:      true,
			Results:      []recognitionResult{{MaterialType: "HDPE", Confidence: 0.88}},
			Engine:       EngineRealInference,
			ModelVersion: "yolov8n@ul8.1.0-sha256:0f3a9c",
		})
	})

	rec, err := c.RecognizeDetailed(context.Background(), "base64data", 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Engine != EngineRealInference {
		t.Errorf("expected engine %q, got %q", EngineRealInference, rec.Engine)
	}
	if rec.ModelVersion != "yolov8n@ul8.1.0-sha256:0f3a9c" {
		t.Errorf("unexpected model_version %q", rec.ModelVersion)
	}
}

// Case A3 (对抗性): a mock result must be REJECTED, not forwarded.
// This is the gate that stops placeholder data from reaching the carbon ledger.
func TestRecognizeRejectsMockEngine(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ImageRecognitionResponse{
			Success:      true,
			Results:      []recognitionResult{{MaterialType: "PET", Confidence: 0.97}},
			Engine:       "mock",
			ModelVersion: "mock@0.0.0-untrained",
		})
	})

	_, _, err := c.Recognize(context.Background(), "base64data", 42)
	if err == nil {
		t.Fatal("P0: mock result was accepted — placeholder data can reach the carbon ledger")
	}
	if !errors.Is(err, ErrNotRealInference) {
		t.Errorf("expected ErrNotRealInference, got %v", err)
	}
}

// Case A4 (对抗性): a response that does not state its engine must be rejected.
// "Silence about provenance" must never be read as "real".
func TestRecognizeRejectsMissingProvenance(t *testing.T) {
	for _, tc := range []struct {
		name    string
		engine  string
		version string
	}{
		{"engine 缺失", "", ""},
		{"engine 有但 model_version 缺失", EngineRealInference, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(ImageRecognitionResponse{
					Success:      true,
					Results:      []recognitionResult{{MaterialType: "PET", Confidence: 0.9}},
					Engine:       tc.engine,
					ModelVersion: tc.version,
				})
			})
			if _, _, err := c.Recognize(context.Background(), "base64data", 42); !errors.Is(err, ErrNoProvenance) {
				t.Errorf("expected ErrNoProvenance, got %v", err)
			}
		})
	}
}

// Case B: an upstream 5xx surfaces the error (with the service message/code).
func TestRecognizeUpstream500(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		if err := json.NewEncoder(w).Encode(errorResponse{
			Success:   false,
			Message:   "model load failed",
			ErrorCode: 5001,
		}); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	})

	_, _, err := c.Recognize(context.Background(), "base64data", 42)
	if err == nil {
		t.Fatal("expected error for upstream 500")
	}
	want := "ai service: model load failed (code 5001)"
	if err.Error() != want {
		t.Errorf("expected error %q, got %q", want, err.Error())
	}
}

// Case C: a 200 response with success=false surfaces an error (no fallback).
func TestRecognizeSuccessFalse(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewEncoder(w).Encode(ImageRecognitionResponse{
			Success: false,
			Message: "no material detected",
		}); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	})

	_, _, err := c.Recognize(context.Background(), "base64data", 42)
	if err == nil {
		t.Fatal("expected error when success=false")
	}
}

// Case D: a server that sleeps longer than the client timeout surfaces a
// timeout error rather than hanging or returning a fake result.
func TestRecognizeTimeout(t *testing.T) {
	c := newTestClient(t, 1, func(w http.ResponseWriter, r *http.Request) {
		// Sleep beyond the 1s client timeout before responding.
		time.Sleep(2 * time.Second)
		_ = json.NewEncoder(w).Encode(ImageRecognitionResponse{
			Success: true,
			Results: []recognitionResult{{MaterialType: "PET", Confidence: 0.9}},
		})
	})

	_, _, err := c.Recognize(context.Background(), "base64data", 42)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

// Case E: New with non-positive timeout defaults to 3 seconds.
func TestNew_DefaultTimeout(t *testing.T) {
	c := New("http://test", 0)
	if c.Timeout != 3*time.Second {
		t.Errorf("expected default timeout 3s, got %v", c.Timeout)
	}
	if c.BaseURL != "http://test" {
		t.Errorf("expected BaseURL http://test, got %q", c.BaseURL)
	}
}

// Case F: New with custom timeout.
func TestNew_CustomTimeout(t *testing.T) {
	c := New("http://example.com", 5)
	if c.Timeout != 5*time.Second {
		t.Errorf("expected timeout 5s, got %v", c.Timeout)
	}
	if c.BaseURL != "http://example.com" {
		t.Errorf("expected BaseURL http://example.com, got %q", c.BaseURL)
	}
}

// Case G: Recognize with nil client returns error.
func TestRecognize_NilClient(t *testing.T) {
	var c *Client
	_, _, err := c.Recognize(context.Background(), "data", 1)
	if err == nil {
		t.Fatal("expected error for nil client")
	}
}

// Case H: Recognize with empty BaseURL returns error.
func TestRecognize_EmptyBaseURL(t *testing.T) {
	c := New("", 3)
	_, _, err := c.Recognize(context.Background(), "data", 1)
	if err == nil {
		t.Fatal("expected error for empty BaseURL")
	}
}

// Case I: Non-JSON error response (plain text 500).
func TestRecognize_NonJSONErrorResponse(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Internal Server Error"))
	})

	_, _, err := c.Recognize(context.Background(), "base64data", 42)
	if err == nil {
		t.Fatal("expected error for 500 status")
	}
}

// Case J: 404 response.
func TestRecognize_404(t *testing.T) {
	c := newTestClient(t, 3, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, _, err := c.Recognize(context.Background(), "base64data", 42)
	if err == nil {
		t.Fatal("expected error for 404 status")
	}
}
