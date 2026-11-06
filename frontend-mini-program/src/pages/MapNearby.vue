<template>
  <van-nav-bar :title="t('mapNearby.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

  <view class="map-page">
    <ErrorBoundary :error="error" @retry="locateThenLoad">
      <view v-if="!hasLocation && !loading" class="locate-tip">
        <van-icon name="location-o" size="40" />
        <view class="tip-text">{{ t('mapNearby.permission') }}</view>
        <van-button type="primary" size="small" @click="locateThenLoad">{{ t('mapNearby.get_location') }}</van-button>
      </view>

      <van-pull-refresh v-else :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <view class="origin-tip">{{ t('mapNearby.origin', { value: originText }) }}</view>
          <van-list>
            <van-cell
              v-for="p in points"
              :key="p.id"
              :title="p.name"
              :label="pointLabel(p)"
              @click="onNavigate(p)"
            >
              <template #icon>
                <van-icon name="location" class="point-icon" />
              </template>
              <template #right-icon>
                <view class="point-dist">{{ formatDist(p.distance_m) }}</view>
              </template>
            </van-cell>
          </van-list>
          <van-empty v-if="!loading && !points.length" :description="t('mapNearby.empty')" />
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { getNearby, openNavigation } from '@/api/map'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

const loading = ref(false)
const error = ref(null)
const hasLocation = ref(false)
const origin = ref({ lat: 0, lng: 0 })
const points = ref([])

const originText = computed(() => {
  if (!hasLocation.value) return '—'
  return `${origin.value.lat.toFixed(4)}, ${origin.value.lng.toFixed(4)}`
})

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

function formatDist(m) {
  if (m == null) return ''
  if (m < 1000) return `${Math.round(m)} m`
  return `${(m / 1000).toFixed(1)} km`
}

function pointLabel(p) {
  const parts = []
  if (p.address) parts.push(p.address)
  if (p.status === 'ACTIVE') parts.push(t('mapNearby.active'))
  else if (p.status) parts.push(p.status)
  if (p.capacity != null) parts.push(t('mapNearby.capacity', { value: p.capacity }))
  return parts.join(' · ')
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
  Toast(t('mapNearby.refreshed'))
}

function onNavigate(p) {
  openNavigation({ lat: p.lat, lng: p.lng, name: p.name, address: p.address })
}

onMounted(locateThenLoad)
</script>

<style scoped>
.map-page { padding: 56px 12px 24px; background: #f7f8fa; min-height: 100vh; }
.locate-tip {
  margin-top: 80px;
  text-align: center;
  color: #888;
}
.tip-text { margin: 12px 0; font-size: 14px; }
.origin-tip { font-size: 12px; color: #999; padding: 8px 4px; }
.point-icon { font-size: 20px; color: #4caf50; margin-right: 8px; align-self: center; }
.point-dist { color: #ff9800; font-weight: 600; font-size: 13px; }
</style>
