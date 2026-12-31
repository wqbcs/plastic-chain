<template>
  <div class="page-container">
    <van-nav-bar :title="t('trace.title')" :border="false" fixed />

    <!-- 扫码入口：Vant 4 没有 Scanner（那是 Vant 2 的组件，装了也不会渲染）。
         这里对齐 VerifyScan.vue 的做法——微信内用原生 wx.scanCode，浏览器环境
         老实提示「不支持扫码，请手动输入」，不画一个假取景框骗用户。 -->
    <div class="scanner-section">
      <!-- 输入框右侧的动作必须跟着输入变：空着的时候人是想「扫」，
           打了字之后人是想「查」。一个永远写「扫码」的按钮，等于把
           查询这条路从界面上抹掉——之前只能靠软键盘回车。
           按钮与输入框同处一行，而不是塞进 van-field 的 #button 具名插槽：
           插值写在具名插槽里会让模板编译器在自定义元素分支丢掉 codegen 节点
           （整页 interText 一变就编不过），这一屏的测试也正好被这个坑挡住过。 -->
      <div class="scanner-row">
        <van-field class="scanner-row__field" v-model="scanInput" :placeholder="t('trace.scan_placeholder')" clearable
          @keyup.enter="resolveScan()" />
        <van-button class="scanner-row__action" round color="var(--su-primary)" @click="resolveScan()">
          {{ hasInput ? t('trace.query') : t('trace.scan') }}
        </van-button>
      </div>
    </div>

    <!-- Result Area -->
    <ErrorBoundary :error="traceError" @retry="retryLast">
      <SkeletonLoader :loading="traceLoading" :row="8">
        <view v-if="traceResult" class="trace-result">
          <!-- Product Info Card -->
          <view class="product-info-card">
            <view class="product-header">
              <view class="product-name">{{ traceResult.product.product_name }}</view>
              <view class="product-badge badge-level-{{ traceResult.product.badge_level.toLowerCase() }}">
                {{ getBadgeLevelName(traceResult.product.badge_level) }}
              </view>
            </view>
            <van-row gutter="15" class="stats-row">
              <van-col span="6"><span class="stat-label">{{ t('trace.cycles') }}</span>{{ traceResult.product.cycles_completed }}</van-col>
              <van-col span="6"><span class="stat-label">{{ t('trace.weight') }}</span>{{ fmtKg(traceResult.product.weight_kg) }} kg</van-col>
              <van-col span="6"><span class="stat-label">{{ t('trace.material') }}</span>{{ materialLabel(traceResult.product.material_type, t) }}</van-col>
              <van-col span="6"><span class="stat-label is-primary">{{ t('trace.carbon_reduction') }}</span>{{ fmtKg(traceResult.product.carbon_reduction_kg) }}kg CO₂</van-col>
            </van-row>
          </view>

          <!-- 生产者认证区（CO-3）：徽标卡 + 工厂参观视频卡 -->
          <view
            v-if="producer && producer.certified"
            class="producer-cert-section"
          >
            <!-- 徽标卡：已认证展示，已过期灰态 -->
            <view
              class="cert-badge-card"
              :class="{ 'is-expired': producer.is_expired }"
              @click="openCertDetail"
            >
              <img
                v-if="producer.cert_logo_url && isValidMediaURL(producer.cert_logo_url)"
                :src="producer.cert_logo_url"
                class="cert-logo"
                alt="cert logo"
              />
              <view class="cert-badge-text">
                <view class="cert-title">
                  {{ producer.is_expired ? t('trace.cert_expired') : t('trace.certified') + ' · ' + producer.cert_type }}
                </view>
                <view class="cert-sub">
                  {{ producer.is_expired ? producer.cert_type + ' · ' + t('trace.cert_invalid') : t('trace.view_cert') }}
                </view>
              </view>
              <text v-if="!producer.is_expired" class="cert-arrow">›</text>
            </view>

            <!-- 该批次护照「现在还站不站得住」：溯源记录是不可变的，内容被人动过只能靠
                 重算印章发现。把这一跳直接放在溯源页上，篡改态才不用点进护照页才看得见。 -->
            <view
              v-if="passportState"
              class="passport-state"
              :class="'is-' + passportState"
              @click="openPassport"
            >
              <text class="ps-label">{{ t('trace.passport_state') }}</text>
              <text class="ps-value">{{ passportStateText }}</text>
              <text class="ps-arrow">›</text>
            </view>

            <!-- 视频卡（工厂参观）：URL 为空隐藏，非法静默降级 -->
            <view
              v-if="producer.factory_tour_url && isValidMediaURL(producer.factory_tour_url)"
              class="cert-video-card"
            >
              <video
                :src="producer.factory_tour_url"
                class="cert-video"
                controls
                playsinline
                :poster="producer.cert_logo_url || ''"
              />
            </view>
          </view>

          <!-- 认证详情弹层（P1）：字段 + 审计时间线 -->
          <view v-if="showCertDetail && producer" class="cert-detail-mask" @click="showCertDetail = false">
            <view class="cert-detail-panel" @click.stop>
              <view class="cert-detail-header">
                <text class="cert-detail-title">{{ t('trace.producer_cert') }}</text>
                <text class="cert-detail-close" @click="showCertDetail = false">{{ t('trace.close') }}</text>
              </view>
              <view class="cert-detail-body">
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.producer') }}</text>
                  <text class="value">{{ producer.name }}</text>
                </view>
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.cert_status') }}</text>
                  <text class="value">{{ producer.is_expired ? t('trace.expired') : (producer.certified ? t('trace.certified') : t('trace.not_certified')) }}</text>
                </view>
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.cert_type') }}</text>
                  <text class="value">{{ producer.cert_type || '—' }}</text>
                </view>
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.cert_no') }}</text>
                  <text class="value">{{ producer.cert_no || '—' }}</text>
                </view>
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.valid_until') }}</text>
                  <text class="value">{{ formatDate(producer.cert_expires_at) }}</text>
                </view>
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.verify_link') }}</text>
                  <text class="value cert-link">{{ producer.verify_url || '—' }}</text>
                </view>
                <!-- 认证链的下一跳：就是这个批次的数字护照。链接给了却点不动，
                     等于把「可核验」做成了装饰品。 -->
                <van-button
                  v-if="producer.verify_url"
                  block
                  size="small"
                  plain
                  type="primary"
                  class="cert-verify-btn"
                  @click="openVerifyUrl"
                >{{ t('trace.open_passport') }}</van-button>
                <view class="cert-detail-row">
                  <text class="label">{{ t('trace.tamper_hash') }}</text>
                  <text class="value cert-hash">{{ producer.payload_hash || '—' }}</text>
                </view>

                <view v-if="producer.audit_summary && producer.audit_summary.length" class="cert-audit">
                  <text class="cert-audit-title">{{ t('trace.audit_timeline') }}</text>
                  <view
                    v-for="(a, i) in producer.audit_summary"
                    :key="i"
                    class="cert-audit-item"
                  >
                    <text class="cert-audit-action">{{ auditActionLabel(a.action) }}</text>
                    <text class="cert-audit-time">{{ formatDateTime(a.created_at) }}</text>
                  </view>
                </view>
              </view>
            </view>
          </view>

          <!-- 流转时间线：Vant 4 没有 Timeline，自己画一条。
               竖线由 .tl__rail 伪元素出，圆点用实心 dot，节点里仍是 van-cell（信息结构不变）。 -->
          <view class="timeline-section">
            <view class="section-title">{{ t('trace.circulation_timeline') }}</view>
            <div v-if="traceResult.timeline && traceResult.timeline.length" class="tl">
              <div v-for="(stage, index) in traceResult.timeline" :key="index" class="tl__item">
                <span class="tl__rail" aria-hidden="true"><i class="tl__dot"></i></span>
                <van-cell
                  class="tl__cell"
                  :title="getStageLabel(stage.stage)"
                  :value="formatDateTime(stage.timestamp)"
                  :label="getStageDescription(stage)"
                  icon="calendar-o"
                />
                <!-- 时间线上出现批次号的那一刻，观众心里问的就是「这一批的护照能验吗」。
                     顺手给出这一跳，溯源叙述才闭合。 -->
                <van-button
                  v-if="stage.stage === 'PRODUCTION' && stage.batch_code"
                  size="mini"
                  plain
                  type="primary"
                  class="tl__verify"
                  @click="openPassportBatch(stage.batch_code)"
                >{{ t('trace.open_passport') }}</van-button>
              </div>
            </div>
            <van-empty v-else :description="t('trace.no_timeline')" />
          </view>

          <!-- Actions -->
          <view class="action-buttons">
            <van-button round color="var(--su-primary)" @click="generateSharePoster">{{ t('trace.share') }}</van-button>
            <van-button round type="default" color="var(--su-ground)" @click="resetTrace">{{ t('trace.reset') }}</van-button>
          </view>

          <!-- F7 分享海报：服务端持有可扫描真 QR（EN 18219 UPI + 材料真相块），
               客户端把 poster 载荷合成到 canvas type=2d（平台最优分工）。
               jsdom 下 toDataURL 为安全 no-op，导出失败仅 Toast，不阻断查询流。 -->
          <view v-if="sharePosterPayload" class="share-poster-section">
            <view class="section-title">{{ t('trace.share') }}</view>
            <SharePoster
              :data="posterData"
              ref="posterRef"
            />
          </view>
        </view>
        <TraceJourney v-else-if="!traceLoading" @mine="goMyDeliveries" />
      </SkeletonLoader>
    </ErrorBoundary>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import { verifyDPP } from '@/api/dpp'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import TraceJourney from '@/components/TraceJourney.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import SharePoster from '@/components/SharePoster/SharePoster.vue'
