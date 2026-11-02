<template>
  <van-nav-bar :title="t('dpp.title')" left-text="返回" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="dpp-page">
    <OfflineTip :show="offline" />

    <!-- 入口：扫码 / 手动输入 -->
    <view v-if="!dpp && !loading && !error" class="entry">
      <view class="scan-zone" @click="onScan">
        <van-icon name="scan" size="72" class="scan-icon" />
        <div class="scan-hint">点击扫码，验证产品数字护照</div>
        <div class="scan-sub">支持 GS1 Digital Link 二维码 / 批次号</div>
      </view>
      <van-cell-group inset class="manual">
        <van-field
          v-model="manualInput"
          label="批次号/链接"
          placeholder="手动输入 batch_no 或 GS1 链接"
          :border="false"
        />
        <van-button size="small" type="primary" plain class="manual-btn" @click="onManual">
          查询
        </van-button>
      </van-cell-group>
    </view>

    <!-- 加载态 -->
    <div v-if="loading" class="loading">
      <van-loading size="24px" vertical>正在验证产品护照…</van-loading>
    </div>

    <!-- 错误态 -->
    <ErrorState
      v-if="error && !loading && !dpp"
      :show="!!error"
      :description="error"
      :loading="loading"
      @retry="retry"
    />

    <!-- 护照展示 -->
    <div v-if="dpp && !loading" class="result">
      <!-- 信任徽章 — 顶部突出展示 -->
      <van-cell-group inset class="badges" title="信任验证">
        <van-cell title="防篡改印章 (HMAC)" :value="sealValidText" :icon="sealValid ? 'passed' : 'warning'" />
        <van-cell title="eIDAS 电子签章" :value="eidasValidText" :icon="eidasValid ? 'passed' : 'warning'" />
        <van-cell title="内容完整性" :value="contentValid ? '有效' : '异常'" :icon="contentValid ? 'passed' : 'warning'" />
      </van-cell-group>

      <!-- QR 码区域 — 点击加载，避免预请求 -->
      <van-cell-group v-if="hasQrCode" inset class="qr-section" title="产品二维码">
        <view class="qr-wrap" @click="loadQR">
          <van-loading v-if="!qrLoaded && !qrError" size="24px" class="qr-loading" />
          <image
            v-else-if="qrUrl"
            :src="qrUrl"
            mode="aspectFit"
            class="qr-image"
            lazy-load
          />
          <view v-else-if="qrError" class="qr-error">
            <van-icon name="warning" size="24" color="#ff9800" />
            <div>QR 码生成失败</div>
          </view>
          <div class="qr-hint">点击加载二维码</div>
        </view>
        <van-cell
          v-if="qrUrl"
          title="扫码验证"
          label="用微信/任意扫码工具扫描上方二维码"
          :icon="qrLoaded ? 'passed' : ''"
        />
      </van-cell-group>

      <!-- 产品信息 -->
      <van-cell-group inset class="info" title="产品信息">
        <van-cell title="产品名称" :value="str(dpp.product_name)" />
        <van-cell title="物料类型" :value="str(dpp.material_type)" />
        <van-cell title="再生产料占比" :value="pct(dpp.recycled_content_pct)" />
        <van-cell title="碳足迹" :value="kg(dpp.carbon_footprint_kg)" />
        <van-cell v-if="dpp.certified" title="认证" :value="certLabel" />
        <van-cell title="批次号" :value="str(dpp.batch_no)" />
        <van-cell v-if="dpp.product_id" title="产品标识 (GTIN)" :value="str(dpp.product_id)" />
        <van-cell v-if="dpp.registry_id" title="注册编号" :value="str(dpp.registry_id)" />
      </van-cell-group>

      <!-- GB/T 24067-2024 合规元数据（有则展示） -->
      <van-cell-group v-if="hasGbt" inset class="gbt" title="GB/T 24067-2024 合规">
        <van-cell v-if="dpp.standard_version" title="标准版本" :value="str(dpp.standard_version)" />
        <van-cell v-if="dpp.boundary" title="系统边界" :value="str(dpp.boundary)" />
        <van-cell v-if="dpp.primary_data_pct != null" title="一手数据占比" :value="pct(dpp.primary_data_pct)" />
        <van-cell v-if="dpp.geo_scope" title="地理范围" :value="str(dpp.geo_scope)" />
        <van-cell v-if="dpp.temporal_scope" title="时间范围" :value="str(dpp.temporal_scope)" />
      </van-cell-group>

      <!-- 印章透明化 -->
      <van-cell-group inset class="seal" title="印章透明化">
        <van-cell title="印章算法" :label="algoLabel" />
        <van-cell v-if="dpp.seal_hash" title="HMAC 摘要" :label="shortHash(dpp.seal_hash)" />
        <van-cell v-if="dpp.eidas_seal_hash" title="eIDAS 摘要" :label="shortHash(dpp.eidas_seal_hash)" />
      </van-cell-group>

      <!-- 操作按钮 — 移动优先，大触点 -->
      <view class="actions">
        <van-button block type="primary" class="action-btn share-btn" @click="copyBatchNo">
          <van-icon name="passed" /> 复制批次号
        </van-button>
        <van-button block type="default" class="action-btn reset-btn" @click="reset">
          <van-icon name="scan" /> 扫下一个
        </van-button>
      </view>
    </div>
  </view>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { Toast, showLoadingToast, closeToast } from 'vant'
