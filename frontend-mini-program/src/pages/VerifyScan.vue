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
        <!-- 这里原来显示「订单 #- / 预估积分 +0」：两个都是占位符。
             核销前没有任何接口能按码预知明细，拿「-」和 0 上屏只会让核验员
             以为系统坏了或这单没积分。现在如实说清楚：明细要核销后才知道。 -->
        <div class="result-tip">{{ t('verifyScan.confirm_tip') }}</div>
        <div class="result-tip">{{ t('verifyScan.preview_unknown') }}</div>
      </view>
    </van-dialog>

    <!-- 操作反馈 -->
    <van-dialog v-model:show="feedbackShow" :title="feedbackTitle" :confirm-button-text="t('common.ok')">
      <view class="result-body">
        <div>{{ feedbackText }}</div>
      </view>
    </van-dialog>

    <!-- 拒绝原因：C 端会把这句原样展示给用户，所以必须让回收员选出真实原因，
         而不是把「核验员拒绝」这五个字丢回去（用户看了等于没信息）。 -->
    <van-action-sheet
      v-model:show="rejectSheetShow"
      :actions="rejectActions"
      :title="t('verifyScan.reject_reason_title')"
      :cancel-text="t('common.cancel')"
      close-on-click-action
      @select="onRejectReason"
    />
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { verifyDelivery, rejectOrder } from '@/api/verifier'
import { verifyFailureKey, isSessionExpired } from '@/utils/verifyErrors'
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
const rejectSheetShow = ref(false)

/**
 * 拒绝原因清单：取值即当前语言的文案，会原样写给后端，再原样展示给 C 端用户。
 * 覆盖现场最常见的四类，少了就退回到「其他」，不做自由文本以免录入口径失控。
 */
const rejectActions = computed(() => [
  { name: t('verifyScan.reject_reason_material') },
  { name: t('verifyScan.reject_reason_weight') },
  { name: t('verifyScan.reject_reason_offsite') },
  { name: t('verifyScan.reject_reason_other') },
])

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

/** 预核验（弹确认框） */
async function doVerify(code) {
  pendingCode.value = code
  // 后端 VerifyOrder 一调即落库，所以确认必须在调用之前，不能先「试」一次。
  resultTitle.value = t('verifyScan.confirm_verify')
  resultShow.value = true
}

async function onConfirmOk() {
  try {
    const res = await verifyDelivery(pendingCode.value)
    store.setResult(res)
    resultShow.value = false
    feedbackTitle.value = t('verifyScan.verify_success')
    // 积分到账 ≠ 料进了库。这单若从头到尾没有归属点位（用户没选点、而本账号
    // 管着多个点），服务端不会替我们猜一个点，那一袋重量就落在系统之外。
    // 此时仍核销成功（积分/碳不能连带失败），但必须当场说出来。
    feedbackText.value =
      res.stock_counted === false
        ? t('verifyScan.order_verified_stock_lost', { order_id: res.order_id, points: res.points || 0 })
        : t('verifyScan.order_verified', { order_id: res.order_id, points: res.points || 0 })
    feedbackShow.value = true
  } catch (e) {
    // 「核销失败」这三个字对回收员没有信息量：码过期、已经核销过、码不存在、
    // 登录过期是四种完全不同的现场处置。后端已经给了业务码，这里翻译成能照着做的一句话。
    showToast(t(verifyFailureKey(e)))
    resultShow.value = false
    if (isSessionExpired(e)) {
      // 令牌被撤销/换设备登录：留着只会一直失败，清会话并回登录页重新登录。
      store.logout()
      router.replace('/verifier')
    }
  }
}

async function onConfirmReject() {
  // 先收起确认框，让回收员选真实原因；选完才真正提交拒绝。
  // 直接在「拒绝」按钮上就把订单打回，等于不给他第二次确认的机会。
  resultShow.value = false
  rejectSheetShow.value = true
}

/** 选拒绝原因后才真正打回订单；原样把原因带给 C 端展示。 */
async function onRejectReason(action) {
  const reason = action && action.name ? action.name : ''
  if (!reason) return
  try {
    await rejectOrder(pendingCode.value, reason)
    resultShow.value = false
    feedbackTitle.value = t('verifyScan.rejected_title')
    feedbackText.value = t('verifyScan.rejected_text')
    feedbackShow.value = true
  } catch (e) {
    showToast(t(verifyFailureKey(e, 'verifyScan.reject_failed')))
    resultShow.value = false
    if (isSessionExpired(e)) {
      store.logout()
      router.replace('/verifier')
    }
  }
}
</script>

<style scoped>
.scan-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 10px 0;
}
.scan-zone {
  margin: 20px 16px;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 40px 16px;
  text-align: center;
  box-shadow: var(--su-shadow);
  cursor: pointer;
}
.scan-icon {
  color: var(--su-primary);
}
.scan-hint {
  margin-top: 10px;
  font-size: 16px;
  color: var(--su-text-1);
}
.scan-sub {
  margin-top: 4px;
  font-size: 12px;
  color: var(--su-text-3);
}
.manual {
  margin: 0 16px;
}
.manual-btn {
  margin: 12px 16px 16px;
  width: calc(100% - 32px);
}
.result-body {
  padding: 12px 16px;
  font-size: 14px;
  color: var(--su-text-1);
}
.result-points {
  margin-top: 4px;
  color: var(--su-primary);
  font-weight: 600;
}
.result-tip {
  margin-top: 6px;
  font-size: 12px;
  color: var(--su-text-3);
}
</style>
