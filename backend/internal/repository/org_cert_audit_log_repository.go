package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// OrgCertAuditLogRepository owns producer-certification audit persistence
// (R12 CO-3). The table is a minimal, purpose-built audit trail (see
// docs/R12-co3-ARCHITECTURE.md §8.2); there is no generic audit framework to
// extend.
type OrgCertAuditLogRepository struct {
	*BaseRepository
}

// NewOrgCertAuditLogRepository builds an OrgCertAuditLogRepository.
func NewOrgCertAuditLogRepository(db *gorm.DB) *OrgCertAuditLogRepository {
	return &OrgCertAuditLogRepository{NewBaseRepository(db)}
}

// Create persists a new audit log entry.
func (r *OrgCertAuditLogRepository) Create(log *model.OrgCertAuditLog) error {
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	return r.db.Create(log).Error
}

// ListByOrg returns the audit entries for a single organization, ordered by
// org_id ASC then created_at ASC (chronological) so the certification timeline
// renders in the order events happened.
func (r *OrgCertAuditLogRepository) ListByOrg(orgID uint64) ([]model.OrgCertAuditLog, error) {
	var logs []model.OrgCertAuditLog
	err := r.db.
		Where("org_id = ?", orgID).
		Order("org_id ASC, created_at ASC, id ASC").
		Find(&logs).Error
	if err != nil {
		return nil, err
	}
	return logs, nil
}

// FindByID returns a single audit log by primary key.
func (r *OrgCertAuditLogRepository) FindByID(id uint64) (*model.OrgCertAuditLog, error) {
	var log model.OrgCertAuditLog
	if err := r.db.First(&log, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &log, nil
}
