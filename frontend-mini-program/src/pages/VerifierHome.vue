<template>
  <view class="verifier-page">
    <!-- 头部：这是工具页不是品牌页。原来 40px 上留白 + 52px 徽标 + slogan 吃掉近三成
         首屏，而站在门口的人只需要知道「我是谁、能不能干活」。压成一条细头栏。 -->
    <header class="v-brand">
      <view class="v-brand-logo">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="#1F4D33" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z" />
          <path d="M9 12l2 2 4-4" />
        </svg>
      </view>
      <div class="v-brand-title">{{ t('verifierHome.title') }}</div>
    </header>

    <!-- 未登录：登录表单 -->
    <view v-if="!store.isLoggedIn()" class="v-card">
      <div class="v-card-title">{{ t('verifierHome.title') }}</div>
      <div class="v-card-sub">{{ t('verifierHome.subtitle') }}</div>
      <div class="v-divider"></div>

      <label class="v-field-label">{{ t('verifierHome.phone_label') }}</label>
      <div class="v-input">
        <van-icon name="phone-o" class="v-input-icon" />
        <input
          v-model="phone"
          type="tel"
          class="v-input-el"
          :placeholder="t('verifierHome.phone_placeholder')"
          placeholder-class="v-input-ph"
        />
      </div>

      <label class="v-field-label">{{ t('verifierHome.password_label') }}</label>
      <div class="v-input">
        <van-icon name="lock" class="v-input-icon" />
        <input
          v-model="password"
          :type="showPwd ? 'text' : 'password'"
          class="v-input-el"
          :placeholder="t('verifierHome.password_placeholder')"
          placeholder-class="v-input-ph"
        />
        <van-icon
          :name="showPwd ? 'closed-eye' : 'eye-o'"
          class="v-input-eye"
          @click="showPwd = !showPwd"
        />
      </div>

      <van-button
        round
        block
        color="var(--su-primary)"
        class="v-login-btn"
        :loading="store.loading"
        @click="onLogin"
      >
        {{ t('verifierHome.login') }}
      </van-button>
      <div class="v-note">{{ t('verifierHome.note') }}</div>
    </view>

    <!-- 已登录：功能入口 -->
    <template v-else>
      <view class="v-welcome">
        <div class="v-welcome-row">
          <span class="v-welcome-label">{{ t('verifierHome.role_label') }}</span>
          <span class="v-welcome-value">{{ roleLabel }}</span>
        </div>
        <div v-if="lastVerifyText" class="v-welcome-recent">{{ lastVerifyText }}</div>
        <view class="v-welcome-logout" @click="onLogout">{{ t('verifierHome.logout') }}</view>
      </view>

      <!-- 点位已停用：登录照样放行（存量订单必须能结清），但必须在这一屏就把
           「不要收新料」说清楚。后台停用只是把 C 端入口关掉，线下的人是看不到
           后台那一列的；不给这行提示，停用就只是一个后台标签。 -->
      <view v-if="store.recoveryPointStatus === 'INACTIVE'" class="v-inactive">
        <van-icon name="warning-o" size="18" />
        <view class="v-inactive-text">
          <div class="v-inactive-title">{{ t('verifierHome.point_inactive_title') }}</div>
          <div class="v-inactive-sub">{{ t('verifierHome.point_inactive_sub') }}</div>
        </view>
      </view>

      <!-- 入口：由 2×2 等权卡改成「按频率排序的纵向行」。
           原来四张卡视觉权重完全一致，最高频的扫码核验没有任何优先待遇，
           而真正要抢眼的队列深度反而藏在二级页里 —— 站在强光下的人得先做一遍
           视觉搜索再精准点选。行高 ≥84px 是按戴薄手套的触控精度留的。 -->
      <section class="action-list">
        <div class="action-row scan" @click="goScan">
          <van-icon name="scan" size="26" class="action-icon" />
          <view class="action-text">
            <div class="action-name">{{ t('verifierHome.action_scan') }}</div>
            <div class="action-desc">{{ t('verifierHome.action_scan_desc') }}</div>
          </view>
          <van-icon name="arrow" size="14" class="action-arrow" />
        </div>
        <div class="action-row" @click="goStock">
          <van-icon name="add-o" size="26" class="action-icon" />
          <view class="action-text">
            <div class="action-name">{{ t('verifierHome.action_stock') }}</div>
            <div class="action-desc">{{ t('verifierHome.action_stock_desc') }}</div>
          </view>
          <van-icon name="arrow" size="14" class="action-arrow" />
        </div>
        <div class="action-row" @click="goPending">
          <van-icon name="orders-o" size="26" class="action-icon" />
          <view class="action-text">
            <div class="action-name">{{ t('verifierHome.action_pending') }}</div>
            <div class="action-desc">{{ t('verifierHome.action_pending_desc') }}</div>
          </view>
          <!-- 队列深度是这一屏唯一会变的数：能不能歇口气，看他一眼就知道，
               不必点进二级页。0 单时整行弱化，不挂「0」这种噪音。 -->
          <span v-if="pendingTotal > 0" class="pending-badge">{{ pendingBadgeText }}</span>
          <van-icon name="arrow" size="14" class="action-arrow" />
        </div>
        <!-- 异常上报是低频动作，原先是全屏唯一暖色（强调橙），在强光下比扫码还醒目。
             警示色留给「真有异常待处理」的状态，入口本身用中性灰。 -->
        <div class="action-row" @click="goReport">
          <van-icon name="warning-o" size="26" class="action-icon" />
          <view class="action-text">
            <div class="action-name">{{ t('verifierHome.action_report') }}</div>
            <div class="action-desc">{{ t('verifierHome.action_report_desc') }}</div>
          </view>
          <van-icon name="arrow" size="14" class="action-arrow" />
        </div>
      </section>

      <!-- 主操作固定贴底：单手拎秤时拇指自然活动区就在这里。 -->
      <div ref="scanBarEl" class="v-scan-bar">
        <van-button
          round
          block
          color="var(--su-primary)"
          class="v-scan-btn"
          icon="scan"
          @click="goScan"
        >
          {{ t('verifierHome.action_scan') }}
        </van-button>
      </div>
    </template>

    <!-- 公共核验：不需要账号，也不是核验员的主流程。
         它是给「想看一眼这批料到底真不真」的外人（评审、监管、收货方）准备的兜底通道，
         所以放在页尾、标题按小节降级，而不是和扫码抢首屏。 -->
    <view class="v-card v-probe">
      <div class="v-probe-title">{{ t('verifierHome.probe_title') }}</div>
      <div class="v-probe-sub">{{ t('verifierHome.probe_sub') }}</div>

      <div class="v-probe-row">
        <div class="v-input v-probe-input">
          <van-icon name="qr" class="v-input-icon" />
          <input
            v-model="probeBatch"
            class="v-input-el"
            :placeholder="t('verifierHome.probe_placeholder')"
            placeholder-class="v-input-ph"
          />
        </div>
        <van-button
          round
          plain
          color="var(--su-primary)"
          class="v-probe-btn"
          :loading="probeState === 'loading'"
          @click="onProbe"
        >
          {{ t('verifierHome.probe_action') }}
        </van-button>
      </div>

      <!-- 结果区状态用数组 class，不用静态 class + :class 混写 -->
      <div v-if="probeMeta.via" class="v-probe-via">
        {{ t('verifierHome.probe_via_trace', { code: probeMeta.via, batch: probeMeta.batch }) }}
      </div>
      <div v-if="probeState === 'valid' || probeState === 'invalid'" :class="['v-probe-result', probeState]">
        <div class="v-probe-verdict">{{ probeVerdictText }}</div>
        <div class="v-probe-facts">
          <span>{{ t('verifierHome.probe_seal') }}：{{ sealText }}</span>
          <span>{{ t('verifierHome.probe_content') }}：{{ contentText }}</span>
          <span>{{ t('dpp.offline_verify') }}：{{ sigText }}</span>
        </div>
        <div v-if="probeMeta.algo" class="v-probe-algo">{{ probeMeta.algo }}</div>
        <!-- 第三方可验的那一层：核验员可以当场自己算，不必相信平台这次的返回值 -->
        <div class="v-probe-local">
          <span v-if="probeSig.present" class="v-probe-local-btn" @click="onProbeLocalVerify">{{ localText }}</span>
          <span v-else class="v-probe-local-note">{{ probeAbsentText }}</span>
        </div>
      </div>
      <div v-else-if="probeState === 'no_batch'" class="v-probe-result unknown">
        <div class="v-probe-verdict">{{ t('verifierHome.probe_trace_no_batch') }}</div>
      </div>
      <div v-else-if="probeState === 'unknown'" class="v-probe-result unknown">
        <div class="v-probe-verdict">{{ probeUnknownText }}</div>
      </div>

      <div v-if="probeState === 'valid' || probeState === 'invalid'" class="v-probe-links">
        <span class="v-probe-link" @click="openPassport">{{ t('verifierHome.probe_open_passport') }}</span>
        <span class="v-probe-link" @click="openTrace">{{ t('verifierHome.probe_open_trace') }}</span>
      </div>
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { useI18nStore } from '@/locale/i18n'
import { verifyDPP } from '@/api/dpp'
import { listPendingOrders } from '@/api/verifier'
import api from '@/api'
import {
  normalizeBatch,
  probeVerdict,
  probeDetail,
  classifyScanInput,
  batchFromTrace,
  signatureState,
} from '@/utils/dppProbe'
import { fetchJwks, verifySignatureLocal } from '@/utils/dppVerifyClient'

