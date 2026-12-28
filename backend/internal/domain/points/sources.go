// Package points 定义积分流水的来源类型（source_type）单一事实来源。
//
// 此前每个发放方各写一段字符串字面量，前端筛选器再各自复制一份，导致
// RECYCLE / VERIFY / CHALLENGE 等从未写入的值长期挂在筛选器上（R19 P1-9）。
// 新增来源时只改这里 + 发放调用点，前端守卫测试会强制同步筛选器。
package points

// 积分来源类型。值必须与数据库里已写入的历史值保持一致，不可重命名。
const (
	SourceRegistrationBonus = "REGISTRATION_BONUS"
	SourceWechatLoginBonus  = "WECHAT_LOGIN_BONUS"
	SourceRecycleVerify     = "RECYCLE_VERIFY"
	SourceDailyBonus        = "DAILY_BONUS"
	SourceTaskReward        = "TASK_REWARD"
	SourcePlanetUnlock      = "PLANET_UNLOCK"
	SourceInviteReward      = "INVITE_REWARD"
	SourceChallengeReward   = "CHALLENGE_REWARD"
	SourceExchange          = "EXCHANGE"
	SourceAdminAdjust       = "ADMIN_ADJUST"
)

// Sources 返回全部来源类型（按发放场景顺序），供校验与文档使用。
func Sources() []string {
	return []string{
		SourceRegistrationBonus,
		SourceWechatLoginBonus,
		SourceRecycleVerify,
		SourceDailyBonus,
		SourceTaskReward,
		SourcePlanetUnlock,
		SourceInviteReward,
		SourceChallengeReward,
		SourceExchange,
		SourceAdminAdjust,
	}
}
