package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// InviteRelationRepository manages referral relationships between users.
type InviteRelationRepository struct {
	*BaseRepository
}

func NewInviteRelationRepository(db *gorm.DB) *InviteRelationRepository {
	return &InviteRelationRepository{NewBaseRepository(db)}
}

// Create persists a new invite relation.
func (r *InviteRelationRepository) Create(rel *model.InviteRelation) error {
	if rel.CreatedAt.IsZero() {
		rel.CreatedAt = time.Now()
	}
	rel.UpdatedAt = time.Now()
	return r.db.Create(rel).Error
}

// FindByInvitee returns the relation where the given user is the invitee.
func (r *InviteRelationRepository) FindByInvitee(inviteeID uint64) (*model.InviteRelation, error) {
	var rel model.InviteRelation
	err := r.db.Where("invitee_id = ?", inviteeID).First(&rel).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &rel, nil
}

// CountByInviter returns the total number of invitees referred by a user and how
// many of those referrals have already been rewarded.
func (r *InviteRelationRepository) CountByInviter(inviterID uint64) (total int64, rewarded int64, err error) {
	if err = r.db.Model(&model.InviteRelation{}).Where("inviter_id = ?", inviterID).Count(&total).Error; err != nil {
		return 0, 0, err
	}
	if err = r.db.Model(&model.InviteRelation{}).Where("inviter_id = ? AND status = ?", inviterID, "REWARDED").Count(&rewarded).Error; err != nil {
		return 0, 0, err
	}
	return total, rewarded, nil
}

// MarkRewardedTx flips a PENDING relation for the given invitee to REWARDED and
// records the reward points, inside the caller-supplied transaction.
//
// The `status = 'PENDING'` guard is evaluated by the database in the same
// UPDATE statement, so a racing second reward cannot also flip an already
// rewarded relation. RowsAffected is the only reliable success signal: 0
// means the relation is missing or was already rewarded, and the caller must
// treat the reward as a no-op (never credit a second time).
func (r *InviteRelationRepository) MarkRewardedTx(tx *gorm.DB, inviteeID uint64, points int) (int64, error) {
	res := tx.Model(&model.InviteRelation{}).
		Where("invitee_id = ? AND status = ?", inviteeID, "PENDING").
		Updates(map[string]interface{}{
			"status":        "REWARDED",
			"reward_points": points,
			"updated_at":    time.Now(),
		})
	return res.RowsAffected, res.Error
}

// CountByInviterInWindow counts invite relations created by the inviter within
// [start, end]. Used by the weekly "邀请2位好友" task — counting relations
// created in the window (not lifetime) is what makes a weekly task resettable.
func (r *InviteRelationRepository) CountByInviterInWindow(inviterID uint64, start, end time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.InviteRelation{}).
		Where("inviter_id = ? AND created_at >= ? AND created_at <= ?", inviterID, start, end).
		Count(&count).Error
	return count, err
}

// InviteeSummary 是邀请明细的只读投影：只暴露昵称、绑定时间与激活状态，
// 不返回被邀请人的内部 ID、OpenID 等敏感标识。
type InviteeSummary struct {
	Nickname  string    `json:"nickname"`
	CreatedAt time.Time `json:"created_at"`
	Status    string    `json:"-"`
	IsActive  bool      `json:"is_active"`
}

// ListByInviter returns the inviter's most recent invitees. limit is clamped to
// [1, 50] so a caller cannot ask for an unbounded list.
func (r *InviteRelationRepository) ListByInviter(inviterID uint64, limit int) ([]InviteeSummary, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var rows []InviteeSummary
	err := r.db.Model(&model.InviteRelation{}).
		Select("COALESCE(users.nickname, '') AS nickname, invite_relations.created_at AS created_at, invite_relations.status AS status").
		Joins("JOIN users ON users.id = invite_relations.invitee_id").
		Where("invite_relations.inviter_id = ?", inviterID).
		Order("invite_relations.created_at DESC").
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].IsActive = rows[i].Status == "REWARDED"
	}
	return rows, nil
}

// SumRewardPoints returns the total points an inviter has earned from referrals
// that have already been rewarded.
func (r *InviteRelationRepository) SumRewardPoints(inviterID uint64) (int, error) {
	var total int
	err := r.db.Model(&model.InviteRelation{}).
		Where("inviter_id = ? AND status = ?", inviterID, "REWARDED").
		Select("COALESCE(SUM(reward_points), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}
