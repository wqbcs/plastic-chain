package carbonhub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/plastic-chain/backend/pkg/carbonhub/adapter"
)

func TestNewCarbonHubService(t *testing.T) {
	svc := NewCarbonHubService()
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
}

func TestValidatePlatformID(t *testing.T) {
	tests := []struct {
		id       PlatformID
		expected bool
	}{
		{PlatformDidi, true},
		{PlatformTencentMap, true},
		{PlatformAlipay, true},
		{PlatformWeChat, true},
		{PlatformElectric, true},
		{"unknown", false},
		{"", false},
	}
	
	for _, tt := range tests {
		result := ValidatePlatformID(tt.id)
		if result != tt.expected {
			t.Errorf("ValidatePlatformID(%s) = %v, want %v", tt.id, result, tt.expected)
		}
	}
}

func TestConnectPlatform_NotFound(t *testing.T) {
	svc := NewCarbonHubService()
	ctx := context.Background()
	
	_, err := svc.ConnectPlatform(ctx, 1, PlatformID("nonexistent"))
	if err == nil {
		t.Fatal("expected error for nonexistent platform")
	}
}

func TestConnectPlatform_Success(t *testing.T) {
	svc := NewCarbonHubService()
	didi := adapter.NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	svc.(*carbonHubService).registry.Register(didi)

	ctx := context.Background()
	authURL, err := svc.ConnectPlatform(ctx, 1, PlatformDidi)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if authURL == "" {
		t.Fatal("expected non-empty auth URL")
	}
	if len(authURL) < 10 {
		t.Errorf("expected a reasonable auth URL, got: %s", authURL)
	}
}

func TestCompleteConnection_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "test-token",
			"refresh_token": "test-refresh",
			"expires_in":    3600,
		})
	}))
	defer server.Close()

	svc := NewCarbonHubService()
	didi := adapter.NewDidiAdapter(server.URL, "id", "secret", "http://localhost/callback")
	svc.(*carbonHubService).registry.Register(didi)

	ctx := context.Background()
	err := svc.CompleteConnection(ctx, 1, PlatformDidi, "auth-code")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSyncRecords_Success(t *testing.T) {
	svc := NewCarbonHubService()
	didi := adapter.NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	svc.(*carbonHubService).registry.Register(didi)

	ctx := context.Background()
	from := time.Now().AddDate(0, -1, 0)
	to := time.Now()

	err := svc.SyncRecords(ctx, 1, PlatformDidi, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetActivityRecords_Success(t *testing.T) {
	svc := NewCarbonHubService()
	from := time.Now().AddDate(0, -1, 0)
	to := time.Now()

	records, err := svc.GetActivityRecords(1, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestCompleteConnection_NotFound(t *testing.T) {
	svc := NewCarbonHubService()
	ctx := context.Background()
	
	err := svc.CompleteConnection(ctx, 1, PlatformID("nonexistent"), "code")
	if err == nil {
		t.Fatal("expected error for nonexistent platform")
	}
}

func TestGetBalance(t *testing.T) {
	svc := NewCarbonHubService()
	
	balance, err := svc.GetBalance(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if balance.UserID != 1 {
		t.Errorf("expected user_id 1, got %d", balance.UserID)
	}
}

func TestListPlatforms_Empty(t *testing.T) {
	svc := NewCarbonHubService()
	
	platforms, err := svc.ListPlatforms(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(platforms) != 0 {
		t.Errorf("expected 0 platforms, got %d", len(platforms))
	}
}

func TestGetMethodology(t *testing.T) {
	svc := NewCarbonHubService()
	
	method, err := svc.GetMethodology()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if method == nil {
		t.Fatal("expected non-nil methodology service")
	}
}

func TestGetActivityRecords_Empty(t *testing.T) {
	svc := NewCarbonHubService()
	from := time.Now().AddDate(0, -1, 0)
	to := time.Now()
	
	records, err := svc.GetActivityRecords(1, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestSerializeCarbonBalance(t *testing.T) {
	balance := &CarbonBalance{
		UserID:          1,
		TotalReductionKg: 10.5,
		VerifiedReductionKg: 8.0,
		CurrentPoints:   100,
		LastSyncAt:      time.Now(),
	}
	
	jsonStr, err := SerializeCarbonBalance(balance)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if jsonStr == "" {
		t.Error("expected non-empty JSON string")
	}
}

func TestSyncRecords_NotFound(t *testing.T) {
	svc := NewCarbonHubService()
	ctx := context.Background()
	from := time.Now().AddDate(0, -1, 0)
	to := time.Now()
	
	err := svc.SyncRecords(ctx, 1, PlatformID("nonexistent"), from, to)
	if err == nil {
		t.Fatal("expected error for nonexistent platform")
	}
}

func TestPlatformIDConstants(t *testing.T) {
	if PlatformDidi != "didi" {
		t.Errorf("expected didi, got %s", PlatformDidi)
	}
	if PlatformTencentMap != "tencent_map" {
		t.Errorf("expected tencent_map, got %s", PlatformTencentMap)
	}
	if PlatformAlipay != "alipay" {
		t.Errorf("expected alipay, got %s", PlatformAlipay)
	}
	if PlatformWeChat != "wechat" {
		t.Errorf("expected wechat, got %s", PlatformWeChat)
	}
	if PlatformElectric != "electric" {
		t.Errorf("expected electric, got %s", PlatformElectric)
	}
}

func TestAuthorizationStatusConstants(t *testing.T) {
	if AuthUnauthorized != 0 {
		t.Errorf("expected 0, got %d", AuthUnauthorized)
	}
	if AuthPending != 1 {
		t.Errorf("expected 1, got %d", AuthPending)
	}
	if AuthAuthorized != 2 {
		t.Errorf("expected 2, got %d", AuthAuthorized)
	}
	if AuthRevoked != 3 {
		t.Errorf("expected 3, got %d", AuthRevoked)
	}
}

func TestSyncRecords_WithValidPlatform(t *testing.T) {
	svc := NewCarbonHubService()
	// Register Didi adapter
	didi := adapter.NewDidiAdapter("https://api.didiglobal.com", "id", "secret", "http://localhost/callback")
	svc.(*carbonHubService).registry.Register(didi)
	
	ctx := context.Background()
	from := time.Now().AddDate(0, -1, 0)
	to := time.Now()
	
	// Didi platform is registered in adapter
	err := svc.SyncRecords(ctx, 1, PlatformDidi, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func BenchmarkNewCarbonHubService(b *testing.B) {
	for i := 0; i < b.N; i++ {
		NewCarbonHubService()
	}
}