const router = useRouter()
const store = useVerifierStore()
const { t } = useI18nStore()
const phone = ref('')
const password = ref('')
const showPwd = ref(false)

const roleLabel = computed(() =>
  store.role === 'manager' ? t('verifierHome.role_manager') : store.role || '-'
)

/** 待核验单数。只取 total，不拉整页列表：这是首屏的一个数字，不是资料列表。 */
const pendingTotal = ref(0)
/** 超过 99 就写 99+：徽标是胶囊不是定宽圆，两位数自然撑宽，
 *  但三位数会把「待核验」那行的标题挤走，99+ 已经足够表达「很多」。 */
const pendingBadgeText = computed(() => (pendingTotal.value > 99 ? '99+' : String(pendingTotal.value)))/**
 * 拉不到就当 0（不显示徽标），不 blocking、不弹错：队列深度是辅助信息，
 * 为它把整屏卡住或报错，比不显示更糟。
 */
async function loadPendingCount() {
  if (!store.isLoggedIn()) return
  try {
    const page = await listPendingOrders(1, 1)
    pendingTotal.value = Number(page && page.total) || 0
  } catch (e) {
    pendingTotal.value = 0
  }
}

/**
 * 把底栏实际高度告诉全局的无障碍悬浮球。
 * 那个球是 fixed 在 right/bottom 的全局控件，实拍量过：底部这条扫码通栏一加，
 * 球底离按钮顶只剩 6.5px，点球下缘会戳中主按钮直接拉起扫码。球本身不改，
 * 由声明了底栏的页面把高度写进 CSS 变量，球自己抬上去。
 */
