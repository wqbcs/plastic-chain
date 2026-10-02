package carbonhub

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/plastic-chain/backend/pkg/carbonhub/adapter"
	"github.com/plastic-chain/backend/pkg/carbonhub/methodology"
	"github.com/plastic-chain/backend/pkg/carbonhub/oauth"
)

// CarbonHubService orchestrates the integration with third-party carbon
// data platforms and provides unified carbon accounting.
type CarbonHubService interface {
	// ConnectPlatform initiates OAuth2.0 authorization for a platform.
	ConnectPlatform(ctx context.Context, userID uint64, platform PlatformID) (string, error)
	
	// CompleteConnection handles the OAuth callback and stores tokens.
	CompleteConnection(ctx context.Context, userID uint64, platform PlatformID, code string) error
	
	// SyncRecords triggers a carbon record sync from a platform.
	SyncRecords(ctx context.Context, userID uint64, platform PlatformID, from, to time.Time) error
	
	// GetBalance returns the user's carbon balance.
	GetBalance(userID uint64) (*CarbonBalance, error)
	
	// ListPlatforms returns all connected platforms for a user.
	ListPlatforms(userID uint64) ([]PlatformAccount, error)
	
	// GetMethodology returns available methodology standards.
	GetMethodology() (methodology.MethodologyService, error)
	
	// GetActivityRecords returns carbon records for a user.
	GetActivityRecords(userID uint64, from, to time.Time) ([]CarbonRecord, error)
}

// carbonHubService implements CarbonHubService.
type carbonHubService struct {
	registry    *adapter.AdapterRegistry
	methodology methodology.MethodologyService
}

// NewCarbonHubService creates a new CarbonHubService.
func NewCarbonHubService() CarbonHubService {
	return &carbonHubService{
		registry:    adapter.NewAdapterRegistry(),
		methodology: methodology.NewMethodologyService(),
	}
}

func (s *carbonHubService) ConnectPlatform(ctx context.Context, userID uint64, platform PlatformID) (string, error) {
	ad, ok := s.registry.Get(string(platform))
	if !ok {
		return "", fmt.Errorf("carbonhub: platform %s not registered", platform)
	}
	
	state, err := oauth.GenerateState(userID, string(platform))
	if err != nil {
		return "", fmt.Errorf("carbonhub: generate state: %w", err)
	}
	
	authURL := ad.AuthURL(state)
	return authURL, nil
}

func (s *carbonHubService) CompleteConnection(ctx context.Context, userID uint64, platform PlatformID, code string) error {
	ad, ok := s.registry.Get(string(platform))
	if !ok {
		return fmt.Errorf("carbonhub: platform %s not registered", platform)
	}
	
	token, err := ad.ExchangeCode(ctx, code)
	if err != nil {
		return fmt.Errorf("carbonhub: exchange code: %w", err)
	}
	
	// In production, store the platform account with encrypted tokens.
	// For now, this is a placeholder for the actual storage logic.
	_ = token
	_ = userID
	
	return nil
}

func (s *carbonHubService) SyncRecords(ctx context.Context, userID uint64, platform PlatformID, from, to time.Time) error {
	ad, ok := s.registry.Get(string(platform))
	if !ok {
		return fmt.Errorf("carbonhub: platform %s not registered", platform)
	}
	
	records, err := ad.FetchCarbonRecords(ctx, userID, from, to)
	if err != nil {
		return fmt.Errorf("carbonhub: fetch records: %w", err)
	}
	
	// Process and store each record.
	// In production, this would involve:
	// 1. Validate each record
	// 2. Calculate carbon reduction using methodology
	// 3. Store in carbon_records table
	// 4. Update carbon_balances table
	_ = records
	
	return nil
}

func (s *carbonHubService) GetBalance(userID uint64) (*CarbonBalance, error) {
	// In production, query the database for the user's balance.
	// For now, return a zero balance as placeholder.
	return &CarbonBalance{
		UserID:          userID,
		TotalReductionKg: 0,
		VerifiedReductionKg: 0,
		CurrentPoints:   0,
		LastSyncAt:      time.Now(),
	}, nil
}

func (s *carbonHubService) ListPlatforms(userID uint64) ([]PlatformAccount, error) {
	// In production, query the database for connected platforms.
	// For now, return empty list.
	return []PlatformAccount{}, nil
}

func (s *carbonHubService) GetMethodology() (methodology.MethodologyService, error) {
	return s.methodology, nil
}

func (s *carbonHubService) GetActivityRecords(userID uint64, from, to time.Time) ([]CarbonRecord, error) {
	// In production, query the database for user's carbon records.
	// For now, return empty slice.
	return []CarbonRecord{}, nil
}

// SerializeCarbonBalance serializes a CarbonBalance to JSON for API response.
func SerializeCarbonBalance(balance *CarbonBalance) (string, error) {
	data, err := json.Marshal(balance)
	if err != nil {
		return "", fmt.Errorf("carbonhub: serialize balance: %w", err)
	}
	return string(data), nil
}

// ValidatePlatformID checks if a platform ID is valid.
func ValidatePlatformID(id PlatformID) bool {
	validPlatforms := []PlatformID{
		PlatformDidi,
		PlatformTencentMap,
		PlatformAlipay,
		PlatformWeChat,
		PlatformElectric,
	}
	for _, p := range validPlatforms {
		if p == id {
			return true
		}
	}
	return false
}
