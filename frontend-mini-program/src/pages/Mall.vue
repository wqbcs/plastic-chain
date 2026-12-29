<template>
  <div class="page-container">
    <van-nav-bar :title="t('mall.title')" :border="false" fixed />

    <!-- Balance Card -->
    <div class="balance-card">
      <div class="balance-left">
        <span style="color: rgba(255,255,255,0.82);">{{ t('mall.balance') }}</span>
        <div class="balance-amount">{{ userPointsBalance }} <span>{{ t('mall.points_unit') }}</span></div>
        <span style="font-size: 12px; color: rgba(255,255,255,0.72);">{{ t('mall.available') }}</span>
      </div>
    </div>

    <!-- 我的兑换订单入口：复用既有 GET /exchange-orders -->
    <van-cell-group inset class="orders-entry">
      <van-cell :title="t('mall.orders.entry')" is-link @click="router.push('/exchange-orders')" />
    </van-cell-group>

    <!-- Category Tabs -->
    <!-- 显式 prop + update 事件：与 Vant 4 的 v-model:active 等价，且不依赖自定义元素上的 v-model 语法 -->
    <!-- 分类必须与后端枚举一致（model.ExchangeItem.Category = OFFICE/HOME/ART/LIMITED）。
         早前这里写过一个 ECO，后端根本没有这个值，那个 tab 点了永远是空的 ——
         前端自造分类不是「多一个入口」，是造一个永远查不到东西的抽屉。 -->
    <van-tabs :active="activeCategory" :ellipsis="false" class="category-tabs" @update:active="activeCategory = $event">
      <van-tab :title="t('mall.all')" name="all"></van-tab>
      <van-tab :title="t('mall.office')" name="OFFICE"></van-tab>
      <van-tab :title="t('mall.home')" name="HOME"></van-tab>
      <van-tab :title="t('mall.art')" name="ART"></van-tab>
      <van-tab :title="t('mall.limited')" name="LIMITED"></van-tab>
    </van-tabs>

    <!-- Product Grid -->
    <ErrorBoundary :error="productError" @retry="retryProducts">
      <SkeletonLoader :loading="loadingProducts" :row="6">
        <!-- Vant 4 的列数 prop 是 column-num（不是 column-count！）。
             写错名字时属性落到原生 attribute 上被忽略，Vant 用默认 4 列 ——
             这就是 390 宽手机上一直排 4 列、名称竖折/按钮换行的真正原因。 -->
        <van-grid :column-num="gridColumns" :gutter="10" class="product-grid">
          <van-grid-item v-for="product in filteredProducts" :key="product.id" class="product-cell">
            <!-- 商品图可能为空（早期上架或合作点位没拍图）。留一个物料标签占位，
                 比一张灰白空格更像"这件东西是回收料做的"，也不会让网格塌陷。 -->
            <view class="product-image-wrap">
              <van-image v-if="product.image_url" :src="product.image_url" fit="cover" class="product-image" />
              <view v-else class="product-image product-image-fallback">
                <text class="fallback-material">{{ primaryMaterial(product) }}</text>
              </view>
              <!-- 「是不是造数」由后端 data_source 承载（00010），这里只负责说人话：
                   名字里写「[演示]」等于把内部标记印在商品上，用户一眼就判定商城是假的。
                   角标固定在图上角，位置不随商品名长短漂移。 -->
              <van-tag v-if="isSampleItem(product)" class="sample-tag">{{ t('mall.sample_badge') }}</van-tag>
            </view>
            <view class="product-info">
              <view class="product-name">{{ product.name }}</view>
              <view class="product-meta">
                <span class="points-required">{{ product.required_points }} {{ t('mall.points_unit') }}</span>
                <!-- 「库存充足」是电商运营话术，示例商品谈库存本来就略假（外部审美 P2）：
                     只在库存紧张/售罄时才占位说一句，充足时留白，卡片更安静。 -->
                <span v-if="stockStatusText(product.stock_status)" :class="['stock-status', product.stock_status]">{{ stockStatusText(product.stock_status) }}</span>
              </view>
              <!-- 积分不够时不再是一个只报差距的描边死按钮，而是一个可点的行动按钮：
                   外部审美的判决原话是「『差 N 分』是死路，不是状态——只报差距、不指路」。
                   现在它把差额翻译成学生熟悉的动作单位（再投几趟），点下去直接回投递流程，
                   把商城里「你不够」的终点变成主链路的起点。趟数按后端预览分现算，
                   拿不到分值就退回不带趟数的说法，不编假精度。
                   文案拆两行：单行长句在 2 列卡片里会把 min-content 撑破 50% 栅格，
                   整行换到下一列去（这个坑真实发生过，见 .redeem-btn--short 的注释）。 -->
              <van-button
                v-if="loggedIn && shortfallOf(product) > 0"
                round
                size="small"
                block
                class="redeem-btn redeem-btn--short"
                @click="goDeliverToEarn(product)"
              >
                <view class="short-line1">{{ t('mall.need_more', { points: shortfallOf(product) }) }}</view>
                <view class="short-line2">
                  {{ tripsOf(product) > 0 ? t('mall.need_more_trips', { trips: tripsOf(product) }) : t('mall.need_more_go') }}
                  <text class="redeem-arrow">›</text>
                </view>
              </van-button>
              <van-button v-else round size="small" block color="var(--su-primary)" class="redeem-btn" @click="showProductDetail(product)">
                {{ t('mall.redeem_now') }}
              </van-button>
            </view>
          </van-grid-item>
        </van-grid>
        <!-- 示例商品的说人话说明：角标只说「这不完全是真货」，具体边界写在这里一次。 -->
        <view v-if="!loadingProducts && hasSampleProducts" class="sample-note">
          <van-icon name="info-o" class="sample-note__icon" />
          <text class="sample-note__text">{{ t('mall.sample_hint') }}</text>
        </view>
        <!-- 空态要分清两种：真的没上架，还是这个分类里的都兑完了。
             「限量限定」那一栏必然空（售罄不进 C 端列表），只写「暂无商品」
             会让人以为限量款根本不存在 —— 那正好把产品规则说反。 -->
        <van-empty
          v-if="!loadingProducts && filteredProducts.length === 0"
          :description="activeCategory === 'all' ? t('mall.no_products') : t('mall.no_products_in_category')"
        />
      </SkeletonLoader>
    </ErrorBoundary>

    <!-- 商品详情抽屉：Vant 4 用 van-popup 的 position 实现抽屉（van-drawer 是 Vant 2 的，
         装在这个工程里不会被渲染，用户点「立即兑换」等于什么也没发生）。 -->
    <van-popup
      :show="showDetailDrawer"
      position="right"
      :style="{ width: '80%', height: '100%' }"
      @update:show="showDetailDrawer = $event"
    >
      <div v-if="detailProduct" class="drawer-content">
        <van-notice-bar
          v-if="isSampleItem(detailProduct)"
          left-icon="info-o"
          :text="t('mall.sample_hint')"
          wrapable
          class="sample-notice"
        />
        <van-cell-group inset>
          <van-cell
            :title="detailProduct.name"
            :value="categoryText(detailProduct)"
            :label="t('mall.category_label')"
          />
          <van-cell :title="t('mall.required_points')" :value="detailProduct.required_points" />
          <van-cell :title="t('mall.stock')" :value="detailProduct.stock_quantity" />
          <van-cell
            v-if="requiresPickupPoint"
            :title="t('mall.pickup_point')"
            :value="selectedPickupPoint ? selectedPickupPoint.name : t('mall.select_pickup')"
            is-link
            @click="openPickupPointModal"
          />
          <van-cell v-else :title="t('mall.delivery_method')" :value="t('mall.virtual_no_pickup')" />
        </van-cell-group>

        <!-- 后端只返回 image_url，没有 other_images / main_image_url；空值不再展开 undefined -->
        <van-swipe v-if="detailImages.length" class="image-swipe" :autoplay="3000">
          <van-swipe-item v-for="img in detailImages" :key="img">
            <van-image :src="img" fit="cover" style="width: 100%; height: 300px;" />
          </van-swipe-item>
        </van-swipe>
        <van-empty v-else :description="t('mall.no_product_image')" />

        <van-button block round color="var(--su-primary)" class="drawer-cta" @click="confirmExchange">{{ t('mall.confirm_redeem') }}</van-button>
      </div>
    </van-popup>

    <!-- 取货点选择：底部弹层 -->
    <van-popup
      :show="showPickupDrawer"
      position="bottom"
      round
      :style="{ height: '60%' }"
      @update:show="showPickupDrawer = $event"
    >
      <div class="drawer-title">{{ t('mall.pickup_point') }}</div>
      <van-list :loading-text="t('mall.loading')">
        <van-cell v-for="point in recoveryPoints" :key="point.id" :title="point.name" :value="point.address" @click="selectPickupPoint(point)" />
      </van-list>
      <van-empty v-if="recoveryPoints && recoveryPoints.length === 0" :description="t('mall.pickup_not_open')" />
    </van-popup>

    <!-- Success Popup：Vant 4 的 Popup 默认就是居中定位，`center` 不是它的 prop
         （那是 Vant 2 的写法），写了也只会落到 DOM 上被忽略；`full-round` 同理，
         圆角按钮的 prop 是 round。 -->
    <van-popup :show="showSuccess" round class="success-popup" @update:show="showSuccess = $event">
      <div v-if="exchangeOrder" class="success-content">
        <van-icon name="passed" size="64" color="var(--su-primary)" />
        <div class="success-title">{{ t('mall.redeem_success') }}</div>
        <!-- 订单号 24 个字符，原来和自提码各占半栏：390 宽下订单号被折成两行，
             自提码反而缩成一小块。现在各占一行——订单号小号等宽（核对用），
             自提码大号等宽（到店念给店员听的才是它）。 -->
        <view class="success-field">
          <span>{{ t('mall.order_no') }}</span>
          <view class="success-order-no">{{ exchangeOrder.order_no }}</view>
        </view>
        <view class="success-field success-code-box">
          <span>{{ t('mall.pickup_code') }}</span>
          <view class="success-code">{{ exchangeOrder.self_pickup_code }}</view>
        </view>
        <van-button block round color="var(--su-primary)" @click="closeSuccess">{{ t('mall.view_details') }}</van-button>
      </div>
    </van-popup>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useResource } from '@/composables/useResource'
