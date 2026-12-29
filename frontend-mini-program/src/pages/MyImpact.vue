<template>
  <div class="page-container">
    <van-nav-bar :title="t('myImpact.title')" :left-text="t('common.back')" left-arrow @click-left="goBack" :border="false" fixed />

    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading && !impact" :row="6">
        <!-- 无数据占位（无已核销回收记录） -->
        <van-empty v-if="!loading && !impact" :description="t('myImpact.no_data')" />

        <!-- F5 个人影响面板 -->
        <template v-if="impact">
            <!-- 主数字卡：碳减排 + 等价物锚定 -->
          <view class="impact-hero">
            <view class="impact-hero-label">{{ t('myImpact.headline') }}</view>
            <view class="impact-hero-number">
              {{ Number(impact.carbon_reduction_kg || 0).toFixed(1) }}<span class="unit">{{ t('myImpact.kg_co2e') }}</span>
            </view>

            <!-- F5 深化：累计回收量（最可感知的物理事实，后端 PersonalImpactView.total_recycled_kg 已就绪） -->
            <view v-if="impact.total_recycled_kg > 0" class="impact-recycled">
              {{ t('myImpact.total_recycled') }} {{ fmtTrim(impact.total_recycled_kg, 2) }} kg
            </view>

            <!-- 等价物锚定：最直观的可比数字（≈ N 棵树） -->
            <view v-if="impact.share_tagline && impact.share_tagline.trees_planted" class="impact-trees">
              {{ treeLine }}
            </view>

            <!-- 三指标：循环次数 / 连续天数 / 徽章 -->
            <view class="impact-grid">
              <view class="impact-cell">
                <span class="cell-val">{{ impact.cycles_completed }}</span>
                <span class="cell-label">{{ t('myImpact.cycles') }}</span>
              </view>
              <view class="impact-cell">
                <span class="cell-val">{{ impact.streak_days }}</span>
                <span class="cell-label">{{ t('myImpact.streak') }}</span>
              </view>
              <view class="impact-cell">
                <span class="cell-val badge-badge" :class="badgeClass">{{ tierLabel(impact.badge_level) }}</span>
                <span class="cell-label">{{ t('myImpact.badge') }}</span>
              </view>
            </view>
            <!-- 徽章只报现状会变成贴纸：补一句「离下一级还差多少 kg」。
                 放在三格下方通栏，不塞进徽章格——格宽只够两个词，
                 塞进去会把「徽章等级」和距离挤成三行，反而看不清等级本身。
                 按累计减碳 kg 判定（后端 badgeLevelOf 口径），不换成次数。 -->
            <view v-if="badgeGapText" class="impact-badge-note">{{ badgeGapText }}</view>
          </view>

          <!-- 等价物列表（可溯源：来源名/版本） -->
          <view v-if="equivalences.length" class="equivalence-section">
            <view class="section-title">{{ t('myImpact.equivalences') }}</view>
            <van-cell-group :border="false">
              <van-cell
                v-for="(e, i) in equivalences"
                :key="i"
                :title="e.name"
                :value="`${fmtTrim(e.amount)} ${e.unit || ''}`.trim()"
              >
                <template #label>
                  <view class="eq-source" v-if="e.source_name || e.version">
                    {{ sourceText(e) }}
                  </view>
                </template>
              </van-cell>
            </van-cell-group>
          </view>

          <!-- 口径入口：用户盯着「减碳 3.4 kg」时最想问的是「怎么算的」 -->
          <view class="method-link" @click="goMethod">
            <span class="method-link__text">{{ t('carbonMethod.entry') }}</span>
            <van-icon name="arrow" size="14" />
          </view>

          <!-- 分享卡（F7：服务端可扫 QR + UPI，客户端合成视觉） -->
          <view class="share-section">
            <!-- 半屏大绿卡必须自报身份，否则学生以为是页面的第二个主数字 -->
            <view class="share-section__title">{{ t('myImpact.share_preview') }}</view>
            <view class="share-card" v-if="impact.share_tagline">
              <view class="share-headline">{{ shareHeadline }}</view>
              <view class="share-sub" v-if="impact.share_tagline.trees_planted">
                {{ treeLine }}
              </view>
              <SharePoster
                :data="{
                  nickname: nickname,
                  carbon_kg: impact.carbon_reduction_kg,
                  recycles: impact.cycles_completed,
                  points: 0,
                  date: todayStr,
                }"
                :unit="t('myImpact.kg_co2e')"
                :qr="shareQr"
                ref="posterRef"
              />
              <van-button
                v-if="canExportPoster"
                size="small"
                type="primary"
                block
                round
                :loading="posterBusy"
                @click="onGeneratePoster"
              >
                {{ t('myImpact.share_btn') }}
              </van-button>

              <!-- 分享卡只是一张图，朋友无法验证；这里给一条能被验证的只读链接 -->
              <view class="share-verify">
                <!-- 生成前先交代产物：这是全页最独特的功能，按钮不能光有个动词 -->
                <view v-if="!shareLink" class="share-verify__lead">{{ t('sharedCarbon.mint_lead') }}</view>
                <van-button
                  v-if="!shareLink"
                  size="small"
                  plain
                  type="primary"
                  block
                  round
                  :loading="linkBusy"
                  @click="onMintLink"
                >
                  {{ t('sharedCarbon.mint_btn') }}
                </van-button>
                <view v-else class="share-verify__box">
                  <div class="share-verify__url">{{ shareUrl }}</div>
                  <div class="share-verify__hint">
                    {{ t('sharedCarbon.mint_hint', { date: humanDate(shareLink.expires_at) }) }}
                  </div>
                  <div class="share-verify__acts">
                    <van-button size="mini" type="primary" round @click="onCopyLink">
                      {{ t('sharedCarbon.copy_btn') }}
                    </van-button>
                    <van-button size="mini" plain round @click="onOpenLink">
                      {{ t('sharedCarbon.open_btn') }}
                    </van-button>
                  </div>
                </view>
              </view>
            </view>
          </view>
        </template>
      </SkeletonLoader>
    </ErrorBoundary>
  </div>