import { getCache, setCache } from '@/utils/cache'
import { fmtKg } from '@/utils/number'
import { materialLabel } from '@/utils/material'
import { captureError } from '@/utils/errorBoundary'
import { resolveLinkTarget } from '@/utils/linkTarget'
import { classifyScanInput } from '@/utils/dppProbe'
import { traceActionOf } from '@/utils/traceAction'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const route = useRoute()
const { t, locale } = useI18nStore()
const scanInput = ref('')
/** 输入框右侧按钮的语义开关：空 → 扫，有字 → 查。 */
const hasInput = computed(() => traceActionOf(scanInput.value) === 'query')

/** 回车与按钮共用一个入口，避免两条路径行为分叉。 */
function resolveScan() {
  if (traceActionOf(scanInput.value) === 'scan') return startScan()
  traceProduct(String(scanInput.value || '').trim())
}

/** 「查我投过的料」：溯源码印在小票/瓶身上，而单号在投递记录里——
 *  不给这条桥，学生知道有码也找不到它。 */
function goMyDeliveries() {
  router.push('/my-deliveries')
}
const traceResult = ref(getCache('trace.last', null))
const traceLoading = ref(false)
const traceError = ref(null)
const lastCode = ref('')
// CO-3 认证详情弹层开关
const showCertDetail = ref(false)

