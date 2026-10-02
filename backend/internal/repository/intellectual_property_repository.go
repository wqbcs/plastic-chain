package repository

import (
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// IntellectualPropertyRepository persists 知识产权佐证台账 records and their
// signatory lists.
type IntellectualPropertyRepository struct {
	*BaseRepository
}

func NewIntellectualPropertyRepository(db *gorm.DB) *IntellectualPropertyRepository {
	return &IntellectualPropertyRepository{NewBaseRepository(db)}
}

// ListAll returns every record — including REJECTED and WITHDRAWN ones.
//
// Failed applications are deliberately *not* filtered out at the storage
// layer. A ledger that quietly forgets its rejections is a ledger nobody can
// audit; the service decides what is citable, and says so per record. Teams
// also routinely need to answer "这个专利后来怎么样了?" at defence.
//
// Ordering is by filing date then id so exports diff cleanly across rounds.
func (r *IntellectualPropertyRepository) ListAll() ([]model.IntellectualProperty, error) {
	var records []model.IntellectualProperty
	err := r.db.Order("filed_at ASC, id ASC").Find(&records).Error
	return records, err
}

// InventorsByIPIDs loads signatories for the given records in signature order.
//
// An empty id slice returns an empty map rather than falling through to a
// full-table scan — the same guard the talent report uses. A silent fan-out is
// the kind of bug that only shows up once the table is large.
func (r *IntellectualPropertyRepository) InventorsByIPIDs(ipIDs []uint64) (map[uint64][]model.IPInventor, error) {
	out := make(map[uint64][]model.IPInventor, len(ipIDs))
	if len(ipIDs) == 0 {
		return out, nil
	}
	var rows []model.IPInventor
	if err := r.db.Where("ip_id IN ?", ipIDs).
		Order("ip_id ASC, ordinal ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.IPID] = append(out[row.IPID], row)
	}
	return out, nil
}

// Create inserts a ledger record.
func (r *IntellectualPropertyRepository) Create(ip *model.IntellectualProperty) error {
	return r.db.Create(ip).Error
}

// Update saves a ledger record.
func (r *IntellectualPropertyRepository) Update(ip *model.IntellectualProperty) error {
	return r.db.Save(ip).Error
}

// FindByID loads one ledger record.
func (r *IntellectualPropertyRepository) FindByID(id uint64) (*model.IntellectualProperty, error) {
	var ip model.IntellectualProperty
	if err := r.db.First(&ip, id).Error; err != nil {
		return nil, err
	}
	return &ip, nil
}

// ReplaceInventors swaps the signatory list of one record atomically.
//
// Signature order is a single logical value: a partial update that leaves two
// people both holding ordinal 1 would silently break the 第一作者 check, which
// is the one thing this table exists to support. So the whole list is replaced
// inside a transaction rather than diffed row by row.
func (r *IntellectualPropertyRepository) ReplaceInventors(ipID uint64, inventors []model.IPInventor) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("ip_id = ?", ipID).Delete(&model.IPInventor{}).Error; err != nil {
			return err
		}
		if len(inventors) == 0 {
			return nil
		}
		rows := make([]model.IPInventor, 0, len(inventors))
		for i := range inventors {
			row := inventors[i]
			row.ID = 0
			row.IPID = ipID
			rows = append(rows, row)
		}
		return tx.Create(&rows).Error
	})
}
