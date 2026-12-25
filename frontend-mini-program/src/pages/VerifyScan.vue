<template>
  <van-nav-bar :title="t('verifyScan.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="scan-page">
    <view class="scan-zone" @click="onScan">
      <van-icon name="scan" size="72" class="scan-icon" />
      <div class="scan-hint">{{ t('verifyScan.scan_hint') }}</div>
      <div class="scan-sub">{{ t('verifyScan.scan_sub') }}</div>
    </view>

    <!-- 浏览器回退：手动输入 -->
    <van-cell-group inset class="manual">
      <van-field
        v-model="manualCode"
        :label="t('verifyScan.code_label')"
        :placeholder="t('verifyScan.code_placeholder')"
        :border="false"
      />
      <van-button size="small" type="primary" plain class="manual-btn" @click="onManualVerify">
        {{ t('verifyScan.manual_verify') }}
      </van-button>
    </van-cell-group>

    <!-- 核验结果弹窗 -->
    <van-dialog
      v-model:show="resultShow"
      :title="resultTitle"
      show-cancel-button
      :confirm-button-text="t('common.confirm')"
      :cancel-button-text="t('verifyScan.reject')"
      @confirm="onConfirmOk"
      @cancel="onConfirmReject"
    >
      <view class="result-body">
        <div v-if="pendingResult">
          <div>{{ t('verifyScan.order_no', { id: pendingResult.order_id }) }}</div>
          <div class="result-points">{{ t('verifyScan.estimated_points', { points: pendingResult.points || 0 }) }}</div>
          <div class="result-tip">{{ t('verifyScan.confirm_tip') }}</div>
        </div>
      </view>
    </van-dialog>

    <!-- 操作反馈 -->
    <van-dialog v-model:show="feedbackShow" :title="feedbackTitle" :confirm-button-text="t('common.ok')">
      <view class="result-body">
        <div>{{ feedbackText }}</div>
      </view>
    </van-dialog>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { verifyDelivery, rejectOrder } from '@/api/verifier'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const router = useRouter()
const store = useVerifierStore()

const manualCode = ref('')
const resultShow = ref(false)
const feedbackShow = ref(false)
const feedbackTitle = ref('')
const feedbackText = ref('')
const resultTitle = ref(t('verifyScan.confirm_title'))
const pendingCode = ref('')
const pendingResult = ref(null)

function onBack() {
  router.back()
}

/** 扫码：优先微信原生 scanCode，浏览器回退到手动输入 */
function onScan() {
  if (typeof wx !== 'undefined' && wx && typeof wx.scanCode === 'function') {
    wx.scanCode({
      success: (res) => {
        const code = extractCode(res.result)
        if (code) doVerify(code)
      },
      fail: () => showToast(t('verifyScan.scan_cancelled')),
    })
  } else {
    showToast(t('verifyScan.scan_unsupported'))
  }
}

/** 从扫码结果中提取核验码（支持纯码或 URL 形式） */
function extractCode(raw) {
  if (!raw) return ''
  const s = String(raw).trim()
  // 若是 URL，尝试取 ?code= 参数
  const m = s.match(/[?&]code=([^&]+)/)
  if (m) return decodeURIComponent(m[1])
  return s
}

async function onManualVerify() {
  const code = manualCode.value.trim()
  if (!code) {
    showToast(t('verifyScan.enter_code'))
    return
  }
  await doVerify(code)
}

/** 预核验（拿预估积分，弹确认框） */
async function doVerify(code) {
  pendingCode.value = code
  try {
    // 先尝试验证：后端 VerifyOrder 直接落库并返回 points；
    // 这里用一次 verify 作为「预核验」会直接生效，故改为调用前先弹确认。
    pendingResult.value = { order_id: '-', points: null }
    resultTitle.value = t('verifyScan.confirm_verify')
    resultShow.value = true
  } catch (e) {
    showToast(t('verifyScan.verify_failed'))
  }
}

async function onConfirmOk() {
  try {
    const res = await verifyDelivery(pendingCode.value)
    store.setResult(res)
    resultShow.value = false
    feedbackTitle.value = t('verifyScan.verify_success')
    feedbackText.value = t('verifyScan.order_verified', { order_id: res.order_id, points: res.points || 0 })
    feedbackShow.value = true
  } catch (e) {
    showToast(t('verifyScan.verify_invalid'))
  }
}

async function onConfirmReject() {
  try {
    await rejectOrder(pendingCode.value, '核验员拒绝')
    resultShow.value = false
    feedbackTitle.value = t('verifyScan.rejected_title')
    feedbackText.value = t('verifyScan.rejected_text')
    feedbackShow.value = true
  } catch (e) {
    showToast(t('verifyScan.reject_failed'))
  }
}
</script>

<style scoped>
.scan-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 20rpx 0;
}
.scan-zone {
  margin: 40rpx 16rpx;
  background: var(--su-surface);
  border-radius: 16px;
  padding: 80rpx 20rpx;
  text-align: center;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.06);
  cursor: pointer;
}
.scan-icon {
  color: var(--su-primary);
}
.scan-hint {
  margin-top: 20rpx;
  font-size: 16px;
  color: var(--su-text-1);
}
.scan-sub {
  margin-top: 8rpx;
  font-size: 12px;
  color: var(--su-text-3);
}
.manual {
  margin-top: 20rpx;
}
.manual-btn {
  margin: 16rpx 24rpx 24rpx;
  width: calc(100% - 48rpx);
}
.result-body {
  padding: 24rpx;
  font-size: 14px;
  color: var(--su-text-1);
}
.result-points {
  margin-top: 8rpx;
  color: var(--su-primary);
  font-weight: 600;
}
.result-tip {
  margin-top: 12rpx;
  font-size: 12px;
  color: var(--su-text-3);
}
</style>
