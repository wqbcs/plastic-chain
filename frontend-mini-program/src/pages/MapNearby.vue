<template>
  <van-nav-bar :title="t('mapNearby.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="map-page">
    <ErrorBoundary :error="error" @retry="locateThenLoad">
      <view v-if="!hasLocation && !loading" class="locate-tip">
        <van-icon name="location-o" size="40" />
        <view class="tip-text">{{ t('mapNearby.permission') }}</view>
        <van-button type="primary" size="small" color="var(--su-primary)" @click="locateThenLoad">{{ t('mapNearby.get_location') }}</van-button>
      </view>

      <van-pull-refresh v-else :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 概览地图卡 -->
          <view v-if="!loading" class="map-summary">
            <view class="map-summary-pin">
              <van-icon name="location" size="30" color="#fff" />
            </view>
            <view class="map-pills">
              <span class="map-pill dark">{{ t('mapNearby.nearest', { value: nearestDist }) }}</span>
              <span class="map-pill light">{{ t('mapNearby.open', { value: openCount }) }}</span>
            </view>
          </view>

          <view class="section-head">
            <span class="section-title">{{ t('mapNearby.title') }}</span>
            <span class="section-count">{{ t('mapNearby.count', { value: points.length }) }}</span>
          </view>

          <view class="pt-list">
            <view v-for="p in points" :key="p.id" class="pt-card" @click="onNavigate(p)">
              <view class="pt-icon">
                <van-icon name="location" size="20" />
              </view>
              <view class="pt-main">
                <div class="pt-name">{{ p.name }}</div>
                <div class="pt-addr">{{ p.address || '—' }}</div>
                <div class="pt-tags">
                  <span class="pt-dist">{{ formatDist(p.distance_m) }}</span>
                  <span class="pt-status" :class="{ off: p.status !== 'ACTIVE' }">{{ statusText(p) }}</span>
                </div>
              </view>
              <view class="pt-nav">
                <van-icon name="arrow" size="16" color="#fff" />
              </view>
            </view>
          </view>

          <van-empty v-if="!loading && !points.length" :description="t('mapNearby.empty')" />
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { getNearby, openNavigation } from '@/api/map'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

const loading = ref(false)
const error = ref(null)
const hasLocation = ref(false)
const origin = ref({ lat: 0, lng: 0 })
const points = ref([])

const nearestDist = computed(() => {
  const d = points.value.map((p) => p.distance_m).filter((d) => d != null)
  if (!d.length) return '—'
  return formatDist(Math.min(...d))
})

const openCount = computed(() => points.value.filter((p) => p.status === 'ACTIVE').length)

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

function formatDist(m) {
  if (m == null) return '—'
  if (m < 1000) return `${Math.round(m)} m`
  return `${(m / 1000).toFixed(1)} km`
}

function statusText(p) {
  if (p.status === 'ACTIVE') return t('mapNearby.active')
  return p.status || '—'
}

// 先取定位，再拉附近回收点（UX-2：弱网/拒绝授权时降级为列表 + 提示）。
function locateThenLoad() {
  if (typeof wx === 'undefined' || !wx.getLocation) {
    // 非小程序环境：用 0,0 兜底（后端按 haversine 计算，结果仍可展示）。
    origin.value = { lat: 0, lng: 0 }
    hasLocation.value = true
    return load()
  }
  wx.getLocation({
    type: 'gcj02',
    success: (res) => {
      origin.value = { lat: res.latitude, lng: res.longitude }
      hasLocation.value = true
      load()
    },
    fail: () => {
      // 拒绝授权：降级为「无定位列表」提示，仍可手动查看全部回收点。
      hasLocation.value = false
      error.value = t('mapNearby.locate_failed')
      origin.value = { lat: 0, lng: 0 }
      load()
    },
  })
}

async function load() {
  if (loading.value) return
  loading.value = true
  error.value = null
  try {
    const data = await getNearby(origin.value.lat, origin.value.lng, 20)
    points.value = Array.isArray(data.points) ? data.points : []
  } catch (e) {
    error.value = (e && e.message) || t('mapNearby.load_failed')
  } finally {
    loading.value = false
  }
}

async function onRefresh() {
  await load()
  showToast(t('mapNearby.refreshed'))
}

function onNavigate(p) {
  openNavigation({ lat: p.lat, lng: p.lng, name: p.name, address: p.address })
}

onMounted(locateThenLoad)
</script>

<style scoped>
.map-page {
  min-height: 100vh;
  padding: 56px 16px 24px;
  background: var(--su-ground);
}

.locate-tip {
  margin-top: 80px;
  text-align: center;
  color: var(--su-text-2);
}
.tip-text {
  margin: 12px 0;
  font-size: 14px;
}

/* 概览地图卡 */
.map-summary {
  position: relative;
  display: flex;
  align-items: center;
  gap: 16px;
  height: 150px;
  margin-top: 4px;
  padding: 20px;
  border-radius: var(--su-radius-card);
  background: linear-gradient(150deg, var(--su-primary-tint) 0%, #F0EFE6 100%);
  box-shadow: var(--su-shadow);
  overflow: hidden;
}
.map-summary-pin {
  display: inline-flex;
  width: 56px;
  height: 56px;
  border-radius: 50%;
  background: var(--su-primary);
  align-items: center;
  justify-content: center;
  flex: none;
  box-shadow: 0 6px 14px rgba(31, 77, 51, 0.28);
}
.map-pills {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.map-pill {
  display: inline-flex;
  align-items: center;
  height: 30px;
  padding: 0 14px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 600;
}
.map-pill.dark {
  background: var(--su-primary);
  color: #fff;
}
.map-pill.light {
  background: var(--su-surface);
  color: var(--su-text-2);
}

.section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin: 22px 4px 12px;
}
.section-title {
  font-size: 17px;
  font-weight: 700;
  color: var(--su-text-1);
}
.section-count {
  font-size: 13px;
  color: var(--su-text-2);
}

.pt-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.pt-card {
  display: flex;
  align-items: center;
  gap: 14px;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  padding: 16px;
  cursor: pointer;
}
.pt-icon {
  display: inline-flex;
  width: 46px;
  height: 46px;
  border-radius: var(--su-radius-icon);
  background: var(--su-primary-tint);
  color: var(--su-primary);
  align-items: center;
  justify-content: center;
  flex: none;
}
.pt-main {
  flex: 1;
  min-width: 0;
}
.pt-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.pt-addr {
  margin-top: 3px;
  font-size: 13px;
  color: var(--su-text-2);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pt-tags {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
}
.pt-dist {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-radius: 999px;
  background: rgba(224, 163, 60, 0.14);
  color: var(--su-accent);
  font-size: 12px;
  font-weight: 600;
}
.pt-status {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-radius: 999px;
  background: var(--su-primary-tint);
  color: var(--su-primary);
  font-size: 12px;
}
.pt-status.off {
  background: var(--su-line);
  color: var(--su-text-3);
}
.pt-nav {
  display: inline-flex;
  width: 38px;
  height: 38px;
  border-radius: 50%;
  background: var(--su-primary);
  align-items: center;
  justify-content: center;
  flex: none;
}
</style>
