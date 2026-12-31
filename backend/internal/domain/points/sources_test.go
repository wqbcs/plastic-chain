package points

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Sources 是积分来源类型的单一事实来源：前端筛选器、校验与文档都从这里取，
// 因此必须保证集合完整、无重复、顺序与常量声明一致，不能出现写了不用的孤儿值。
func TestSources_CompletenessAndUniqueness(t *testing.T) {
	want := []string{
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

	got := Sources()
	require.Equal(t, want, got, "Sources 必须与常量声明顺序、取值完全一致")

	seen := make(map[string]struct{}, len(got))
	for _, s := range got {
		_, dup := seen[s]
		require.False(t, dup, "来源类型不得重复: %s", s)
		seen[s] = struct{}{}
	}
	require.Len(t, seen, len(want))
}
