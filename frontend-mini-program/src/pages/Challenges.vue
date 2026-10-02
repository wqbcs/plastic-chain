<template>
  <van-nav-bar title="回收挑战" left-text="返回" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="challenges-page">
    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="4">
        <van-cell-group v-for="c in challenges" :key="c.id" inset class="challenge-card">
          <van-cell :title="c.title" :label="c.description" />
          <van-progress :percentage="progressOf(c.id).percent || 0" :show-pivot="false" />
          <van-cell
            :title="`进度 ${progressOf(c.id).current} / ${c.target}（${progressOf(c.id).percent || 0}%）`"
            :value="(c.reward_points || 0) + ' 积分'"
          />
          <van-button size="small" type="primary" @click="loadProgress(c.id)">查看我的进度</van-button>
        </van-cell-group>
        <van-empty v-if="!loading && !challenges.length" description="暂无进行中的挑战" />
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const challenges = ref([])
const progresses = reactive({})
const loading = ref(true)
const error = ref(null)

async function load() {
  loading.value = true
  error.value = null
  try {
    const data = await api.getChallenges()
    challenges.value = (data && data.challenges) || []
  } catch (err) {
    error.value = err
    Toast('挑战列表加载失败')
  } finally {
    loading.value = false
  }
}

async function loadProgress(id) {
  try {
    const data = await api.getChallengeProgress(id)
    if (data && data.progress) progresses[id] = data.progress
  } catch (err) {
    Toast('进度加载失败')
  }
}

function progressOf(id) {
  return progresses[id] || { current: 0, target: 0, percent: 0, completed: false }
}

function goBack() {
  router.back()
}

onMounted(load)
</script>

<style scoped>
.challenges-page { padding-top: 48px; padding-bottom: 20px; }
.challenge-card { margin-bottom: 12px; }
</style>
