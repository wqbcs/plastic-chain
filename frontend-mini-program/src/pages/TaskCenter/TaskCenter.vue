<template>
  <view class="task-page">
    <van-nav-bar
      :title="t('taskCenter.title')"
      :left-text="t('common.back')"
      left-arrow
      @click-left="goBack"
      :border="false"
      fixed
    />

    <view class="task-content">
      <!-- 口径说明：进度来自真实核销/邀请事件；无埋点的任务如实标注 -->
      <view class="task-notice">
        <van-icon name="info-o" color="var(--su-accent)" />
        <text>{{ t('taskCenter.notice') }}</text>
      </view>

      <view v-if="errorMessage" class="task-error" role="alert">
        <text class="task-error-text">{{ errorMessage }}</text>
        <van-button size="small" plain type="primary" @click="loadProgress">{{ t('common.retry') }}</van-button>
      </view>

      <view v-if="claimMessage" class="task-claim-tip" :class="{ 'task-claim-tip--error': claimError }">
        <text>{{ claimMessage }}</text>
      </view>

      <!-- 按周期分组；数据全部来自 GET /tasks/progress -->
      <view v-for="group in groups" :key="group.type" class="task-section" v-show="group.items.length > 0">
        <view class="section-header">
          <text class="section-title">{{ t(group.titleKey) }}</text>
          <text class="section-sub">{{ t('taskCenter.task_count', { count: group.items.length }) }}</text>
        </view>
        <view class="task-list">
          <view v-for="item in group.items" :key="item.task.id" class="task-item">
            <view class="task-icon">
              <van-icon :name="group.icon" :color="group.color" />
            </view>
            <view class="task-info">
              <text class="task-title">{{ item.task.title }}</text>
              <text class="task-desc">{{ item.task.description }}</text>
              <text class="task-target">{{ t('taskCenter.target', { value: formatTarget(item.task) }) }}</text>

              <!-- 有权威口径才渲染进度；否则如实显示暂未开放，不用 0% 冒充 -->
              <view v-if="item.metric_supported" class="task-progress-block">
                <view class="task-progress-track">
                  <view class="task-progress-fill" :style="{ width: percentOf(item) + '%' }"></view>
                </view>
                <text class="task-progress-text">
                  {{ formatNumber(Math.min(item.current, item.task.target)) }} / {{ formatNumber(item.task.target) }}
                  <text v-if="overageOf(item) > 0" class="task-progress-over">超额 +{{ formatNumber(overageOf(item)) }}</text>
                </text>
              </view>
              <text v-else class="task-unsupported">{{ t('taskCenter.progress_unsupported') }}</text>

              <text v-if="item.period_end" class="task-period">{{ t('taskCenter.period_end', { date: item.period_end }) }}</text>
            </view>
            <view class="task-action">
              <van-button
                v-if="canClaim(item)"
                size="small"
                type="primary"
                :loading="claimingId === item.task.id"
                @click="claim(item)"
              >{{ t('taskCenter.claim') }}</van-button>
              <text v-else-if="item.claimed" class="task-claimed">{{ t('taskCenter.claimed') }}</text>
              <text v-else-if="item.completed" class="task-done">{{ t('taskCenter.completed') }}</text>
              <text v-else class="task-reward">{{ t('taskCenter.points', { points: item.task.reward_points }) }}</text>
            </view>
          </view>
        </view>
      </view>

      <van-empty
        v-if="!loading && !errorMessage && progresses.length === 0"
        class="task-empty"
        :description="t('taskCenter.empty')"
      />
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18nStore } from '@/locale/i18n'
import { getTaskProgress, claimTask } from '@/api/task'
import type { Task, TaskProgress } from '@/api/task'

const router = useRouter()
const { t } = useI18nStore()

const progresses = ref<TaskProgress[]>([])
const loading = ref(false)
const errorMessage = ref('')
const claimingId = ref<number | null>(null)
const claimMessage = ref('')
const claimError = ref(false)

const GROUPS = [
  { type: 'DAILY', titleKey: 'taskCenter.group_daily', icon: 'clock-o', color: '#ff9800' },
  { type: 'WEEKLY', titleKey: 'taskCenter.group_weekly', icon: 'calendar-o', color: '#2196f3' },
  { type: 'MONTHLY', titleKey: 'taskCenter.group_monthly', icon: 'award-o', color: '#7c4dff' },
  { type: 'ONCE', titleKey: 'taskCenter.group_once', icon: 'fire', color: '#f44336' },
] as const

const groups = computed(() => GROUPS.map((g) => ({
  ...g,
  items: progresses.value.filter((p) => p.task.task_type === g.type),
})))

const METRIC_UNITS: Record<string, string> = {
  orders: 'taskCenter.unit_orders',
  carbon: 'taskCenter.unit_carbon',
  weight: 'taskCenter.unit_weight',
  invite: 'taskCenter.unit_invite',
  share: 'taskCenter.unit_share',
  login: 'taskCenter.unit_login',
  streak: 'taskCenter.unit_streak',
  planet: 'taskCenter.unit_planet',
}

function formatTarget(task: Task): string {
  const unitKey = METRIC_UNITS[task.metric]
  // 没登记单位就只显示数字：以前这里回落成 task.metric 原始码，屏上真的出现过
  // 「目标：5 weight」——后端加了新口径，前端不发版就会把英文枚举直接印给用户。
  if (!unitKey) return String(task.target)
  return `${task.target} ${t(unitKey)}`
}

function formatNumber(value: number): string {
  if (!Number.isFinite(value)) return '0'
  return Number.isInteger(value) ? String(value) : value.toFixed(1)
}

