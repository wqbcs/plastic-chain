<template>
  <van-nav-bar :title="t('dpp.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="dpp-page">
    <OfflineTip :show="offline" />

    <!-- 入口：扫码 / 手动输入 -->
    <view v-if="!dpp && !loading && !error" class="entry">
      <view class="scan-zone" @click="onScan">
        <van-icon name="scan" size="72" class="scan-icon" />
        <div class="scan-hint">{{ t('dpp.scan_hint') }}</div>
        <div class="scan-sub">{{ t('dpp.scan_sub') }}</div>
      </view>
      <van-cell-group inset class="manual">
        <van-field
          v-model="manualInput"
          :label="t('dpp.batch_label')"
          :placeholder="t('dpp.batch_placeholder')"
          :border="false"
        />
        <van-button size="small" type="primary" plain class="manual-btn" @click="onManual">
          {{ t('dpp.query') }}
        </van-button>
      </van-cell-group>
    </view>

    <!-- 加载态 -->
    <div v-if="loading" class="loading">
      <van-loading size="24px" vertical>{{ t('dpp.loading') }}</van-loading>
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
      <van-cell-group inset class="badges" :title="t('dpp.trust_verify')">
        <van-cell :title="t('dpp.hmac_seal')" :value="sealValidText" :icon="sealValid ? 'passed' : 'warning'" />
        <van-cell :title="t('dpp.eidas_seal')" :value="eidasValidText" :icon="eidasValid ? 'passed' : 'warning'" />
        <van-cell :title="t('dpp.content_integrity')" :value="contentValid ? t('dpp.valid') : t('dpp.invalid')" :icon="contentValid ? 'passed' : 'warning'" />
      </van-cell-group>

      <!-- 对外可验证（ADR-032）：这份凭证把可离线核验的证据一起带走了，
           第三方拿公钥就能自己核，不必先相信平台。没有签名就如实说
           「仅平台可验（历史记录）」，绝不补造一个签名。 -->
      <van-cell-group inset class="offline-verify" :title="t('dpp.offline_verify')">
        <van-cell
          :title="t('dpp.signature_algo')"
          :value="sig.present ? str(sig.algo) : t('dpp.signature_absent')"
          :icon="sig.present ? 'passed' : 'warning'"
        />
        <van-cell v-if="sig.kid" :title="t('dpp.signature_kid')" :value="str(sig.kid)" />
        <van-cell
          :title="t('dpp.verifiable_by')"
          :value="sig.present ? t('dpp.verifiable_anyone') : absentCopy.value"
          :label="sig.present ? jwksDisplayUrl : absentCopy.label"
          :icon="sig.present ? 'passed' : absentCopy.icon"
        />
        <van-cell
          v-if="sig.present"
          :title="t('dpp.local_verify')"
          :value="localVerifyText"
          :icon="localVerifyIcon"
          :label="localVerify.detail"
          clickable
          @click="runLocalVerify"
        />
          <van-cell
            v-if="signatureConflict"
            :title="t('dpp.sign_conflict')"
            :label="t('dpp.sign_conflict_hint')"
            icon="warning"
          />
      </van-cell-group>

      <!-- QR 码区域 — 点击加载，避免预请求 -->
      <van-cell-group v-if="hasQrCode" inset class="qr-section" :title="t('dpp.product_qr')">
        <view class="qr-wrap" @click="loadQR">
          <van-loading v-if="!qrLoaded && !qrError" size="24px" class="qr-loading" />
          <img
            v-else-if="qrUrl"
            :src="qrUrl"
            class="qr-image"
            alt="QR"
          />
          <view v-else-if="qrError" class="qr-error">
            <van-icon name="warning" size="24" color="var(--su-accent)" />
            <div>{{ t('dpp.qr_gen_failed') }}</div>
          </view>
          <div v-if="!qrError" class="qr-hint">{{ t('dpp.click_load_qr') }}</div>
        </view>
        <van-cell
          v-if="qrUrl"
          :title="t('dpp.scan_verify')"
          :label="t('dpp.scan_hint2')"
          :icon="qrLoaded ? 'passed' : ''"
        />
      </van-cell-group>

      <!-- 产品信息 -->
      <van-cell-group inset class="info" :title="t('dpp.product_info')">
        <van-cell :title="t('dpp.product_name')" :value="str(dpp.product_name)" />
        <van-cell :title="t('dpp.material_type')" :value="str(dpp.material_type)" />
        <van-cell :title="t('dpp.recycled_content')" :value="pct(dpp.recycled_content_pct)" />
        <van-cell :title="t('dpp.carbon_footprint')" :value="kg(dpp.carbon_footprint_kg)" />
        <!-- 护照上写了证书号，就该点得进那一张证书。三条线（护照/证书/溯源）
             互相跳得通，才叫一个能自证的系统，而不是三张互不相识的页面。 -->
        <van-cell
          v-if="dpp.certified"
          :title="t('dpp.certified')"
          :value="certLabel"
          :is-link="!!dpp.cert_no"
          @click="openCertificate"
        />
        <van-cell :title="t('dpp.batch_no')" :value="str(dpp.batch_no)" />
        <van-cell v-if="dpp.product_id" :title="t('dpp.product_id')" :value="str(dpp.product_id)" />
        <van-cell v-if="dpp.registry_id" :title="t('dpp.registry_id')" :value="str(dpp.registry_id)" />
      </van-cell-group>

      <!-- GB/T 24067-2024 合规元数据（有则展示） -->
      <van-cell-group v-if="hasGbt" inset class="gbt" :title="t('dpp.gbt_compliance')">
        <van-cell v-if="dpp.standard_version" :title="t('dpp.standard_version')" :value="str(dpp.standard_version)" />
        <van-cell v-if="dpp.boundary" :title="t('dpp.system_boundary')" :value="str(dpp.boundary)" />
        <van-cell v-if="dpp.primary_data_pct != null" :title="t('dpp.primary_data_pct')" :value="pct(dpp.primary_data_pct)" />
        <van-cell v-if="dpp.geo_scope" :title="t('dpp.geo_scope')" :value="str(dpp.geo_scope)" />
        <van-cell v-if="dpp.temporal_scope" :title="t('dpp.temporal_scope')" :value="str(dpp.temporal_scope)" />
      </van-cell-group>

      <!-- 印章透明化 -->
      <van-cell-group inset class="seal" :title="t('dpp.seal_transparency')">
        <van-cell :title="t('dpp.seal_algo')" :label="algoLabel" />
        <van-cell v-if="dpp.seal_hash" :title="t('dpp.hmac_digest')" :label="shortHash(dpp.seal_hash)" />
        <van-cell v-if="dpp.eidas_seal_hash" :title="t('dpp.eidas_digest')" :label="shortHash(dpp.eidas_seal_hash)" />
      </van-cell-group>

      <!-- 操作按钮 — 移动优先，大触点 -->
      <view class="actions">
        <van-button block type="primary" class="action-btn share-btn" @click="copyBatchNo">
          <van-icon name="passed" /> {{ t('dpp.copy_batch_no') }}
        </van-button>
        <van-button block type="default" class="action-btn reset-btn" @click="reset">
          <van-icon name="scan" /> {{ t('dpp.scan_next') }}
        </van-button>
      </view>
    </div>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { showLoadingToast, closeToast, showToast, showSuccessToast } from 'vant'
