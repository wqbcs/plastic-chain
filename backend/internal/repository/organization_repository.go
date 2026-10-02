package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// OrganizationRepository owns Organization persistence (SP-3).
type OrganizationRepository struct {
	*BaseRepository
}

func NewOrganizationRepository(db *gorm.DB) *OrganizationRepository {
	return &OrganizationRepository{NewBaseRepository(db)}
}

// Create persists a new organization.
func (r *OrganizationRepository) Create(org *model.Organization) error {
	if org.CreatedAt.IsZero() {
		org.CreatedAt = time.Now()
	}
	org.UpdatedAt = time.Now()
	return r.db.Create(org).Error
}

// Update applies a partial update to the organization identified by id.
func (r *OrganizationRepository) Update(id uint64, changes map[string]interface{}) error {
	changes["updated_at"] = time.Now()
	return r.db.Model(&model.Organization{}).Where("id = ?", id).Updates(changes).Error
}

// FindByID returns the organization with the given primary key.
func (r *OrganizationRepository) FindByID(id uint64) (*model.Organization, error) {
	var org model.Organization
	if err := r.db.First(&org, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrOrgNotFound
		}
		return nil, err
	}
	return &org, nil
}

// ListActive returns organizations visible to the C-end league page (ACTIVE).
func (r *OrganizationRepository) ListActive() ([]model.Organization, error) {
	var orgs []model.Organization
	err := r.db.Where("status = ?", "ACTIVE").Order("name ASC").Find(&orgs).Error
	return orgs, err
}

// ListByIDs returns the organizations whose ids are in the supplied set
// (used by the league aggregation to decorate org entries).
func (r *OrganizationRepository) ListByIDs(ids []uint64) ([]model.Organization, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var orgs []model.Organization
	err := r.db.Where("id IN ?", ids).Find(&orgs).Error
	return orgs, err
}

// ListAdminFilter returns paginated organizations for the admin console with
// server-side keyword (name) / type / status filters and safe sort.
func (r *OrganizationRepository) ListAdminFilter(q dto.ListQuery) ([]model.Organization, int64, error) {
	var orgs []model.Organization
	var total int64

	scoped := r.db.Model(&model.Organization{})
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		scoped = scoped.Where("name LIKE ?", kw)
	}
	if q.Type != "" {
		scoped = scoped.Where("type = ?", q.Type)
	}
	if q.Status != "" {
		scoped = scoped.Where("status = ?", q.Status)
	}
	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := Apply(scoped, q, orgAllowedSort, "created_at", "DESC").Find(&orgs).Error; err != nil {
		return nil, 0, err
	}
	return orgs, total, nil
}

var orgAllowedSort = map[string]string{
	"name":       "name",
	"created_at": "created_at",
	"type":       "type",
	"id":         "id",
}