// F7 分享海报载荷（服务端可扫描 QR + UPI + 材料真相块），持久化供分享卡渲染
const sharePosterPayload = ref(null)
const posterRef = ref(null)
const posterBusy = ref(false)

// 溯源响应中的生产者认证视图（可能为空对象，统一兜底）
const producer = ref(null)


/**
 * 扫码。Vant 4 没有 Scanner 组件，浏览器也没有稳定的通用条码接口
 * （BarcodeDetector 只在部分 Chrome/Android 上可用），所以照 VerifyScan.vue 的既有口径：
 * 微信内走 wx.scanCode，其它环境明确告知「不支持扫码，请手动输入」，
 * 而不是弹一个永远黑的取景框。
 */
async function startScan() {
  if (typeof wx !== 'undefined' && wx && typeof wx.scanCode === 'function') {
    wx.scanCode({
      success: (res) => {
        const code = extractTraceCode(res.result)
        if (!code) return
        scanInput.value = code
        traceProduct(code)
      },
      fail: () => showToast(t('trace.scan_cancelled')),
    })
    return
  }
  showToast(t('verifyScan.scan_unsupported'))
}

/** 扫码结果可能是纯码，也可能是 URL（?code=xxx 或直接 /trace/xxx）。 */
function extractTraceCode(raw) {
  const s = String(raw || '').trim()
  if (!s) return ''
  const m = s.match(/[?&]code=([^&]+)/)
  if (m) return decodeURIComponent(m[1])
  return s
}