function percentOf(item: TaskProgress): number {
  // 只有服务端明确支持的口径才渲染进度条；percent 也以服务端为准。
  if (!item.metric_supported) return 0
  return Math.max(0, Math.min(100, item.percent))
}

// 超额完成量。进度条已经封顶在 100%，文字再写「2 / 1」会让人以为是算错了；
// 真实数字不藏，但要说清它是超额，而不是把两套口径摆在一起自相矛盾。
function overageOf(item: TaskProgress): number {
  if (!item.metric_supported) return 0
  const over = item.current - item.task.target
  return over > 0 ? over : 0
}

function canClaim(item: TaskProgress): boolean {
  return item.metric_supported && item.completed && !item.claimed
}

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) {
    wx.navigateBack()
  } else {
    router.back()
  }
}

async function loadProgress() {
  loading.value = true
  errorMessage.value = ''
  try {
    progresses.value = await getTaskProgress()
  } catch (e) {
    console.error('Failed to load task progress:', e)
    errorMessage.value = t('taskCenter.load_failed')
  } finally {
    loading.value = false
  }
}

async function claim(item: TaskProgress) {
  if (!canClaim(item) || claimingId.value !== null) return
  claimingId.value = item.task.id
  claimError.value = false
  claimMessage.value = ''
  try {
    const result = await claimTask(item.task.id)
    const target = progresses.value.find((p) => p.task.id === item.task.id)
    if (target) target.claimed = true
    claimMessage.value = t('taskCenter.claim_success', { points: result.reward_points, balance: result.balance_after })
  } catch (e) {
    const status = (e as { response?: { status?: number } })?.response?.status
    claimError.value = true
    if (status === 409) {
      claimMessage.value = t('taskCenter.claim_already')
      // 服务端说已领取，本地状态同步为已领取，避免重复点击。
      const target = progresses.value.find((p) => p.task.id === item.task.id)
      if (target) target.claimed = true
    } else if (status === 412) {
      claimMessage.value = t('taskCenter.claim_incomplete')
    } else if (status === 422) {
      claimMessage.value = t('taskCenter.claim_unsupported')
    } else {
      claimMessage.value = t('taskCenter.claim_failed')
    }
  } finally {
    claimingId.value = null
  }
}

onMounted(loadProgress)
</script>

<style scoped>
.task-page {
  background: var(--su-ground);
  min-height: 100vh;
  padding-top: 56px;
}

.task-content {
  padding: 12px 12px 28px;
}

.task-notice {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 12px 14px;
  margin-bottom: 12px;
  background: rgba(224, 163, 60, 0.14);
  border-radius: var(--su-radius-btn);
  font-size: 12px;
  line-height: 1.5;
  color: var(--su-accent);
}

.task-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 12px 14px;
  margin-bottom: 12px;
  background: rgba(198, 40, 40, 0.1);
  border-radius: var(--su-radius-btn);
}

.task-error-text {
  flex: 1;
  font-size: 12px;
  color: var(--su-danger);
  line-height: 1.5;
}

.task-claim-tip {
  padding: 10px 12px;
  margin-bottom: 12px;
  border-radius: 10px;
  font-size: 12px;
  line-height: 1.5;
  background: var(--su-primary-tint);
  color: var(--su-primary);
}

.task-claim-tip--error {
  background: rgba(198, 40, 40, 0.1);
  color: var(--su-danger);
}

.task-section {
  margin-bottom: 16px;
}

.section-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 12px;
}

.section-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--su-text-1);
}

.section-sub {
  font-size: 12px;
  color: var(--su-text-3);
}

.task-list {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  overflow: hidden;
}

.task-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 12px;
  border-bottom: 1px solid var(--su-line);
}

.task-item:last-child {
  border-bottom: none;
}

.task-icon {
  flex-shrink: 0;
  width: 44px;
  height: 44px;
  border-radius: var(--su-radius-icon);
  background: var(--su-primary-tint);
  display: flex;
  align-items: center;
  justify-content: center;
}

.task-info {
  flex: 1;
  min-width: 0;
}

.task-title {
  font-size: 14px;
  font-weight: 500;
  color: var(--su-text-1);
  display: block;
}

.task-desc {
  font-size: 12px;
  color: var(--su-text-3);
  display: block;
  margin-top: 2px;
}

.task-target {
  font-size: 12px;
  color: var(--su-text-2);
  display: block;
  margin-top: 4px;
}

.task-progress-block {
  margin-top: 6px;
}

.task-progress-track {
  height: 6px;
  background: var(--su-line);
  border-radius: 3px;
  overflow: hidden;
}

.task-progress-fill {
  height: 100%;
  background: var(--su-primary);
  border-radius: 3px;
  transition: width 0.3s ease;
}

.task-progress-text {
  font-size: 11px;
  color: var(--su-text-2);
  display: block;
  margin-top: 2px;
}

.task-progress-over {
  margin-left: 4px;
  color: var(--su-brand, #2f7d5d);
  font-size: 11px;
}

.task-unsupported {
  font-size: 11px;
  color: var(--su-text-3);
  display: block;
  margin-top: 6px;
}

.task-period {
  font-size: 11px;
  color: var(--su-text-3);
  display: block;
  margin-top: 2px;
}

.task-action {
  flex-shrink: 0;
  min-width: 56px;
  display: flex;
  justify-content: flex-end;
}

.task-reward {
  font-size: 12px;
  color: var(--su-accent);
  font-weight: 500;
  white-space: nowrap;
}

.task-claimed {
  font-size: 12px;
  color: var(--su-text-3);
  white-space: nowrap;
}

.task-done {
  font-size: 12px;
  color: var(--su-primary);
  white-space: nowrap;
}

.task-empty {
  padding: 24px 0;
}
</style>
