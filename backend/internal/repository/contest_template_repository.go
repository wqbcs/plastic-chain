package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// ContestTemplateRepository owns ContestTemplate / ContestTemplateOrg
// persistence (SP-5 赛事配置中心).
type ContestTemplateRepository struct {
	*BaseRepository
}

func NewContestTemplateRepository(db *gorm.DB) *ContestTemplateRepository {
	return &ContestTemplateRepository{NewBaseRepository(db)}
}

// Create persists a new contest template.
func (r *ContestTemplateRepository) Create(tpl *model.ContestTemplate) error {
	now := time.Now()
	if tpl.CreatedAt.IsZero() {
		tpl.CreatedAt = now
	}
	tpl.UpdatedAt = now
	return r.db.Create(tpl).Error
}

// Update applies a partial update to the template identified by id.
func (r *ContestTemplateRepository) Update(id uint64, changes map[string]interface{}) error {
	changes["updated_at"] = time.Now()
	return r.db.Model(&model.ContestTemplate{}).Where("id = ?", id).Updates(changes).Error
}

// FindByID returns the template with the given primary key.
func (r *ContestTemplateRepository) FindByID(id uint64) (*model.ContestTemplate, error) {
	var tpl model.ContestTemplate
	if err := r.db.First(&tpl, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrContestNotFound
		}
		return nil, err
	}
	return &tpl, nil
}

// ListActive returns templates visible to the C-end active list (ACTIVE).
func (r *ContestTemplateRepository) ListActive() ([]model.ContestTemplate, error) {
	var tpls []model.ContestTemplate
	err := r.db.Where("status = ?", "ACTIVE").Order("created_at DESC").Find(&tpls).Error
	return tpls, err
}

// ListAdminFilter returns paginated templates for the admin console.
func (r *ContestTemplateRepository) ListAdminFilter(q dto.ListQuery) ([]model.ContestTemplate, int64, error) {
	var tpls []model.ContestTemplate
	var total int64

	scoped := r.db.Model(&model.ContestTemplate{})
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		scoped = scoped.Where("name LIKE ?", kw)
	}
	if q.Status != "" {
		scoped = scoped.Where("status = ?", q.Status)
	}
	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := Apply(scoped, q, contestAllowedSort, "created_at", "DESC").Find(&tpls).Error; err != nil {
		return nil, 0, err
	}
	return tpls, total, nil
}

var contestAllowedSort = map[string]string{
	"name":       "name",
	"created_at": "created_at",
	"scene":      "scene",
	"status":     "status",
	"id":         "id",
}

// BindOrgs (re)sets the participating organizations for a template. The whole
// binding set is replaced transactionally so the admin console can simply pass
// the full desired list without diffing.
func (r *ContestTemplateRepository) BindOrgs(templateID uint64, orgIDs []uint64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("template_id = ?", templateID).Delete(&model.ContestTemplateOrg{}).Error; err != nil {
			return err
		}
		for _, oid := range orgIDs {
			row := &model.ContestTemplateOrg{TemplateID: templateID, OrganizationID: oid}
			if err := tx.Create(row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ListOrgs returns the organization ids bound to a template.
func (r *ContestTemplateRepository) ListOrgs(templateID uint64) ([]uint64, error) {
	var rows []model.ContestTemplateOrg
	if err := r.db.Where("template_id = ?", templateID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]uint64, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.OrganizationID)
	}
	return out, nil
}
