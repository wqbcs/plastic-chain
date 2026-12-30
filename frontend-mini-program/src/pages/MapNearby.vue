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
      <!-- 定位中：只是一行状态，不接管整页。
           定位最长要等 10s（浏览器权限、室内无信号），拿它挡首屏等于把「打开 ≤1s」作废，
           所以列表与地图先渲染，定位回来再补距离。 -->
      <view v-if="locating" class="locating">
        <van-loading size="16">{{ t('mapNearby.locating') }}</van-loading>
      </view>

      <!-- 定位缺失：说清原因 + 两个可行动作（重试定位 / 在地图上选点） -->
    <view v-if="!origin && !locating" class="geo-tip" role="status">
        <van-icon name="location-o" size="24" />
        <view class="geo-tip__text">
          <div class="geo-tip__title">{{ t('mapNearby.permission') }}</div>
          <div class="geo-tip__sub">{{ tipSub }}</div>
        </view>
        <view class="geo-tip__actions">
          <van-button
            type="primary"
            size="mini"
            color="var(--su-primary)"
            :loading="retrying"
            @click="relocate"
          >
            {{ t('mapNearby.get_location') }}
          </van-button>
          <van-button size="mini" plain :type="pickMode ? 'default' : 'primary'" @click="togglePick">
            {{ pickMode ? t('mapNearby.pick_cancel') : t('mapNearby.pick_action') }}
          </van-button>
        </view>
      </view>

      <!-- 手动选点：说清「这是你点的位置，不是系统定位」，并留一条换回定位的路 -->
      <view v-else-if="isManual" class="geo-tip geo-tip--manual" role="status">
        <van-icon name="aim" size="22" />
        <view class="geo-tip__text">
          <div class="geo-tip__title">{{ t('mapNearby.manual_origin') }}</div>
          <div class="geo-tip__sub">{{ t('mapNearby.manual_note') }}</div>
        </view>
        <van-button size="small" plain :loading="retrying" @click="relocate">
          {{ t('mapNearby.get_location') }}
        </van-button>
      </view>

      <!-- 真实地图 -->
      <view class="map-card">
        <!-- 浮层（工具/统计胶囊）锚在这层：它只包地图画布，不含下面的材质筛选条 -->
        <view class="map-canvas">
        <PointMap
          :points="visiblePoints"
          :origin="origin"
          :active-id="activeId"
          :pick-mode="pickMode"
          :pick-hint="t('mapNearby.pick_hint')"
          :show-service="opsMode"
          :service-legend="t('mapNearby.service_legend')"
          :popup-meta="popupMeta"
          height="220px"
          :label="t('mapNearby.map_label')"
          :degraded-text="t('mapNearby.map_degraded')"
          @select="selectPoint"
          @pick="onPick"
        />
        <!-- 地图工具：重新定位 + 服务圈开关。两个都是「看完地图才想做的事」，
             所以浮在地图上，而不是藏进下拉刷新。 -->
        <view class="map-tools">
          <button
            class="map-tool"
            type="button"
            :aria-label="t('mapNearby.relocate')"
            :aria-pressed="false"
            @click="relocate"
          >
            <van-icon name="aim" size="16" :class="{ 'is-busy': retrying }" />
          </button>
          <button
            class="map-tool map-tool--layers"
            :class="{ 'is-on': opsMode }"
            type="button"
            :aria-label="t('mapNearby.ops_toggle')"
            :aria-pressed="opsMode ? 'true' : 'false'"
            :title="t('mapNearby.ops_toggle')"
            @click="opsMode = !opsMode"
          >
            <van-icon name="cluster-o" size="18" />
          </button>
        </view>
        <view v-if="!needLogin" class="map-pills">
          <span v-if="nearestText !== '—'" class="map-pill dark" :title="nearestText">{{ t('mapNearby.nearest', { value: nearestText }) }}</span>
          <span class="map-pill light">{{ t('mapNearby.open', { value: openCount }) }}</span>
        </view>
        </view>

        <!-- 按材质筛选：只在真的有多种材质时才出现。
             一种料的时候显示这排 chip 纯属装饰，还占掉地图的一行高度。 -->
        <view v-if="!needLogin && materialOptions.length > 1" class="mat-bar" role="group" :aria-label="t('mapNearby.filter_label')">
          <button
            class="mat-chip"
            :class="{ 'is-on': !activeMaterial }"
            type="button"
            :aria-pressed="!activeMaterial"
            @click="activeMaterial = ''"
          >
            {{ t('mapNearby.filter_all') }}
          </button>
          <button
            v-for="code in materialOptions"
            :key="code"
            class="mat-chip"
            :class="{ 'is-on': activeMaterial === code }"
            type="button"
            :aria-pressed="activeMaterial === code"
            @click="toggleMaterial(code)"
          >
            {{ code }}
          </button>
        </view>
      </view>

      <!-- 覆盖洞察（运营视角，默认不显示）：用千舆实测的等时圈数据说清「哪里还没有覆盖」。
           这是选址/答辩口径，不参与「现在去哪投」的决策，所以收进 opsMode 后面。 -->
      <view v-if="opsMode" class="coverage">
        <view class="coverage__head">
          <van-icon name="chart-trending-o" size="16" />
          <span class="coverage__title">{{ t('mapNearby.coverage_title') }}</span>
        </view>
        <view class="coverage__scope">{{ t('mapNearby.ops_scope') }}</view>
        <view class="coverage__body">{{ t('mapNearby.coverage_body') }}</view>
        <view class="coverage__tip">{{ t('mapNearby.coverage_tip') }}</view>
        <view class="coverage__source">{{ t('mapNearby.coverage_source') }}</view>
      </view>

      <!-- 未登录：说清为什么看不到点位，并给一条能走通的路（而不是让重试按钮空转） -->
      <view v-if="needLogin" class="login-hint" role="status">
        <van-icon name="shield-o" size="22" />
        <view class="login-hint__text">
          <div class="login-hint__title">{{ t('mapNearby.login_title') }}</div>
          <div class="login-hint__sub">{{ t('mapNearby.login_sub') }}</div>
        </view>
        <van-button type="primary" size="small" color="var(--su-primary)" @click="goLogin">
          {{ t('mapNearby.login_action') }}
        </van-button>
      </view>

      <view class="section-head">
        <span class="section-title">{{ t('mapNearby.list_title') }}</span>
        <!-- 未登录时后端一条数据都没给：「共 0 处」会被读成「附近没有点位」，所以干脆不显示 -->
        <span v-if="!needLogin" class="section-count">{{ t('mapNearby.count', { value: visiblePoints.length }) }}</span>
      </view>

      <!-- 这页叫「附近」，就必须交代按什么排的：没有定位时绝不默认当前地图视野就是「你附近」。
           外部审美的判决原话是「列表头要交代真实排序依据，授权定位后按距离排序」。 -->
      <view v-if="!needLogin && visiblePoints.length" class="sort-hint">{{ sortHintText }}</view>

      <!-- 「能投料」和「能核销」是两件事。若可见点位全都没配核验员，
           逐卡贴标签会变成三张警告贴纸、读作噪音；改成列表上方一句通栏事实，
           把「这趟可能等不到当场核销」一次说清（外部审美 P0）。 -->
      <view v-if="!needLogin && allNoVerifier" class="verifier-banner" role="status">
        <van-icon name="info-o" size="16" />
        <span>{{ t('mapNearby.no_verifier_all', { n: visiblePoints.length }) }}</span>
      </view>

      <!-- 筛出来是空的：说清是「这个料没人收」，不是「附近没有点位」。
           这条分支只在「选中的材质在数据刷新后消失了」时出现——
           平时点 chip 不会空，因为 chip 本身就是从数据里长出来的。 -->
      <view v-if="!needLogin && !loading && activeMaterial && !visiblePoints.length" class="mat-empty" role="status">
        <van-icon name="info-o" size="18" />
        <div class="mat-empty__text">
          <div>{{ t('mapNearby.filter_empty', { material: activeMaterial }) }}</div>
          <button class="mat-empty__clear" type="button" @click="activeMaterial = ''">{{ t('mapNearby.filter_clear') }}</button>
        </div>
      </view>
      <van-pull-refresh :model-value="loading" @refresh="onRefresh">
        <SkeletonLoader :loading="loading" :row="6">
          <view class="pt-list">
            <view
              v-for="p in visiblePoints"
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
                  <span v-if="formatDistance(p.distance_m) !== '—'" class="pt-dist">{{ formatDistance(p.distance_m) }}</span>
                  <span v-if="walkLabel(p)" class="pt-walk">{{ walkLabel(p) }}</span>
                  <span class="pt-status" :class="`is-${availabilityOf(p)}`">{{ statusText(p) }}</span>
                  <span v-if="stockLabel(p)" class="pt-stock">{{ t('mapNearby.stock', { value: stockLabel(p) }) }}</span>
                  <span v-if="p.opening_hours" class="pt-hours">{{ t('mapNearby.hours', { value: p.opening_hours }) }}</span>
                  <!-- 「能投料」和「能核销」是两件事。点位可以收料，但如果没配核验员，
                       用户当场拿不到积分——这一行必须在出发前说清，而不是到了才发现。
                       全都没核验员时列表上方已有通栏，这里就不重复（三张贴纸＝噪音），
                       只保留真正的例外：有核验员的点不缺这行，没核验员的点才需要。 -->
                  <span v-if="p.verifier_ready === false && !allNoVerifier" class="pt-no-verifier">{{ t('mapNearby.no_verifier') }}</span>
                </div>
                <div v-if="materialsLabel(p) || clearanceText(p) || p.address" class="pt-sub">
                  <span v-if="materialsLabel(p)" class="pt-material">{{ t('mapNearby.accepts', { value: materialsLabel(p) }) }}</span>
                  <span v-if="clearanceText(p)" class="pt-clear" :class="{ 'is-stale': isStale(p) }">{{ clearanceText(p) }}</span>
                </div>
                <view v-if="canDropoff(p) || p.address" class="pt-acts">
                  <span
                      v-if="canDropoff(p)"
                      class="pt-go"
                      role="button"
                      tabindex="0"
                      :aria-label="t('mapNearby.go_dropoff')"
                      @click.stop="onDropoff(p)"
                      @keydown.enter.stop="onDropoff(p)"
                    >{{ t('mapNearby.go_dropoff') }}</span>
                    <span
                      v-if="p.address"
                      class="pt-copy"
                      role="button"
                      tabindex="0"
                      :aria-label="t('mapNearby.copy_address')"
                      @click.stop="copyAddress(p)"
                      @keydown.enter.stop="copyAddress(p)"
                    >{{ t('mapNearby.copy_address') }}</span>
                </view>
              </view>
              <view class="pt-nav" role="button" tabindex="0" :aria-label="t('mapNearby.navigate')" @click.stop="onNavigate(p)">
                <van-icon name="guide-o" size="18" color="#fff" />
              </view>
            </view>
          </view>

          <van-empty v-if="!loading && !points.length && !needLogin" :description="t('mapNearby.empty')" />
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>
  </view>