</template>

<script setup>
/**
 * 我的影响页（F5 / P1-5）— 个人级可分享/可审计影响面板。
 *
 * 消费 GET /carbon-accounts/me/impact（F5 后端 personal_impact.go 纯决策层产出）：
 *   - 主数字卡：碳减排 kg + 等价物锚定（≈ N 棵树）
 *   - 三指标：循环次数 / 连续天数 / 徽章等级
 *   - 等价物列表：可溯源（来源名 + 版本，抗漂绿）
 *   - 分享卡（F7）：服务端持有可扫描真 QR，客户端只做视觉合成
 *
 * 复用 P4 基础设施：ErrorBoundary / SkeletonLoader / cache / captureError。
 */
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import api from '@/api'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import SharePoster from '@/components/SharePoster/SharePoster.vue'
import { getCache, setCache } from '@/utils/cache'
import { captureError } from '@/utils/errorBoundary'
import { nextTierGap, tierLabelKey } from '@/utils/badgeRules'
import { fmtTrim } from '@/utils/number'
import { copyText } from '@/utils/clipboard'
import { mintShareLink, shareQrUrl } from '@/api/carbon'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

// 冷启动：先渲染缓存，再后台刷新（异常降级，不白屏）
const impact = ref(getCache('myImpact.last', null))
const loading = ref(true)
const error = ref(null)
const nickname = ref('')
// 可验证分享链接：分享卡是图，链接才是别人能核对的东西
const linkBusy = ref(false)
const shareLink = ref(null)
const shareUrl = computed(() => {
  if (!shareLink.value) return ''
  const path = shareLink.value.share_path || ''
  const origin = typeof window !== 'undefined' && window.location ? window.location.origin : ''
  return origin && path ? `${origin}${path}` : path
})
// 海报上的二维码：只有拿到链接之后才有内容可编码，之前不画（不留空方框）
const shareQr = computed(() => (shareUrl.value ? shareQrUrl(shareUrl.value) : ''))
const posterRef = ref(null)
const posterBusy = ref(false)

/** 等价物列表（后端已按 amount 降序 + top-8 截断）。 */
const equivalences = computed(() => (impact.value && impact.value.equivalences) || [])

/** 主数字卡下方的一句话影响陈述（结构化数字，C 端控制 copy/本地化）。 */
const shareHeadline = computed(() => {
  const s = impact.value && impact.value.share_tagline
  if (!s) return ''
  return t('myImpact.share_headline', {
    n: s.headline_number,
    c: s.cycle_count,
  })
})

/** 树锚定行（≈ N 棵树），无树行则空。 */
const treeLine = computed(() => {
  const s = impact.value && impact.value.share_tagline
  if (!s || !s.trees_planted) return ''
  return t('myImpact.share_trees', { n: s.trees_planted })
})

