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
      <!-- 每日任务 -->
      <view class="task-section">
        <view class="section-header">
          <text class="section-title">每日任务</text>
          <text class="section-sub">{{ dailyTasks.length }} 个任务</text>
        </view>
        <view class="task-list">
          <view
            v-for="task in dailyTasks"
            :key="task.id"
            class="task-item"
            :class="{ 'task-completed': task.completed }"
          >
            <view class="task-icon">
              <van-icon
                :name="task.completed ? 'success' : 'clock-o'"
                :color="task.completed ? '#4caf50' : '#ff9800'"
              />
            </view>
            <view class="task-info">
              <text class="task-title">{{ task.title }}</text>
              <text class="task-desc">{{ task.description }}</text>
              <view class="task-progress">
                <van-progress
                  :percentage="task.percent"
                  :show-pivot="false"
                  stroke-width="4"
                  color="#4caf50"
                  track-color="#e8f5e9"
                />
                <text class="task-reward">{{ task.reward_points }} 积分</text>
              </view>
            </view>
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
          <view
            v-for="task in weeklyTasks"
            :key="task.id"
            class="task-item"
            :class="{ 'task-completed': task.completed }"
          >
            <view class="task-icon">
              <van-icon
                :name="task.completed ? 'success' : 'clock-o'"
                :color="task.completed ? '#4caf50' : '#2196f3'"
              />
            </view>
            <view class="task-info">
              <text class="task-title">{{ task.title }}</text>
              <text class="task-desc">{{ task.description }}</text>
              <view class="task-progress">
                <van-progress
                  :percentage="task.percent"
                  :show-pivot="false"
                  stroke-width="4"
                  color="#2196f3"
                  track-color="#e3f2fd"
                />
                <text class="task-reward">{{ task.reward_points }} 积分</text>
              </view>
            </view>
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
          <view
            v-for="task in onceTasks"
            :key="task.id"
            class="task-item"
            :class="{ 'task-completed': task.completed }"
          >
            <view class="task-icon">
              <van-icon
                :name="task.completed ? 'success' : 'fire'"
                :color="task.completed ? '#4caf50' : '#f44336'"
              />
            </view>
            <view class="task-info">
              <text class="task-title">{{ task.title }}</text>
              <text class="task-desc">{{ task.description }}</text>
              <text class="task-reward">{{ task.reward_points }} 积分</text>
            </view>
          </view>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { getTasks, getDailyTasks, getWeeklyTasks } from '@/api/task'
import type { Task } from '@/api/task'

// 展示层额外字段：completed / percent 不在后端 Task 定义里，
// 由本地 taskProgress 模拟进度提供。这里只补类型可空字段，不改变业务语义
// （模板对 undefined 仍按未完成/0 处理）。
type TaskView = Task & { completed?: boolean; percent?: number }

const router = useRouter()

const dailyTasks = ref<TaskView[]>([])
const weeklyTasks = ref<TaskView[]>([])
const onceTasks = ref<TaskView[]>([])
const allTasks = ref<TaskView[]>([])
const loading = ref(false)

// 模拟任务进度（实际应从API获取）
const taskProgress = ref<Record<number, { current: number; percent: number; completed: boolean }>>({})

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) {
    wx.navigateBack()
  } else {
    router.back()
  }
}

async function loadTasks() {
  loading.value = true
  try {
    const [daily, weekly, once] = await Promise.all([
      getDailyTasks(),
      getWeeklyTasks(),
      getTasks()
    ])
    dailyTasks.value = daily
    weeklyTasks.value = weekly
    // Filter once tasks (not daily or weekly)
    const dailyIds = new Set(daily.map(t => t.id))
    const weeklyIds = new Set(weekly.map(t => t.id))
    onceTasks.value = once.filter(t => !dailyIds.has(t.id) && !weeklyIds.has(t.id))
    allTasks.value = [...daily, ...weekly, ...onceTasks.value]
  } catch (e) {
    console.error('Failed to load tasks:', e)
  } finally {
    loading.value = false
  }
}

// 模拟进度更新（实际应由后端推送）
function simulateProgress() {
  allTasks.value.forEach(task => {
    const randomProgress = Math.random() * 100
    taskProgress.value[task.id] = {
      current: randomProgress,
      percent: Math.round(randomProgress),
      completed: randomProgress >= task.target
    }
  })
}

onMounted(() => {
  loadTasks()
  // 模拟进度更新（测试用）
  setTimeout(simulateProgress, 500)
})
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

.task-item.task-completed {
  opacity: 0.6;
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

.task-progress {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
}

.task-reward {
  font-size: 12px;
  color: #ff9800;
  font-weight: 500;
  white-space: nowrap;
}
</style>
