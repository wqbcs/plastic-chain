<template>
  <van-nav-bar :title="t('gamification.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="gx-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 等级卡 -->
          <view class="level-card" :class="levelClass">
            <!-- 一张卡里只留一套名字。原先「L1 减塑新星」下面挂「青铜守护者」，
                 两个名字都像等级、还和「距下一级」用的第三套刻度打架；
                 段位（BRONZE/SILVER…）在「我的影响」页已经出现过，这里不再重复。 -->
            <view class="level-name">{{ center.level || t('gamification.level_newbie') }}</view>
            <view class="level-sub">{{ t('gamification.level_rule') }}</view>
            <van-progress
              :percentage="progressPct"
              :show-pivot="false"
              color="var(--su-primary)"
              track-color="var(--su-primary-tint)"
            />
            <view class="level-meta">
              <span>{{ t('gamification.carbon_reduced') }} {{ toFixed(center.level_progress_kg, 1) }} kg</span>
              <span v-if="center.next_level_kg > 0">{{ t('gamification.next_level') }} {{ nextGapKg.toFixed(1) }} kg（{{ toFixed(center.next_level_kg, 0) }} kg）</span>
              <span v-else>{{ t('gamification.max_level') }}</span>
            </view>
          </view>

          <!-- 连续投放 + 今日加倍 -->
          <view class="stat-row">
            <view class="stat-card">
              <view class="stat-num">{{ center.streak_days || 0 }}</view>
              <view class="stat-label">{{ t('gamification.streak_days') }}</view>
            </view>
            <!-- 加倍卡是状态不是数字，但状态也得能问「凭什么翻倍」：点开讲规则。 -->
            <view class="stat-card stat-card--tappable" :class="{ 'stat-on': center.today_doubled }" @click="showDoubleRule = true">
              <view class="stat-num">{{ center.today_doubled ? t('gamification.doubled') : t('gamification.not_doubled') }}</view>
              <view class="stat-label">{{ t('gamification.first_throw') }}</view>
              <van-icon class="stat-info" name="question-o" size="12" />
            </view>
          </view>

          <!-- 徽章墙 -->
          <view class="section-title">{{ t('gamification.badge_wall') }}</view>
          <view class="badge-grid">
            <view
              v-for="b in center.badges || []"
              :key="b.key"
              class="badge-item"
              :class="{ 'badge-earned': b.earned }"
            >
              <!-- 图标随 key 走：此前解锁态一律一枚金色勋章，五枚徽章长得一样，
                   徽章墙等于五块同色砖。 -->
              <van-icon :name="badgeIcon(b.key)" />
              <view class="badge-name">{{ b.name }}</view>
            </view>
            <van-empty v-if="!(center.badges || []).length" :description="t('gamification.no_badges')" />
          </view>

          <!-- 里程碑：与「我的资料」共用同一份呈现组件，不再各写一套 -->
          <view class="section-title">{{ t('gamification.milestones') }}</view>
          <MilestoneList
            :milestones="center.milestones || []"
            :carbon-kg="Number(center.level_progress_kg) || 0"
            :failed="!!error"
          />

          <!-- 行动出口：游戏化页最忌只展示不让人玩，底部留白顺手就填上了。 -->
          <van-button class="cta" type="primary" block round @click="goDeliver">
            {{ nextGapKg > 0 ? t('gamification.go_deliver_gap', { gap: nextGapKg.toFixed(1) }) : t('gamification.go_deliver_max') }}
          </van-button>

          <van-popup v-model:show="showDoubleRule" round position="bottom">
            <view class="rule-sheet">
              <view class="rule-sheet__title">{{ t('gamification.double_rule_title') }}</view>
              <view class="rule-sheet__body">{{ t('gamification.double_rule_body') }}</view>
            </view>
          </van-popup>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useGamificationStore } from '@/store/gamification'
import { useI18nStore } from '@/locale/i18n'
import { badgeIcon } from '@/utils/badgeIcons'
import MilestoneList from '@/components/MilestoneList.vue'
import { toFixed } from '@/utils/number'

const router = useRouter()
const gamificationStore = useGamificationStore()
const { t } = useI18nStore()

const center = computed(() => gamificationStore.center || {})
const loading = computed(() => gamificationStore.loading)
const error = computed(() => gamificationStore.error)
const showDoubleRule = ref(false)