import { requestWithRetry } from '@/utils/request'
import { getDPP, verifyDPP, resolveGS1DPP } from '@/api/dpp'
import ErrorState from '@/components/ErrorState.vue'
import OfflineTip from '@/components/OfflineTip.vue'
import { useI18nStore } from '@/locale/i18n'

// 模板直接使用 t(...)（如 nav-bar 标题），setup 必须显式提供，
// 否则渲染期 _ctx.t 为 undefined 导致整页崩溃（R20 基线遗留缺陷）。
const { t } = useI18nStore()

const router = useRouter()

const manualInput = ref('')
const lastInput = ref('')
const dpp = ref(null)
const verify = ref(null)
const loading = ref(false)
const error = ref('')
const offline = ref(false)

// QR 码状态（懒加载，仅在用户点击时请求）
const qrLoaded = ref(false)
const qrError = ref(false)
const qrUrl = ref('')

const sealValid = computed(() => !!(verify.value && verify.value.seal_valid))
const eidasValid = computed(() => !!(verify.value && verify.value.eidas_valid))
const contentValid = computed(() => !!(verify.value && verify.value.content_valid))
const sealValidText = computed(() => (sealValid.value ? '有效' : '无效'))
const eidasValidText = computed(() => (eidasValid.value ? '有效' : '未配置/无效'))
const certLabel = computed(() => `${str(dpp.value && dpp.value.cert_type)} ${str(dpp.value && dpp.value.cert_no)}`)
const algoLabel = computed(() => {
  const a = (verify.value && verify.value.seal_algo) || (dpp.value && dpp.value.algo) || ''
  return a || '—'
})
const hasGbt = computed(() => {
  const d = dpp.value || {}
  return !!(d.standard_version || d.boundary || d.primary_data_pct != null || d.geo_scope || d.temporal_scope)
})
const hasQrCode = computed(() => !!(dpp.value && dpp.value.product_id && dpp.value.batch_no))

// 基础 URL：从当前环境推导，开发时代理到后端
const baseUrl = computed(() => {
  if (typeof window !== 'undefined') {
    return window.location.origin
  }
  return ''
})

function onBack() {
  router.back()
}

function isUrl(s) {
  return /^https?:\/\//i.test(s || '')
}

function onScan() {
  if (typeof wx !== 'undefined' && wx && typeof wx.scanCode === 'function') {
    wx.scanCode({
      success: (res) => loadFromInput(res.result),
      fail: () => Toast('扫码取消'),
    })
  } else {
    Toast('当前环境不支持扫码，请手动输入')
  }
}

function onManual() {
  const v = (manualInput.value || '').trim()
  if (!v) {
    Toast('请输入批次号或链接')
    return
  }
  loadFromInput(v)
}

async function loadFromInput(raw) {
  const input = (raw || '').trim()
  lastInput.value = input
  if (!input) {
    error.value = '未获取到有效输入'
    return
  }
  loading.value = true
  error.value = ''
  offline.value = false
  // 重置 QR 码状态
  qrLoaded.value = false
  qrError.value = false
  qrUrl.value = ''
  try {
    let batchNo = ''
    let dppData = null
    if (isUrl(input)) {
      const r = await resolveGS1DPP(input)
      dppData = r.dpp || null
      batchNo = r.batch_no || (r.dpp && r.dpp.batch_no) || ''
    } else {
      batchNo = input
    }
    if (!batchNo) {
      error.value = '无法从输入解析出批次号'
      return
    }
    const v = await verifyDPP(batchNo)
    if (!dppData) dppData = await getDPP(batchNo)
    dpp.value = dppData
    verify.value = v
    if (!dpp.value) error.value = '未找到该产品护照'
  } catch (e) {
    offline.value = !!(e && e.offline)
    error.value = e && e.offline ? '网络已断开，请检查网络后重试' : (e && e.message) || '查询失败，请确认批次号或链接'
  } finally {
    loading.value = false
  }
}

