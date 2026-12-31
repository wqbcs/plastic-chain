<template>
  <van-nav-bar :title="t('verifyScan.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />

  <view class="scan-page">
    <!-- 这一屏丢了身份就是最大的风险：核销是记账动作，记到哪个点是这条记录的合法性来源。
         核验员可能排多个点位、登录态也可能挂错点，这里是拦住「登错点还照常核销」的唯一检查点。 -->
    <div v-if="activePointName" class="point-badge">
      <van-icon name="location-o" size="14" />
      <span>{{ t('verifyScan.scan_at', { point: activePointName }) }}</span>
    </div>

    <!-- 手动输入是主力：解锁手机、打六个数字、点按钮，永远走得通；
         扫码要多一步唤起摄像头（微信/浏览器能不能调起不由我们决定），再对准另一台手机。
         读六位大字比扫屏快，也比扫屏可靠——所以输入卡在上，扫码降为增强入口。 -->
    <van-cell-group inset class="manual">
      <van-field
        v-model="manualCode"
        :label="t('verifyScan.code_label')"
        :placeholder="t('verifyScan.code_placeholder')"
        :border="false"
        type="digit"
        maxlength="12"
      />
      <van-button round block type="primary" class="manual-btn" @click="onManualVerify">
        {{ t('verifyScan.manual_verify') }}
      </van-button>
    </van-cell-group>

    <!-- 管多个点位的账号必须自己说清这袋料进了哪个点：服务端不许替他猜，
         猜错就是把料记到别人的点位上。只显示在有多个点位时——单点账号
         多一个选择框只会让人怀疑自己选错了。 -->
    <van-cell
      v-if="myPoints.length > 1"
      class="point-cell"
      :title="t('verifyScan.record_to_label')"
      :value="chosenPointName"
      is-link
      @click="pointSheetShow = true"
    />

    <!-- 扫码是增强路径：C 端凭条当前只有六位数字，没有二维码可扫，
         所以它不能占主位。整卡可点并给按压态，是「能点」的最低交代。 -->
    <view class="scan-zone" @click="onScan">
      <van-icon name="scan" size="40" class="scan-icon" />
      <div class="scan-hint">{{ t('verifyScan.scan_hint') }}</div>
      <div class="scan-sub">{{ t('verifyScan.scan_sub') }}</div>
    </view>

    <!-- 核验完一单、下一个人还没接上来的时候，核验员最想知道的是「还有几单在等」。
         这个答案必须在手边：原来要「返回 → 工作台 → 待核验队列」两跳才看得到。
         形态照 C 端凭条那套——安静的文字入口锚在底部，空白从页尾变结构。
         入口常显（过期单也值得去对账），但徽标只数有效单：0 单时不显数字，
         否则「还有人等你」是假的。 -->
    <div class="queue-link" @click="goQueue">
      <span>{{ t('verifyScan.go_queue') }}</span>
      <span v-if="queueValidCount > 0" class="queue-count">{{ queueValidCount > 99 ? '99+' : queueValidCount }}</span>
      <van-icon name="arrow" size="12" class="queue-arrow" />
    </div>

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
        <div v-if="chosenPointName" class="result-tip">
          {{ t('verifyScan.record_to', { point: chosenPointName }) }}
        </div>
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

    <!-- 落点选择：只在管多个点位时才出现 -->
    <van-action-sheet
      v-model:show="pointSheetShow"
      :actions="pointActions"
      :title="t('verifyScan.record_to_label')"
      :cancel-text="t('common.cancel')"
      close-on-click-action
      @select="onPickPoint"
    />
  </view>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { verifyDelivery, rejectOrder, listMyPoints, listPendingOrders } from '@/api/verifier'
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
const pointSheetShow = ref(false)
/** 本账号绑定的全部点位。只有 >1 时才让它参与交互。 */
const myPoints = ref([])
/** 本次核销记到哪个点。0 表示「交给后端按绑定推断」（单点账号的常态）。 */
const chosenPointId = ref(0)

const chosenPointName = computed(() => {
  const hit = myPoints.value.find((p) => p.id === chosenPointId.value)
  return hit ? hit.name : ''
})

/** 这屏的「我在哪个点」：多点时以「记录到点位」那个选择为准，单点时就是登录绑定的点。 */
const activePointName = computed(() => {
  if (myPoints.value.length > 1) return chosenPointName.value || store.recoveryPointName || ''
  return store.recoveryPointName || (myPoints.value[0] && myPoints.value[0].name) || ''
})

const pointActions = computed(() =>
  myPoints.value.map((p) => ({
    name: p.name,
    id: p.id,
    // 面板里要能一眼看出当前记的是哪个点；Vant 的 action 不支持内置选中态，用左侧勾号代替。
    icon: p.id === chosenPointId.value ? 'success' : undefined,
  })),
)

/**
 * 拉一次「我管的点位」。失败不提示也不拦核销：拿不到列表时后端仍能按绑定
 * 推断单点账号的归属，把核销卡在一个辅助信息上得不偿失。
 */