/** 距下一级还差多少 kg；满级时返回 0，用于底部按钮文案。
 *  先按页面显示的一位小数取整再相减：7.7 + 12.3 必须正好等于 20，
 *  拿 7.65 直接减会得到 12.35，卡片和按钮一个显示 12.3、一个 12.4。 */
const nextGapKg = computed(() => {
  const cur = Math.round((Number(center.value.level_progress_kg) || 0) * 10) / 10
  const next = Number(center.value.next_level_kg) || 0
  if (next <= cur || next <= 0) return 0
  return Math.round((next - cur) * 10) / 10
})

const progressPct = computed(() => {
  const cur = Number(center.value.level_progress_kg) || 0
  const next = Number(center.value.next_level_kg) || 0
  if (next <= cur || next <= 0) return 100
  // 以「上一级阈值」为起点计算相对进度；简单按 next 比例展示。
  return Math.min(100, Math.round((cur / next) * 100))
})

const levelClass = computed(() => {
  const lvl = (center.value.level || '').toUpperCase()
  if (lvl.includes('L5')) return 'lvl-5'
  if (lvl.includes('L4')) return 'lvl-4'
  if (lvl.includes('L3')) return 'lvl-3'
  if (lvl.includes('L2')) return 'lvl-2'
  return 'lvl-1'
})

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

/** 行动出口：去投递（AI 拍照投放流程）。 */
function goDeliver() {
  router.push('/ai')
}

async function load() {
  await gamificationStore.loadCenter(false)
}

async function onRefresh() {
  const data = await gamificationStore.loadCenter(true)
  // loadCenter 失败返回 null；按返回值分流，避免失败也弹「已刷新」。
  if (data) showToast(t('gamification.refresh_success'))
  else showToast(t('gamification.refresh_failed'))
}

onMounted(load)
</script>

<style scoped>
/* 底部 104px：给全局无障碍浮球留避让带。浮球固定在右下，主按钮原本
   正好被它压住右半个字（实拍抓到）。这一屏没有 fixed 底栏，按浮球高 + 间距预留。 */
.gx-page { padding: 56px 12px 104px; background: var(--su-ground); min-height: 100vh; }.level-card {
  background: linear-gradient(135deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
  border-radius: var(--su-radius-card);
  padding: 18px;
  color: #fff;
  box-shadow: var(--su-shadow);
}
.level-card.lvl-5 { background: linear-gradient(135deg, var(--su-accent), var(--su-accent)); }
.level-card.lvl-4 { background: linear-gradient(135deg, #42a5f5, #1e88e5); }
.level-name { font-size: 22px; font-weight: 700; }
.level-sub { font-size: 13px; opacity: 0.85; margin-bottom: 10px; }
.level-meta { display: flex; justify-content: space-between; font-size: 12px; margin-top: 8px; opacity: 0.9; }

.stat-row { display: flex; gap: 12px; margin-top: 14px; }
.stat-card {
  flex: 1;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 14px;
  text-align: center;
  box-shadow: var(--su-shadow);
}
.stat-card.stat-on { border: 1px solid var(--su-accent); }
.stat-num { font-size: 18px; font-weight: 700; color: var(--su-text-1); }
.stat-label { font-size: 12px; color: var(--su-text-2); margin-top: 4px; }

.section-title { font-size: 15px; font-weight: 600; margin: 18px 4px 10px; color: var(--su-text-1); }
.badge-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
.badge-item {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 12px 6px;
  text-align: center;
  opacity: 0.55;
  color: var(--su-text-3);
}
.badge-item.badge-earned { opacity: 1; color: var(--su-accent); }
.badge-name { font-size: 12px; margin-top: 4px; }

/* 加倍卡是「可问规则」的状态卡，右下角挂一枚问号，避免看起来死板。 */
.stat-card--tappable { position: relative; cursor: pointer; }
.stat-card--tappable:active { transform: scale(0.98); }
.stat-info { position: absolute; right: 8px; bottom: 8px; color: var(--su-text-3); opacity: 0.6; }

.cta { margin: 18px 4px 4px; }

.rule-sheet { padding: 20px 18px 28px; }
.rule-sheet__title { font-size: 16px; font-weight: 700; color: var(--su-text-1); }
.rule-sheet__body { margin-top: 10px; font-size: 13px; line-height: 1.7; color: var(--su-text-2); }
</style>