const scanBarEl = ref(null)
function reportBottomBarInset() {
  const el = scanBarEl.value
  const h = el && el.offsetHeight ? el.offsetHeight : 0
  const root = document.documentElement
  if (h > 0) root.style.setProperty('--su-bottom-bar-inset', h + 'px')
  else root.style.removeProperty('--su-bottom-bar-inset')
}
onBeforeUnmount(() => {
  document.documentElement.style.removeProperty('--su-bottom-bar-inset')
})
onMounted(() => {
  loadPendingCount()
  reportBottomBarInset()
})

const lastVerifyText = computed(() => {
  const r = store.lastResult
  if (!r) return ''
  if (r.status === 'VERIFIED') {
    return t('verifierHome.verify_ok', { order: r.order_id, points: r.points || 0 })
  }
  if (r.status === 'REJECTED') return t('verifierHome.verify_rejected')
  return t('verifierHome.verify_order', { order: r.order_id || '-' })
})

async function onLogin() {
  if (!phone.value || !password.value) {
    showToast(t('verifierHome.missing_credentials'))
    return
  }
  try {
    await store.login(phone.value, password.value)
    showToast(t('verifierHome.login_success'))
  } catch (e) {
    showToast(t('verifierHome.login_failed'))
  }
}

function goScan() {
  router.push('/verify-scan')
}
function goPending() {
  router.push('/verify-pending')
}
function goStock() {
  router.push('/verify-stock')
}
function goReport() {
  router.push('/verify-report')
}

function onLogout() {
  store.logout()
  showToast(t('verifierHome.logged_out'))
}

/* ===== 公共核验（不需要账号） ===== */
const probeBatch = ref('')
// '' | 'loading' | 'valid' | 'invalid' | 'unknown'
const probeState = ref('')
const probeMeta = ref({ seal: null, content: null, algo: '', batch: '', via: '', input: '' })
// 对外签名（ADR-032）：核验员正是那个「不该先信任平台」的人，
// 所以这里必须给出签名状态，并能当场在本机算一遍。
const probeSig = ref(signatureState(null))
const probeView = ref(null)
const probeLocal = ref({ status: 'idle', detail: '' })

