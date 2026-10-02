<template>
  <van-nav-bar title="积分商城" left-text="返回" left-arrow @click-left="router.back()" :border="false" fixed>
    <template #right>
      <van-button size="small" type="primary" @click="showRedeemModal = true">积分兑换</van-button>
    </template>
  </van-nav-bar>

  <view class="mall-page">
    <ErrorBoundary :error="error" @retry="load">
      <van-pull-refresh v-model="refreshing" @refresh="load">
        <SkeletonLoader :loading="loading" :row="6">
          <!-- 积分余额卡片 -->
          <view class="balance-card">
            <view class="balance-label">可用积分</view>
            <view class="balance-value">{{ totalPoints }}</view>
            <view class="balance-value-cny">≈ ¥{{ pointValue.toFixed(2) }}</view>
            <view class="balance-tip">100积分 = ¥1</view>
          </view>

          <!-- 兑换记录 -->
          <view class="section-title">兑换记录</view>
          <view class="redeem-list">
            <view v-for="point in recentPoints" :key="point.id" class="redeem-item">
              <view class="redeem-icon" :class="point.status">
                <van-icon :name="point.status === 'redeemed' ? 'success' : point.status === 'expired' ? 'warning' : 'clock-o'" />
              </view>
              <view class="redeem-info">
                <view class="redeem-desc">{{ point.description }}</view>
                <view class="redeem-meta">
                  <span>{{ formatDate(point.created_at) }}</span>
                  <span class="redeem-points">{{ point.points }} 积分</span>
                </view>
              </view>
              <view class="redeem-status" :class="point.status">
                {{ statusText(point.status) }}
              </view>
            </view>
            <van-empty v-if="!recentPoints.length" description="暂无兑换记录" />
          </view>

          <!-- 兑换商品 -->
          <view class="section-title">兑换商品</view>
          <view class="product-grid">
            <view
              v-for="product in products"
              :key="product.id"
              class="product-item"
              @click="showRedeemModal = true"
            >
              <view class="product-image" :style="{ backgroundColor: product.color }">
                <van-icon :name="product.icon" size="40" color="#fff" />
              </view>
              <view class="product-info">
                <view class="product-name">{{ product.name }}</view>
                <view class="product-points">{{ product.points }} 积分</view>
              </view>
            </view>
          </view>
        </SkeletonLoader>
      </van-pull-refresh>
    </ErrorBoundary>

    <!-- 积分兑换弹窗 -->
    <van-popup v-model:show="showRedeemModal" position="bottom" round>
      <view class="redeem-modal">
        <view class="modal-title">积分兑换</view>
        <view class="modal-balance">
          当前积分: <text class="balance-num">{{ totalPoints }}</text>
        </view>
        <van-field v-model="redeemPoints" label="兑换积分" type="number" placeholder="请输入兑换积分">
          <template #button>
            <van-button size="small" type="primary" @click="redeemPoints = Math.floor(totalPoints / 2)">
              半额
            </van-button>
            <van-button size="small" type="danger" @click="redeemPoints = totalPoints">
              全部
            </van-button>
          </template>
        </van-field>
        <van-field v-model="redeemDesc" label="描述" placeholder="可选，用于备注">
          <template #button>
            <van-button size="small" type="primary" @click="redeemDesc = '积分兑换'">
              默认
            </van-button>
          </template>
        </van-field>
        <view class="modal-preview">
          兑换后可用: <text class="preview-points">{{ remainingPoints }}</text>
        </view>
        <view class="modal-actions">
          <van-button block @click="showRedeemModal = false">取消</van-button>
          <van-button block type="primary" :disabled="redeemPoints <= 0 || redeemPoints > totalPoints" @click="submitRedeem">
            确认兑换
          </van-button>
        </view>
      </view>
    </van-popup>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { getCarbonPoints, redeemCarbonPoints, calculatePointValue } from '@/api/wechat_payment'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'

const router = useRouter()
const loading = ref(true)
const refreshing = ref(false)
const error = ref(null)
const points = ref([])

const totalPoints = computed(() => points.value.reduce((sum, p) => sum + (p.status === 'pending' ? p.points : 0), 0))
const pointValue = computed(() => calculatePointValue(totalPoints.value))
const remainingPoints = computed(() => totalPoints.value - parseInt(redeemPoints.value) || 0)