</template>

<script setup>
/**
 * 附近回收点（CO-1 / UX-2）。
 *
 * 数据链路：定位（wx → 浏览器 → 手动选点 → 无）→ GET /recovery-points/near → 真实地图 + 列表。
 * 四条硬规则：
 *   1. 没有定位就不带坐标请求，列表照常展示但不编造距离（后端 distance_m=null）。
 *   2. 地图与列表共用同一个 activeId，点地图 marker 滚到卡片，点卡片地图飞过去。
 *   3. 可交投状态用「颜色 + 图标形状 + 文案」三重表达，不只靠颜色（WCAG 1.4.1）。
 *   4. 定位失败必须给出**可行动的原因**：浏览器拒绝（去权限里改）、超时（开定位）、
 *      不支持（手动选点）。只回一句「定位失败」会让重试按钮看起来像没反应。
 */
import { ref, computed, onMounted, defineAsyncComponent } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { getNearby, openNavigation } from '@/api/map'
import { useI18nStore } from '@/locale/i18n'
import { locateWithReason, permissionState, LOCATION_REASON, LOCATION_SOURCE, PERMISSION_STATE } from '@/utils/geo'
import { acceptsMaterial, availabilityOf, amapMarkerUrl, clearanceOf, collectMaterials, formatDistance, materialsLabel, sortPoints, stockLabel } from '@/utils/mapMarker'
import { walkMinutes } from '@/utils/serviceArea'
import { copyText } from '@/utils/clipboard'
import { userFacingError } from '@/utils/apiFailure'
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
const retrying = ref(false)
const loading = ref(false)
const pickMode = ref(false)
const error = ref(null)
/**
 * 需要登录：点位接口在鉴权组内（backend/app.go 的 c 组），匿名访客必然 401。
 * 这不是「加载失败」——重试一万次还是 401，必须给一条能走通的路。
 */