const probeVerdictText = computed(() =>
  probeState.value === 'valid'
    ? t('verifierHome.probe_valid')
    : probeState.value === 'invalid'
      ? t('verifierHome.probe_invalid')
      : ''
)
const probeUnknownText = computed(() => t('verifierHome.probe_unknown'))

// 布尔三态直译：服务端没说（null）就不替它下结论。
function boolText(v) {
  if (v === true) return t('verifierHome.probe_flag_true')
  if (v === false) return t('verifierHome.probe_flag_false')
  return t('verifierHome.probe_flag_missing')
}
const sealText = computed(() => boolText(probeMeta.value.seal))
const contentText = computed(() => boolText(probeMeta.value.content))
// 没有签名时，原因不同说法就不同：部署没配密钥（not_configured）与
// 签发在双签上线前（absent）不是一回事，前者是这套部署的缺口，
// 说成「历史记录」会让核验员以为这批货本来就老。
const probeAbsentText = computed(() => {
  const s = probeSig.value.state
  if (s === 'not_configured') return t('dpp.signature_not_configured')
  if (s === 'unknown_kid') return t('dpp.signature_unknown_kid')
  return t('dpp.verifiable_platform_only')
})

// 签名状态只陈述事实：带没带、算法、kid。不带就直说「仅平台可验」。
const sigText = computed(() =>
  probeSig.value.present ? t('dpp.signature_carried') : t('dpp.signature_absent')
)
const localText = computed(() => {
  const s = probeLocal.value.status
  if (s === 'running') return t('dpp.local_verify_running')
  if (s === 'valid') return t('dpp.local_verify_ok')
  if (s === 'invalid') return t('dpp.local_verify_bad')
  if (s === 'unsupported_env') return t('dpp.local_verify_unsupported')
  if (s === 'unknown_kid' || s === 'fetch_failed') return t('dpp.local_verify_nokey')
  return t('dpp.local_verify')
})

async function onProbeLocalVerify() {
  if (probeLocal.value.status === 'running') return
  probeLocal.value = { status: 'running', detail: '' }
  try {
    const jwks = await fetchJwks()
    probeLocal.value = await verifySignatureLocal(probeView.value, probeSig.value.signature, jwks)
  } catch (e) {
    probeLocal.value = { status: 'fetch_failed', detail: '' }
  }
}

async function onProbe() {
  const code = normalizeBatch(probeBatch.value)
  if (!code) {
    showToast(t('verifierHome.probe_empty'))
    return
  }
  probeBatch.value = code
  probeState.value = 'loading'
  probeMeta.value = { seal: null, content: null, algo: '', batch: '', via: '', input: code }
  // 换一个码就必须清掉上一个码的签名与本机结论，否则会把 A 的「验证通过」挂在 B 上
  probeSig.value = signatureState(null)
  probeView.value = null
  probeLocal.value = { status: 'idle', detail: '' }
  // 溯源码与批次号是两套编码：瓶身/袋子上印的多半是溯源码，
  // 直接拿去打批次号接口只会 404，用户看到「查不到」却不知道是自己扫错了还是货有问题。
  // 这里先分类，溯源码就多走一步换成批次号，再核验。
  const kind = classifyScanInput(code)
  try {
    let batchNo = code
    let via = ''
    if (kind === 'trace') {
      const src = await api.getSourceProduct(code)
      batchNo = batchFromTrace(src)
      if (!batchNo) {
        // 溯源码本身查到了，但它没挂批次：说清是哪一步缺东西，别笼统说「查不到」。
        probeState.value = 'no_batch'
        return
      }
      via = code
    }
    const result = await verifyDPP(batchNo)
    probeMeta.value = {
      ...(probeDetail(result) || { seal: null, content: null, algo: '', batch: batchNo }),
      via,
      input: code,
    }
    // 验的是**接口刚返回的这份字段**：核验员要判断的是眼前这份货，不是平台另存的一份
    probeSig.value = signatureState(result)
    probeView.value = result && result.dpp ? result.dpp : null
    probeState.value = probeVerdict(result)
  } catch (e) {
    // 404（查无此批次/此码）与网络故障在这条业务线上是两回事，但对核验者都是「拿不到证据」，
    // 统一按 unknown 呈现，不冒充 invalid —— 否则一次断网就等于替人判了假。
    probeState.value = 'unknown'
  }
}

function openPassport() {
  // 护照页要的是批次号（SL2026…），不是溯源码（SL-LZ-…）。
  // 用户手输的多半是溯源码，所以优先用响应里带回来的 batch_no；没有就退到入口态。
  const batch = probeMeta.value.batch
  router.push(batch ? '/dpp-scan/' + encodeURIComponent(batch) : '/dpp-scan')
}

