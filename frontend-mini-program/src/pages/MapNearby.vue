<template>
  <van-nav-bar
    :title="t('mapNearby.title')"
    :left-text="t('common.back')"
    left-arrow
    :border="false"
    fixed
    @click-left="goBack"
  />

  <view class="map-page">
    <ErrorBoundary :error="error" @retry="locateThenLoad">
      <!-- 定位中：先给状态，不留白屏 -->
      <view v-if="locating" class="locating">
        <van-loading size="22" vertical>{{ t('mapNearby.locating') }}</van-loading>
      </view>

      <template v-else>
        <!-- 定位缺失：如实说明，可重试；列表仍然可用（无距离） -->
        <view v-if="!origin" class="geo-tip" role="status">
          <van-icon name="location-o" size="24" />
          <view class="geo-tip__text">
            <div class="geo-tip__title">{{ t('mapNearby.permission') }}</div>
            <div class="geo-tip__sub">{{ t('mapNearby.no_geo') }}</div>
          </view>
          <van-button type="primary" size="small" color="var(--su-primary)" @click="relocate">
            {{ t('mapNearby.get_location') }}
          </van-button>
        </view>

        <!-- 真实地图 -->
        <view class="map-card">
          <PointMap
            :points="points"
            :origin="origin"
            :active-id="activeId"
            height="260px"
            :label="t('mapNearby.map_label')"
            :degraded-text="t('mapNearby.map_degraded')"
            @select="selectPoint"
          />
          <view class="map-pills">
            <span class="map-pill dark">{{ t('mapNearby.nearest', { value: nearestDist }) }}</span>
            <span class="map-pill light">{{ t('mapNearby.open', { value: openCount }) }}</span>
          </view>
        </view>

        <view class="section-head">
          <span class="section-title">{{ t('mapNearby.list_title') }}</span>
          <span class="section-count">{{ t('mapNearby.count', { value: points.length }) }}</span>
        </view>

        <van-pull-refresh :model-value="loading" @refresh="onRefresh">
          <SkeletonLoader :loading="loading" :row="6">
            <view class="pt-list">
              <view
                v-for="p in points"
                :id="`pt-${p.id}`"
                :key="p.id"
                class="pt-card"
                :class="{ 'is-active': String(p.id) === String(activeId) }"
                role="button"
                tabindex="0"
                @click="selectPoint(p.id)"
                @keydown.enter="selectPoint(p.id)"
              >
                <view class="pt-icon" :class="`is-${availabilityOf(p)}`">
                  <van-icon :name="p.status === 'ACTIVE' ? 'location' : 'close'" size="20" />
                </view>
                <view class="pt-main">
                  <div class="pt-name">{{ p.name }}</div>
                  <div class="pt-addr">{{ p.address || '—' }}</div>
                  <div class="pt-tags">
                    <span class="pt-dist">{{ formatDistance(p.distance_m) }}</span>
                    <span class="pt-status" :class="`is-${availabilityOf(p)}`">{{ statusText(p) }}</span>
                    <span v-if="p.opening_hours" class="pt-hours">{{ t('mapNearby.hours', { value: p.opening_hours }) }}</span>
                  </div>
                </view>
                <view class="pt-nav" role="button" tabindex="0" :aria-label="t('mapNearby.navigate')" @click.stop="onNavigate(p)">
                  <van-icon name="guide-o" size="18" color="#fff" />
                </view>
              </view>
            </view>

            <van-empty v-if="!loading && !points.length" :description="t('mapNearby.empty')" />
          </SkeletonLoader>
        </van-pull-refresh>
      </template>
    </ErrorBoundary>
  </view>
</template>

<script setup>
/**
 * 附近回收点（CO-1 / UX-2）。
 *
 * 数据链路：定位（wx → 浏览器 → 无）→ GET /recovery-points/near → 真实地图 + 列表。
 * 三条硬规则：
 *   1. 没有定位就不带坐标请求，列表照常展示但不编造距离（后端 distance_m=null）。
 *   2. 地图与列表共用同一个 activeId，点地图 marker 滚到卡片，点卡片地图飞过去。
 *   3. 可交投状态用「颜色 + 图标形状 + 文案」三重表达，不只靠颜色（WCAG 1.4.1）。
 */