const needLogin = ref(false)
const origin = ref(null)
const points = ref([])
const activeId = ref(null)
/** 请求序号：首屏会「无坐标 → 有坐标」连发两次，只认最后一次的结果。 */
let loadSeq = 0
/**
 * 运营视角开关（默认关）。
 *
 * 服务圈与覆盖洞察回答的是「这片区域还差几个点位」，属于选址/答辩口径，
 * 不帮用户决定「现在去哪投」——PRD 对 C 端地图的验收口径是「地图页打开 ≤1s、
 * 到选定回收点 ≤2 步」。所以它们不进首屏默认态，只在用户主动打开时出现，
 * 并且标签写明这是运营视角，避免被误读成投放信息。
 */
const opsMode = ref(false)
/** 最近一次定位失败原因（LOCATION_REASON）；决定提示条文案。 */
const failReason = ref('')
/** 失败时的浏览器授权状态：把「被阻止 / 没弹框 / 系统定位关闭」区分开。 */
const permState = ref('')

const isManual = computed(() => !!origin.value && origin.value.source === LOCATION_SOURCE.MANUAL)

/** 失败原因 → 用户能照做的一句话。 */
const tipSub = computed(() => {
  switch (failReason.value) {
    case LOCATION_REASON.DENIED:
      // code=1 是三种情况共用的：站点被阻止、根本没弹框、系统定位关闭。
      if (permState.value === PERMISSION_STATE.PROMPT) return t('mapNearby.geo_denied_noprompt')
      if (permState.value === PERMISSION_STATE.GRANTED) return t('mapNearby.geo_denied_os')
      return t('mapNearby.geo_denied')
    case LOCATION_REASON.TIMEOUT:
      return t('mapNearby.geo_timeout')
    case LOCATION_REASON.UNSUPPORTED:
      return t('mapNearby.geo_unsupported')
    case LOCATION_REASON.UNAVAILABLE:
    case LOCATION_REASON.INVALID:
      return t('mapNearby.geo_unavailable')
    default:
      return t('mapNearby.no_geo')
  }
})

