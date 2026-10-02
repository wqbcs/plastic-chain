package repository

import (
	"errors"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// SysConfigRepository handles system configuration data access
type SysConfigRepository struct {
	*BaseRepository
}

func NewSysConfigRepository(db *gorm.DB) *SysConfigRepository {
	return &SysConfigRepository{NewBaseRepository(db)}
}

// GetByKey retrieves a config value by key
func (r *SysConfigRepository) GetByKey(key string) (*model.SysConfig, error) {
	var cfg model.SysConfig
	err := r.db.Where("config_key = ?", key).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &cfg, nil
}

// UpdateByKey updates a config value by key
func (r *SysConfigRepository) UpdateByKey(key string, value string) error {
	return r.db.Model(&model.SysConfig{}).Where("config_key = ?", key).UpdateColumn("config_value", value).Error
}

// ListAll retrieves all configs for admin
func (r *SysConfigRepository) ListAll() ([]model.SysConfig, error) {
	var configs []model.SysConfig
	err := r.db.Order("config_key ASC").Find(&configs).Error
	return configs, err
}
