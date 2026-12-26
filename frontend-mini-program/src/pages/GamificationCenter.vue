<template>
  <van-nav-bar :title="t('gamification.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="gx-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 等级卡 -->
          <view class="level-card" :class="levelClass">
            <view class="level-name">{{ center.level || t('gamification.level_newbie') }}</view>
            <view class="level-sub">{{ tierLabel(center.badge_level) }}</view>
            <van-progress
              :percentage="progressPct"
              :show-pivot="false"
              color="var(--su-primary)"
              track-color="var(--su-primary-tint)"
            />
            <view class="level-meta">
              <span>{{ t('gamification.carbon_reduced') }} {{ toFixed(center.level_progress_kg, 1) }} kg</span>
              <span v-if="center.next_level_kg > 0">{{ t('gamification.next_level') }} {{ toFixed(center.next_level_kg - center.level_progress_kg, 1) }} kg</span>
              <span v-else>{{ t('gamification.max_level') }}</span>
            </view>
          </view>

          <!-- 连续投放 + 今日加倍 -->
          <view class="stat-row">
            <view class="stat-card">
              <view class="stat-num">{{ center.streak_days || 0 }}</view>
              <view class="stat-label">{{ t('gamification.streak_days') }}</view>
            </view>
            <view class="stat-card" :class="{ 'stat-on': center.today_doubled }">
              <view class="stat-num">{{ center.today_doubled ? t('gamification.doubled') : t('gamification.not_doubled') }}</view>
              <view class="stat-label">{{ t('gamification.first_throw') }}</view>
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
              <van-icon :name="b.earned ? 'award' : 'lock'" />
              <view class="badge-name">{{ b.name }}</view>
            </view>
            <van-empty v-if="!(center.badges || []).length" :description="t('gamification.no_badges')" />
          </view>

          <!-- 里程碑 -->
          <view class="section-title">{{ t('gamification.milestones') }}</view>
          <view class="milestone-list">
            <view
              v-for="m in center.milestones || []"
              :key="m.carbon_kg"
              class="milestone-item"
              :class="{ 'ms-reached': m.reached }"
            >
              <van-icon :name="m.reached ? 'success' : 'clock-o'" />
              <view class="ms-label">{{ m.label }}</view>
            </view>
            <van-empty v-if="!(center.milestones || []).length" :description="t('gamification.no_milestones')" />
          </view>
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
import { tierLabelKey } from '@/utils/badgeRules'

const router = useRouter()
const gamificationStore = useGamificationStore()
const { t } = useI18nStore()

const center = computed(() => gamificationStore.center || {})
const loading = computed(() => gamificationStore.loading)
const error = computed(() => gamificationStore.error)

function tierLabel(code) {
  const key = tierLabelKey(code)
  return key ? t(key) : (code || '')
}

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

async function load() {
  await gamificationStore.loadCenter(false)
}

async function onRefresh() {
  await gamificationStore.loadCenter(true)
  showToast(t('gamification.refresh_success'))
}

function toFixed(v, n = 0) {
  const num = Number(v)
  if (Number.isNaN(num)) return '0'
  return num.toFixed(n)
}

onMounted(load)
</script>

<style scoped>
.gx-page { padding: 56px 12px 24px; background: var(--su-ground); min-height: 100vh; }
.level-card {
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

.milestone-list { background: var(--su-surface); border-radius: var(--su-radius-card); padding: 6px 12px; }
.milestone-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 0;
  border-bottom: 1px solid var(--su-line);
  color: var(--su-text-3);
}
.milestone-item:last-child { border-bottom: none; }
.milestone-item.ms-reached { color: var(--su-primary); font-weight: 600; }
</style>