/* ===== 按材质筛选 =====
   用户手上拿的东西决定了该去哪个点，而不是「离我最近的那个」。
   选项从当前列表里现收集（collectMaterials），不写死一份材质全集：
   数据里没有的料不出现，就不会出现「点了才发现没人收」。 */
const activeMaterial = ref('')
const materialOptions = computed(() => collectMaterials(points.value))
const visiblePoints = computed(() => points.value.filter((p) => acceptsMaterial(p, activeMaterial.value)))
// 数据刷新后选中的材质可能已经不存在（换了一片区域）：**不自动重置**。
// 悄悄把筛选清掉，用户会以为自己点的筛选没生效；宁可列表空着，
// 由空态明说「附近暂无回收 ABS 的点位」并给一个「查看全部点位」。
function toggleMaterial(code) {
  activeMaterial.value = activeMaterial.value === code ? '' : code
}

const nearestDist = computed(() => {
  const list = visiblePoints.value.map((p) => p.distance_m).filter((d) => d !== null && d !== undefined)
  if (!list.length) return '—'
  return formatDistance(Math.min(...list))
})

/**
 * 「最近」到底指哪个点：可交投里距离最短的那一个。
 * 不是列表第一行——列表按「可交投优先」排过序，关着的点可能排在第一行但不该被叫「最近」。
 * 筛选生效时只在筛出来的点里算：徽标说的必须与眼前列表一致。
 */
const nearestOpen = computed(() => {
  const usable = visiblePoints.value.filter(
    (p) => availabilityOf(p) === 'open' && p.distance_m !== null && p.distance_m !== undefined && Number.isFinite(Number(p.distance_m))
  )
  if (!usable.length) return null
  return usable.reduce((a, b) => (Number(b.distance_m) < Number(a.distance_m) ? b : a))
})

/** 地图上那颗深色徽标的文案：点名 + 距离。没有定位时退回全局最近距离，都没有给「—」。 */
const nearestText = computed(() => {
  if (nearestOpen.value) return `${nearestOpen.value.name} · ${formatDistance(nearestOpen.value.distance_m)}`
  return nearestDist.value
})

const openCount = computed(() => visiblePoints.value.filter((p) => availabilityOf(p) === 'open').length)

/**
 * 可见点位里是否「全都没配核验员」。
 * 全都没 → 列表上方说一次通栏事实，卡内不再逐张贴标签（三张贴纸＝噪音）。
 * 只有部分没有 → 那才是例外，逐卡说。
 * 尚未加载到数据时返回 false，避免闪一下空状态横幅。
 */
const allNoVerifier = computed(() => {
  const list = visiblePoints.value
  if (!list.length) return false
  return list.every((p) => p.verifier_ready === false)
})