import { getCache, setCache } from '@/utils/cache'
import { primaryMaterial, redeemGate, pointsShortfall, pickupPointIdFor, gridColumnsFor, isSampleItem, categoryText, tripsToAfford } from '@/utils/mall'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()
const activeCategory = ref('all')
const showDetailDrawer = ref(false)
const showPickupDrawer = ref(false)
const showSuccess = ref(false)
const userInfo = ref(getCache('mall.user', {}) || {})

// 商品栅格列数：按**可用宽度**算，而不是按机型猜（规则见 utils/mall.js，可单测）。
// 旧实现 `isIOS ? 2 : 3` 在 390 宽的安卓/桌面 H5 上会排出 3~4 列，卡片只有 100
// 出头，商品名竖着折行、「立即兑换」被挤成两行。
const gridColumns = ref(2)
function computeGridColumns() {
  gridColumns.value = gridColumnsFor(typeof window !== 'undefined' ? window.innerWidth || 375 : 375)
}
function onViewportResize() {
  computeGridColumns()
}

// 商品列表：骨架屏 + 缓存兜底 + 错误边界
const productResource = useResource(
  'mall.products',
  () => api.listExchangeItems().then((r) => r.items || []),
  { ttl: 5 * 60 * 1000, onError: (e) => captureError(e, { page: 'Mall', phase: 'products' }) }
)
const { data: allProducts, loading: loadingProducts, error: productError, retry: retryProducts } = productResource

