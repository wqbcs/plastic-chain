<template>
  <div class="point-map" :style="{ height }">
    <div
      ref="host"
      class="point-map__canvas"
      :class="{ 'is-pick': pickMode }"
      role="application"
      :aria-label="label"
      tabindex="0"
    ></div>

    <!-- 手动选点：定位被拒/不可用时，让用户自己指位置，比反复点「获取定位」有用 -->
    <div v-if="pickMode" class="point-map__pick" role="status">
      <van-icon name="aim" size="14" />
      <span>{{ pickHint }}</span>
    </div>

    <div
      v-if="showService && serviceRings.length"
      class="point-map__legend"
      :class="{ 'is-picked': pickMode }"
      role="note"
    >
      <span class="point-map__legend-swatch" aria-hidden="true"></span>
      <span>{{ serviceLegend }}</span>
    </div>

    <div v-if="degraded" class="point-map__notice" role="status">
      <van-icon name="warning-o" size="14" />
      <span>{{ degradedText }}</span>
    </div>

    <div v-if="!ready" class="point-map__mask" aria-hidden="true">
      <van-loading size="20" />
    </div>
  </div>
</template>

<script setup>
/**
 * PointMap —— 回收点真实地图（Leaflet + 高德 GCJ-02 瓦片）。
 *
 * 为什么是 Leaflet：底图只需要「瓦片 + 标记 + 视野自适应」，Leaflet（BSD-2，
 * 42KB gz）是这件事的公认最优解；自研瓦片引擎是在重复造一个已经被造了 15 年
 * 的轮子。选高德瓦片而不是 OSM，是因为点位坐标本身是 GCJ-02（微信 getLocation
 * 与高德地理编码都返回 GCJ-02），配 OSM 会整体偏 300–700 米。
 *
 * 组件只负责画：不请求接口、不做定位、不排序，全部由页面传入，避免地图组件
 * 变成第二个数据源。
 */
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { availabilityOf, boundsOf, markerModifier } from '@/utils/mapMarker'
import { serviceRingsOf, ringBounds } from '@/utils/serviceArea'
import { DEFAULT_VIEW, TILE_CONFIG } from '@/config/mapTiles'

const props = defineProps({
  points: { type: Array, default: () => [] },
  origin: { type: Object, default: null },
  activeId: { type: [Number, String], default: null },
  height: { type: String, default: '240px' },
  label: { type: String, default: '回收点分布地图' },
  degradedText: { type: String, default: '底图加载失败，点位按真实坐标排布' },
  /** 手动选点模式：点地图即回传经纬度（定位被拒/不可用时的兜底入口）。 */
  pickMode: { type: Boolean, default: false },
  pickHint: { type: String, default: '点一下你所在的位置' },
  /**
   * 服务圈图层。圈半径来自点位自身的 service_radius_m（千舆实测等时圈的等面积半径），
   * 没测算过的点位不画圈——宁可少一层，也不拿默认值凑一个假圆。
   */
  showService: { type: Boolean, default: false },
  serviceLegend: { type: String, default: '15 分钟步行服务圈（等面积近似）' },
  /**
   * 点位气泡里除了名字之外的文字行（距离 / 状态 / 营业时间），由页面注入。
   * 做成函数而不是在组件里写文案，是为了让 i18n 与状态口径只存在于页面一处。
   */
  popupMeta: { type: Function, default: null },
})

const emit = defineEmits(['select', 'pick'])

/**
 * 底图源。默认高德栅格瓦片：点位坐标是 GCJ-02（微信 getLocation、高德地理编码都是），
 * 换 OSM 会整体偏 300–700 米，所以坐标系必须和底图一致。
 *
 * ⚠️ 公开的 webrd0x.is.autonavi.com 只适合开发与演示。**对外发布前必须换成已授权来源**：
 * 见 config/mapTiles.js，买好 Key 后只改 VITE_MAP_TILE_URL / VITE_MAP_ATTRIBUTION 即可。
 */