/** 徽章等级配色类（BRONZE/SILVER/GOLD/DIAMOND）。 */
const badgeClass = computed(() => {
  const lvl = (impact.value && impact.value.badge_level || '').toUpperCase()
  if (lvl === 'DIAMOND') return 'badge-diamond'
  if (lvl === 'GOLD') return 'badge-gold'
  if (lvl === 'SILVER') return 'badge-silver'
  if (lvl === 'BRONZE') return 'badge-bronze'
  return ''
})

/** 段位码 → 本地化译名；未知段位回退原值。 */
function tierLabel(code) {
  const key = tierLabelKey(code)
  return key ? t(key) : (code || '-')
}

/**
 * 「离下一级还差多少 kg」。
 *
 * 徽章按累计减碳 kg 判定（后端 badgeLevelOf：20 / 50 / 100），
 * 所以这里报 kg，不报次数——次数是循环指标的货币，不是徽章的。
 * 已满级（钻石）或数据缺失时返回空串，模板不渲染这一行。
 */
const badgeGapText = computed(() => {
  if (!impact.value) return ''
  const gap = nextTierGap(impact.value.carbon_reduction_kg, impact.value.badge_level)
  if (!gap) return t('myImpact.badge_max')
  const nextKey = tierLabelKey(gap.nextCode)
  const nextLabel = nextKey ? t(nextKey) : gap.nextCode
  return t('myImpact.badge_gap', { next: nextLabel, kg: fmtTrim(gap.gapKg, 1) })
})

/** 当日日期（分享卡时间戳，本地化）。 */
const todayStr = computed(() => new Date().toLocaleDateString('zh-CN'))

/** 等价物来源文本（来源名 + 版本，抗漂绿：每个数字可溯源，绝不编造）。 */
function sourceText(e) {
  const parts = []
  if (e.source_name) parts.push(e.source_name)
  if (e.version) parts.push(e.version)
  if (!parts.length) return ''
  return t('myImpact.source_hint', { source: parts.join(' · ') })
}

async function load() {
  loading.value = true
  error.value = null
  try {
    const data = await api.getPersonalImpact()
    impact.value = data || null
    setCache('myImpact.last', impact.value)
    if (impact.value && !nickname.value) {
      nickname.value = impact.value.nickname || ''
    }
  } catch (err) {
    error.value = err
    captureError(err, { page: 'MyImpact', phase: 'load' })
    // 异常降级：保留缓存兜底数据（若首屏无数据才 Toast）
    if (!getCache('myImpact.last', null)) {
      showToast(t('myImpact.load_failed'))
    }
  } finally {
    loading.value = false
  }
}