// 自提点：同样享受缓存兜底。
// 不传经纬度（列表模式）：商城页只需要「有哪些可选点位」，
// 传 (0,0) 会被后端当成几内亚湾坐标并按距离过滤成空列表。
const pointsResource = useResource(
  'mall.points',
  () => api.getRecoveryPoints().then((r) => r.items || []),
  { onError: (e) => captureError(e, { page: 'Mall', phase: 'points' }) }
)
const { data: recoveryPoints } = pointsResource

const filteredProducts = computed(() => {
  let p = allProducts.value || []
  if (activeCategory.value !== 'all') {
    p = p.filter((pt) => pt.category === activeCategory.value)
  }
  return p
})

/** 当前分类里有没有示例商品：有才显示那行说明，避免真实商品列表里挂一句无关解释。 */
const hasSampleProducts = computed(() => filteredProducts.value.some(isSampleItem))

async function init() {
  loggedIn.value = api.isLoggedIn()
  try {
    // GET /users/me 的真实响应是 { user: {...} }，不是扁平用户对象。
    const data = await api.getUserMe()
    userInfo.value = data || {}
    loggedIn.value = api.isLoggedIn()
    setCache('mall.user', userInfo.value)
  } catch (e) {
    captureError(e, { page: 'Mall', phase: 'user' })
  }
  await Promise.all([productResource.load(), pointsResource.load()])
  // 分值预览与商品列表并行：它只影响差额按钮上的那句话，不该拖住首屏。
  loadPointsPerTrip()
}