const { url: TILE_URL, attribution: TILE_ATTRIBUTION, subdomains: TILE_SUBDOMAINS } = TILE_CONFIG

const host = ref(null)
const ready = ref(false)
const degraded = ref(false)
const serviceRings = computed(() => (props.showService ? serviceRingsOf(props.points) : []))

let map = null
let markers = new Map() // id -> L.Marker
let originLayer = null
let serviceLayer = null
let resizeObserver = null
let tileErrors = 0

function iconFor(point) {
  const mod = markerModifier(point)
  const badge = availabilityOf(point) === 'closed' ? '<i class="su-marker__bar"></i>' : ''
  return L.divIcon({
    className: `su-marker ${mod}`,
    html: `<span class="su-marker__dot">${badge}</span>`,
    // 触控热区 44×44（WCAG 2.5.5），圆点视觉仍是 28：热区只放大点击范围，
    // 锚点仍取中心，所以图钉落点与之前完全一致。
    iconSize: [44, 44],
    iconAnchor: [22, 22],
    popupAnchor: [0, -12],
  })
}

function clearMarkers() {
  markers.forEach((m) => m.remove())
  markers = new Map()
}

/**
 * 点位气泡。用 DOM 逐节点拼，不用 innerHTML：点位名字来自数据库（管理端可编辑），
 * 拼字符串等于把 XSS 口子开在地图上。
 */
function popupFor(point) {
  const box = document.createElement('div')
  box.className = 'su-popup'

  const name = document.createElement('div')
  name.className = 'su-popup__name'
  name.textContent = point && point.name ? String(point.name) : ''
  box.appendChild(name)

  let lines = []
  if (typeof props.popupMeta === 'function') {
    try {
      lines = props.popupMeta(point) || []
    } catch (e) {
      lines = []
    }
  }
  const meta = document.createElement('div')
  meta.className = 'su-popup__meta'
  lines
    .filter((s) => s !== null && s !== undefined && String(s).trim() !== '')
    .forEach((s) => {
      const chip = document.createElement('span')
      chip.textContent = String(s)
      meta.appendChild(chip)
    })
  if (meta.childNodes.length) box.appendChild(meta)
  return box
}

function openPopup(point, marker) {
  if (!map || !marker) return
  marker.bindPopup(popupFor(point), {
    closeButton: false,
    offset: [0, -10],
    autoPanPadding: [24, 24],
    className: 'su-popup-wrap',
  })
  marker.openPopup()
}

function closePopups() {
  if (!map) return
  markers.forEach((m) => {
    if (m.isPopupOpen && m.isPopupOpen()) m.closePopup()
  })
}

function renderPoints() {
  if (!map) return
  clearMarkers()
  ;(props.points || []).forEach((p) => {
    const lat = Number(p && p.lat)
    const lng = Number(p && p.lng)
    if (!Number.isFinite(lat) || !Number.isFinite(lng) || (lat === 0 && lng === 0)) return
    const marker = L.marker([lat, lng], {
      icon: iconFor(p),
      keyboard: true,
      title: p.name || '',
      alt: p.name || '',
    })
    marker.on('click', () => {
      emit('select', p.id)
      // 点 marker 必须有东西出现：只把列表卡片描边高亮，用户会以为地图没反应。
      openPopup(p, marker)
    })
    marker.addTo(map)
    markers.set(p.id, marker)
  })
  syncActive()
}

function renderService() {
  if (!map) return
  if (serviceLayer) {
    serviceLayer.remove()
    serviceLayer = null
  }
  const rings = serviceRings.value
  if (!rings.length) return
  serviceLayer = L.layerGroup()
  rings.forEach((r) => {
    L.circle([r.lat, r.lng], {
      radius: r.radius,
      color: '#14532d',
      weight: 1.6,
      opacity: 0.8,
      dashArray: '6 6',
      fillColor: '#1f4d33',
      // 0.08 的填充在高德绿地上几乎看不出边界（实测截图只有虚线勉强可见），
      // 抬到 0.12 仍然不挡瓦片路名，但能一眼分辨「哪些点在圈里」。
      fillOpacity: 0.12,
      // 圈只表达范围，不可点：点圈抢走 marker 的点击会让「点了没反应」再次出现。
      interactive: false,
    }).addTo(serviceLayer)
  })
  serviceLayer.addTo(map)
}