async function traceProduct(code) {
  if (!code) return
  lastCode.value = code
  traceLoading.value = true
  traceError.value = null
  try {
    // api/index.ts 的每个函数都已经 `return res.data`（见该文件 request() 注释），
    // 这里再取一次 .data 就会拿到 undefined —— 而空信封时代（data:{}）恰好不会报错，
    // 于是一直没人发现：后端起真数据的那一刻，这一页才崩。
    // 这就是「静默坏」的反面教材：错误被空数据掩盖了整整一个版本。
    const data = await api.getSourceProduct(code)
    if (!data || !data.product) {
      throw new Error('trace payload missing product')
    }
    traceResult.value = data
    producer.value = data.producer || null
    setCache('trace.last', data)
    // 不 await：护照验证是画龙点睛，不该拖慢「产品+时间线」先出现的速度。
    checkPassport()
    showToast(`${data.product.product_name} ${t('trace.load_success')}`)
  } catch (err) {
    // 批次号与溯源码是两套编码：把批次号输进溯源框，后端只会 404，用户看到的是
    // 「查询失败」—— 分不清码错了还是这批货有问题。认出来就直接带去护照页，
    // 那正是「想看这一批」的人要的东西；批次号真的不存在时，护照页也会自己说清楚。
    if (classifyScanInput(code) === 'batch') {
      traceError.value = null
      showToast(t('trace.batch_redirect'))
      router.push('/dpp-scan/' + encodeURIComponent(code))
      return
    }
    traceError.value = err
    captureError(err, { page: 'Trace', phase: 'trace', code })
    // 异常降级：保留缓存兜底数据
    showToast(t('trace.query_failed'))
  } finally {
    traceLoading.value = false
  }
}

function retryLast() {
  if (lastCode.value) {
    traceProduct(lastCode.value)
  } else {
    traceError.value = null
  }
}

// 溯源与护照是同一件事的两面：回收物从哪来是一面，这个批次的数字护照有没有被改是另一面。
// 两面互相跳得通，体验站才演示得出「可信溯源」——否则只是两张各自好看的静态页。
const passportState = ref('') // '' 未查 | valid | invalid | unknown

const passportStateText = computed(() => {
  if (passportState.value === 'valid') return t('trace.passport_valid')
  if (passportState.value === 'invalid') return t('trace.passport_invalid')
  if (passportState.value === 'unknown') return t('trace.passport_unknown')
  return ''
})

// 溯源记录本身不可变：里面那份 payload_hash 永远是签发时的值。
// 内容被人动过这件事，只有拿批次现算一遍才看得出来 —— 所以这里主动问一次护照。
async function checkPassport() {
  const batch = traceResult.value && traceResult.value.batch_no
  if (!batch) {
    passportState.value = ''
    return
  }
  try {
    const v = await verifyDPP(batch)
    // valid 由服务端把 seal/content/eIDAS 一起判过；这里只认它的结论，
    // 不自己拼「哈希相等就算过」的土逻辑。
    passportState.value = v && v.valid ? 'valid' : 'invalid'
  } catch (err) {
    passportState.value = 'unknown'
  }
}

function openPassport() {
  const batch = traceResult.value && traceResult.value.batch_no
  if (batch) openPassportBatch(batch)
}

function openPassportBatch(batch) {
  if (!batch) return
  router.push({ path: '/dpp-scan', query: { batch: String(batch) } })
}

// 生产方给的是完整 URL（可能是站内相对路径，也可能是外部核验站），交给纯函数判态，
// 不让 /trace 里再长一套 if (url.startsWith('http')) 的土办法。
function openVerifyUrl() {
  const target = resolveLinkTarget(producer.value && producer.value.verify_url)
  if (target.kind === 'internal') {
    router.push(target.href)
    return
  }
  if (target.kind === 'external') {
    window.open(target.href, '_blank', 'noopener')
    return
  }
  showToast(t('trace.verify_unavailable'))
}