/**
 * 列表头那句排序交代。
 * 有定位：营业中的在前，同状态按距离由近到远（与 utils/mapMarker.sortPoints 一致）。
 * 无定位：明说「营业中的在前；授权定位后按距离排序」，绝不把当前地图视野当「你附近」。
 */
const sortHintText = computed(() =>
  origin.value ? t('mapNearby.sort_by_distance') : t('mapNearby.sort_no_geo')
)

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

/**
 * 步行时长估算文案。口径见 utils/serviceArea：直线距离 × 千舆实测绕行系数 ÷ 常速。
 * 没有距离（未定位）就不显示——「步行约 1 分钟」这种假精确比不显示更糟。
 */
function walkLabel(p) {
  const min = walkMinutes(p && p.distance_m)
  return min ? t('mapNearby.walk_est', { min }) : ''
}

/**
 * 清运新鲜度文案（R14 FE-9）：未登记返回空串——不猜「N 天前」。
 * 超过阈值换成告警口径（「6 天未清运」），而不是把同一句话染个色。
 */
function clearanceText(p) {
  const info = clearanceOf(p)
  if (!info) return ''
  // 「0 天前清运」是机翻腔，中文里今天发生的事要直说今天。
  if (info.days === 0) return t('mapNearby.cleared_today')
  return info.stale
    ? t('mapNearby.cleared_stale', { value: info.days })
    : t('mapNearby.cleared_ago', { value: info.days })
}

function isStale(p) {
  const info = clearanceOf(p)
  return !!(info && info.stale)
}

/**
 * 复制地址（P2 弱网降级）：底图瓦片拉不下来、或者用户要把位置发给别人时，
 * 一段可选中的文字比一张糊掉的截图有用。失败必须提示，别让用户以为复制成功。
 */
async function copyAddress(p) {
  const ok = await copyText(p && p.address)
  if (ok) showToast(t('mapNearby.copy_address_done'))
  else showToast(t('mapNearby.copy_address_failed'))
}

/**
 * 地图气泡里的附加信息（名称由地图组件自己渲染，这里只给数字与状态）。
 * 空项直接丢掉：气泡里留一行空白会被读成「有信息但加载失败」。
 */
function popupMeta(p) {
  return [
    formatDistance(p && p.distance_m),
    walkLabel(p),
    statusText(p),
    p && p.opening_hours ? t('mapNearby.hours', { value: p.opening_hours }) : '',
    materialsLabel(p) ? t('mapNearby.accepts', { value: materialsLabel(p) }) : '',
    clearanceText(p),
  ].filter((line) => !!line)
}

/** 记下失败原因，并在被拒时补查一次浏览器授权状态（文案要靠它分流）。 */
async function noteFailure(reason) {
  failReason.value = reason
  permState.value = reason === LOCATION_REASON.DENIED ? await permissionState() : ''
}

function noteSuccess() {
  failReason.value = LOCATION_REASON.OK
  permState.value = ''
}

/** 首屏：定位与列表解耦并行——列表先出，定位回来再补距离。 */
async function locateThenLoad() {
  locating.value = true
  error.value = null
  // 先不带坐标请求一次：点位列表是首屏主内容，不能等定位。
  const first = load()
  const res = await locateWithReason()
  // 用户在等待期间已经手动选了点：尊重他的选择，不拿迟到的定位覆盖。
  if (origin.value && origin.value.source === LOCATION_SOURCE.MANUAL) {
    locating.value = false
    await first
    return
  }
  origin.value = res.point
  if (res.point) noteSuccess()
  else await noteFailure(res.reason)
  locating.value = false
  await first
  // 有坐标再刷一次，把 distance_m / 最近点补上（第一次请求的是无距离列表）。
  if (res.point) await load()
}

/** 主动重试：按钮转圈 + 结果用 toast 明说，绝不让点击看起来没反应。 */
async function relocate() {
  if (retrying.value) return
  retrying.value = true
  const res = await locateWithReason()
  retrying.value = false
  if (res.point) {
    origin.value = res.point
    noteSuccess()
    pickMode.value = false
    showToast(t('mapNearby.located'))
    await load()
    return
  }
  // 已有定位时不要因为这次失败把距离清空：保留上一次的位置更接近用户预期。
  await noteFailure(res.reason)
  showToast(tipSub.value)
}

function togglePick() {
  pickMode.value = !pickMode.value
}