function renderOrigin() {
  if (!map) return
  if (originLayer) {
    originLayer.remove()
    originLayer = null
  }
  const o = props.origin
  if (!o) return
  const lat = Number(o.lat)
  const lng = Number(o.lng)
  if (!Number.isFinite(lat) || !Number.isFinite(lng) || (lat === 0 && lng === 0)) return
  const manual = o.source === 'manual'
  originLayer = L.marker([lat, lng], {
    icon: L.divIcon({
      // 手动选点必须和 GPS 定位长得不一样：一个是「系统知道你在哪」，
      // 另一个是「你自己指的」，混用会让用户以为定位成功了。
      className: `su-origin${manual ? ' su-origin--manual' : ''}`,
      html: manual
        ? '<span class="su-origin__ring"></span><span class="su-origin__dot"></span>'
        : '<span class="su-origin__pulse"></span><span class="su-origin__dot"></span>',
      iconSize: [24, 24],
      iconAnchor: [12, 12],
    }),
    interactive: false,
    zIndexOffset: 500,
  }).addTo(map)
}

function syncActive() {
  markers.forEach((marker, id) => {
    const el = marker.getElement()
    if (!el) return
    el.classList.toggle('is-active', String(id) === String(props.activeId))
  })
}

function fit() {
  if (!map) return
  let box = boundsOf(props.points, props.origin)
  // 打开服务圈时视野要包住圈，否则圈被裁在屏幕外，用户会以为没生效。
  // 注意 boundsOf 返回的是 [[s,w],[n,e]] 数组，不是 L.LatLngBounds，
  // 所以这里自己合并，不用 bounds.extend()。
  serviceRings.value.forEach((r) => {
    const rb = ringBounds(r)
    if (!rb) return
    box = box
      ? [
          [Math.min(box[0][0], rb[0][0]), Math.min(box[0][1], rb[0][1])],
          [Math.max(box[1][0], rb[1][0]), Math.max(box[1][1], rb[1][1])],
        ]
      : rb
  })
  if (!box) {
    // 完全没有可画点时，停在默认城市中心，别让用户看到一片灰。
    map.setView(DEFAULT_VIEW.center, DEFAULT_VIEW.zoom)
    return
  }
  // 上一次缩放动画还没结束就再 setView，Leaflet 会在过渡回调里拿到已销毁的 pane
  // 并抛错，因此每次改动视野前先 stop()（幂等）。
  map.stop()
  // 右下角有缩放控件与高德署名、右侧还有浮层工具按钮：对称 28 的内边距会让
  // 最右下那个点位被白框压住，所以右下多留一些。
  map.fitBounds(box, { paddingTopLeft: [30, 34], paddingBottomRight: [46, 42], maxZoom: 16 })
}

function focusActive() {
  if (!map || props.activeId === null || props.activeId === undefined) return
  const marker = markers.get(props.activeId)
  if (!marker) return
  const ll = marker.getLatLng()
  if (map.getZoom() < 15) map.setView(ll, 16)
  else map.panTo(ll)
  // 这里刻意不自动弹气泡：260px 高的地图上，进页面就盖住半张图会挡住「附近有几个点」
  // 这个更重要的信息，而卡片本身已经把这条点位的信息说全了。气泡只在用户点 marker 时出现。
}