function getStockStatusText(status) {
  const map = {
    // 充足时返回空串：调用方据此不渲染这个 span（见模板）。
    sufficient: '',
    low: t('mall.low'),
    out_of_stock: t('mall.out_of_stock'),
  }
  // 这里不能写 `map[status] || status`：空串是 falsy，会被 || 判成「没这个键」再回落成
  // 原值，于是「库存充足」静默变成卡片上印一个英文 sufficient。用 hasOwnProperty 判存在性。
  return Object.prototype.hasOwnProperty.call(map, status) ? map[status] : status
}
const stockStatusText = getStockStatusText

/**
 * 无商品图时的占位文案只取主成分，实现见 utils/mall.js（可单测）。
 */
const userPointsBalance = computed(() => {
  const user = userInfo.value && userInfo.value.user
  return user ? Number(user.points_balance) || 0 : 0
})

/**
 * 登录态：只在登录后才把「差 N 分」印在按钮上。
 * 未登录时缓存里没有 user、积分恒为 0，按余量算会把每一件商品都说成
 * 「差 260 分」——把「没登录」说成「分不够」，正是 redeemGate 当初要避免的错。
 */
const loggedIn = ref(false)

/** 这件商品还差多少分（够则 0），规则见 utils/mall.js 的 pointsShortfall。 */
function shortfallOf(product) {
  return pointsShortfall(product.required_points, userPointsBalance.value)
}

// 一趟投递大约到账多少分：由后端预览接口现算，不在前端写死 10 分/kg。
// 取 0.5 kg PET 这一趟（校园里最常见的「一袋饮料瓶」），积分公式带碳加成，
// 写死分值会随系数调整越飘越远。拿不到就退化成不带趟数的文案。
const TYPICAL_TRIP_KG = 0.5
const TYPICAL_TRIP_MATERIAL = 'PET'
const pointsPerTrip = ref(0)
async function loadPointsPerTrip() {
  if (!api.isLoggedIn()) return
  try {
    const data = await api.previewRecyclingOrder({ input_kg: TYPICAL_TRIP_KG, material_type: TYPICAL_TRIP_MATERIAL })
    const est = Number(data && (data.estimated_points ?? data.influence_points))
    pointsPerTrip.value = Number.isFinite(est) && est > 0 ? est : 0
  } catch (e) {
    // 预览失败不影响商城能看能兑：按钮退回「还差 N 分 · 去投递攒分」。
    pointsPerTrip.value = 0
  }
}

/** 这一件还差几趟：差额 ÷ 一趟到账分，规则见 utils/mall.js 的 tripsToAfford。 */
function tripsOf(product) {
  return tripsToAfford(shortfallOf(product), pointsPerTrip.value)
}

/** 差的分没兑之前，这个按钮的落点是「再去投一次」——主链路入口，不是商品详情。 */
function goDeliverToEarn(product) {
  // 先把「哪件商品还差多少」记在 query 里：投递回来落到商城时能顺着这条线继续看，
  // 而不是从一屏商品的顶部重新找起。
  router.push({ path: '/ai', query: { from: 'mall', want: String(product && product.id ? product.id : '') } })
}

/**
 * 判定规则都在 utils/mall.js（可单测的纯函数），页面只负责把它们翻成提示文案。
 * 之前把 if 写在页面里，测试只能对着自己造的常量断言，等于没测。
 */
function showProductDetail(product) {
  const gate = redeemGate({
    loggedIn: api.isLoggedIn(),
    balance: userPointsBalance.value,
    requiredPoints: product.required_points,
  })
  if (gate === 'login') {
    showToast(t('mall.login_first'))
    router.push({ path: '/login', query: { redirect: '/mall' } })
    return
  }
  if (gate === 'points') {
    showToast(t('payment.insufficient_points'))
    return
  }
  detailProduct.value = product
  showDetailDrawer.value = true
}

const detailProduct = ref(null)
const selectedPickupPoint = ref(null)
const exchangeOrder = ref(null)

// 虚拟权益不要求用户选自提点；实物（含合作点位）必须选。
const requiresPickupPoint = computed(
  () => (detailProduct.value ? detailProduct.value.supply_type !== 'VIRTUAL' : true)
)

// 后端 ExchangeItem 只有 image_url，没有 other_images；空值统一过滤掉。
const detailImages = computed(() => {
  const item = detailProduct.value
  if (!item) return []
  return [item.image_url].filter((url) => typeof url === 'string' && url.length > 0)
})

function openPickupPointModal() {
  if (!detailProduct.value) return
  showPickupDrawer.value = true
}

