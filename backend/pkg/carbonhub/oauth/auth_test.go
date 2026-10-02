package oauth

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestGenerateState(t *testing.T) {
	t.Run("generates non-empty token", func(t *testing.T) {
		token, err := GenerateState(42, "github")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if token == "" {
			t.Fatal("expected non-empty token")
		}
	})

	t.Run("each call produces different token", func(t *testing.T) {
		t1, err := GenerateState(1, "github")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		t2, err := GenerateState(2, "github")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if t1 == t2 {
			t.Fatal("expected different tokens")
		}
	})

	t.Run("various user IDs and platforms", func(t *testing.T) {
		for _, tc := range []struct {
			userID   uint64
			platform string
		}{
			{0, "google"},
			{100, "wechat"},
			{^uint64(0), "facebook"},
		} {
			token, err := GenerateState(tc.userID, tc.platform)
			if err != nil {
				t.Fatalf("userID=%d platform=%s: unexpected error: %v", tc.userID, tc.platform, err)
			}
			if token == "" {
				t.Fatalf("userID=%d platform=%s: expected non-empty token", tc.userID, tc.platform)
			}
		}
	})
}

func TestParseState(t *testing.T) {
	t.Run("parses valid state", func(t *testing.T) {
		token, err := GenerateState(123, "github")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		s, err := ParseState(token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if s.UserID != 123 {
			t.Errorf("expected UserID=123, got %d", s.UserID)
		}
		if s.Platform != "github" {
			t.Errorf("expected Platform=github, got %s", s.Platform)
		}
		if s.CreatedAt == 0 {
			t.Error("expected non-zero CreatedAt")
		}
	})

	t.Run("rejects invalid hex string", func(t *testing.T) {
		_, err := ParseState("not-a-valid-hex!!")
		if err == nil {
			t.Fatal("expected error for invalid hex")
		}
	})

	t.Run("rejects valid hex but invalid JSON", func(t *testing.T) {
		data := hex.EncodeToString([]byte("not json"))
		_, err := ParseState(data)
		if err == nil {
			t.Fatal("expected error for invalid JSON payload")
		}
	})

	t.Run("rejects expired state", func(t *testing.T) {
		s := State{
			UserID:    1,
			Platform:  "test",
			CreatedAt: time.Now().Unix() - 11*60, // 11 minutes ago
		}
		raw, _ := json.Marshal(s)
		data := hex.EncodeToString(raw)
		_, err := ParseState(data)
		if err == nil {
			t.Fatal("expected error for expired state")
		}
	})

	t.Run("accepts fresh state", func(t *testing.T) {
		s := State{
			UserID:    99,
			Platform:  "wechat",
			CreatedAt: time.Now().Unix(),
		}
		raw, _ := json.Marshal(s)
		data := hex.EncodeToString(raw)
		result, err := ParseState(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.UserID != 99 {
			t.Errorf("expected UserID=99, got %d", result.UserID)
		}
	})

	t.Run("rejects empty string", func(t *testing.T) {
		_, err := ParseState("")
		if err == nil {
			t.Fatal("expected error for empty string")
		}
	})
}

func TestBuildAuthURL(t *testing.T) {
	t.Run("builds URL with minimal config", func(t *testing.T) {
		cfg := Config{
			ClientID:    "my-client-id",
			AuthURL:     "https://example.com/auth",
			RedirectURL: "https://example.com/callback",
		}
		u := BuildAuthURL(cfg, "my-state")
		if u == "" {
			t.Fatal("expected non-empty URL")
		}
		if !strings.Contains(u, "response_type=code") {
			t.Errorf("URL missing response_type: %s", u)
		}
		if !strings.Contains(u, "client_id=my-client-id") {
			t.Errorf("URL missing client_id: %s", u)
		}
		if !strings.Contains(u, "state=my-state") {
			t.Errorf("URL missing state: %s", u)
		}
		if !strings.Contains(u, "redirect_uri=") {
			t.Errorf("URL missing redirect_uri: %s", u)
		}
	})

	t.Run("builds URL with multiple scopes", func(t *testing.T) {
		cfg := Config{
			ClientID:    "cid",
			AuthURL:     "https://oauth.example.com/authorize",
			RedirectURL: "https://app.example.com/cb",
			Scopes:      []string{"read", "write", "delete"},
		}
		u := BuildAuthURL(cfg, "state123")
		if !strings.Contains(u, "client_id=cid") {
			t.Errorf("URL missing client_id: %s", u)
		}
		if !strings.Contains(u, "state=state123") {
			t.Errorf("URL missing state: %s", u)
		}
		// Multiple scopes should produce multiple scope= params
		scopeCount := strings.Count(u, "scope=")
		if scopeCount < 3 {
			t.Errorf("expected at least 3 scope params, got %d in: %s", scopeCount, u)
		}
	})

	t.Run("empty scopes produces no scope param", func(t *testing.T) {
		cfg := Config{
			ClientID:    "cid",
			AuthURL:     "https://example.com/auth",
			RedirectURL: "https://example.com/cb",
		}
		u := BuildAuthURL(cfg, "st")
		if strings.Contains(u, "scope=") {
			t.Error("expected no scope parameter when scopes is empty")
		}
	})

	t.Run("single scope", func(t *testing.T) {
		cfg := Config{
			ClientID:    "cid",
			AuthURL:     "https://example.com/auth",
			RedirectURL: "https://example.com/cb",
			Scopes:      []string{"profile"},
		}
		u := BuildAuthURL(cfg, "s")
		if !strings.Contains(u, "scope=profile") {
			t.Errorf("expected scope=profile in URL: %s", u)
		}
	})
}