/** 用户在地图上点了自己的位置：按这个点算距离，并标明它不是系统定位。 */
async function onPick({ lat, lng }) {
  pickMode.value = false
  origin.value = { lat, lng, source: LOCATION_SOURCE.MANUAL }
  failReason.value = LOCATION_REASON.OK
  showToast(t('mapNearby.pick_done'))
  await load()
}

/**
 * 拉点位。首屏会发起两次（无坐标一次、有坐标一次），所以用序号守卫：
 * 后发起的请求优先，先返回的旧结果直接丢弃，避免距离被上一次覆盖成 null。
 */
async function load() {
  const seq = ++loadSeq
  loading.value = true
  try {
    const data = await getNearby(origin.value ? origin.value.lat : null, origin.value ? origin.value.lng : null, 20)
    if (seq !== loadSeq) return false
    needLogin.value = false
    points.value = sortPoints(Array.isArray(data.points) ? data.points : [])
    // 定位成功且有点位时，默认选中最近的一个，地图与列表开局就对齐。
    if (!activeId.value && points.value.length) activeId.value = points.value[0].id
    return true
  } catch (e) {
    if (seq !== loadSeq) return false
    // 401 走「需要登录」，其它才是真的失败（网络、5xx、契约不匹配）。
    if (e && e.response && e.response.status === 401) {
      needLogin.value = true
      error.value = null
    } else {
      // 不直传 e.message：底层的英文原文会让用户以为是自己的定位有问题（见 utils/apiFailure.js）
      error.value = userFacingError(e, t, 'mapNearby.load_failed')
    }
    return false
  } finally {
    if (seq === loadSeq) {
      loading.value = false
      markPointsReady(points.value.length)
    }
  }
}

/**
 * 打一个「点位已渲染」的时间点。
 *
 * 为什么要埋这个点：这个页面在弱网下的体感延迟全部来自「页面能看见」到「点位出来」
 * 这一段，而 FCP/LCP 只测到第一帧（骨架屏），根本量不到真实等待。埋点后可以用
 * performance.getEntriesByName('sl:map-points-ready') 直接拿到与 navigationStart 的差值，
 * 弱网基线和回归都能拿它当数字。
 *
 * 只在浏览器且支持 User Timing 时打点；一次页面导航只记第一条（首屏那次），
 * 后续刷新/重试不覆盖首个数字——那才是用户真实感觉到的时间。
 */
function markPointsReady(count) {
  if (typeof performance === 'undefined' || typeof performance.mark !== 'function') return
  try {
    if (performance.getEntriesByName('sl:map-points-ready').length) return
    performance.mark('sl:map-points-ready', { detail: { points: count } })
  } catch (e) {
    /* 埋点失败绝不影响主流程 */
  }
}

/** 去登录：带上 redirect，登录后回到本页继续看点位。 */
function goLogin() {
  router.push({ path: '/login', query: { redirect: '/map-nearby' } })
}

async function onRefresh() {
  const res = await locateWithReason()
  let locateOk = false
  if (res.point) {
    // 手动选过的位置在用户主动下拉刷新时才被真实定位替换，避免一次失败就丢掉。
    origin.value = res.point
    noteSuccess()
    locateOk = true
  } else {
    await noteFailure(res.reason)
  }
  const ok = await load()
  // 成功提示只以数据加载结果为准：定位成功但点位请求失败时，不谎称「已刷新」；
  // 加载失败的错误面板已呈现，这里不再重复弹失败提示。
  if (ok && locateOk) showToast(t('mapNearby.refreshed'))
  else if (!locateOk) showToast(tipSub.value)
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

/**
 * 能否直接「去投放」：只有真的能收的点才给 CTA。
 * 停用或当日容量已满的点，点了也只会走到「暂无可接收点」——不如不给按钮。
 * 口径与 backend DispatchService.recommendAll 一致（ACTIVE + 库存未超日容量）。
 */
function canDropoff(p) {
  return !!p && p.status === 'ACTIVE' && Number(p.current_stock_kg) < Number(p.capacity_per_day_kg)
}

/**
 * 去投放（PRD 4.2 线框的 [去投放]）：带着这个点的坐标进 AI 回收流程。
 *
 * 下单契约不收 recovery_point_id，所以这里传的是坐标：AI 回收页拿它当 origin，
 * 派单（按最近点分配）自然落回用户已经走过去的那一个点，不需要改后端协议。
 */
function onDropoff(p) {
  router.push({
    path: '/ai',
    query: { point: String(p.id), lat: String(p.lat), lng: String(p.lng), name: p.name },
  })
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

/* 定位提示：诚实的说明必须保留（怎么改权限 + 还能手动选点），
   但它不该占掉第一眼的三分之一——地图和列表已经证明这页有东西可看。
   外部审美的判决原话是「压成一条细横幅，让地图和列表先出场」。
   做法：小一号内边距、mini 按钮、正文两行内收，整块高度压掉约一半。 */
.geo-tip {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 6px 0 10px;
  padding: 9px 12px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
  color: var(--su-primary);
}
.geo-tip--manual {
  color: var(--su-accent);
}
.geo-tip__text {
  flex: 1;
  min-width: 0;
}
.geo-tip__title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--su-text-1);
}
.geo-tip__sub {
  margin-top: 1px;
  font-size: 11px;
  color: var(--su-text-2);
  line-height: 1.35;
}
.geo-tip__actions {
  display: flex;
  flex-direction: column;
  gap: 5px;
  flex: none;
}
/* 两个 mini 按钮文案长度不同，等宽才不显得一长一短像两个层级 */
.geo-tip__actions :deep(.van-button) {
  width: 96px;
}