import { ref, computed, onMounted, defineAsyncComponent } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { getNearby, openNavigation } from '@/api/map'
import { useI18nStore } from '@/locale/i18n'
import { locate } from '@/utils/geo'
import { availabilityOf, amapMarkerUrl, formatDistance, sortPoints } from '@/utils/mapMarker'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import SkeletonLoader from '@/components/SkeletonLoader.vue'

// 地图组件按需加载：Leaflet + 瓦片 CSS 只在进入本页时才下载，
// 不进主包（分包体积红线 OP-1）。
const PointMap = defineAsyncComponent({
  loader: () => import('@/components/PointMap.vue'),
  delay: 120,
  timeout: 12000,
})

const router = useRouter()
const { t } = useI18nStore()

const locating = ref(true)
const loading = ref(false)
const error = ref(null)
const origin = ref(null)
const points = ref([])
const activeId = ref(null)

const nearestDist = computed(() => {
  const list = points.value.map((p) => p.distance_m).filter((d) => d !== null && d !== undefined)
  if (!list.length) return '—'
  return formatDistance(Math.min(...list))
})

const openCount = computed(() => points.value.filter((p) => availabilityOf(p) === 'open').length)

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

function statusText(p) {
  const a = availabilityOf(p)
  if (a === 'open') return t('mapNearby.active')
  if (a === 'full') return t('mapNearby.full')
  return t('mapNearby.closed')
}

async function locateThenLoad() {
  locating.value = true
  error.value = null
  origin.value = await locate()
  locating.value = false
  if (!origin.value) error.value = null // 无定位不是错误，是降级态
  await load()
}

function relocate() {
  locateThenLoad()
}

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    const data = await getNearby(origin.value ? origin.value.lat : null, origin.value ? origin.value.lng : null, 20)
    points.value = sortPoints(Array.isArray(data.points) ? data.points : [])
    // 定位成功且有点位时，默认选中最近的一个，地图与列表开局就对齐。
    if (!activeId.value && points.value.length) activeId.value = points.value[0].id
  } catch (e) {
    error.value = (e && e.message) || t('mapNearby.load_failed')
  } finally {
    loading.value = false
  }
}

async function onRefresh() {
  origin.value = (await locate()) || origin.value
  await load()
  showToast(t('mapNearby.refreshed'))
}

function selectPoint(id) {
  activeId.value = id
  if (typeof document !== 'undefined') {
    const el = document.getElementById(`pt-${id}`)
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  }
}

function onNavigate(p) {
  openNavigation({ lat: p.lat, lng: p.lng, name: p.name, address: p.address }, amapMarkerUrl(p))
}

onMounted(locateThenLoad)
</script>

<style scoped>
.map-page {
  min-height: 100vh;
  padding: 56px 16px 24px;
  background: var(--su-ground);
}

.locating {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 96px 0;
  color: var(--su-text-2);
}

.geo-tip {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 8px 0 14px;
  padding: 14px 16px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
  color: var(--su-primary);
}
.geo-tip__text {
  flex: 1;
  min-width: 0;
}
.geo-tip__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--su-text-1);
}
.geo-tip__sub {
  margin-top: 2px;
  font-size: 12px;
  color: var(--su-text-2);
  line-height: 1.4;
}

.map-card {
  position: relative;
  border-radius: var(--su-radius-card);
  overflow: hidden;
  box-shadow: var(--su-shadow);
  background: var(--su-surface);
}
.map-pills {
  position: absolute;
  left: 12px;
  bottom: 12px;
  z-index: 500;
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: flex-start;
  pointer-events: none;
}
.map-pill {
  display: inline-flex;
  align-items: center;
  height: 28px;
  padding: 0 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
}
.map-pill.dark {
  background: var(--su-primary);
  color: #fff;
}
.map-pill.light {
  background: rgba(255, 255, 255, 0.94);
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
  border: 1px solid transparent;
  transition: border-color 0.18s ease;
}
.pt-card.is-active {
  border-color: var(--su-primary);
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
.pt-icon.is-full {
  background: rgba(224, 163, 60, 0.16);
  color: var(--su-accent);
}
.pt-icon.is-closed {
  background: var(--su-line);
  color: var(--su-text-3);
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
  flex-wrap: wrap;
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
.pt-status.is-full {
  background: rgba(224, 163, 60, 0.14);
  color: var(--su-accent);
}
.pt-status.is-closed {
  background: var(--su-line);
  color: var(--su-text-3);
}
.pt-hours {
  font-size: 12px;
  color: var(--su-text-2);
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
