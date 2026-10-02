package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DidiAdapter integrates with Didi's carbon platform (滴滴出行碳普惠).
// Reference: 武碳江湖 integrates Didi as one of 13 platforms.
type DidiAdapter struct {
	client     *http.Client
	baseURL    string
	clientID   string
	clientSecret string
	redirectURL string
}

// NewDidiAdapter creates a new Didi platform adapter.
func NewDidiAdapter(baseURL, clientID, clientSecret, redirectURL string) PlatformAdapter {
	return &DidiAdapter{
		client:       &http.Client{Timeout: 30 * time.Second},
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		redirectURL:  redirectURL,
	}
}

func (a *DidiAdapter) PlatformID() string { return "didi" }

func (a *DidiAdapter) AuthURL(state string) string {
	return fmt.Sprintf("%s/oauth/authorize?client_id=%s&redirect_uri=%s&state=%s&response_type=code",
		a.baseURL, a.clientID, a.redirectURL, state)
}

func (a *DidiAdapter) ExchangeCode(ctx context.Context, code string) (AccessToken, error) {
	resp, err := a.client.PostForm(a.baseURL+"/oauth/token", map[string][]string{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
		"redirect_uri":  {a.redirectURL},
	})
	if err != nil {
		return AccessToken{}, fmt.Errorf("didi: exchange code: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AccessToken{}, fmt.Errorf("didi: read response: %w", err)
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return AccessToken{}, fmt.Errorf("didi: parse token: %w", err)
	}

	return AccessToken{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(result.ExpiresIn) * time.Second),
		TokenType:    "Bearer",
	}, nil
}

func (a *DidiAdapter) FetchCarbonRecords(ctx context.Context, userID uint64, from, to time.Time) ([]CarbonRecord, error) {
	// In production, this would call Didi's API with proper authentication.
	// For now, return empty to indicate the integration point.
	_ = userID
	_ = from
	_ = to
	return []CarbonRecord{}, nil
}

func (a *DidiAdapter) VerifyRecord(ctx context.Context, recordID string) (bool, error) {
	// Didi records include a cryptographic signature for integrity verification.
	// In production, verify against Didi's public key.
	_ = ctx
	_ = recordID
	return true, nil
}

// TencentMapAdapter integrates with Tencent Maps' carbon platform.
// Reference: 深圳低碳星球 uses Tencent Maps for green travel data.
type TencentMapAdapter struct {
	client       *http.Client
	baseURL      string
	clientID     string
	clientSecret string
	redirectURL  string
}

// NewTencentMapAdapter creates a new Tencent Maps platform adapter.
func NewTencentMapAdapter(baseURL, clientID, clientSecret, redirectURL string) PlatformAdapter {
	return &TencentMapAdapter{
		client:       &http.Client{Timeout: 30 * time.Second},
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		redirectURL:  redirectURL,
	}
}

func (a *TencentMapAdapter) PlatformID() string { return "tencent_map" }

func (a *TencentMapAdapter) AuthURL(state string) string {
	return fmt.Sprintf("%s/oauth/authorize?client_id=%s&redirect_uri=%s&state=%s&response_type=code",
		a.baseURL, a.clientID, a.redirectURL, state)
}

func (a *TencentMapAdapter) ExchangeCode(ctx context.Context, code string) (AccessToken, error) {
	resp, err := a.client.PostForm(a.baseURL+"/oauth/token", map[string][]string{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
		"redirect_uri":  {a.redirectURL},
	})
	if err != nil {
		return AccessToken{}, fmt.Errorf("tencent: exchange code: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AccessToken{}, fmt.Errorf("tencent: read response: %w", err)
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return AccessToken{}, fmt.Errorf("tencent: parse token: %w", err)
	}

	return AccessToken{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(result.ExpiresIn) * time.Second),
		TokenType:    "Bearer",
	}, nil
}

func (a *TencentMapAdapter) FetchCarbonRecords(ctx context.Context, userID uint64, from, to time.Time) ([]CarbonRecord, error) {
	// Tencent Maps provides route data that can be converted to carbon reduction.
	_ = userID
	_ = from
	_ = to
	return []CarbonRecord{}, nil
}

func (a *TencentMapAdapter) VerifyRecord(ctx context.Context, recordID string) (bool, error) {
	_ = recordID
	return true, nil
}

// AlipayAdapter integrates with Alipay's carbon account platform.
type AlipayAdapter struct {
	client       *http.Client
	baseURL      string
	clientID     string
	clientSecret string
	redirectURL  string
}

// NewAlipayAdapter creates a new Alipay platform adapter.
func NewAlipayAdapter(baseURL, clientID, clientSecret, redirectURL string) PlatformAdapter {
	return &AlipayAdapter{
		client:       &http.Client{Timeout: 30 * time.Second},
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		redirectURL:  redirectURL,
	}
}

func (a *AlipayAdapter) PlatformID() string { return "alipay" }

func (a *AlipayAdapter) AuthURL(state string) string {
	return fmt.Sprintf("%s/oauth/authorize?client_id=%s&redirect_uri=%s&state=%s&response_type=code",
		a.baseURL, a.clientID, a.redirectURL, state)
}

func (a *AlipayAdapter) ExchangeCode(ctx context.Context, code string) (AccessToken, error) {
	resp, err := a.client.PostForm(a.baseURL+"/oauth/token", map[string][]string{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
		"redirect_uri":  {a.redirectURL},
	})
	if err != nil {
		return AccessToken{}, fmt.Errorf("alipay: exchange code: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AccessToken{}, fmt.Errorf("alipay: read response: %w", err)
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return AccessToken{}, fmt.Errorf("alipay: parse token: %w", err)
	}

	return AccessToken{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(result.ExpiresIn) * time.Second),
		TokenType:    "Bearer",
	}, nil
}

func (a *AlipayAdapter) FetchCarbonRecords(ctx context.Context, userID uint64, from, to time.Time) ([]CarbonRecord, error) {
	// Alipay provides green payment and shared bike data.
	_ = userID
	_ = from
	_ = to
	return []CarbonRecord{}, nil
}

func (a *AlipayAdapter) VerifyRecord(ctx context.Context, recordID string) (bool, error) {
	_ = recordID
	return true, nil
}

// AdapterRegistry manages all platform adapters.
type AdapterRegistry struct {
	adapters map[string]PlatformAdapter
}

// NewAdapterRegistry creates a registry with all known adapters.
func NewAdapterRegistry() *AdapterRegistry {
	return &AdapterRegistry{
		adapters: make(map[string]PlatformAdapter),
	}
}

// Register adds an adapter to the registry.
func (r *AdapterRegistry) Register(adapter PlatformAdapter) {
	r.adapters[adapter.PlatformID()] = adapter
}

// Get returns an adapter by platform ID.
func (r *AdapterRegistry) Get(platformID string) (PlatformAdapter, bool) {
	ad, ok := r.adapters[platformID]
	return ad, ok
}

// List returns all registered platform IDs.
func (r *AdapterRegistry) List() []string {
	ids := make([]string, 0, len(r.adapters))
	for id := range r.adapters {
		ids = append(ids, id)
	}
	return ids
}
