package repository

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// UserRepository manages C-end user accounts.
type UserRepository struct {
	*BaseRepository
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{NewBaseRepository(db)}
}

// Create persists a new user and assigns a stable, globally unique invite code.
// The invite code is generated here (rather than by callers) so that every user
// — regardless of registration path — can act as an inviter.
func (r *UserRepository) Create(user *model.User) error {
	if user.InviteCode == "" {
		user.InviteCode = generateInviteCode()
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now()
	}
	user.UpdatedAt = time.Now()
	return r.db.Create(user).Error
}

// FindByID returns the user with the given primary key.
func (r *UserRepository) FindByID(id uint64) (*model.User, error) {
	var u model.User
	if err := r.db.First(&u, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// FindByOpenID returns the user matching a WeChat openid (unique).
func (r *UserRepository) FindByOpenID(openid string) (*model.User, error) {
	var u model.User
	if err := r.db.Where("open_id = ?", openid).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// FindByPhone returns the user matching a phone number (M-end manager accounts
// are looked up by phone, since that is what the verifier types at /m/login).
//
// phone 上没有唯一索引（C 端注册不强制手机号），所以这里不能 First：如果一个
// 手机号被两个账号占用，First 会随机挑一个，等于把核验员绑到一个不确定的账号上。
// 只接受唯一命中，多个命中时返回 ErrInvalidParam 让调用方显式报冲突。
func (r *UserRepository) FindByPhone(phone string) (*model.User, error) {
	var users []model.User
	if err := r.db.Where("phone = ?", phone).Limit(2).Find(&users).Error; err != nil {
		return nil, err
	}
	switch len(users) {
	case 0:
		return nil, errcode.ErrNotFound
	case 1:
		return &users[0], nil
	default:
		return nil, errcode.ErrInvalidParam
	}
}

// FindByUserName returns the user matching an openid used as a login username.
// C-end login treats the openid as the username.
func (r *UserRepository) FindByUserName(username string) (*model.User, error) {
	var u model.User
	if err := r.db.Where("open_id = ?", username).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// FindByInviteCode returns the inviter identified by a supplied invite code.
func (r *UserRepository) FindByInviteCode(code string) (*model.User, error) {
	var u model.User
	if err := r.db.Where("invite_code = ?", code).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// Update partially updates the user identified by id.
func (r *UserRepository) Update(id uint64, changes map[string]interface{}) error {
	changes["updated_at"] = time.Now()
	return r.db.Model(&model.User{}).Where("id = ?", id).Updates(changes).Error
}

// DeductPoints atomically subtracts points from a user's balance inside the
// caller-supplied transaction.
//
// The balance guard (`points_balance >= ?`) is evaluated by the database in the
// same UPDATE statement, so two concurrent redemptions cannot both pass a
// read-then-write check and drive the balance negative. The returned rows
// affected is the only reliable success signal: 0 means the guard failed
// (insufficient balance or unknown user) and the caller must abort.
func (r *UserRepository) DeductPoints(tx *gorm.DB, userID uint64, points int) (int64, error) {
	res := tx.Model(&model.User{}).
		Where("id = ? AND points_balance >= ?", userID, points).
		UpdateColumn("points_balance", gorm.Expr("points_balance - ?", points))
	return res.RowsAffected, res.Error
}

// CreditPoints atomically adds points to a user's balance inside the
// caller-supplied transaction（取消兑换的回补路径）。
//
// 用 `points_balance + ?` 的表达式更新而不是「先读后写」：回补与扣减可能
// 同时发生，读—算—写会丢失并发写入。返回 RowsAffected，0 行表示用户不存在。
func (r *UserRepository) CreditPoints(tx *gorm.DB, userID uint64, points int) (int64, error) {
	res := tx.Model(&model.User{}).
		Where("id = ?", userID).
		UpdateColumn("points_balance", gorm.Expr("points_balance + ?", points))
	return res.RowsAffected, res.Error
}

// BalanceTx reads a user's points balance using the given transaction handle.
// Reading immediately after DeductPoints inside the same transaction yields the
// post-deduction balance, which is exactly what the SPEND ledger row must
// record as BalanceAfter.
func (r *UserRepository) BalanceTx(tx *gorm.DB, userID uint64) (int, error) {
	var balance int
	err := tx.Model(&model.User{}).
		Where("id = ?", userID).
		Select("points_balance").
		Scan(&balance).Error
	return balance, err
}

// CountAll returns the total number of user records.
func (r *UserRepository) CountAll() (int64, error) {
	var count int64
	if err := r.db.Model(&model.User{}).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// RegistrationTimestamps returns the created_at of every user registered
// within [start, end], ascending.
//
// Only the timestamp column is selected: the caller (S1 申报书数据页) merely
// needs to bucket registrations by month, and pulling whole user rows would
// drag PII (openid / phone) through the export path for no reason.
//
// Bucketing is deliberately done in Go rather than via a GROUP BY on a
// formatted date. `DATE_FORMAT` (MySQL) and `strftime` (SQLite) are mutually
// incompatible, and the project runs SQLite in tests but MySQL in production —
// a dialect-specific query would pass CI and break in prod. One column scan
// plus an in-process bucket loop is both portable and cheap at this scale.
func (r *UserRepository) RegistrationTimestamps(start, end time.Time) ([]time.Time, error) {
	var rows []struct {
		CreatedAt time.Time
	}
	if err := r.db.Model(&model.User{}).
		Select("created_at").
		Where("created_at BETWEEN ? AND ?", start, end).
		Order("created_at ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.CreatedAt)
	}
	return out, nil
}

// ListByRole returns every user carrying the given role (e.g. "admin").
// Used by ReportIssue to fan an exception notification out to all admins.
func (r *UserRepository) ListByRole(role string) ([]model.User, error) {
	var users []model.User
	err := r.db.Where("role = ?", role).Find(&users).Error
	return users, err
}

// List returns users matching the supplied query (search/sort/pagination).
// Search/filter is applied here; ordering and pagination are delegated to the
// shared, injection-safe Apply helper.
func (r *UserRepository) List(q dto.ListQuery) ([]model.User, int64, error) {
	var users []model.User
	var total int64

	tx := r.db.Model(&model.User{})
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		tx = tx.Where("nickname LIKE ? OR open_id LIKE ?", kw, kw)
	}
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	tx = Apply(tx, q, userAllowedSort, "id", "DESC")
	if err := tx.Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

// ListAdminFilter retrieves paginated users for the admin console with
// server-side keyword search (nickname OR phone), exact status filter, sort and
// pagination. The returned total reflects the filtered count (Count runs after
// WHERE). The default sort is created_at DESC.
func (r *UserRepository) ListAdminFilter(q dto.ListQuery) ([]model.User, int64, error) {
	var users []model.User
	var total int64

	scoped := r.db.Model(&model.User{})
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		scoped = scoped.Where("nickname LIKE ? OR phone LIKE ?", kw, kw)
	}
	if q.Status != "" {
		scoped = scoped.Where("status = ?", q.Status)
	}

	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := Apply(scoped, q, userAllowedSort, "created_at", "DESC").Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

// generateInviteCode produces a random 8-character uppercase invite code.
func generateInviteCode() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		// Fallback to time-based entropy; collisions are astronomically unlikely.
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405")))
	}
	return hex.EncodeToString(b)[:8]
}