function openTrace() {
  // 溯源码与批次号是两个体系：这里用用户输入的那个码，查不到就由溯源页给 404 提示。
  router.push('/trace?code=' + encodeURIComponent(probeBatch.value))
}
</script>

<style scoped>
.verifier-page {
  min-height: 100vh;
  background: var(--su-ground);
  /* 底部有固定的扫码大按钮（64 + 安全边），内容要留出被遮的高度 */
  padding-bottom: 108px;
}

/* 细头栏 */
.v-brand {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 16px;
  background: var(--su-primary);
}
.v-brand-logo {
  display: inline-flex;
  width: 30px;
  height: 30px;
  border-radius: 9px;
  background: var(--su-surface);
  align-items: center;
  justify-content: center;
  flex: none;
}
.v-brand-title {
  font-size: 15px;
  font-weight: 700;
  color: #fff;
  letter-spacing: 0.02em;
}

/* 登录卡片：与欢迎卡同一套「不上浮」口径，头栏压成细条后不能再盖它 */
.v-card {
  position: relative;
  margin: 12px 16px 0;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  padding: 24px 20px;
}
.v-card-title {
  font-size: 20px;
  font-weight: 700;
  color: var(--su-text-1);
}
.v-card-sub {
  margin-top: 6px;
  font-size: 14px;
  color: var(--su-text-2);
}
.v-divider {
  width: 44px;
  height: 4px;
  border-radius: 999px;
  background: var(--su-accent);
  margin-top: 14px;
}

.v-field-label {
  display: block;
  margin: 18px 0 8px;
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
}
.v-input {
  display: flex;
  align-items: center;
  height: 48px;
  padding: 0 14px;
  border-radius: var(--su-radius-btn);
  background: var(--su-ground);
  border: 1px solid var(--su-line);
  gap: 10px;
}
.v-input-icon {
  color: var(--su-text-2);
  font-size: 18px;
  flex: none;
}
.v-input-el {
  flex: 1;
  border: none;
  outline: none;
  background: transparent;
  font-size: 15px;
  color: var(--su-text-1);
    /* 触控目标：实测输入框只有 22px 高，手指点不中（AC-8） */
    min-height: 44px;
  min-width: 0;
}
.v-input-ph {
  color: var(--su-text-3);
}
.v-input-eye {
  color: var(--su-text-3);
  font-size: 18px;
  flex: none;
}
.v-login-btn {
  width: 100%;
  height: 48px;
  margin-top: 26px;
  border-radius: 999px;
  font-size: 16px;
  font-weight: 600;
  box-shadow: 0 8px 18px rgba(31, 77, 51, 0.28);
}
.v-note {
  margin-top: 14px;
  text-align: center;
  font-size: 12px;
  color: var(--su-text-3);
}

/* 公共核验 */
.v-probe {
  margin-top: 16px;
}
/* 它是页尾的兜底通道，不是与扫码并列的入口：标题按小节规格，不抢首屏 */
.v-probe-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-2);
}
.v-probe-sub {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--su-text-3);
}
.v-probe-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 16px;
}
.v-probe-input {
  flex: 1;
  min-width: 0;
}
.v-probe-btn {
  flex: none;
  height: 48px;
  padding: 0 20px;
  border-radius: 999px;
  font-size: 15px;
  font-weight: 600;
}
.v-probe-result {
  margin-top: 16px;
  border-radius: 12px;
  padding: 14px;
  background: rgba(31, 77, 51, 0.06);
  border: 1px solid rgba(31, 77, 51, 0.16);
}
.v-probe-result.valid {
  background: rgba(31, 77, 51, 0.08);
  border-color: rgba(31, 77, 51, 0.28);
}
.v-probe-result.invalid {
  background: rgba(183, 68, 44, 0.08);
  border-color: rgba(183, 68, 44, 0.32);
}
.v-probe-result.unknown {
  background: rgba(120, 120, 120, 0.08);
  border-color: rgba(120, 120, 120, 0.24);
}
.v-probe-verdict {
  font-size: 15px;
  font-weight: 700;
  color: var(--su-text-1);
}
.v-probe-result.invalid .v-probe-verdict {
  color: #b7442c;
}
.v-probe-facts {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 13px;
  color: var(--su-text-2);
}
.v-probe-algo {
  margin-top: 8px;
  font-size: 11px;
  color: var(--su-text-3);
  word-break: break-all;
}
/* 本机验签入口：核验员可以不问平台，自己算一遍。
   没有签名时这里退化成一行说明（「仅平台可验」），不给一个点了必然失败的按钮。 */
