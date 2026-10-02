package adapter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDidiAdapter_PlatformID(t *testing.T) {
	a := NewDidiAdapter("https://api.didiglobal.com", "client_id", "secret", "http://localhost/callback")
	if a.PlatformID() != "didi" {
		t.Errorf("expected didi, got %s", a.PlatformID())
	}
}

func TestTencentMapAdapter_PlatformID(t *testing.T) {
	a := NewTencentMapAdapter("https://apis.map.qq.com", "client_id", "secret", "http://localhost/callback")
	if a.PlatformID() != "tencent_map" {
		t.Errorf("expected tencent_map, got %s", a.PlatformID())
	}
}

func TestAlipayAdapter_PlatformID(t *testing.T) {
	a := NewAlipayAdapter("https://openapi.alipay.com", "client_id", "secret", "http://localhost/callback")
	if a.PlatformID() != "alipay" {
		t.Errorf("expected alipay, got %s", a.PlatformID())
	}
}

func TestAdapterRegistry(t *testing.T) {
	registry := NewAdapterRegistry()
	
	didi := NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	tencent := NewTencentMapAdapter("https://apis.map.qq.com", "id", "secret", "http://localhost/callback")
	alipay := NewAlipayAdapter("https://openapi.alipay.com", "id", "secret", "http://localhost/callback")
	
	registry.Register(didi)
	registry.Register(tencent)
	registry.Register(alipay)
	
	ids := registry.List()
	if len(ids) != 3 {
		t.Errorf("expected 3 adapters, got %d", len(ids))
	}
	
	ad, ok := registry.Get("didi")
	if !ok {
		t.Error("did not find didi adapter")
	}
	if ad.PlatformID() != "didi" {
		t.Errorf("expected didi, got %s", ad.PlatformID())
	}
	
	_, ok = registry.Get("unknown")
	if ok {
		t.Error("should not find unknown adapter")
	}
}

func TestAuthURLFormat(t *testing.T) {
	a := NewDidiAdapter("https://api.didiglobal.com", "test_client", "test_secret", "http://localhost/callback")
	url := a.AuthURL("test_state_123")
	
	expected := "https://api.didiglobal.com/oauth/authorize?client_id=test_client&redirect_uri=http://localhost/callback&state=test_state_123&response_type=code"
	if url != expected {
		t.Errorf("auth URL mismatch.\nexpected: %s\n got: %s", expected, url)
	}
}

func TestFetchCarbonRecords_Empty(t *testing.T) {
	a := NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	from := time.Now().AddDate(0, -1, 0)
	to := time.Now()
	
	records, err := a.FetchCarbonRecords(ctx, 1, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestVerifyRecord_ReturnsTrue(t *testing.T) {
	a := NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	ctx := context.Background()

	verified, err := a.VerifyRecord(ctx, "record_123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !verified {
		t.Error("expected verified=true")
	}
}

// --- Constructor tests ---

func TestNewDidiAdapter(t *testing.T) {
	a := NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	if a.PlatformID() != "didi" {
		t.Errorf("expected didi, got %s", a.PlatformID())
	}
}

func TestNewTencentMapAdapter(t *testing.T) {
	a := NewTencentMapAdapter("https://apis.map.qq.com", "id", "secret", "http://localhost/callback")
	if a.PlatformID() != "tencent_map" {
		t.Errorf("expected tencent_map, got %s", a.PlatformID())
	}
}

func TestNewAlipayAdapter(t *testing.T) {
	a := NewAlipayAdapter("https://openapi.alipay.com", "id", "secret", "http://localhost/callback")
	if a.PlatformID() != "alipay" {
		t.Errorf("expected alipay, got %s", a.PlatformID())
	}
}

// --- AuthURL tests for all adapters ---

func TestTencentMapAdapter_AuthURL(t *testing.T) {
	a := NewTencentMapAdapter("https://apis.map.qq.com", "test_client", "test_secret", "http://localhost/callback")
	url := a.AuthURL("test_state_456")
	expected := "https://apis.map.qq.com/oauth/authorize?client_id=test_client&redirect_uri=http://localhost/callback&state=test_state_456&response_type=code"
	if url != expected {
		t.Errorf("auth URL mismatch.\nexpected: %s\n got: %s", expected, url)
	}
}

func TestAlipayAdapter_AuthURL(t *testing.T) {
	a := NewAlipayAdapter("https://openapi.alipay.com", "test_client", "test_secret", "http://localhost/callback")
	url := a.AuthURL("test_state_789")
	expected := "https://openapi.alipay.com/oauth/authorize?client_id=test_client&redirect_uri=http://localhost/callback&state=test_state_789&response_type=code"
	if url != expected {
		t.Errorf("auth URL mismatch.\nexpected: %s\n got: %s", expected, url)
	}
}

// --- ExchangeCode tests using httptest ---

func TestDidiAdapter_ExchangeCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "didi-test-token",
			"refresh_token": "didi-test-refresh",
			"expires_in":    3600,
		})
	}))
	defer server.Close()

	a := NewDidiAdapter(server.URL, "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	token, err := a.ExchangeCode(ctx, "auth-code")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token.AccessToken != "didi-test-token" {
		t.Errorf("expected didi-test-token, got %s", token.AccessToken)
	}
	if token.RefreshToken != "didi-test-refresh" {
		t.Errorf("expected didi-test-refresh, got %s", token.RefreshToken)
	}
	if token.TokenType != "Bearer" {
		t.Errorf("expected Bearer, got %s", token.TokenType)
	}
	if token.ExpiresAt.IsZero() {
		t.Error("expected non-zero ExpiresAt")
	}
}