.login-hint {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 8px 0 14px;
  padding: 14px 16px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
  color: var(--su-warn);
}
.login-hint__text {
  flex: 1;
  min-width: 0;
}
.login-hint__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--su-text-1);
}
.login-hint__sub {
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
  /* 触控目标：28px 高的胶囊实测点不中，抬到 44（AC-8） */
  min-height: 44px;
  padding: 0 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
}
.map-pill.dark {
  background: var(--su-primary);
  color: #fff;
  /* 点名可能很长：一行截断，完整信息在 title 与列表里 */
  max-width: 78%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  display: block;
  /* 44 高的胶囊里文字必须垂直居中：padding 上下各 12、行高 20 */
  padding-top: 12px;
  padding-bottom: 12px;
  line-height: 20px;
}
.map-pill.light {
  background: rgba(255, 255, 255, 0.94);
  color: var(--su-text-2);
}

/* 两个工具横排：竖排占掉 96px，260px 高的地图上等于让出四成视野，
   还会把右上角的点位压在白框下面。横排只占一行 44。 */
.map-tools {
  position: absolute;
  right: 12px;
  top: 12px;
  z-index: 500;
  display: flex;
  flex-direction: row;
  gap: 8px;
}
/* 材质筛选条：贴在药丸行下面，与地图一起滚走 —— 它不是常驻导航，不占满屏。 */
.mat-bar {
  display: flex;
  gap: 6px;
  margin-top: 8px;
  overflow-x: auto;
  scrollbar-width: none;
  -webkit-overflow-scrolling: touch;
}
.mat-bar::-webkit-scrollbar {
  display: none;
}
.mat-chip {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0 14px;
  /* 触控目标：26px 高的 chip 实测点不中，抬到 44（AC-8）；
     宽度也要兜住 —— 短标签（「PP」）只有 39 宽，同样点不准 */
  min-height: 44px;
  min-width: 44px;
  border-radius: 22px;
  border: 1px solid rgba(255, 255, 255, 0.9);
  background: rgba(255, 255, 255, 0.9);
  color: var(--su-text-2);
  font-size: 12px;
  font-family: inherit;
  line-height: 24px;
  cursor: pointer;
  transition: background 0.16s ease, color 0.16s ease, border-color 0.16s ease;
}
.mat-chip.is-on {
  background: var(--su-primary);
  border-color: var(--su-primary);
  color: #fff;
  font-weight: 600;
}
.mat-empty {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 4px 0 12px;
  padding: 12px 14px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.92);
  color: var(--su-text-2);
  font-size: 13px;
  line-height: 1.5;
}
.mat-empty__text {
  flex: 1;
  min-width: 0;
}
.mat-empty__clear {
  margin-top: 6px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--su-primary);
  font-size: 13px;
  font-family: inherit;
  cursor: pointer;
  text-decoration: underline;
}
.map-tool {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  /* 触控目标：34×34 实测点不中，抬到 44×44（AC-8） */
  width: 44px;
  height: 44px;
  padding: 0;
  border: 0;
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.95);
  color: var(--su-primary);
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.14);
  cursor: pointer;
}
.map-canvas {
  /* 浮层锚点：只覆盖地图画布本身，不把下面的筛选条算进参照盒 */
  position: relative;
}
.map-tool.is-on {
  background: var(--su-primary);
  color: #fff;
}
.map-tool .is-busy {
  animation: map-tool-spin 1s linear infinite;
}
@keyframes map-tool-spin {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .map-tool .is-busy {
    animation: none;
  }
}

