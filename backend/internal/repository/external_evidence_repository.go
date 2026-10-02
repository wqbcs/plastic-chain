package repository

import (
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// ExternalEvidenceRepository stores externally-sourced supporting material.
type ExternalEvidenceRepository struct {
	db *gorm.DB
}

func NewExternalEvidenceRepository(db *gorm.DB) *ExternalEvidenceRepository {
	return &ExternalEvidenceRepository{db: db}
}

// ListAll returns every record in a stable order.
//
// Ordered by issue date then id so two runs of the export produce a diffable
// document: a ledger whose row order shuffles between builds is impossible to
// review across submission rounds.
//
// Records the team is unhappy with are NOT filtered out here. Deciding what a
// judge gets to see is not a storage-layer concern, and a repository that
// quietly drops rows makes the whole audit worthless.
func (r *ExternalEvidenceRepository) ListAll() ([]model.ExternalEvidence, error) {
	var out []model.ExternalEvidence
	if err := r.db.Order("issued_at ASC, id ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ExternalEvidenceRepository) Create(e *model.ExternalEvidence) error {
	return r.db.Create(e).Error
}

func (r *ExternalEvidenceRepository) Update(e *model.ExternalEvidence) error {
	return r.db.Save(e).Error
}

func (r *ExternalEvidenceRepository) FindByID(id uint64) (*model.ExternalEvidence, error) {
	var e model.ExternalEvidence
	if err := r.db.First(&e, id).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *ExternalEvidenceRepository) Delete(id uint64) error {
	return r.db.Delete(&model.ExternalEvidence{}, id).Error
}