function selectPickupPoint(point) {
  selectedPickupPoint.value = point
  showPickupDrawer.value = false
}

async function confirmExchange() {
  if (!detailProduct.value) return

  if (requiresPickupPoint.value) {
    if (!recoveryPoints.value || recoveryPoints.value.length === 0) {
      showToast(t('mall.pickup_not_open_retry'))
      return
    }
    if (!selectedPickupPoint.value) {
      showToast(t('mall.select_pickup_first'))
      return
    }
  }
  if (!selectedPickupPoint.value && requiresPickupPoint.value) {
    // 兜底：走到这里说明上面那个分支被改坏了。虚拟权益不走这条，后端
    // CreateOrder 按 supply_type 判定自提点必填，VIRTUAL 传 0 是合法的。
    showToast(t('mall.select_pickup_first'))
    return
  }

  showToast(t('mall.loading'))
  try {
    exchangeOrder.value = await api.createExchangeOrder({
      item_id: detailProduct.value.id,
      quantity: 1,
      // 虚拟权益没有自提点，传 0 让后端按 supply_type 放行；
      // 不要为了「凑一个字段」塞假点位 id —— 那正是旧的 {id:1} 假点位来源。
      pickup_point_id: pickupPointIdFor(detailProduct.value.supply_type, selectedPickupPoint.value)
    })
    showSuccess.value = true
    // 这一单花掉了积分、也扣了库存：静默刷新一次，否则用户关掉成功弹层后
    // 页头还显示兑换前的余额（80 分），会以为「东西换到了但分没扣」或「白扣了」。
    // 不 await：弹层先出现，数字随后补上，不为了一次刷新把成功反馈拖慢。
    init()
  } catch (e) {
    captureError(e, { page: 'Mall', phase: 'createOrder' })
    showToast(t('payment.redeem_failed'))
  }
}

/**
 * 成功弹层唯一的按钮在四种语言里都写作「查看详情」，那就必须真的把用户带到
 * 兑换单页去看状态与自提码。原实现只关弹层、留在商城列表，点完等于什么都没
 * 发生——用户刚花掉积分，最想知道「我的东西在哪」，这一步断了闭环。
 * 清状态照做：目标页重新挂载时会自己拉最新列表，不必在这里 init()。
 */
function closeSuccess() {
  showSuccess.value = false
  showDetailDrawer.value = false
  selectedPickupPoint.value = null
  router.push('/exchange-orders')
}

onMounted(() => {
  computeGridColumns()
  if (typeof window !== 'undefined' && window.addEventListener) {
    window.addEventListener('resize', onViewportResize, { passive: true })
  }
  init()
})

onUnmounted(() => {
  if (typeof window !== 'undefined' && window.removeEventListener) {
    window.removeEventListener('resize', onViewportResize)
  }
})
</script>

<style scoped>
.page-container { min-height: 100vh; background: var(--su-ground); padding-top: 46px; }
.balance-card {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: linear-gradient(135deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
  color: #fff;
  padding: 18px 16px;
  border-radius: var(--su-radius-card);
  margin: 12px;
  box-shadow: var(--su-shadow);
  .balance-amount { font-size: 28px; font-weight: 700; }
}
.category-tabs { background: var(--su-surface); }
.product-grid {
  padding: 10px;
  margin: 12px;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
}
/* 商品图容器：给浮标一个定位上下文，图片本身仍按原样式铺满 */
.product-image-wrap {
  position: relative;
  width: 100%;
  line-height: 0;
}
/* 示例角标：角标固定在图左上角，7 张卡片位置一致；
   白底半透明是为了在任何商品图上都能读，不抢「名称 + 积分」的主视觉。 */
.sample-tag {
  position: absolute;
  top: 6px;
  left: 6px;
  padding: 0 5px;
  font-size: 10px;
  line-height: 16px;
  font-weight: 600;
  color: var(--su-text-1);
  background: rgba(255, 255, 255, 0.92);
  border: 1px solid rgba(46, 74, 58, 0.16);
  border-radius: 4px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);
}
/* 示例说明：一行灰字，说清「能兑、但实物以线下发放为准」 */
.sample-note {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0 12px 12px;
  padding: 8px 10px;
  background: rgba(46, 74, 58, 0.06);
  border-radius: var(--su-radius-card);
  .sample-note__icon { font-size: 13px; color: var(--su-text-2); margin-top: 1px; }
  .sample-note__text { flex: 1; font-size: 12px; line-height: 1.5; color: var(--su-text-2); }
}
.sample-notice { margin-bottom: 8px; }
.product-image { border-radius: 10px; width: 100%; height: 108px; margin-bottom: 8px; }
/* 卡片内容必须能收敛：名称最多两行、按钮一行不折。
   390 宽下三列时「立即兑换」会被压成两行，看起来像排版坏了。 */