.coverage {
  margin-top: 14px;
  padding: 14px 16px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
  border-left: 3px solid var(--su-primary);
}
.coverage__head {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--su-primary);
}
.coverage__title {
  font-size: 14px;
  font-weight: 700;
  color: var(--su-text-1);
}
.coverage__body {
  margin-top: 8px;
  font-size: 13px;
  line-height: 1.55;
  color: var(--su-text-2);
}
.coverage__scope {
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.4;
  color: var(--su-text-3);
}
.coverage__tip {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--su-accent);
}
.coverage__source {
  margin-top: 8px;
  font-size: 11px;
  color: var(--su-text-3);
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

/* 排序交代：比标题小两档，读作注脚，不抢「回收点列表」这四个字 */
.sort-hint {
  margin: -6px 4px 10px;
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--su-text-3);
}

/* 全点位无核验员的通栏：一句事实，不逐卡贴警告；琥珀底是「注意」不是「错误」 */
.verifier-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0 0 10px;
  padding: 9px 12px;
  border-radius: 12px;
  background: rgba(196, 138, 32, 0.1);
  color: var(--su-text-1);
  font-size: 12px;
  line-height: 1.45;
}
.verifier-banner .van-icon {
  flex: none;
  margin-top: 1px;
  color: var(--su-accent);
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
  /* --su-accent 是装饰金，作 12px 正文只有 2:1；改用深琥珀 */
  color: var(--su-warn);
  font-size: 12px;
  font-weight: 600;
}
.pt-walk {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-radius: 999px;
  background: var(--su-primary-tint);
  color: var(--su-primary);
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
.pt-stock {
  font-size: 12px;
  color: var(--su-text-2);
  font-variant-numeric: tabular-nums;
}
/* 未配核验员是「能收料但不能当场结算」的告警级事实：用告警色，但不做成红色错误，
   因为它不影响用户把废塑料交出去这件事本身。 */
.pt-no-verifier {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-radius: 999px;
  background: rgba(224, 163, 60, 0.14);
  color: var(--su-accent);
  font-size: 12px;
}
/* 第二行事实：收什么材质 / 上次清运。单独成行，否则会把 [去投放] CTA 挤出可见区 */
.pt-sub {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin-top: 6px;
  font-size: 12px;
  line-height: 18px;
  color: var(--su-text-3);
}
.pt-material {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* 清运时间超过阈值才升为告警色；正常态保持次要信息灰，不制造虚假紧迫感 */
.pt-clear.is-stale {
  color: var(--su-warn);
  font-weight: 600;
}
/* 卡片底部操作区：行内 22/18px 的小动作实测点不中（AC-8），
   统一收到这里做成一行 44 高的真按钮 —— 主按钮实底、次按钮文字。 */
.pt-acts {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}
/* 复制地址：弱网/底图失败时唯一还能带走的信息，做成低噪文字按钮 */
.pt-copy {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 44px;
  padding: 0 12px;
  color: var(--su-primary);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
}
.pt-copy:focus-visible {
  outline: 2px solid var(--su-primary);
  outline-offset: 2px;
  border-radius: 4px;
}
.pt-nav {
  display: inline-flex;
  /* 38px 实测点不中，抬到 44（AC-8）；图标视觉不变 */
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: var(--su-primary);
  align-items: center;
  justify-content: center;
  flex: none;
}
/* [去投放] 主 CTA：只出现在真的能收的点上；44 高，是这张卡片唯一的重心 */
.pt-go {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 44px;
  padding: 0 16px;
  border-radius: 999px;
  background: var(--su-primary);
  color: #fff;
  font-size: 13px;
  font-weight: 600;
  line-height: 20px;
  cursor: pointer;
}
.pt-go:focus-visible {
  outline: 2px solid var(--su-primary);
  outline-offset: 2px;
}
/* Leaflet 默认版权链接是 51×14 的细字，手指点不中；只加内边距，不放大字号。
   注意必须用 :deep —— Leaflet 的 DOM 是运行时插入的，scoped 选择器打不到它
   （第一版写成裸选择器，实测仍未生效，白改一轮）。 */
:deep(.leaflet-control-attribution a) {
  display: inline-block;
  min-height: 44px;
  line-height: 44px;
  padding: 0 6px;
}
</style>