func TestTencentMapAdapter_ExchangeCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "tencent-test-token",
			"refresh_token": "tencent-test-refresh",
			"expires_in":    7200,
		})
	}))
	defer server.Close()

	a := NewTencentMapAdapter(server.URL, "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	token, err := a.ExchangeCode(ctx, "auth-code")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token.AccessToken != "tencent-test-token" {
		t.Errorf("expected tencent-test-token, got %s", token.AccessToken)
	}
	if token.ExpiresAt.IsZero() {
		t.Error("expected non-zero ExpiresAt")
	}
}

func TestAlipayAdapter_ExchangeCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "alipay-test-token",
			"refresh_token": "alipay-test-refresh",
			"expires_in":    1800,
		})
	}))
	defer server.Close()

	a := NewAlipayAdapter(server.URL, "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	token, err := a.ExchangeCode(ctx, "auth-code")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token.AccessToken != "alipay-test-token" {
		t.Errorf("expected alipay-test-token, got %s", token.AccessToken)
	}
	if token.ExpiresAt.IsZero() {
		t.Error("expected non-zero ExpiresAt")
	}
}

func TestExchangeCode_ParseError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("not-json"))
	}))
	defer server.Close()

	a := NewDidiAdapter(server.URL, "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	_, err := a.ExchangeCode(ctx, "auth-code")
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// --- FetchCarbonRecords tests for all adapters ---

func TestTencentMapAdapter_FetchCarbonRecords_Empty(t *testing.T) {
	a := NewTencentMapAdapter("https://apis.map.qq.com", "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	records, err := a.FetchCarbonRecords(ctx, 1, time.Now().AddDate(0, -1, 0), time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestAlipayAdapter_FetchCarbonRecords_Empty(t *testing.T) {
	a := NewAlipayAdapter("https://openapi.alipay.com", "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	records, err := a.FetchCarbonRecords(ctx, 1, time.Now().AddDate(0, -1, 0), time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

// --- VerifyRecord tests for all adapters ---

func TestTencentMapAdapter_VerifyRecord(t *testing.T) {
	a := NewTencentMapAdapter("https://apis.map.qq.com", "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	verified, err := a.VerifyRecord(ctx, "record_123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !verified {
		t.Error("expected verified=true")
	}
}

func TestAlipayAdapter_VerifyRecord(t *testing.T) {
	a := NewAlipayAdapter("https://openapi.alipay.com", "id", "secret", "http://localhost/callback")
	ctx := context.Background()
	verified, err := a.VerifyRecord(ctx, "record_123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !verified {
		t.Error("expected verified=true")
	}
}