// 溯源码也要能被分享：/trace?code=SL-LZ-2026-001 打开即查，不用让观众看着你手输。
// 分享卡片、二维码、聊天里贴出去的都是这一条链接。
onMounted(() => {
  const code = extractTraceCode((route && route.query && route.query.code) || '')
  if (!code) return
  scanInput.value = code
  traceProduct(code)
})

// F7 分享海报：服务端持有可扫描真 QR（EN 18219 UPI + 材料真相块），客户端把
// poster 载荷映射到 SharePoster 组件。该 computed 在 traceResult 缺失时返回空
// 对象（组件内部对 undefined 字段有默认值兜底），不会因 traceResult 未初始化而崩溃。
const posterData = computed(() => {
  const p = sharePosterPayload.value || {}
  const prod = traceResult.value && traceResult.value.product ? traceResult.value.product : {}
  return {
    nickname: p.nickname || t('trace.user_fallback'),
    carbon_kg: Number(p.carbon_reduction_kg || prod.carbon_reduction_kg || 0),
    recycles: Number(p.cycles_completed || prod.cycles_completed || 0),
    points: Number(p.points || 0),
    date: p.date || new Date().toLocaleDateString(locale.value),
  }
})

async function generateSharePoster() {
  if (!traceResult.value?.product.id) {
    showToast(t('trace.poster_failed'))
    return
  }
  // F7: actually fetch the shareable poster payload (real scannable QR +
  // EN 18219 UPI + material-truth block) instead of the old "developing" stub.
  // The server owns the verifiable QR; the client composites it onto a canvas
  // (the platform-optimal split). On export failure we still surface the QR
  // data so the share flow degrades gracefully, never silently.
  try {
    const poster = await api.generateSharePoster(traceResult.value.product.id)
    const payload = poster?.data || poster
    setCache('trace.poster.last', payload)
    // Hand the poster payload to the SharePoster component / share sheet. In a
    // mini-program runtime the canvas type=2d export (toDataURL) is wired by
    // the host page; here we persist the payload so the share card can render
    // the scannable QR + impact numbers (the 履历可分享 flywheel).
    sharePosterPayload.value = payload
  } catch (err) {
    showToast(t('trace.poster_failed'))
  }
}

function resetTrace() {
  traceResult.value = null
  scanInput.value = ''
  passportState.value = ''
}

function getStageLabel(stage) {
  const map = { RECYCLING: t('trace.stage_recycling'), PRODUCTION: t('trace.stage_production'), EXCHANGE: t('trace.stage_exchange') }
  return map[stage] || t('trace.stage_unknown')
}

function getStageDescription(stage) {
  if (stage.stage === 'RECYCLING') return `${stage.source_station || ''} | ${stage.material_type || ''}`
  if (stage.stage === 'PRODUCTION') return `${stage.merchant_name || ''} | ${stage.batch_code || ''}`
  return `${stage.pickup_point || ''}`
}

function getBadgeLevelName(level) {
  const names = { BRONZE: t('trace.badge_bronze'), SILVER: t('trace.badge_silver'), GOLD: t('trace.badge_gold'), DIAMOND: t('trace.badge_diamond') }
  return names[level] || t('trace.badge_unknown')
}

function formatDateTime(dateString) {
  if (!dateString) return ''
  return new Date(dateString).toLocaleString('zh-CN')
}

// ===== CO-3 生产者认证区辅助 =====

// isValidMediaURL：仅放行 http/https，用于视频/徽标 URL 静默降级（非法则隐藏）。
function isValidMediaURL(url) {
  if (!url || typeof url !== 'string') return false
  return /^https?:\/\//i.test(url.trim())
}

// openCertDetail：打开认证详情弹层（仅已认证可点）。
function openCertDetail() {
  if (!producer.value || !producer.value.certified) return
  showCertDetail.value = true
}