onMounted(async () => {
  await nextTick()
  if (!host.value) return
  map = L.map(host.value, {
    zoomControl: false,
    attributionControl: true,
    preferCanvas: true,
    // 高德瓦片的最小/最大级别
    minZoom: 3,
    maxZoom: 18,
  })
  L.control.zoom({ position: 'bottomright' }).addTo(map)

  const tiles = L.tileLayer(TILE_URL, {
    subdomains: TILE_SUBDOMAINS,
    minZoom: 3,
    maxZoom: 18,
    attribution: TILE_ATTRIBUTION,
  })
  tiles.on('tileerror', () => {
    tileErrors += 1
    // 零星失败（弱网）不打扰用户；连续失败说明底图不可用，如实提示。
    if (tileErrors >= 6) degraded.value = true
  })
  tiles.on('tileload', () => {
    tileErrors = 0
  })
  tiles.addTo(map)

  map.setView(DEFAULT_VIEW.center, DEFAULT_VIEW.zoom + 1)
  map.on('click', (e) => {
    if (!props.pickMode) return
    const lat = Number(e && e.latlng && e.latlng.lat)
    const lng = Number(e && e.latlng && e.latlng.lng)
    if (!Number.isFinite(lat) || !Number.isFinite(lng)) return
    emit('pick', { lat, lng })
  })
  renderOrigin()
  renderPoints()
  renderService()
  fit()
  ready.value = true

  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      if (map) map.invalidateSize()
    })
    resizeObserver.observe(host.value)
  }
})

watch(
  () => props.points,
  () => {
    renderPoints()
    renderService()
    fit()
  }
)

watch(
  () => props.showService,
  () => {
    renderService()
    fit()
  }
)

watch(
  () => props.origin,
  () => {
    renderOrigin()
    fit()
  }
)

watch(
  () => props.activeId,
  () => {
    syncActive()
    focusActive()
  }
)

watch(
  () => props.pickMode,
  (on) => {
    // 进选点模式前先关气泡：气泡盖在图上会吃掉那一下点击。
    if (on) closePopups()
  }
)

onBeforeUnmount(() => {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  clearMarkers()
  if (serviceLayer) {
    serviceLayer.remove()
    serviceLayer = null
  }
  if (originLayer) {
    originLayer.remove()
    originLayer = null
  }
  if (map) {
    // 先停动画再销毁：动画回调晚到一步会去访问已经被移除的 pane。
    try {
      map.stop()
    } catch (e) {
      /* 已经处于销毁流程中，停不了就算了 */
    }
    map.remove()
    map = null
  }
})
</script>

<style scoped>
.point-map {
  position: relative;
  width: 100%;
  border-radius: var(--su-radius-card);
  overflow: hidden;
  background: #eef0ea;
}
.point-map__canvas {
  width: 100%;
  height: 100%;
  /* Leaflet 需要明确的容器尺寸；这里跟随外层 height 撑满。 */
  min-height: 160px;
}
.point-map__canvas.is-pick {
  cursor: crosshair;
}
.point-map__pick {
  position: absolute;
  left: 12px;
  /* 右侧留给页面浮层工具（横排两枚 44 按钮）：提示条铺满整行会把按钮盖住，
     选点过程中还想重新定位就点不到了。 */
  right: 118px;
  top: 12px;
  z-index: 500;
  display: flex;
  align-items: center;
  gap: 6px;
  pointer-events: none;
  padding: 8px 12px;
  border-radius: 12px;
  background: rgba(31, 77, 51, 0.92);
  color: #fff;
  font-size: 12px;
  line-height: 1.4;
}
.point-map__mask {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--su-ground);
}
.point-map__notice {
  position: absolute;
  left: 12px;
  right: 12px;
  top: 12px;
  z-index: 500;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  border-radius: 12px;
  background: rgba(31, 77, 51, 0.92);
  color: #fff;
  font-size: 12px;
  line-height: 1.4;
}
/* 图例放左上：右下角整块被 Leaflet 缩放控件（z-index 1000）占着，放右侧会被
   缩放按钮压住文字（实测「等面积近似」被截）。左上角在 260px 高的地图里是空的，
   只有手动选点提示会占顶部，那种情况图例下移一行让位。 */