// 懒加载 QR 码：仅在用户点击时请求
function loadQR() {
  if (qrLoaded.value || qrError.value) return
  const batchNo = dpp.value?.batch_no
  if (!batchNo) return
  qrLoaded.value = false
  qrError.value = false
  showLoadingToast({ message: '加载中…', forbidClick: true, duration: 0 })
  requestWithRetry({ url: `/open/cert/chain/dpp/${encodeURIComponent(batchNo)}/qr` })
    .then(() => {
      // requestWithRetry 返回信封，但 QR 端点返回原始 PNG
      // 需要通过原生 fetch 获取 blob URL
      return fetch(`${baseUrl.value}/api${baseUrl.value.endsWith('/') ? '' : '/api'}/open/cert/chain/dpp/${encodeURIComponent(batchNo)}/qr`)
        .then(r => {
          if (!r.ok) throw new Error(`HTTP ${r.status}`)
          return r.blob()
        })
    })
    .then(blob => {
      qrUrl.value = URL.createObjectURL(blob)
      qrLoaded.value = true
      closeToast()
    })
    .catch(err => {
      console.error('QR load failed:', err)
      qrError.value = true
      qrLoaded.value = false
      closeToast()
    })
}

function copyBatchNo() {
  const batchNo = dpp.value?.batch_no
  if (!batchNo) return
  if (navigator.clipboard) {
    navigator.clipboard.writeText(batchNo).then(() => {
      Toast.success('批次号已复制')
    }).catch(() => {
      Toast('复制失败，请手动复制')
    })
  } else {
    // Fallback for WeChat mini-program
    if (typeof wx !== 'undefined' && wx.setClipboardData) {
      wx.setClipboardData({
        data: batchNo,
        success: () => Toast.success('批次号已复制'),
      })
    } else {
      Toast('复制功能不可用')
    }
  }
}

function retry() {
  if (lastInput.value) loadFromInput(lastInput.value)
}

function reset() {
  dpp.value = null
  verify.value = null
  error.value = ''
  manualInput.value = ''
  lastInput.value = ''
  qrLoaded.value = false
  qrError.value = false
  qrUrl.value = ''
}

function str(v) {
  return v == null || v === '' ? '—' : String(v)
}
function pct(v) {
  return v == null ? '—' : `${Number(v)}%`
}
function kg(v) {
  return v == null ? '—' : `${Number(v).toFixed(2)} kg CO₂e`
}
function shortHash(v) {
  const s = String(v || '')
  return s.length > 24 ? `${s.slice(0, 24)}…` : s
}
</script>

<style scoped>
.dpp-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding: 20rpx 0;
}
.entry {
  margin-top: 20rpx;
}
.scan-zone {
  margin: 40rpx 16rpx;
  background: #fff;
  border-radius: 16px;
  padding: 80rpx 20rpx;
  text-align: center;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.06);
  cursor: pointer;
  transition: transform 0.15s ease;
}
.scan-zone:active {
  transform: scale(0.98);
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
.loading {
  padding: 60rpx;
  text-align: center;
  color: #969799;
}
.result {
  padding-bottom: 40rpx;
}
/* QR 码区域 */
.qr-section {
  margin: 16rpx 0;
}
.qr-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 24rpx;
  background: #fafafa;
  border-radius: 12px;
  min-height: 200rpx;
  cursor: pointer;
  transition: background 0.15s ease;
}
.qr-wrap:active {
  background: #f0f0f0;
}
.qr-image {
  width: 280rpx;
  height: 280rpx;
  margin-bottom: 12rpx;
}
.qr-loading {
  margin: 40rpx 0;
}
.qr-error {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8rpx;
  color: #ff9800;
  font-size: 14px;
  padding: 40rpx;
}
.qr-hint {
  margin-top: 12rpx;
  font-size: 12px;
  color: #969799;
}
/* 操作按钮 */
.actions {
  padding: 0 16rpx;
  margin-top: 24rpx;
  display: flex;
  flex-direction: column;
  gap: 16rpx;
}
.action-btn {
  height: 88rpx !important;
  font-size: 16px !important;
  border-radius: 12px !important;
  display: flex !important;
  align-items: center;
  justify-content: center;
  gap: 8rpx;
}
.share-btn {
  background: #2e7d32 !important;
  color: #fff !important;
}
.reset-btn {
  background: #fff !important;
  color: #212121 !important;
  border: 1px solid #e0e0e0 !important;
}
</style>