import { requestWithRetry } from '@/utils/request'
import { userFacingError } from '@/utils/apiFailure'
import { getDPP, verifyDPP, resolveGS1DPP } from '@/api/dpp'
import { signatureState } from '@/utils/dppProbe'
import { fetchJwks, resolveJwksUrl, verifySignatureLocal } from '@/utils/dppVerifyClient'
import ErrorState from '@/components/ErrorState.vue'
import OfflineTip from '@/components/OfflineTip.vue'
import { useI18nStore } from '@/locale/i18n'

// 模板直接使用 t(...)（如 nav-bar 标题），setup 必须显式提供，
// 否则渲染期 _ctx.t 为 undefined 导致整页崩溃（R20 基线遗留缺陷）。
const { t } = useI18nStore()

const router = useRouter()
const route = useRoute()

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
// 对外签名（ADR-032）：只陈述事实（带没带、算法、kid、公钥在哪），
// 不在这里下「已验证」的结论 —— 前端验 Ed25519 依赖 WebCrypto，
// 旧 WebView 静默失败就会变成「盖了绿章但没人验过」。详见 utils/dppProbe.js。
const sig = computed(() => signatureState(verify.value))

// 没有对外签名时，「为什么没有」有几种完全不同的原因，不能共用一句话：
//   absent        → 这份记录签发在双签上线前，历史事实，护照本身没问题；
//   not_configured→ 这套部署没配签名密钥，是**部署缺口**，不怪护照；
//   unknown_kid   → 签名在，但本平台的公钥集里没有对应 kid，材料缺了。
// 原来三种都落进「仅平台可验（签发于双签上线前）」，等于把部署缺口说成历史属性。
const absentCopy = computed(() => {
  const s = sig.value.state
  if (s === 'not_configured') {
    return { value: t('dpp.signature_not_configured'), label: t('dpp.signature_not_configured_hint'), icon: 'warning' }
  }
  if (s === 'unknown_kid') {
    return { value: t('dpp.signature_unknown_kid'), label: t('dpp.signature_unknown_kid_hint'), icon: 'warning' }
  }
  return { value: t('dpp.verifiable_platform_only'), label: '', icon: 'warning' }
})

