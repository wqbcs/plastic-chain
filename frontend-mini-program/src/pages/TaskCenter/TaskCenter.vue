<template>
  <view class="task-page">
    <van-nav-bar
      title="任务中心"
      left-text="返回"
      left-arrow
      @click-left="goBack"
      :border="false"
      fixed
    />

    <view class="task-content">
      <!-- 诚实空态：进度尚未落库，不渲染任何伪造百分比 -->
      <view class="task-notice">
        <van-icon name="info-o" color="#ff9800" />
        <text>当前展示的是任务规则；进度统计暂未开放，完成情况以实际回收与兑换记录为准。</text>
      </view>

      <view v-if="errorMessage" class="task-error" role="alert">
        <text class="task-error-text">{{ errorMessage }}</text>
        <van-button size="small" plain type="primary" @click="loadTasks">重试</van-button>
      </view>

      <!-- 每日任务 -->
      <view class="task-section">
        <view class="section-header">
          <text class="section-title">每日任务</text>
          <text class="section-sub">{{ dailyTasks.length }} 个任务</text>
        </view>
        <view class="task-list">
          <view v-for="task in dailyTasks" :key="task.id" class="task-item">
            <view class="task-icon">
              <van-icon name="clock-o" color="#ff9800" />
            </view>
            <view class="task-info">
              <text class="task-title">{{ task.title }}</text>
              <text class="task-desc">{{ task.description }}</text>
              <text class="task-target">目标：{{ formatTarget(task) }}</text>
            </view>
            <text class="task-reward">{{ task.reward_points }} 积分</text>
          </view>
        </view>
      </view>

      <!-- 每周任务 -->
      <view class="task-section">
        <view class="section-header">
          <text class="section-title">每周任务</text>
          <text class="section-sub">{{ weeklyTasks.length }} 个任务</text>
        </view>
        <view class="task-list">
          <view v-for="task in weeklyTasks" :key="task.id" class="task-item">
            <view class="task-icon">
              <van-icon name="clock-o" color="#2196f3" />
            </view>
            <view class="task-info">
              <text class="task-title">{{ task.title }}</text>
              <text class="task-desc">{{ task.description }}</text>
              <text class="task-target">目标：{{ formatTarget(task) }}</text>
            </view>
            <text class="task-reward">{{ task.reward_points }} 积分</text>
          </view>
        </view>
      </view>

      <!-- 一次性任务 -->
      <view class="task-section" v-if="onceTasks.length > 0">
        <view class="section-header">
          <text class="section-title">特别任务</text>
          <text class="section-sub">{{ onceTasks.length }} 个任务</text>
        </view>
        <view class="task-list">
          <view v-for="task in onceTasks" :key="task.id" class="task-item">
            <view class="task-icon">
              <van-icon name="fire" color="#f44336" />
            </view>
            <view class="task-info">
              <text class="task-title">{{ task.title }}</text>
              <text class="task-desc">{{ task.description }}</text>
              <text class="task-target">目标：{{ formatTarget(task) }}</text>
            </view>
            <text class="task-reward">{{ task.reward_points }} 积分</text>
          </view>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { getTasks, getDailyTasks, getWeeklyTasks } from '@/api/task'
import type { Task } from '@/api/task'

const router = useRouter()

const dailyTasks = ref<Task[]>([])
const weeklyTasks = ref<Task[]>([])
const onceTasks = ref<Task[]>([])
const loading = ref(false)
const errorMessage = ref('')

const METRIC_UNITS: Record<string, string> = {
  orders: '次回收',
  carbon: 'kg 减碳',
  invite: '位好友',
  share: '次分享',
  login: '次登录',
  streak: '天连续投放',
  planet: '颗星球',
}

function formatTarget(task: Task): string {
  const unit = METRIC_UNITS[task.metric] || task.metric
  return `${task.target} ${unit}`
}

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) {
    wx.navigateBack()
  } else {
    router.back()
  }
}

async function loadTasks() {
  loading.value = true
  errorMessage.value = ''
  try {
    const [daily, weekly, once] = await Promise.all([
      getDailyTasks(),
      getWeeklyTasks(),
      getTasks()
    ])
    dailyTasks.value = daily
    weeklyTasks.value = weekly
    // 特别任务 = 全量里既非每日也非每周的部分
    const dailyIds = new Set(daily.map(t => t.id))
    const weeklyIds = new Set(weekly.map(t => t.id))
    onceTasks.value = once.filter(t => !dailyIds.has(t.id) && !weeklyIds.has(t.id))
  } catch (e) {
    console.error('Failed to load tasks:', e)
    errorMessage.value = '任务加载失败，请检查网络后重试'
  } finally {
    loading.value = false
  }
}

onMounted(loadTasks)
</script>

<style scoped>
.task-page {
  background: #f7f8fa;
  min-height: 100vh;
  padding-top: 56px;
}

.task-content {
  padding: 12px;
}

.task-notice {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 12px;
  background: #fff7e6;
  border-radius: 10px;
  font-size: 12px;
  line-height: 1.5;
  color: #8a5a00;
}

.task-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 12px;
  background: #ffebee;
  border-radius: 10px;
}

.task-error-text {
  flex: 1;
  font-size: 12px;
  color: #c62828;
  line-height: 1.5;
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
  color: #333;
}

.section-sub {
  font-size: 12px;
  color: #999;
}

.task-list {
  background: #fff;
  border-radius: 12px;
  overflow: hidden;
}

.task-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border-bottom: 1px solid #f0f0f0;
}

.task-item:last-child {
  border-bottom: none;
}

.task-icon {
  flex-shrink: 0;
}

.task-info {
  flex: 1;
  min-width: 0;
}

.task-title {
  font-size: 14px;
  font-weight: 500;
  color: #333;
  display: block;
}

.task-desc {
  font-size: 12px;
  color: #999;
  display: block;
  margin-top: 2px;
}

.task-target {
  font-size: 12px;
  color: #666;
  display: block;
  margin-top: 4px;
}

.task-reward {
  font-size: 12px;
  color: #ff9800;
  font-weight: 500;
  white-space: nowrap;
}
</style>
