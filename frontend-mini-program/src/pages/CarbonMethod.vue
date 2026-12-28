<template>
  <div class="page-container">
    <van-nav-bar
      :title="t('carbonMethod.title')"
      :left-text="t('common.back')"
      left-arrow
      :border="false"
      fixed
      @click-left="goBack"
    />

    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading && !method" :row="5">
        <!-- 口径为空：如实说「后端还没披露」，不编一份看起来专业的假表 -->
        <van-empty v-if="!loading && !coeffs.length" :description="t('carbonMethod.empty')">
          <div class="cm-empty-hint">{{ t('carbonMethod.empty_hint') }}</div>
        </van-empty>

        <template v-if="coeffs.length">
          <view class="cm-hero">
            <div class="cm-hero__label">{{ t('carbonMethod.hero_label') }}</div>
            <div class="cm-hero__title">{{ method.methodology || t('carbonMethod.hero_fallback') }}</div>
            <div class="cm-hero__sub">{{ t('carbonMethod.hero_sub') }}</div>
          </view>

          <!-- 免责声明放在因子表之前：先划清「这不是可交易碳资产」，再谈数字 -->
          <view v-if="method.disclaimer" class="cm-disclaimer" role="note">
            <van-icon name="warning-o" size="16" />
            <span>{{ method.disclaimer }}</span>
          </view>

          <!-- 统一口径：7 种材质同源时，把边界/不确定度说一次，别在 7 张卡里重复 7 遍 -->
          <view v-if="sharedSourceLine || sharedBoundary || sharedUncertainty || sharedEffective" class="cm-common">
            <div class="cm-common__title">{{ t('carbonMethod.common_title') }}</div>
            <dl class="cm-item__facts">
              <div v-if="sharedSourceLine" class="cm-fact">
                <dt>{{ t('carbonMethod.source') }}</dt>
                <dd>
                  {{ sharedSourceLine }}
                  <a
                    v-if="sharedSourceURL"
                    class="cm-fact__link"
                    :href="sharedSourceURL"
                    target="_blank"
                    rel="noopener noreferrer"
                  >{{ t('carbonMethod.source_link') }}</a>
                </dd>
              </div>
              <div v-if="sharedBoundary" class="cm-fact">
                <dt>{{ t('carbonMethod.boundary') }}</dt>
                <dd>{{ sharedBoundary }}</dd>
              </div>
              <div v-if="sharedUncertainty" class="cm-fact">
                <dt>{{ t('carbonMethod.uncertainty') }}</dt>
                <dd>{{ sharedUncertainty }}</dd>
              </div>
              <div v-if="sharedEffective" class="cm-fact">
                <dt>{{ t('carbonMethod.effective') }}</dt>
                <dd>{{ sharedEffective }}</dd>
              </div>
            </dl>
          </view>

          <view class="cm-section">
            <div class="cm-section__title">
              {{ t('carbonMethod.table_title') }}
              <span class="cm-section__count">{{ t('carbonMethod.table_count', { n: coeffs.length }) }}</span>
            </div>

            <div
              v-for="c in coeffs"
              :key="c.material_type"
              class="cm-item"
              :class="{ 'is-compact': !hasOwnFacts(c) }"
            >
              <div class="cm-item__head">
                <span class="cm-item__mat">{{ materialName(c.material_type) }}</span>
                <span class="cm-item__factor">
                  {{ formatFactor(c.recycle_reduction_factor) }}
                  <small>{{ c.factor_unit || 'kgCO₂e/kg' }}</small>
                </span>
              </div>

              <!-- 只显示与统一口径**不同**的事实：同源信息已在上面说过一次 -->
              <dl v-if="hasOwnFacts(c)" class="cm-item__facts">
                <div v-if="sourceLine(c) && sourceLine(c) !== sharedSourceLine" class="cm-fact">
                  <dt>{{ t('carbonMethod.source') }}</dt>
                  <dd>
                    {{ sourceLine(c) }}
                    <a
                      v-if="safeHref(c.source_url)"
                      class="cm-fact__link"
                      :href="safeHref(c.source_url)"
                      target="_blank"
                      rel="noopener noreferrer"
                    >{{ t('carbonMethod.source_link') }}</a>
                  </dd>
                </div>
                <div v-if="c.boundary && c.boundary !== sharedBoundary" class="cm-fact">
                  <dt>{{ t('carbonMethod.boundary') }}</dt>
                  <dd>{{ c.boundary }}</dd>
                </div>
                <div
                  v-if="c.uncertainty_note && c.uncertainty_note !== sharedUncertainty"
                  class="cm-fact"
                >
                  <dt>{{ t('carbonMethod.uncertainty') }}</dt>
                  <dd>{{ c.uncertainty_note }}</dd>
                </div>
                <div v-if="effectiveLine(c) && effectiveLine(c) !== sharedEffective" class="cm-fact">
                  <dt>{{ t('carbonMethod.effective') }}</dt>
                  <dd>{{ effectiveLine(c) }}</dd>
                </div>
              </dl>
            </div>
          </view>

          <!-- 说清「为什么是简化法」：用户真正会问的是「这个数可信到什么程度」 -->
          <view class="cm-why">
            <div class="cm-why__title">{{ t('carbonMethod.why_title') }}</div>
            <p class="cm-why__body">{{ t('carbonMethod.why_body') }}</p>
            <p class="cm-why__body">{{ t('carbonMethod.why_boundary') }}</p>
          </view>
        </template>
      </SkeletonLoader>
    </ErrorBoundary>
  </div>
