<template>
  <van-nav-bar title="碳普惠平台" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed />

  <view class="carbon-hub-page">
    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading" :row="8">
        <!-- 连接状态概览 -->
        <view class="overview-card">
          <view class="overview-title">已连接平台</view>
          <view class="overview-stats">
            <view class="stat-item">
              <view class="stat-num">{{ connectedCount }}</view>
              <view class="stat-label">已连接</view>
            </view>
            <view class="stat-item">
              <view class="stat-num">{{ totalCarbonKg.toFixed(1) }}</view>
              <view class="stat-label">总碳减排(kg)</view>
            </view>
            <view class="stat-item">
              <view class="stat-num">{{ totalPoints }}</view>
              <view class="stat-label">总积分</view>
            </view>
          </view>
        </view>

        <!-- 平台列表 -->
        <view class="section-title">碳普惠平台</view>
        <view class="platform-list">
          <view
            v-for="p in platforms"
            :key="p.id"
            class="platform-item"
            :class="{ 'platform-connected': p.is_connected }"
          >
            <van-icon :name="p.icon" size="32" class="platform-icon" />
            <view class="platform-info">
              <view class="platform-name">{{ p.name }}</view>
              <view class="platform-desc">{{ p.description }}</view>
              <view v-if="p.is_connected" class="platform-status">已连接</view>
              <view v-else class="platform-status pending">未连接</view>
            </view>
            <van-button
              size="small"
              :type="p.is_connected ? 'default' : 'primary'"
              @click="handleConnect(p.id)"
            >
              {{ p.is_connected ? '同步' : '连接' }}
            </van-button>
          </view>
        </view>

        <!-- 方法论 -->
        <view class="section-title">计量标准</view>
        <view class="methodology-list">
          <view v-for="m in methodologies" :key="m.code" class="methodology-item">
            <view class="methodology-code">{{ m.code }}</view>
            <view class="methodology-name">{{ m.name }}</view>
            <view class="methodology-scope">{{ m.scope }}</view>
          </view>
          <van-empty v-if="!methodologies.length" description="暂无方法论" />
        </view>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { getCarbonPlatforms, getMethodologies, connectPlatform } from '@/api/carbon_hub'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const loading = ref(true)
const error = ref(null)
const platforms = ref([])
const methodologies = ref([])

const connectedCount = computed(() => platforms.value.filter(p => p.is_connected).length)
const totalCarbonKg = computed(() => 0) // Placeholder
const totalPoints = computed(() => 0) // Placeholder

async function load() {
  loading.value = true
  error.value = null
  try {
    const [plats, methods] = await Promise.all([
      getCarbonPlatforms().catch(() => []),
      getMethodologies().catch(() => []),
    ])
    platforms.value = plats
    methodologies.value = methods
  } catch (e) {
    error.value = e?.message || '加载失败'
  } finally {
    loading.value = false
  }
}

async function handleConnect(platformId) {
  try {
    const result = await connectPlatform(platformId)
    if (result.auth_url) {
      // Open OAuth URL (in production, use wx.openUrl)
      Toast('正在跳转授权页面...')
    }
    // Refresh platform list
    await load()
  } catch (e) {
    Toast.fail(e?.message || '连接失败')
  }
}

onMounted(load)
</script>

<style scoped>
.carbon-hub-page {
  padding-bottom: 24px;
}
.overview-card {
  background: linear-gradient(135deg, #10b981, #059669);
  color: #fff;
  margin: 16px;
  padding: 20px;
  border-radius: 16px;
  box-shadow: 0 4px 12px rgba(16, 185, 129, 0.3);
}
.overview-title {
  font-size: 14px;
  opacity: 0.9;
  margin-bottom: 12px;
}
.overview-stats {
  display: flex;
  gap: 24px;
}
.stat-item {
  text-align: center;
}
.stat-num {
  font-size: 24px;
  font-weight: 700;
  line-height: 1.2;
}
.stat-label {
  font-size: 12px;
  opacity: 0.8;
  margin-top: 4px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.platform-list {
  padding: 0 16px;
}
.platform-item {
  display: flex;
  align-items: center;
  gap: 12px;
  background: #fff;
  padding: 16px;
  border-radius: 12px;
  margin-bottom: 12px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
}
.platform-connected {
  border-left: 4px solid #10b981;
}
.platform-icon {
  color: #10b981;
}
.platform-info {
  flex: 1;
}
.platform-name {
  font-size: 15px;
  font-weight: 600;
  color: #333;
}
.platform-desc {
  font-size: 12px;
  color: #666;
  margin-top: 4px;
}
.platform-status {
  font-size: 11px;
  margin-top: 4px;
  color: #10b981;
}
.platform-status.pending {
  color: #999;
}
.methodology-list {
  padding: 0 16px;
}
.methodology-item {
  background: #fff;
  padding: 12px 16px;
  border-radius: 10px;
  margin-bottom: 8px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.methodology-code {
  font-size: 13px;
  font-weight: 600;
  color: #059669;
  font-family: monospace;
}
.methodology-name {
  font-size: 14px;
  color: #333;
  margin-top: 4px;
}
.methodology-scope {
  font-size: 11px;
  color: #999;
  margin-top: 2px;
}
</style>