/** 只显示到分钟：分享链接的有效期精度不需要秒。 */
function humanDate(iso) {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

async function onMintLink() {
  if (linkBusy.value) return
  linkBusy.value = true
  try {
    const link = await mintShareLink()
    shareLink.value = link
  } catch (e) {
    captureError(e, { page: 'MyImpact', phase: 'mint-link' })
    showToast(t('sharedCarbon.mint_fail'))
  } finally {
    linkBusy.value = false
  }
}

async function onCopyLink() {
  const ok = await copyText(shareUrl.value)
  showToast(ok ? t('sharedCarbon.copied') : t('sharedCarbon.copy_fail'))
}

function onOpenLink() {
  if (!shareLink.value) return
  router.push(shareLink.value.share_path)
}

// 只有小程序运行时才能把 canvas 导出成图；H5 里 toDataURL 必然返回空，
// 留一个点了没反应的按钮比没有按钮更差，所以 H5 直接用可读海报预览代替。
const canExportPoster = typeof uni !== 'undefined' && !!uni.createSelectorQuery

async function onGeneratePoster() {  // F7：调用 SharePoster 的 toDataURL 导出钩子（jsdom 下安全 no-op）。
  // 小程序运行时由 host page 接 canvas type=2d 导出；此处失败静默降级，
  // 不阻断分享流（分享卡数据本身已可渲染）。
  posterBusy.value = true
  try {
    if (posterRef.value && typeof posterRef.value.toDataURL === 'function') {
      const url = await posterRef.value.toDataURL()
      if (!url) {
        showToast(t('myImpact.no_data'))
      }
    }
  } catch (err) {
    captureError(err, { page: 'MyImpact', phase: 'poster' })
  } finally {
    posterBusy.value = false
  }
}

function goBack() {
  if (typeof wx !== 'undefined' && wx.navigateBack) wx.navigateBack()
  else router.back()
}

// 口径页：不复用 goBack 的判断（那是导航栏语义，这里是前进）
function goMethod() {
  router.push('/carbon-method')
}

onMounted(load)
</script>

<style scoped>
.page-container {
  min-height: 100vh;
  background: var(--su-ground);
  padding-top: 48px;
  padding-bottom: 24px;
}

/* ===== 主数字卡 ===== */
.impact-hero {
  background: linear-gradient(135deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
  color: #fff;
  margin: 12px;
  border-radius: var(--su-radius-card);
  padding: 22px 18px;
  box-shadow: var(--su-shadow);
}
.impact-hero-label {
  font-size: 13px;
  opacity: 0.85;
}
.impact-hero-number {
  font-size: 44px;
  font-weight: 700;
  line-height: 1.1;
  margin-top: 4px;
}
.impact-hero-number .unit {
  font-size: 14px;
  font-weight: 400;
  margin-left: 4px;
}
/* F5 深化：累计回收量行（最可感知的物理事实，缺失/0 时省略，不渲染 "0 kg"） */
.impact-recycled {
  margin-top: 10px;
  font-size: 14px;
  font-weight: 600;
  color: #fff;
  background: rgba(255, 255, 255, 0.15);
  display: inline-block;
  padding: 4px 10px;
  border-radius: 12px;
}
.impact-trees {
  margin-top: 10px;
  font-size: 13px;
  color: #fff;
  background: rgba(255, 255, 255, 0.15);
  display: inline-block;
  padding: 4px 10px;
  border-radius: 12px;
}
.impact-grid {
  display: flex;
  gap: 8px;
  margin-top: 16px;
}
.impact-cell {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  background: rgba(255, 255, 255, 0.12);
  border-radius: 10px;
  padding: 10px 4px;
}
.cell-val {
  font-size: 18px;
  font-weight: 700;
}
.badge-badge {
  font-size: 14px;
}
.badge-bronze { color: var(--su-accent); }
.badge-silver { color: #c8d0ca; }
.badge-gold { color: var(--su-accent); }
/* 钻石档：深绿底上唯一不用暖色的段位，避免和青铜/黄金抢同一族色 */
.badge-diamond { color: #9ed9e6; }
.cell-label {
  font-size: 11px;
  opacity: 0.8;
  margin-top: 4px;
}
/* 徽章距离通栏：一行小字，读作注脚，不和主数字抢同一视线 */
.impact-badge-note {
  margin-top: 10px;
  font-size: 11.5px;
  line-height: 1.4;
  text-align: center;
  opacity: 0.72;
}

/* ===== 等价物列表 ===== */
.section-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
  margin: 18px 12px 10px;
  padding-left: 10px;
  border-left: 4px solid var(--su-primary);
}
.equivalence-section {
  margin: 0 12px;
}
.eq-source {
  font-size: 11px;
  color: var(--su-text-3);
  margin-top: 2px;
}

/* ===== 口径入口 ===== */
.method-link {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 12px 12px 0;
  padding: 12px 14px;
  border-radius: var(--su-radius-card);
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
}
.method-link__text {
  font-size: 13px;
  color: var(--su-text-2);
}

/* ===== 可验证分享链接 ===== */
.share-verify {
  margin-top: 12px;
}
/* 生成前的那句话：说明产物是什么，字号低于按钮文案，读起来像注解不像说教 */
.share-verify__lead {
  margin-bottom: 8px;
  font-size: 11.5px;
  line-height: 1.55;
  color: var(--su-text-3);
  text-align: center;
}
.share-verify__box {
  padding: 10px 12px;
  border-radius: 12px;
  background: rgba(30, 77, 58, 0.05);
}
.share-verify__url {
  font-size: 12px;
  line-height: 1.5;
  color: var(--su-primary);
  word-break: break-all;
}
.share-verify__hint {
  margin-top: 6px;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--su-text-3);
}
.share-verify__acts {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}

/* ===== 分享卡 ===== */
.share-section {
  margin: 16px 12px;
}
/* 半屏大绿卡的身份标签：没有它，学生以为页面上还有第二个主数字 */
.share-section__title {
  margin: 0 0 8px 2px;
  font-size: 13px;
  font-weight: 600;
  color: var(--su-text-2);
}
.share-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 18px;
  box-shadow: var(--su-shadow);
}
.share-headline {
  font-size: 16px;
  font-weight: 600;
  color: var(--su-primary);
  text-align: center;
  margin-bottom: 4px;
}
.share-sub {
  font-size: 13px;
  color: var(--su-primary);
  text-align: center;
  margin-bottom: 12px;
}
.share-card :deep(.share-poster) {
  margin: 12px 0;
}
</style>
