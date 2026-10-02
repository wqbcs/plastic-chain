<template>
  <van-view class="page-container">
    <van-nav-bar :title="t('mall.title')" :border="false" fixed />

    <!-- Balance Card -->
    <van-view class="balance-card">
      <van-view class="balance-left">
        <van-label style="color: #757571;">{{ t('mall.balance') }}</van-label>
        <van-view class="balance-amount">{{ userInfo.points_balance || 0 }} <span>分</span></van-view>
        <van-label style="font-size: 12px; color: #9E9E9E;">{{ t('mall.available') }}</van-label>
      </van-view>
      <van-button round type="primary" color="#4CAF50" style="height: 36px;">提现</van-button>
    </van-view>

    <!-- Category Tabs -->
    <van-tabs v-model:active-tab="activeCategory" class="category-tabs">
      <van-tab title="全部" name="all"></van-tab>
      <van-tab title="办公用品" name="OFFICE"></van-tab>
      <van-tab title="家居生活" name="HOME"></van-tab>
      <van-tab title="环保周边" name="ECO"></van-tab>
    </van-tabs>

    <!-- Product Grid -->
    <ErrorBoundary :error="productError" @retry="retryProducts">
      <SkeletonLoader :loading="loadingProducts" :row="6">
        <van-grid :column-count="isIOS ? 2 : 3" gap="15px" class="product-grid">
          <van-grid-item v-for="product in filteredProducts" :key="product.id">
            <van-image :src="product.main_image_url" fit="cover" class="product-image" />
            <view class="product-info">
              <view class="product-name">{{ product.name }}</view>
              <view class="product-meta">
                <span class="points-required">{{ product.required_points }} 分</span>
                <span :class="['stock-status', product.stock_status]">{{ getStockStatusText(product.stock_status) }}</span>
              </view>
              <van-button round color="#4CAF50" @click="showProductDetail(product)">{{ t('mall.redeem_now') }}</van-button>
            </view>
          </van-grid-item>
        </van-grid>
        <van-empty v-if="!loadingProducts && filteredProducts.length === 0" description="暂无商品" />
      </SkeletonLoader>
    </ErrorBoundary>

    <!-- Product Detail Drawer -->
    <van-drawer v-model:show="showDetailDrawer" position="right" width="80%">
      <van-view class="drawer-content">
        <van-cell-group inset>
          <van-cell :title="detailProduct.name" :value="detailProduct.material" label="材质" />
          <van-cell title="所需积分" :value="detailProduct.required_points" />
          <van-cell title="库存" :value="detailProduct.stock_quantity" />
          <van-cell title="自提点" value="请选择自提点" is-link @click="openPickupPointModal" />
        </van-cell-group>

        <van-swipe class="image-swipe" :autoplay="3000">
          <van-swipe-item v-for="img in [detailProduct.main_image_url, ...detailProduct.other_images]" :key="img">
            <van-image :src="img" fit="cover" style="width: 100%; height: 300px;" />
          </van-swipe-item>
        </van-swipe>

        <van-button full-round color="#4CAF50" margin-top="20px" @click="confirmExchange">{{ t('mall.confirm_redeem') }}</van-button>
      </van-view>
    </van-drawer>

    <!-- Pickup Point Selection -->
    <van-drawer v-model:show="showPickupDrawer" position="bottom" height="60%">
      <van-view class="drawer-title">{{ t('mall.pickup_point') }}</van-view>
      <van-list loading-text="加载中...">
        <van-cell v-for="point in recoveryPoints" :key="point.id" :title="point.name" :value="point.address" @click="selectPickupPoint(point)" />
      </van-list>
    </van-drawer>

    <!-- Success Popup -->
    <van-popup v-model:show="showSuccess" round center>
      <van-view class="success-content">
        <van-icon name="success-circle" size="64" color="#4CAF50" />
        <van-view class="success-title">{{ t('mall.redeem_success') }}</van-view>
        <van-row gutter="15">
          <van-col span="12"><van-label>订单号</van-label><view>{{ exchangeOrder.order_no }}</view></van-col>
          <van-col span="12"><van-label>自提码</van-label><view style="font-family:monospace;">{{ exchangeOrder.self_pickup_code }}</view></van-col>
        </van-row>
        <van-button full-round color="#4CAF50" @click="closeSuccess">查看详情</van-button>
      </van-view>
    </van-popup>
  </van-view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useResource } from '@/composables/useResource'