</template>

<script setup lang="ts">
/**
 * 碳核算口径页（CO-5 的 C 端落点）。
 *
 * 这一页存在的理由不是「再放一份文档」，而是回答用户看到「减碳 3.4 kg」之后
 * 一定会问的那句：这个数怎么算的、来源是谁、边界到哪、误差多大。
 *
 * 数据只有一处来源：后端 CarbonCoefficient（因子 + 来源名 + 标准版本 + 边界 +
 * 不确定度 + 生效时间）。页面不复制任何因子数字，也不做「大约」「约等于」的润色，
 * 后端没给就整条不渲染 —— 少一行比编一行强。
 *
 * 端点走免密钥消费者组 /open/carbon/methodology：口径要能被任何人读到，
 * 锁在 X-Api-Key 后面等于不披露。
 */
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { getCarbonMethodology } from '@/api/carbon'
import type { CarbonCoefficient, CarbonMethodology } from '@/api/carbon'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()

const loading = ref(true)
const error = ref<unknown>(null)
const method = ref<Partial<CarbonMethodology>>({})
const coeffs = computed<CarbonCoefficient[]>(() => (method.value.coefficients || []) as CarbonCoefficient[])

// 同一份来源/边界/不确定度在 7 张卡里重复 7 遍，会把页面撑成一屏半的流水账，
// 用户反而找不到「哪一条和别的不一样」。所以：所有行取值一致时提到顶部说一次，
// 卡片只负责「材质 → 因子」，以及**与众不同**的那些事实。
function uniqueValue(pick: (c: CarbonCoefficient) => string) {
  const set = new Set(coeffs.value.map((c) => String(pick(c) || '').trim()).filter(Boolean))
  return set.size === 1 ? [...set][0] : ''
}
const sharedSourceLine = computed(() => uniqueValue((c) => sourceLine(c)))
const sharedSourceURL = computed(() => {
  const url = safeHref(uniqueValue((c) => safeHref(c.source_url)))
  return url
})
const sharedBoundary = computed(() => uniqueValue((c) => c.boundary || ''))
const sharedUncertainty = computed(() => uniqueValue((c) => c.uncertainty_note || ''))
// 生效期同理：7 行都是同一天生效时，「自 2025-01-01 起」说一次就够。
const sharedEffective = computed(() =>
  uniqueValue((c) => {
    const from = dateOnly(c.effective_from)
    const to = dateOnly(c.effective_to)
    if (!from && !to) return ''
    if (from && to) return `${from} → ${to}`
    if (from) return t('carbonMethod.since', { date: from })
    return `${to}`
  })
)

async function load() {
  loading.value = true
  error.value = null
  try {
    method.value = await getCarbonMethodology()
  } catch (e) {
    error.value = e
    captureError(e, { scope: 'carbon-method' })
  } finally {
    loading.value = false
  }
}

/** 该行是否有「与统一口径不同」的事实要单独说。没有就收成一行，避免卡片空一截。 */
function hasOwnFacts(c: CarbonCoefficient) {
  return Boolean(
    (sourceLine(c) && sourceLine(c) !== sharedSourceLine.value) ||
      (c.boundary && c.boundary !== sharedBoundary.value) ||
      (c.uncertainty_note && c.uncertainty_note !== sharedUncertainty.value) ||
      (effectiveLine(c) && effectiveLine(c) !== sharedEffective.value)
  )
}

/** 材质显示名：词汇表内的走本地化，表外的原样显示编码（不猜中文名）。 */
function materialName(code: string) {
  if (!code) return t('carbonMethod.material_other')
  const upper = String(code).trim().toUpperCase()
  const key = `carbonMethod.material.${upper}`
  const label = t(key)
  if (label !== key) return label
  // OTHER 是内置表的兜底品类，语义上就是「其他塑料」，不该把内部编码怼给用户看。
  if (upper === 'OTHER') return t('carbonMethod.material_other')
  return String(code).trim()
}

