package repository

import (
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// ProjectMemberRepository persists the competition core-team roster.
type ProjectMemberRepository struct {
	*BaseRepository
}

func NewProjectMemberRepository(db *gorm.DB) *ProjectMemberRepository {
	return &ProjectMemberRepository{NewBaseRepository(db)}
}

// ListActive returns every ACTIVE roster entry, ordered so that 指导教师 sort
// last and the rest keep a stable, reproducible order (by join date then id).
//
// Stable ordering matters more than it looks: the roster is printed into an
// export that gets diffed against a previously submitted 申报书. A roster that
// reshuffles between exports makes a reviewer wonder what else changed.
func (r *ProjectMemberRepository) ListActive() ([]model.ProjectMember, error) {
	var members []model.ProjectMember
	err := r.db.Where("status = ?", "ACTIVE").
		Order("is_advisor ASC, joined_at ASC, id ASC").
		Find(&members).Error
	return members, err
}

// ListByIDs loads the given roster entries keyed by id, including INACTIVE
// ones — a member who has since left the project still signed the certificate,
// and dropping them from the signature list would misrepresent the document.
//
// An empty id slice returns an empty map instead of scanning the whole table.
func (r *ProjectMemberRepository) ListByIDs(ids []uint64) (map[uint64]model.ProjectMember, error) {
	out := make(map[uint64]model.ProjectMember, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var members []model.ProjectMember
	if err := r.db.Where("id IN ?", ids).Find(&members).Error; err != nil {
		return nil, err
	}
	for _, m := range members {
		out[m.ID] = m
	}
	return out, nil
}

// Create inserts a roster entry.
func (r *ProjectMemberRepository) Create(m *model.ProjectMember) error {
	return r.db.Create(m).Error
}

// Update saves a roster entry.
func (r *ProjectMemberRepository) Update(m *model.ProjectMember) error {
	return r.db.Save(m).Error
}

// FindByID loads one roster entry.
func (r *ProjectMemberRepository) FindByID(id uint64) (*model.ProjectMember, error) {
	var m model.ProjectMember
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}
