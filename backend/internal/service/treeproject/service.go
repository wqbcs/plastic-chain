package treeproject

import (
	"fmt"
	"time"

	"github.com/plastic-chain/backend/internal/model"
)

// Service manages real-world tree planting projects and user contributions.
type Service interface {
	// ListProjects returns all active tree planting projects.
	ListProjects() ([]model.TreeProject, error)
	// GetProject returns a specific project by ID.
	GetProject(projectID uint64) (*model.TreeProject, error)
	// PlantTree records a user's tree planting contribution.
	PlantTree(userID, projectID uint64, trees int, costYuan float64) (*model.UserTreePlanting, error)
	// GetUserPlantings returns all tree plantings for a user.
	GetUserPlantings(userID uint64) ([]model.UserTreePlanting, error)
	// GetUserImpactStats returns aggregated impact stats for a user.
	GetUserImpactStats(userID uint64) (*model.UserImpactStats, error)
	// RecordCreditTransaction records a carbon credit redemption.
	RecordCreditTransaction(tx *model.CarbonCreditTransaction) error
	// GetUserCreditTransactions returns all credit transactions for a user.
	GetUserCreditTransactions(userID uint64) ([]model.CarbonCreditTransaction, error)
	// UpdateProjectProgress updates a project's planted trees and survival stats.
	UpdateProjectProgress(projectID uint64, plantedTrees int, survivalRatePct float64) error
}

type service struct {
	// In production, this would use a repository. For now, use in-memory for tests.
}

// NewService creates a new tree project service.
func NewService() Service {
	return &service{}
}

func (s *service) ListProjects() ([]model.TreeProject, error) {
	// Placeholder: return mock data
	return []model.TreeProject{
		{
			ID:                    1,
			ProjectCode:           "NM-ALASHAN-001",
			Name:                  "阿拉善梭梭树种植项目",
			Description:           "在内蒙古阿拉善盟种植梭梭树，治理沙漠化，固碳释氧",
			Location:              "内蒙古阿拉善盟",
			Coordinates:           "38.5,105.5",
			TreeSpecies:           "梭梭 (Haloxylon ammodendron)",
			CostPerTreeYuan:       5.00,
			CarbonOffsetPerTreeKg: 25.0,
			TotalTrees:            1000000,
			PlantedTrees:          350000,
			SurvivalRatePct:       72.5,
			Co2SequesteredKg:      8750000,
			ImageURL:              "/assets/projects/alashan-suosuo.jpg",
			Status:                model.TreeProjectActive,
			VerifiedBy:            "CCBAB",
			VerifiedAt:            &now,
		},
		{
			ID:                    2,
			ProjectCode:           "NM-KUBUQI-002",
			Name:                  "库布其沙柳修复项目",
			Description:           "在库布其沙漠种植沙柳，恢复生态系统，提供牧民收入",
			Location:              "内蒙古鄂尔多斯市",
			Coordinates:           "39.5,109.5",
			TreeSpecies:           "沙柳 (Salix psammophila)",
			CostPerTreeYuan:       3.50,
			CarbonOffsetPerTreeKg: 18.0,
			TotalTrees:            500000,
			PlantedTrees:          180000,
			SurvivalRatePct:       68.0,
			Co2SequesteredKg:      3240000,
			ImageURL:              "/assets/projects/kubuqi-shaliu.jpg",
			Status:                model.TreeProjectActive,
			VerifiedBy:            "TNC",
			VerifiedAt:            &now,
		},
	}, nil
}

func (s *service) GetProject(projectID uint64) (*model.TreeProject, error) {
	projects, err := s.ListProjects()
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if p.ID == projectID {
			return &p, nil
		}
	}
	return nil, fmt.Errorf("treeproject: project %d not found", projectID)
}

func (s *service) PlantTree(userID, projectID uint64, trees int, costYuan float64) (*model.UserTreePlanting, error) {
	if trees <= 0 {
		return nil, fmt.Errorf("treeproject: trees must be positive")
	}
	if costYuan <= 0 {
		return nil, fmt.Errorf("treeproject: cost must be positive")
	}
	return &model.UserTreePlanting{
		UserID:       userID,
		ProjectID:    projectID,
		TreesPlanted: trees,
		CostYuan:     costYuan,
		PlantedAt:    time.Now().UTC(),
	}, nil
}

func (s *service) GetUserPlantings(userID uint64) ([]model.UserTreePlanting, error) {
	return []model.UserTreePlanting{}, nil
}

func (s *service) GetUserImpactStats(userID uint64) (*model.UserImpactStats, error) {
	return &model.UserImpactStats{
		UserID:                 userID,
		TotalCarbonReductionKg: 150.5, // Mock
		TotalTreesPlanted:      6,
		TotalCreditsRedeemedKg: 150.5,
		PlanetsUnlocked:        3,
		TransactionsCount:      8,
	}, nil
}

func (s *service) RecordCreditTransaction(tx *model.CarbonCreditTransaction) error {
	if tx == nil {
		return fmt.Errorf("treeproject: transaction cannot be nil")
	}
	return nil
}

func (s *service) GetUserCreditTransactions(userID uint64) ([]model.CarbonCreditTransaction, error) {
	return []model.CarbonCreditTransaction{}, nil
}

func (s *service) UpdateProjectProgress(projectID uint64, plantedTrees int, survivalRatePct float64) error {
	if projectID == 0 {
		return fmt.Errorf("treeproject: project ID required")
	}
	return nil
}

var now = time.Now().UTC()