.product-cell { align-content: flex-start; min-width: 0; }
.product-info { width: 100%; padding: 0 2px; min-width: 0; }
.redeem-btn {
  margin-top: 6px;
  font-size: 12px;
  white-space: nowrap;
  font-weight: 600;
}
/* 差额按钮：浅色实心 + 深绿字，和「立即可兑」的实心主色明确区分开。
   它现在是一个可点的行动按钮，不是状态牌（外部审美 P0）。
   注意：上层的 .redeem-btn 带 white-space: nowrap，而差额文案比「立即兑换」长两倍，
   nowrap 之下按钮的 min-content 宽度会撑破 50% 栅格，把后面所有卡片挤到单列——
   所以这里显式允许换行，并拆成两行固定结构。 */
.redeem-btn--short {
  color: var(--su-primary);
  background: rgba(31, 77, 51, 0.08);
  border: none;
  white-space: normal;
  padding: 6px 8px;
  line-height: 1.3;
  font-weight: 600;
}
.redeem-btn--short:active {
  background: rgba(31, 77, 51, 0.16);
}
.short-line1 {
  font-size: 12px;
  font-weight: 700;
}
.short-line2 {
  margin-top: 1px;
  font-size: 11px;
  font-weight: 500;
  opacity: 0.9;
}
.redeem-arrow {
  margin-left: 2px;
  font-size: 12px;
  line-height: 1;
}
/* 无商品图时的占位：用物料成分配色，不填假图，也不留白块 */
.product-image-fallback {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0 12px;
  box-sizing: border-box;
  background: linear-gradient(135deg, rgba(46, 74, 58, 0.10), rgba(46, 74, 58, 0.22));
  border: 1px solid rgba(46, 74, 58, 0.12);
  .fallback-material {
    font-size: 12px;
    line-height: 1.35;
    font-weight: 600;
    letter-spacing: 0.2px;
    color: var(--su-text-1);
    opacity: 0.72;
    text-align: center;
    word-break: break-word;
  }
}
.product-info {
  padding: 8px;
  .product-name {
    font-size: 14px;
    font-weight: 600;
    color: var(--su-text-1);
    margin-bottom: 4px;
    line-height: 1.35;
    min-height: 2.7em;
    /* 名称压到两行：演示/真实商品名都可能带前缀，撑到三四行会把整行卡片拉高 */
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    word-break: break-word;
  }
  .product-meta {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 4px;
    flex-wrap: wrap;
    font-size: 12px;
    color: var(--su-text-2);
    /* --su-accent 是装饰金，作正文只有 2.22:1（App.vue 的注释里本来就写着「不作正文」）。
       这里改用深琥珀（白底 6.1:1），保留「金色=积分」的语义。 */
    .points-required { color: var(--su-warn); font-weight: 700; white-space: nowrap; }
    .stock-status { white-space: nowrap; }
    .stock-status.sufficient { color: var(--su-primary); }
    .stock-status.low { color: var(--su-warn); }
    .stock-status.out_of_stock { color: var(--su-danger); }
  }
}
.drawer-content { padding: 15px; max-height: calc(100vh - 150px); overflow-y: auto; }
.drawer-title {
  font-size: 16px;
  font-weight: 700;
  text-align: center;
  padding: 15px;
  background: var(--su-ground);
  border-radius: var(--su-radius-card) var(--su-radius-card) 0 0;
  margin: -15px -15px 15px -15px;
}
.image-swipe { --van-swipe-item-border-radius: 10px; }
.success-content {
  text-align: center;
  padding: 20px;
  .success-title { font-size: 20px; font-weight: 700; color: var(--su-primary); margin: 15px 0; }
}
.success-field {
  margin: 6px 0;
  > span { font-size: 12px; color: var(--su-text-3); }
}
.success-order-no {
  font-family: monospace;
  font-size: 13px;
  word-break: break-all;
  color: var(--su-text-1);
}
.success-code-box {
  margin: 12px 0 16px;
  padding: 12px 10px;
  background: var(--su-ground);
  border-radius: var(--su-radius-card);
}
.success-code {
  font-family: monospace;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 2px;
  color: var(--su-primary);
}
</style>
