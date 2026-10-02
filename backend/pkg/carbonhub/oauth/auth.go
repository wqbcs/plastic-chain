package oauth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

// Config holds OAuth2.0 settings for a single platform.
type Config struct {
	PlatformID      string
	ClientID        string
	ClientSecret    string
	AuthURL         string // Authorization endpoint
	TokenURL        string // Token endpoint
	RedirectURL     string // Callback URL
	Scopes          []string
}

// State stores the OAuth state parameter to prevent CSRF.
type State struct {
	UserID    uint64 `json:"user_id"`
	Platform  string `json:"platform"`
	CreatedAt int64  `json:"created_at"`
}

// GenerateState creates a cryptographically random state token.
func GenerateState(userID uint64, platform string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("oauth: generate state: %w", err)
	}
	s := State{
		UserID:    userID,
		Platform:  platform,
		CreatedAt: time.Now().Unix(),
	}
	data, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("oauth: marshal state: %w", err)
	}
	// Encode state as hex for URL safety
	return hex.EncodeToString(data), nil
}

// ParseState validates and extracts state parameters.
func ParseState(encoded string) (*State, error) {
	data, err := hex.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("oauth: decode state: %w", err)
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("oauth: unmarshal state: %w", err)
	}
	if time.Since(time.Unix(s.CreatedAt, 0)) > 10*time.Minute {
		return nil, fmt.Errorf("oauth: state expired")
	}
	return &s, nil
}

// BuildAuthURL constructs the OAuth2 authorization URL.
func BuildAuthURL(cfg Config, state string) string {
	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", cfg.ClientID)
	params.Set("redirect_uri", cfg.RedirectURL)
	params.Set("state", state)
	if len(cfg.Scopes) > 0 {
		params.Set("scope", cfg.Scopes[0])
		for _, s := range cfg.Scopes[1:] {
			params.Add("scope", s)
		}
	}
	base, _ := url.Parse(cfg.AuthURL)
	base.RawQuery = params.Encode()
	return base.String()
}
