package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// ShareTokenService manages share tokens for consumer-facing carbon endpoints.
type ShareTokenService struct {
	repo *repository.ShareTokenRepository
}

// NewShareTokenService creates a new ShareTokenService.
func NewShareTokenService(repo *repository.ShareTokenRepository) *ShareTokenService {
	return &ShareTokenService{repo: repo}
}

// Generate creates a new share token for the given user and scope.
// TTL defaults to 24h but can be overridden via the tt1l parameter.
func (s *ShareTokenService) Generate(userID uint64, scope string, ttlSeconds int) (*model.ShareToken, error) {
	// Generate a cryptographically secure 32-byte token.
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return nil, fmt.Errorf("share token: generate random: %w", err)
	}
	tokenStr := hex.EncodeToString(bytes)

	ttl := ttlSeconds
	if ttl <= 0 {
		ttl = 86400 // default 24h
	}

	token := &model.ShareToken{
		Token:        tokenStr,
		UserID:       userID,
		Scope:        scope,
		TTLSeconds:   ttl,
		ConsumedAt:   nil,
	}

	if err := s.repo.Create(token); err != nil {
		return nil, fmt.Errorf("share token: create: %w", err)
	}

	return token, nil
}

// Verify checks whether a share token is valid and returns the associated user ID.
// Verify 校验令牌并返回其所属用户 ID。
// Returns (userID, true, nil) on success, (0, false, err) on failure.
func (s *ShareTokenService) Verify(tokenStr string) (uint64, error) {
	t, err := s.Lookup(tokenStr)
	if err != nil {
		return 0, err
	}
	// Parse user ID from scope if present.
	return t.UserID, nil
}

// Lookup 返回令牌记录本身（含 TTL/Scope/CreatedAt），供需要「这条链接什么时候
// 失效」的端点使用 —— 只回 userID 的话，落地页只能对访问者说「有效」，说不出
// 有效期到哪天。
func (s *ShareTokenService) Lookup(tokenStr string) (*model.ShareToken, error) {
	t, err := s.repo.FindByToken(tokenStr)
	if err != nil {
		return nil, fmt.Errorf("share token: verify: %w", err)
	}
	if !t.IsActive() {
		return nil, fmt.Errorf("share token: expired or consumed")
	}
	return t, nil
}

// Consume marks the token as used after a successful access.
func (s *ShareTokenService) Consume(tokenStr string) error {
	if err := s.repo.Consume(tokenStr); err != nil {
		return fmt.Errorf("share token: consume: %w", err)
	}
	return nil
}

// Revoke invalidates a token immediately (admin operation).
func (s *ShareTokenService) Revoke(tokenStr string) error {
	if err := s.repo.Revoke(tokenStr); err != nil {
		return fmt.Errorf("share token: revoke: %w", err)
	}
	return nil
}