/** 因子固定两位小数：四位小数会让移动端数字挤成一坨，且精度本就达不到。 */
function formatFactor(v: number) {
  const n = Number(v)
  if (!Number.isFinite(n)) return '—'
  return n.toFixed(2)
}

function sourceLine(c: CarbonCoefficient) {
  const parts = [c.source_name, c.standard_version].filter((s) => s && String(s).trim() !== '')
  if (parts.length) return parts.join(' · ')
  return c.source ? String(c.source) : ''
}

function effectiveLine(c: CarbonCoefficient) {
  const from = dateOnly(c.effective_from)
  const to = dateOnly(c.effective_to)
  if (!from && !to) return ''
  if (from && to) return `${from} → ${to}`
  if (from) return t('carbonMethod.since', { date: from })
  return `${to}`
}

/** 后端存的是 DATE，可能带时间与 T；移动端只显示到日。 */
function dateOnly(v?: string | null) {
  if (!v) return ''
  const s = String(v)
  const i = s.indexOf('T')
  const d = i > 0 ? s.slice(0, i) : s
  if (!/^\d{4}-\d{2}-\d{2}$/.test(d)) return ''
  // Go 的 time.Time 零值会序列化成 0001-01-01：它是「没设置」，不是事实，不能上屏。
  const year = Number(d.slice(0, 4))
  return year >= 2000 && year <= 2100 ? d : ''
}

/** 外链只放行 http(s)：来源 URL 由运营填写，javascript: 一律不渲染。 */
function safeHref(url?: string) {
  if (!url) return ''
  const s = String(url).trim()
  return /^https?:\/\//i.test(s) ? s : ''
}

function goBack() {
  if (router.options.history.state && router.options.history.state.back) router.back()
  else router.push('/my-impact')
}

onMounted(load)
</script>

<style scoped>
.page-container {
  min-height: 100vh;
  padding: 56px 16px 32px;
  background: var(--su-ground);
}

.cm-hero {
  padding: 20px 18px;
  border-radius: 16px;
  background: linear-gradient(160deg, #1e4d3a 0%, #2e6b52 100%);
  color: #fff;
}
.cm-hero__label {
  font-size: 12px;
  opacity: 0.78;
  letter-spacing: 1px;
}
.cm-hero__title {
  margin-top: 6px;
  font-size: 21px;
  font-weight: 700;
  line-height: 1.35;
}
.cm-hero__sub {
  margin-top: 8px;
  font-size: 12.5px;
  line-height: 1.55;
  opacity: 0.86;
}

.cm-disclaimer {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  margin-top: 12px;
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid #f0e0b8;
  background: #fdf8e9;
  color: #7a5a12;
  font-size: 12.5px;
  line-height: 1.6;
}

.cm-section {
  margin-top: 18px;
}
.cm-common {
  margin-top: 14px;
  padding: 14px;
  border-radius: 14px;
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
}
.cm-common__title {
  font-size: 13px;
  font-weight: 700;
  color: var(--su-text-1);
}
.cm-section__title {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 15px;
  font-weight: 700;
  color: var(--su-text-1);
}
.cm-section__count {
  font-size: 12px;
  font-weight: 500;
  color: var(--su-text-3, #8a8a8a);
}

.cm-item {
  margin-top: 10px;
  padding: 14px;
  border-radius: 14px;
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
}
/* 没有独有事实的行收成单行：7 条同源因子读起来像一张表，而不是 7 张卡 */
.cm-item.is-compact {
  padding: 12px 14px;
}
.cm-item__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}
.cm-item__mat {
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.cm-item__factor {
  font-size: 18px;
  font-weight: 700;
  color: var(--su-primary);
  white-space: nowrap;
}
.cm-item__factor small {
  margin-left: 3px;
  font-size: 11px;
  font-weight: 500;
  color: var(--su-text-3, #8a8a8a);
}

.cm-item__facts {
  margin: 10px 0 0;
}
.cm-fact {
  display: flex;
  gap: 8px;
  margin-top: 6px;
  font-size: 12.5px;
  line-height: 1.6;
}
.cm-fact dt {
  flex: none;
  width: 52px;
  color: var(--su-text-3, #8a8a8a);
}
.cm-fact dd {
  margin: 0;
  color: var(--su-text-2);
}
.cm-fact__link {
  margin-left: 6px;
  color: var(--su-primary);
  text-decoration: underline;
}

.cm-why {
  margin-top: 18px;
  padding: 16px;
  border-radius: 14px;
  background: rgba(30, 77, 58, 0.05);
}
.cm-why__title {
  font-size: 14px;
  font-weight: 700;
  color: var(--su-text-1);
}
.cm-why__body {
  margin: 8px 0 0;
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--su-text-2);
}

.cm-empty-hint {
  margin-top: 6px;
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--su-text-3, #8a8a8a);
}
</style>