async function loadPoints() {
  try {
    const rows = await listMyPoints()
    myPoints.value = Array.isArray(rows) ? rows : []
    // 只有一个点时按绑定推断（后端也这么兜底），只有真管多个点才需要默认选中第一个。
    if (myPoints.value.length > 1) chosenPointId.value = myPoints.value[0].id
  } catch (e) {
    myPoints.value = []
  }
}

function onPickPoint(action) {
  if (action && action.id) chosenPointId.value = action.id
}

/** 队列里「真正在等」的单数：过期单不计入（过期单只在队列页做对账，不算工作承诺）。 */
const queueValidCount = ref(0)

/**
 * 拉一次队列计数。只做提示用，失败就整条不显——一个入口不该因为取数失败变得可疑。
 * 口径与队列页头部一致：按服务端 expired 标记过滤，不在前端二次判断过期时间。
 */
async function loadQueueCount() {
  try {
    const res = await listPendingOrders(1, 50)
    const rows = Array.isArray(res && res.rows) ? res.rows : []
    queueValidCount.value = rows.filter((o) => !o.expired).length
  } catch (e) {
    queueValidCount.value = 0
  }
}

/** 核验成功后队列少一单，就地扣减比重新请求更快，也不会因为网络抖动把数字改错。 */
function consumeQueueCount() {
  if (queueValidCount.value > 0) queueValidCount.value -= 1
}

function goQueue() {
  router.push('/verify-pending')
}

onMounted(() => {
  loadPoints()
  loadQueueCount()
})

/**
 * 拒绝原因清单：取值即当前语言的文案，会原样写给后端，再原样展示给 C 端用户。
 * 覆盖现场最常见的四类，少了就退回到「其他」，不做自由文本以免录入口径失控。
 */
const rejectActions = computed(() => [
  { name: t('verifyScan.reject_reason_material'), code: 'MATERIAL_MISMATCH' },
  { name: t('verifyScan.reject_reason_weight'), code: 'WEIGHT_DIFF' },
  { name: t('verifyScan.reject_reason_offsite'), code: 'NOT_OFFSITE' },
  { name: t('verifyScan.reject_reason_other'), code: 'OTHER' },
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
    const res = await verifyDelivery(pendingCode.value, chosenPointId.value || undefined)
    store.setResult(res)
    consumeQueueCount()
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
  const reasonCode = action && action.code ? action.code : ''
  if (!reason) return
  try {
    await rejectOrder(pendingCode.value, reason, reasonCode)
    consumeQueueCount()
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
  /* 纵向流：入口用 margin-top:auto 贴到内容下方，半屏空白因此变成「内容—出口」之间的呼吸，
     而不是页面没做完。 */
  display: flex;
  flex-direction: column;
}
/* 队列入口：安静的文字链，不跟主操作抢位置 */
.queue-link {
  margin: auto 16px 24px;
  padding-top: 18px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  font-size: 13px;
  color: var(--su-text-2);
  cursor: pointer;
}
.queue-link:active {
  opacity: 0.6;
}
.queue-count {
  min-width: 18px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--su-primary);
  color: #fff;
  font-size: 11px;
  line-height: 18px;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.queue-arrow {
  color: var(--su-text-3);
}
/* 身份行：核验员这一屏最该先看到的是「我在给哪个点核销」 */
.point-badge {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 4px 16px 10px;
  padding: 7px 10px;
  border-radius: 10px;
  background: var(--su-primary-tint);
  color: var(--su-primary);
  font-size: 12.5px;
  font-weight: 600;
}
/* 扫码降为增强入口：虚线框 + 无阴影，读作「可选区域」而不是第二张主卡；可点性靠按压态交代 */
.scan-zone {
  margin: 14px 16px 20px;
  background: transparent;
  border: 1px dashed var(--su-line);
  border-radius: var(--su-radius-card);
  padding: 16px;
  text-align: center;
  cursor: pointer;
  transition: transform 0.12s ease, background 0.12s ease;
}
.scan-zone:active {
  transform: scale(0.985);
  background: var(--su-primary-tint);
}
.scan-icon {
  color: var(--su-primary);
}
.scan-hint {
  margin-top: 6px;
  font-size: 14px;
  color: var(--su-text-1);
}
.scan-sub {
  margin-top: 2px;
  font-size: 12px;
  color: var(--su-text-3);
}
.manual {
  margin: 0 16px;
}
.point-cell {
  margin: 0 16px 10px;
  border-radius: var(--su-radius-card);
  overflow: hidden;
}
/* 点位名可能很长（演示点位带后缀），默认取值区会被撑成两行、箭头夹在中间。
   这里让标题固定、取值区自己右对齐并允许换行，箭头始终贴右边垂直居中。 */
.point-cell :deep(.van-cell__title) {
  flex: 0 0 auto;
  margin-right: 8px;
}
.point-cell :deep(.van-cell__value) {
  flex: 1 1 auto;
  min-width: 0;
  text-align: right;
  overflow-wrap: anywhere;
}
.point-cell :deep(.van-cell__right-icon) {
  flex: 0 0 auto;
  align-self: center;
  margin-left: 2px;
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