const recentPoints = computed(() => points.value.slice(0, 10))
const products = ref([
  { id: 1, name: '环保袋', points: 500, icon: 'bag-o', color: '#10b981' },
  { id: 2, name: '碳积分券', points: 1000, icon: 'coupon-o', color: '#3b82f6' },
  { id: 3, name: '回收工具', points: 2000, icon: 'gift-o', color: '#8b5cf6' },
  { id: 4, name: '会员月卡', points: 5000, icon: 'member-o', color: '#f59e0b' },
])

const showRedeemModal = ref(false)
const redeemPoints = ref(0)
const redeemDesc = ref('')

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleDateString('zh-CN')
}

function statusText(status) {
  const map = { pending: '待兑换', redeemed: '已兑换', expired: '已过期' }
  return map[status] || status
}

async function load() {
  loading.value = true
  refreshing.value = false
  error.value = null
  try {
    // In production, get user_id from store
    const userID = 1
    const result = await getCarbonPoints(userID).catch(() => [])
    points.value = result
  } catch (e) {
    error.value = e?.message || '加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function submitRedeem() {
  const pointsToRedeem = parseInt(redeemPoints.value)
  if (!pointsToRedeem || pointsToRedeem > totalPoints.value) {
    Toast.fail('积分不足')
    return
  }
  try {
    // In production, get open_id from wechat user
    const result = await redeemCarbonPoints({
      user_id: 1,
      open_id: 'test_openid',
      points: pointsToRedeem,
      description: redeemDesc.value || '积分兑换',
    })
    if (result.success) {
      Toast.success('兑换成功')
      showRedeemModal.value = false
      await load()
    }
  } catch (e) {
    Toast.fail(e?.message || '兑换失败')
  }
}

onMounted(load)
</script>

<style scoped>
.mall-page {
  padding-bottom: 24px;
}
.balance-card {
  background: linear-gradient(135deg, #10b981, #059669);
  color: #fff;
  margin: 16px;
  padding: 24px;
  border-radius: 16px;
  text-align: center;
  box-shadow: 0 4px 12px rgba(16, 185, 129, 0.3);
}
.balance-label {
  font-size: 14px;
  opacity: 0.9;
}
.balance-value {
  font-size: 48px;
  font-weight: 700;
  line-height: 1.2;
}
.balance-value-cny {
  font-size: 18px;
  opacity: 0.8;
  margin-top: 4px;
}
.balance-tip {
  font-size: 12px;
  opacity: 0.7;
  margin-top: 8px;
}
.section-title {
  font-size: 16px;
  font-weight: 600;
  color: #333;
  padding: 16px 16px 8px;
}
.redeem-list {
  padding: 0 16px;
}
.redeem-item {
  display: flex;
  align-items: center;
  gap: 12px;
  background: #fff;
  padding: 14px;
  border-radius: 12px;
  margin-bottom: 10px;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.04);
}
.redeem-icon {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
}
.redeem-icon.pending { background: #fef3c7; }
.redeem-icon.redeemed { background: #d1fae5; }
.redeem-icon.expired { background: #fee2e2; }
.redeem-info {
  flex: 1;
}
.redeem-desc {
  font-size: 14px;
  color: #333;
}
.redeem-meta {
  font-size: 12px;
  color: #999;
  margin-top: 4px;
  display: flex;
  gap: 12px;
}
.redeem-points {
  color: #10b981;
  font-weight: 600;
}
.redeem-status {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
}
.redeem-status.pending { background: #fef3c7; color: #92400e; }
.redeem-status.redeemed { background: #d1fae5; color: #065f46; }
.redeem-status.expired { background: #fee2e2; color: #991b1b; }
.product-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
  padding: 0 16px;
}
.product-item {
  background: #fff;
  border-radius: 12px;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}
.product-image {
  height: 100px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.product-info {
  padding: 12px;
}
.product-name {
  font-size: 14px;
  font-weight: 600;
  color: #333;
}
.product-points {
  font-size: 13px;
  color: #10b981;
  font-weight: 600;
  margin-top: 4px;
}
.redeem-modal {
  padding: 20px;
}
.modal-title {
  font-size: 18px;
  font-weight: 600;
  color: #333;
  margin-bottom: 16px;
  text-align: center;
}
.modal-balance {
  text-align: center;
  margin-bottom: 16px;
  font-size: 14px;
  color: #666;
}
.balance-num {
  font-size: 24px;
  font-weight: 700;
  color: #10b981;
}
.modal-preview {
  text-align: center;
  margin: 16px 0;
  font-size: 14px;
  color: #666;
}
.preview-points {
  font-size: 20px;
  font-weight: 700;
  color: #059669;
}
.modal-actions {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-top: 20px;
}
</style>