import { getCache, setCache } from '@/utils/cache'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()
const activeCategory = ref('all')
const showDetailDrawer = ref(false)
const showPickupDrawer = ref(false)
const showSuccess = ref(false)
const userInfo = ref(getCache('mall.user', {}) || {})

// iOS 设备列数适配（修复原模板 isIOS 未定义问题）
const isIOS = typeof navigator !== 'undefined' && /iPad|iPhone|iPod/.test(navigator.userAgent || '')

// 商品列表：骨架屏 + 缓存兜底 + 错误边界
const productResource = useResource(
  'mall.products',
  () => api.listExchangeItems().then((r) => r.items || []),
  { ttl: 5 * 60 * 1000, onError: (e) => captureError(e, { page: 'Mall', phase: 'products' }) }
)
const { data: allProducts, loading: loadingProducts, error: productError, retry: retryProducts } = productResource

// 自提点：同样享受缓存兜底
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

async function init() {
  try {
    userInfo.value = await api.getUserMe()
    setCache('mall.user', userInfo.value)
  } catch (e) {
    captureError(e, { page: 'Mall', phase: 'user' })
  }
  await Promise.all([productResource.load(), pointsResource.load()])
}

function getStockStatusText(status) {
  const map = { sufficient: '充足', low: '紧张', out_of_stock: '售罄' }
  return map[status] || status
}

function showProductDetail(product) {
  if (product.required_points > (userInfo.value.points_balance || 0)) {
    Toast(t('payment.insufficient_points'))
    return
  }
  detailProduct.value = product
  showDetailDrawer.value = true
}

const detailProduct = ref(null)
const selectedPickupPoint = ref(null)
const exchangeOrder = ref(null)

function openPickupPointModal() {
  if (!detailProduct.value) return
  showPickupDrawer.value = true
}

function selectPickupPoint(point) {
  selectedPickupPoint.value = point
  showPickupDrawer.value = false
}

async function confirmExchange() {
  if (!detailProduct.value || !selectedPickupPoint.value) return
  Toast(t('mall.loading'))
  try {
    exchangeOrder.value = await api.createExchangeOrder({
      item_id: detailProduct.value.id,
      quantity: 1,
      pickup_point_id: selectedPickupPoint.value.id
    })
    showSuccess.value = true
  } catch (e) {
    captureError(e, { page: 'Mall', phase: 'createOrder' })
    Toast(t('payment.redeem_failed'))
  }
}

function closeSuccess() {
  showSuccess.value = false
  showDetailDrawer.value = false
  selectedPickupPoint.value = null
  init()
}

onMounted(init)
</script>

<style scoped>.page-container { min-height: 100vh; background: #f5f5f5; }.balance-card { display: flex; justify-content: space-between; align-items: center; background: linear-gradient(135deg, #4CAF50, #66BB6A); color: white; padding: 15px; border-radius: 12px; margin: 10px; .balance-amount { font-size: 28px; font-weight: bold; } }.category-tabs { background: white; }.product-grid { padding: 10px; margin: 10px; background: white; border-radius: 12px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); }.product-image { border-radius: 8px; width: 100%; height: 120px; margin-bottom: 8px; }.product-info { padding: 8px; .product-name { font-size: 14px; font-weight: bold; color: #212121; margin-bottom: 4px; }.product-meta { display: flex; justify-content: space-between; font-size: 12px; color: #757571; .points-required { color: #FFB300; font-weight: bold; } .stock-status.sufficient { color: #4CAF50; } .stock-status.low { color: #FFB300; } .stock-status.out_of_stock { color: #F44336; } } }.drawer-content { padding: 15px; max-height: calc(100vh - 150px); overflow-y: auto; }.drawer-title { font-size: 16px; font-weight: bold; text-align: center; padding: 15px; background: #f5f5f5; border-radius: 12px 12px 0 0; margin: -15px -15px 15px -15px; }.image-swipe { --van-swipe-item-border-radius: 8px; }.success-content { text-align: center; padding: 20px; .success-title { font-size: 20px; font-weight: bold; color: #4CAF50; margin: 15px 0; } }</style>
