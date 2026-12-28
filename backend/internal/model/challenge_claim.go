package model

import "time"

// ChallengeClaim 是「某个用户在某个挑战上的奖励已发放」这一不可重放事实。
//
// 为什么需要这张表：challenges 表里有 reward_points（100/200 分），
// 页面上也一直印着「奖励 200 积分」，但在此之前整个后端没有任何发奖代码 ——
// 用户把 50kg 碳减排做完，积分一分也没到账，文案成了一张空头支票。
//
// 为什么用唯一索引而不是「先查后发」：发奖是资金副作用，同一用户在同一挑战
// 上只能发一次。check-then-insert 在并发下会双发（两个请求同时读到「未领取」），
// 只有数据库唯一索引 (user_id, challenge_id) 是可靠仲裁者。与 task_claims
// 完全同构，不另造一套机制。
type ChallengeClaim struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID      uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index;uniqueIndex:uk_challenge_claim" json:"user_id"`
	ChallengeID uint64    `gorm:"column:challenge_id;type:bigint unsigned;not null;uniqueIndex:uk_challenge_claim" json:"challenge_id"`
	RewardPoints int      `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	ClaimedAt   time.Time `gorm:"column:claimed_at;autoCreateTime" json:"claimed_at"`
}

// TableName pins the physical table name.
func (ChallengeClaim) TableName() string { return "challenge_claims" }