.v-probe-local {
  margin-top: 10px;
}
.v-probe-local-btn {
  display: inline-block;
  padding: 4px 10px;
  border-radius: 999px;
  border: 1px solid var(--su-primary);
  color: var(--su-primary);
  font-size: 12px;
  cursor: pointer;
}
.v-probe-local-note {
  font-size: 12px;
  color: var(--su-text-3);
}
/* 换了哪一步才验到的，要写出来：否则用户以为「溯源码查通了」等于「这批是真的」，
   实际中间还隔着一次批次核验。 */
.v-probe-via {
  margin-top: 10px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--su-text-3);
  word-break: break-all;
}
.v-probe-links {
  margin-top: 12px;
  display: flex;
  gap: 18px;
}
.v-probe-link {
  font-size: 13px;
  font-weight: 600;
  color: var(--su-primary);
}

/* 已登录欢迎卡：不再上浮压头部。
   原来为了盖住大品牌头图用了 -28px，头栏压成 54px 后这一下会把标题切掉一半。 */
.v-welcome {
  position: relative;
  margin: 12px 16px 0;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  padding: 20px;
}
.v-welcome-row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.v-welcome-label {
  font-size: 14px;
  color: var(--su-text-2);
}
.v-welcome-value {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-primary);
}
.v-welcome-recent {
  margin-top: 8px;
  font-size: 13px;
  color: var(--su-text-2);
}
.v-welcome-logout {
  position: absolute;
  top: 20px;
  right: 20px;
  font-size: 13px;
  color: var(--su-text-2);
  padding: 4px 8px;
}

/* 点位停用提示：橘色而非红色 —— 这不是错误，是「今天只结账、不收货」的运营状态 */
.v-inactive {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin: 16px 16px 0;
  padding: 14px 16px;
  border-radius: var(--su-radius-card);
  background: rgba(183, 68, 44, 0.08);
  border: 1px solid rgba(183, 68, 44, 0.28);
  color: #b7442c;
}
.v-inactive-text {
  flex: 1;
  min-width: 0;
}
.v-inactive-title {
  font-size: 14px;
  font-weight: 700;
}
.v-inactive-sub {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--su-text-2);
}

/* 入口列表：按使用频率排序的纵向行。
   行高 ≥84px、图标 26px、副标题 12px —— 戴薄手套、在强光下看得清也点得中。 */
.action-list {
  margin: 12px 16px 0;
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  box-shadow: var(--su-shadow);
  overflow: hidden;
}
.action-row {
  display: flex;
  align-items: center;
  gap: 14px;
  min-height: 84px;
  padding: 14px 16px;
  cursor: pointer;
  /* 图标颜色统一由行给：不写就会继承正文色，看上去像拼凑出来的。
     默认中灰；扫码行用主色作唯一强调，其余靠文字层级区分。 */
  color: var(--su-text-2);
}
.action-row + .action-row {
  border-top: 1px solid var(--su-line);
}
.action-row.scan {
  color: var(--su-primary);
}
.action-icon {
  flex: none;
}
.action-text {
  flex: 1;
  min-width: 0;
}
.action-name {
  font-size: 16px;
  font-weight: 600;
  color: var(--su-text-1);
}
.action-desc {
  margin-top: 3px;
  font-size: 12px;
  color: var(--su-text-3);
}
.action-arrow {
  flex: none;
  color: var(--su-text-3);
}
/* 队列深度：非 0 才挂，形状跟行内文字区分离 */
.pending-badge {
  flex: none;
  min-width: 22px;
  height: 22px;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--su-primary);
  color: #fff;
  font-size: 12px;
  font-weight: 700;
  line-height: 22px;
  text-align: center;
}

/* 固定主操作：拇指区，通栏 64 高 */
.v-scan-bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  padding: 10px 16px calc(10px + env(safe-area-inset-bottom));
  background: linear-gradient(180deg, rgba(246, 243, 236, 0) 0%, var(--su-ground) 42%);
  /* 低于 Vant 弹层（2001）、高于页面内容：弹层在它上面时不能被这条压住 */
  z-index: 900;
}
.v-scan-btn {
  height: 64px;
  border-radius: 999px;
  font-size: 17px;
  font-weight: 700;
  box-shadow: 0 10px 22px rgba(31, 77, 51, 0.26);
}
</style>