// auditActionLabel：审计动作中文映射。
function auditActionLabel(action) {
  const map = { MARK: t('trace.audit_mark'), REVOKE: t('trace.audit_revoke'), UPDATE: t('trace.audit_update') }
  return map[action] || t('trace.audit_unknown')
}

// formatDate：认证有效期展示（空视为长期有效）。
function formatDate(dateString) {
  if (!dateString) return t('trace.valid_permanent')
  const d = new Date(dateString)
  if (isNaN(d.getTime())) return t('trace.valid_permanent')
  return d.toLocaleDateString('zh-CN')
}
</script>

<style scoped>.page-container { min-height: 100vh; background: var(--su-ground); padding-top: 48px; padding-bottom: 80px; }.scanner-section { position: sticky; top: 48px; z-index: 100; background: var(--su-surface); padding: 10px; margin: 10px 12px; border-radius: var(--su-radius-card); box-shadow: var(--su-shadow); }.scanner-row { display: flex; align-items: center; gap: 8px; }
.scanner-row__field { flex: 1 1 auto; min-width: 0; padding: 6px 8px; background: var(--su-ground); border-radius: 999px; }
.scanner-row__action { flex: 0 0 auto; height: 34px; padding: 0 18px; font-size: 13px; }
.trace-result { padding: 10px; }.product-info-card { background: var(--su-surface); border-radius: var(--su-radius-card); padding: 20px; margin: 10px; box-shadow: var(--su-shadow); .product-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 15px; .product-name { font-size: 18px; font-weight: bold; color: var(--su-text-1); line-height: 1.4; }.product-badge { padding: 6px 16px; border-radius: 20px; font-size: 13px; font-weight: 500; color: white; }.badge-level-bronze { background: #9E7D6A; }.badge-level-silver { background: #C0C0C0; color: var(--su-text-1); }.badge-level-gold { background: var(--su-accent); color: var(--su-text-1); } } } .timeline-section { background: var(--su-surface); border-radius: var(--su-radius-card); padding: 15px; margin: 10px; box-shadow: var(--su-shadow); .section-title { font-size: 16px; font-weight: bold; color: var(--su-text-1); margin: 15px 10px 10px; padding-left: 10px; border-left: 4px solid var(--su-primary); } }

/* ===== F7 分享海报 ===== */
.share-poster-section {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 15px;
  margin: 10px;
  box-shadow: var(--su-shadow);
}
.share-poster-section .section-title {
  font-size: 16px;
  font-weight: bold;
  color: var(--su-text-1);
  margin: 0 0 10px;
  padding-left: 10px;
  border-left: 4px solid var(--su-primary);
}

/* ===== 流转时间线（自绘，Vant 4 无 Timeline） ===== */
.tl {
  display: flex;
  flex-direction: column;
  margin-top: 10px;
}
.tl__item {
  position: relative;
  display: flex;
  gap: 10px;
  padding-left: 4px;
}
/* 竖线画在轨道上，最后一个节点不画，避免尾巴悬空 */
.tl__rail {
  position: relative;
  width: 16px;
  flex: none;
  display: flex;
  justify-content: center;
}
.tl__rail::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  width: 2px;
  background: var(--su-line);
}
.tl__item:first-child .tl__rail::before {
  top: 18px;
}
.tl__item:last-child .tl__rail::before {
  bottom: calc(100% - 18px);
}
.tl__dot {
  position: relative;
  z-index: 1;
  width: 9px;
  height: 9px;
  margin-top: 14px;
  border-radius: 50%;
  background: var(--su-primary);
  box-shadow: 0 0 0 3px var(--su-primary-tint);
}
.tl__cell {
  flex: 1;
  min-width: 0;
  padding-left: 0;
}
.tl__cell .van-cell__icon {
  color: var(--su-primary);
}

/* 时间线节点上的「打开数字护照」小按钮：只给生产节点，别把整条时间线变成按钮墙 */
.tl__verify {
  margin: 2px 0 0 26px;
}

/* 统计标签：原来是 van-label（Vant 4 无此组件，等于什么都没渲染） */
.stat-label {
  display: block;
  font-size: 12px;
  color: var(--su-text-2);
  margin-bottom: 2px;
}
.stat-label.is-primary {
  color: var(--su-primary);
  font-weight: 600;
}

/* ===== CO-3 生产者认证区 ===== */
.producer-cert-section { margin: 10px; }

/* 批次护照状态条：有效=绿、被改动过=红、查不到=灰。点它进护照页看细节。 */
.passport-state {
  display: flex; align-items: center; gap: 8px; margin-top: 8px;
  padding: 10px 14px; border-radius: var(--su-radius-card);
  background: var(--su-surface); box-shadow: var(--su-shadow);
  border-left: 3px solid var(--su-line);
  .ps-label { font-size: 13px; color: var(--su-text-2); flex-shrink: 0; }
  .ps-value { flex: 1; font-size: 13px; color: var(--su-text-1); }
  .ps-arrow { color: var(--su-text-3); font-size: 16px; }
  &.is-valid { border-left-color: #2E7D32; .ps-value { color: #2E7D32; } }
  &.is-invalid { border-left-color: #C62828; .ps-value { color: #C62828; font-weight: 600; } }
  &.is-unknown { border-left-color: #9E9E9E; .ps-value { color: var(--su-text-2); } }
}

.cert-badge-card {
  display: flex; align-items: center; background: linear-gradient(135deg, var(--su-primary-tint) 0%, #DCE9DE 100%);
  border-radius: var(--su-radius-card); padding: 14px 16px; box-shadow: var(--su-shadow);
  &.is-expired { background: linear-gradient(135deg, var(--su-ground) 0%, var(--su-line) 100%); box-shadow: var(--su-shadow); }
  .cert-logo { width: 44px; height: 44px; border-radius: 8px; margin-right: 12px; background: var(--su-surface); flex-shrink: 0; object-fit: contain; }
  .cert-badge-text { flex: 1; min-width: 0; .cert-title { font-size: 15px; font-weight: bold; color: var(--su-primary); }
    .is-expired & .cert-title { color: var(--su-text-2); }
    .cert-sub { font-size: 12px; color: var(--su-primary); margin-top: 2px; }
    .is-expired & .cert-sub { color: var(--su-text-3); } }
  .cert-arrow { font-size: 22px; color: var(--su-primary); margin-left: 8px; }
  .is-expired & .cert-arrow { color: var(--su-text-3); } }
.cert-video-card {
  margin-top: 10px; background: #000; border-radius: 12px; overflow: hidden;
  box-shadow: 0 2px 8px rgba(0,0,0,0.12);
  .cert-video { width: 100%; display: block; height: 210px; } }

.cert-detail-mask {
  position: fixed; left: 0; right: 0; top: 0; bottom: 0; background: rgba(0,0,0,0.45);
  display: flex; align-items: flex-end; z-index: 999;
  .cert-detail-panel {
    width: 100%; background: var(--su-surface); border-radius: 16px 16px 0 0; padding: 18px 18px 28px;
    max-height: 80vh; overflow-y: auto;
    .cert-detail-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;
      .cert-detail-title { font-size: 17px; font-weight: bold; color: var(--su-text-1); }
      .cert-detail-close { font-size: 14px; color: var(--su-primary); } }
    .cert-detail-row { display: flex; padding: 8px 0; border-bottom: 1px solid var(--su-line);
      .label { width: 84px; color: var(--su-text-2); font-size: 13px; flex-shrink: 0; }
      .value { flex: 1; color: var(--su-text-1); font-size: 13px; word-break: break-all; }
      .cert-link { color: #1565c0; }
      .cert-hash { font-family: monospace; font-size: 11px; color: var(--su-text-2); } }
    .cert-verify-btn { margin-top: 12px; }
    .cert-audit { margin-top: 14px;
      .cert-audit-title { font-size: 14px; font-weight: bold; color: var(--su-text-1); display: block; margin-bottom: 8px; }
      .cert-audit-item { display: flex; justify-content: space-between; padding: 6px 0; font-size: 13px;
        .cert-audit-action { color: var(--su-primary); }
        .cert-audit-time { color: var(--su-text-3); } } } }
}</style>