// 本机验签（ADR-032 的闭环）：拿公钥在自己设备上算一遍，不向平台要结论。
// 四态分开是为了不把「这台机器不支持」说成「验不过」，更不说成「通过」。
const localVerify = ref({ status: 'idle', detail: '' })
const localVerifyText = computed(() => {
  const s = localVerify.value.status
  if (s === 'running') return t('dpp.local_verify_running')
  if (s === 'valid') return t('dpp.local_verify_ok')
  if (s === 'invalid') return t('dpp.local_verify_bad')
  if (s === 'unsupported_env') return t('dpp.local_verify_unsupported')
  if (s === 'unknown_kid' || s === 'fetch_failed') return t('dpp.local_verify_nokey')
  return t('dpp.local_verify_tap')
})
const localVerifyIcon = computed(() => {
  const s = localVerify.value.status
  if (s === 'valid') return 'passed'
  if (s === 'invalid') return 'close'
  if (s === 'unsupported_env' || s === 'unknown_kid' || s === 'fetch_failed') return 'warning'
  return 'info-o'
})

async function runLocalVerify() {
  if (localVerify.value.status === 'running') return
  localVerify.value = { status: 'running', detail: '' }
  try {
    const jwks = await fetchJwks()
    localVerify.value = await verifySignatureLocal(verify.value && verify.value.dpp, sig.value.signature, jwks)
  } catch (e) {
    // 取不到公钥是「缺材料」，不等于签名坏 —— 说清楚，别让用户以为护照有问题
    localVerify.value = { status: 'fetch_failed', detail: '' }
  }
}
// 两个验签器结论打架，比「验不过」更值得警惕：它说明**其中一边的口径/产物过期了**。
// 真实场景：前端打包产物里的签名口径没跟着 shared core 重建，于是本机验不过、
// 后端说 valid —— 用户只会以为护照有问题。把矛盾摆出来，才有人去修发布。
const signatureConflict = computed(() => {
  const backend = (verify.value && verify.value.signature_state) || ''
  const local = localVerify.value.status
  if (local !== 'valid' && local !== 'invalid') return false // 缺材料/环境不支持：无可比
  if (backend === 'invalid' && local === 'valid') return true
  if (backend === 'valid' && local === 'invalid') return true
  return false
})

const sealValidText = computed(() => (sealValid.value ? t('dpp.valid') : t('dpp.invalid')))
// eIDAS 是三层校验里唯一需要外部证书体系的一层：演示/离线环境根本不签发，
// 后端会回 eidas_status='absent'。旧文案把它和「印章错」并成「未配置/无效」，
// 看的人会误判成护照有问题 —— 三态分开：通过 / 明确未应用 / 判失败。
const eidasValidText = computed(() => {
  if (eidasValid.value) return t('dpp.valid')
  const status = (verify.value && verify.value.eidas_status) || ''
  if (status === 'absent' || status === 'indeterminate') return t('dpp.not_applied')
  return t('dpp.invalid')
})

// 展示给用户看的公钥地址必须是**能直接打开**的绝对地址。
// 原来这里显示的是 core 里的路径常量（/open/.well-known/dpp-keys.json）——
// 真后端的这份公钥挂在 /api/v1 下，照着页面上的路径去打开会 404，
// 而第三方恰恰是照着这行字去取公钥的。
const jwksDisplayUrl = computed(() => {
  const apiBase = import.meta.env.VITE_API_BASE_URL || '/api/v1'
  const path = resolveJwksUrl(apiBase)
  try {
    return new URL(path, window.location.href).href
  } catch {
    return path
  }
})

const certLabel = computed(() => `${str(dpp.value && dpp.value.cert_type)} ${str(dpp.value && dpp.value.cert_no)}`)

