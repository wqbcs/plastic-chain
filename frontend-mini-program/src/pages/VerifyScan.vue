<template>
  <van-nav-bar title="扫码核验" left-text="返回" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="scan-page">
    <view class="scan-zone" @click="onScan">
      <van-icon name="scan" size="72" class="scan-icon" />
      <div class="scan-hint">点击唤起扫码，扫描用户投递码</div>
      <div class="scan-sub">或手动输入 6-12 位核验码</div>
    </view>

    <!-- 浏览器回退：手动输入 -->
    <van-cell-group inset class="manual">
      <van-field
        v-model="manualCode"
        label="核验码"
        placeholder="手动输入 verification_code"
        :border="false"
      />
      <van-button size="small" type="primary" plain class="manual-btn" @click="onManualVerify">
        手动核验
      </van-button>
    </van-cell-group>

    <!-- 核验结果弹窗 -->
    <van-dialog
      v-model:show="resultShow"
      :title="resultTitle"
      show-cancel-button
      confirm-button-text="确认"
      cancel-button-text="拒绝"
      @confirm="onConfirmOk"
      @cancel="onConfirmReject"
    >
      <view class="result-body">
        <div v-if="pendingResult">
          <div>订单 #{{ pendingResult.order_id }}</div>
          <div class="result-points">预估积分 +{{ pendingResult.points || 0 }}</div>
          <div class="result-tip">确认即核验通过并到账；取消则拒绝该订单。</div>
        </div>
      </view>
    </van-dialog>

    <!-- 操作反馈 -->
    <van-dialog v-model:show="feedbackShow" :title="feedbackTitle" confirm-button-text="好的">
      <view class="result-body">
        <div>{{ feedbackText }}</div>
      </view>
    </van-dialog>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { verifyDelivery, rejectOrder } from '@/api/verifier'

const router = useRouter()
const store = useVerifierStore()

const manualCode = ref('')
const resultShow = ref(false)
const feedbackShow = ref(false)
const feedbackTitle = ref('')
const feedbackText = ref('')
const resultTitle = ref('核验确认')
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
      fail: () => Toast('扫码取消'),
    })
  } else {
    Toast('当前环境不支持扫码，请手动输入')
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
    Toast('请输入核验码')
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
    resultTitle.value = '确认核验'
    resultShow.value = true
  } catch (e) {
    Toast('核验失败')
  }
}

async function onConfirmOk() {
  try {
    const res = await verifyDelivery(pendingCode.value)
    store.setResult(res)
    resultShow.value = false
    feedbackTitle.value = '核验成功'
    feedbackText.value = `订单 #${res.order_id} 已通过，积分 +${res.points || 0} 已到账`
    feedbackShow.value = true
  } catch (e) {
    Toast('核验失败：无效或已使用')
  }
}

async function onConfirmReject() {
  try {
    await rejectOrder(pendingCode.value, '核验员拒绝')
    resultShow.value = false
    feedbackTitle.value = '已拒绝'
    feedbackText.value = '该订单已标记为拒绝'
    feedbackShow.value = true
  } catch (e) {
    Toast('拒绝失败')
  }
}
</script>

<style scoped>
.scan-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding: 20rpx 0;
}
.scan-zone {
  margin: 40rpx 16rpx;
  background: #fff;
  border-radius: 16px;
  padding: 80rpx 20rpx;
  text-align: center;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.06);
  cursor: pointer;
}
.scan-icon {
  color: #2e7d32;
}
.scan-hint {
  margin-top: 20rpx;
  font-size: 16px;
  color: #212121;
}
.scan-sub {
  margin-top: 8rpx;
  font-size: 12px;
  color: #969799;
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
  color: #323233;
}
.result-points {
  margin-top: 8rpx;
  color: #2e7d32;
  font-weight: 600;
}
.result-tip {
  margin-top: 12rpx;
  font-size: 12px;
  color: #969799;
}
</style>
