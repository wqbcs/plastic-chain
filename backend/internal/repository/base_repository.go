package repository

import (
	"time"

	"gorm.io/gorm"
)

// BaseRepository provides common database operations
type BaseRepository struct {
	db *gorm.DB
}

func NewBaseRepository(db *gorm.DB) *BaseRepository {
	return &BaseRepository{db: db}
}

// Create inserts a new record
func (r *BaseRepository) Create(value interface{}) error {
	return r.db.Create(value).Error
}

// FindByID finds a record by primary key
func (r *BaseRepository) FindByID(id interface{}, value interface{}) error {
	return r.db.First(value, id).Error
}

// List retrieves all records with pagination
func (r *BaseRepository) List(page, pageSize int, value interface{}, cond ...interface{}) error {
	query := r.db.Model(value)
	if len(cond) > 0 {
		query = query.Where(cond[0].(string), cond[1:]...)
	}
	offset := (page - 1) * pageSize
	return query.Offset(offset).Limit(pageSize).Find(value).Error
}

// Count returns the total count matching conditions
func (r *BaseRepository) Count(value interface{}, cond interface{}) (int64, error) {
	query := r.db.Model(value)
	if cond != nil {
		query = query.Where(cond.(string), cond)
	}
	var count int64
	return count, query.Count(&count).Error
}

// Update partially updates a record
func (r *BaseRepository) Update(value interface{}, changes map[string]interface{}) error {
	return r.db.Model(value).Updates(changes).Error
}

// Delete removes a record
func (r *BaseRepository) Delete(value interface{}, id interface{}) error {
	return r.db.Delete(value, id).Error
}

// Transaction executes a function within a database transaction
func (r *BaseRepository) Transaction(fn func(tx *gorm.DB) error) error {
	return r.db.Transaction(fn)
}

// SoftDelete sets updated_at but marks deleted
func (r *BaseRepository) SoftDelete(value interface{}, id interface{}) error {
	return r.db.Model(value).Where("id = ?", id).UpdateColumn("deleted_at", time.Now()).Error
}