// 护照 → 证书：证书号是真字段，点进去就该看到那一张证书的减碳量与签发对象。
// 没有 cert_no 的老数据不跳（is-link 也随之关掉），避免点了没反应。
function openCertificate() {
  const no = dpp.value && dpp.value.cert_no
  if (!no) return
  router.push(`/certificate/${encodeURIComponent(no)}`)
}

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
      fail: () => showToast(t('dpp.scan_cancelled')),
    })
  } else {
    showToast(t('dpp.scan_unsupported'))
  }
}

function onManual() {
  const v = (manualInput.value || '').trim()
  if (!v) {
    showToast(t('dpp.enter_batch'))
    return
  }
  loadFromInput(v)
}

// 演示/分享要能「一条链接直达护照」。旧版打开是一张空入口，讲解人得当场手输批次号。
// 支持 /dpp-scan?batch=SL2026PET001 与 /dpp-scan/SL2026PET001 两种写法。
onMounted(() => {
  const prefill = (route && (route.query?.batch || route.params?.batch)) || ''
  const v = String(prefill).trim()
  if (!v) return
  manualInput.value = v
  loadFromInput(v)
})

async function loadFromInput(raw) {
  const input = (raw || '').trim()
  lastInput.value = input
  if (!input) {
    error.value = t('dpp.no_valid_input')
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
      error.value = t('dpp.parse_batch_failed')
      return
    }
    const v = await verifyDPP(batchNo)
    if (!dppData) dppData = await getDPP(batchNo)
    dpp.value = dppData
    verify.value = v
    if (!dpp.value) error.value = t('dpp.no_dpp_data')
  } catch (e) {
    offline.value = !!(e && e.offline)
    // 失败原因必须分清：服务不可用、查无此批、输入写错是三件不同的事。
    // 早前这里直接甩 e.message，接口一挂页面上就写「request failed」（英文原文）。
    error.value = userFacingError(e, t, 'dpp.query_failed', { notFound: 'dpp.no_dpp_data' })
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
  showLoadingToast({ message: t('common.loading'), forbidClick: true, duration: 0 })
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
      showSuccessToast(t('dpp.batch_copied'))
    }).catch(() => {
      showToast(t('dpp.copy_failed'))
    })
  } else {
    // Fallback for WeChat mini-program
    if (typeof wx !== 'undefined' && wx.setClipboardData) {
      wx.setClipboardData({
        data: batchNo,
        success: () => showSuccessToast(t('dpp.batch_copied')),
      })
    } else {
      showToast(t('dpp.copy_unavailable'))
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
  background: var(--su-ground);
  padding: 10px 0;
}
.entry {
  margin-top: 10px;
}
.scan-zone {
  margin: 20px 16px;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 40px 16px;
  text-align: center;
  box-shadow: var(--su-shadow);
  cursor: pointer;
  transition: transform 0.15s ease;
}
.scan-zone:active {
  transform: scale(0.98);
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
.loading {
  padding: 30px;
  text-align: center;
  color: var(--su-text-3);
}
.result {
  padding-bottom: 20px;
}
/* QR 码区域 */
.qr-section {
  margin: 8px 0;
}
.qr-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 12px;
  background: var(--su-ground);
  border-radius: var(--su-radius-btn);
  min-height: 100px;
  cursor: pointer;
  transition: background 0.15s ease;
}
.qr-wrap:active {
  background: var(--su-line);
}
.qr-image {
  width: 140px;
  height: 140px;
  object-fit: contain;
  margin-bottom: 6px;
}
.qr-loading {
  margin: 20px 0;
}
.qr-error {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  color: var(--su-accent);
  font-size: 14px;
  padding: 20px;
}
.qr-hint {
  margin-top: 6px;
  font-size: 12px;
  /* 12px 的浅灰在白底只有 2.24:1，实测不达 4.5:1；用二级文字色 */
  color: var(--su-text-2);
}
/* 操作按钮 */
.actions {
  padding: 0 16px;
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.action-btn {
  height: 44px !important;
  font-size: 16px !important;
  border-radius: var(--su-radius-btn) !important;
  display: flex !important;
  align-items: center;
  justify-content: center;
  gap: 4px;
}
.share-btn {
  background: var(--su-primary) !important;
  color: #fff !important;
}
.reset-btn {
  background: var(--su-surface) !important;
  color: var(--su-text-1) !important;
  border: 1px solid var(--su-line) !important;
}
</style>