.point-map__legend {
  position: absolute;
  left: 12px;
  top: 12px;
  z-index: 500;
  display: flex;
  align-items: flex-start;
  gap: 6px;
  max-width: 210px;
  padding: 6px 10px;
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.94);
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.12);
  color: var(--su-text-2);
  font-size: 11px;
  line-height: 1.35;
  pointer-events: none;
}
.point-map__legend.is-picked {
  top: 62px;
}
.point-map__legend-swatch {
  flex: none;
  width: 14px;
  height: 14px;
  margin-top: 1px;
  border-radius: 50%;
  border: 1.5px dashed var(--su-primary-strong, #14532d);
  background: rgba(31, 77, 51, 0.16);
}
</style>

<style>
/* Leaflet 的 DOM 由插件自己创建，作用域样式打不到，故此处使用全局样式。
   类名统一加 su- 前缀，避免与页面其他样式碰撞。 */
.su-marker {
  background: transparent;
  border: 0;
}
.su-marker__dot {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 50% 50% 50% 4px;
  transform: rotate(-45deg);
  border: 2px solid #fff;
  box-shadow: 0 4px 10px rgba(0, 0, 0, 0.24);
  background: #1f4d33;
}
.su-marker__dot > i {
  width: 12px;
  height: 2px;
  border-radius: 2px;
  background: #fff;
  transform: rotate(45deg);
}
.su-marker.is-full .su-marker__dot {
  background: #e0a33c;
}
.su-marker.is-closed .su-marker__dot {
  background: #9aa39c;
}
.su-marker.is-active .su-marker__dot {
  outline: 3px solid rgba(224, 163, 60, 0.55);
  outline-offset: 2px;
  z-index: 700;
}
/* 点位气泡：Leaflet 自己生成 DOM，作用域样式打不到，用全局 su- 前缀。 */
.su-popup-wrap .leaflet-popup-content-wrapper {
  border-radius: 12px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.18);
}
.su-popup-wrap .leaflet-popup-content {
  margin: 10px 12px;
  font-family: inherit;
}
.su-popup {
  min-width: 132px;
}
.su-popup__name {
  font-size: 13px;
  font-weight: 700;
  color: #1f2d24;
  line-height: 1.35;
}
.su-popup__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}
.su-popup__meta > span {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 8px;
  border-radius: 999px;
  background: #eef3ee;
  color: #3f5747;
  font-size: 11px;
  white-space: nowrap;
}
.su-origin {
  background: transparent;
  border: 0;
}
.su-origin__pulse,
.su-origin__dot,
.su-origin__ring {
  position: absolute;
  left: 50%;
  top: 50%;
  border-radius: 50%;
  transform: translate(-50%, -50%);
}
.su-origin__pulse {
  width: 24px;
  height: 24px;
  background: rgba(46, 106, 214, 0.28);
  animation: su-origin-pulse 2s ease-out infinite;
}
.su-origin__dot {
  width: 10px;
  height: 10px;
  background: #2e6ad6;
  border: 2px solid #fff;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.3);
}
/* 手动选点：琥珀色虚线圈 + 实心点，形状与 GPS 蓝点区分（不只靠颜色）。 */
.su-origin__ring {
  width: 22px;
  height: 22px;
  border: 2px dashed #e0a33c;
  background: rgba(224, 163, 60, 0.16);
}
.su-origin--manual .su-origin__dot {
  width: 8px;
  height: 8px;
  background: #e0a33c;
}
@keyframes su-origin-pulse {
  0% {
    transform: translate(-50%, -50%) scale(0.6);
    opacity: 0.9;
  }
  100% {
    transform: translate(-50%, -50%) scale(2.2);
    opacity: 0;
  }
}
/* 尊重系统「减少动态效果」设置（UX-7 动效强度联动）。 */
@media (prefers-reduced-motion: reduce) {
  .su-origin__pulse {
    animation: none;
    opacity: 0.5;
  }
}
</style>
