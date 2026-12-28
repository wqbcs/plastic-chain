<template>
  <div class="page-container">
    <van-nav-bar
      :title="t('sharedCarbon.title')"
      :left-text="t('common.back')"
      left-arrow
      :border="false"
      fixed
      @click-left="goBack"
    />

    <ErrorBoundary :error="error" @retry="load">
      <SkeletonLoader :loading="loading && !view" :row="4">
        <!-- 令牌无效 / 过期：这不是「出错」，是链接本身失效，要说明白而不是报错 -->
        <view v-if="!loading && invalid" class="sc-invalid">
          <van-icon name="clock-o" size="40" class="sc-invalid__icon" />
          <div class="sc-invalid__title">{{ t('sharedCarbon.invalid_title') }}</div>
          <div class="sc-invalid__body">{{ t('sharedCarbon.invalid_body') }}</div>
          <van-button type="primary" round block class="sc-cta" @click="goMyImpact">
            {{ t('sharedCarbon.invalid_cta') }}
          </van-button>
        </view>

        <template v-if="view && !invalid">
          <view class="sc-hero">
            <div class="sc-hero__label">{{ t('sharedCarbon.headline') }}</div>
            <div class="sc-hero__number">
              {{ Number(view.carbon_kg || 0).toFixed(1) }}<span class="sc-hero__unit">{{ t('sharedCarbon.unit') }}</span>
            </div>
            <div v-if="view.expires_at" class="sc-hero__expiry">
              {{ t('sharedCarbon.valid_until', { date: humanDate(view.expires_at) }) }}
            </div>
          </view>

          <!-- 披露边界：这条链接能证明什么、不能证明什么，写清楚比装神秘更重要 -->
          <view class="sc-scope">
            <div class="sc-scope__row">
              <van-icon name="passed" size="15" />
              <span>{{ t('sharedCarbon.scope_yes') }}</span>
            </div>
            <div class="sc-scope__row sc-scope__row--muted">
              <van-icon name="shield-o" size="15" />
              <span>{{ t('sharedCarbon.scope_no') }}</span>
            </div>
          </view>

          <view class="sc-note">{{ t('sharedCarbon.note') }}</view>

          <van-button type="primary" round block class="sc-cta" @click="goFindPoints">
            {{ t('sharedCarbon.cta') }}
          </van-button>
        </template>
      </SkeletonLoader>
    </ErrorBoundary>
  </div>
</template>

<script setup lang="ts">
/**
 * 碳分享落地页（S-04 的消费者侧落点）。
 *
 * 为什么这一页必须存在：分享卡如果只是一张图，朋友看到的「减碳 3.4 kg」无法验证，
 * 等于自说自话。这一页让任何拿到链接的人读到同一个数字，并且能看见：
 *   - 这条链接什么时候失效（后端 expires_at）；
 *   - 它只授予「读碳账本」这一件事，不含身份与明细。
 *
 * 令牌放在 URL 里，是分享的凭证本身；页面不需要登录，也不该要求登录。
 */
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { getSharedCarbon } from '@/api/carbon'
import type { SharedCarbonView } from '@/api/carbon'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const route = useRoute()
const router = useRouter()
const { t } = useI18nStore()

const loading = ref(true)
const error = ref<unknown>(null)
const invalid = ref(false)
const view = ref<SharedCarbonView | null>(null)

const token = computed(() => String(route.params.token || ''))

async function load() {
  loading.value = true
  error.value = null
  invalid.value = false
  if (!token.value) {
    // 没令牌不是网络问题：直接判为失效链接，别让人点「重试」点一百次
    loading.value = false
    invalid.value = true
    return
  }
  try {
    view.value = await getSharedCarbon(token.value)
  } catch (e) {
    const status = (e as { status?: number; response?: { status?: number } }) || {}
    const code = Number(status.status || status.response?.status || 0)
    // 404/401 是「令牌失效」，其余才是真异常 —— 两者对用户的含义完全不同
    if (code === 404 || code === 401) {
      invalid.value = true
    } else {
      error.value = e
      captureError(e, { scope: 'shared-carbon' })
    }
  } finally {
    loading.value = false
  }
}

/** 只显示到分钟：分享链接的有效期精度不需要秒，多一位只是噪声。 */
function humanDate(iso: string) {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/**
 * 转化落点：直奔「附近回收点」，而不是回首页让路人再找一遍入口。
 * 这一页的访客不是老用户，最短路径就是「哪里有回收点 → 去投」。
 */
function goFindPoints() {
  router.push('/map-nearby')
}

/** 失效页的 CTA：他有兴趣，就带他去自己的碳账本（未登录会由路由守卫接走） */
function goMyImpact() {
  router.push('/my-impact')
}

function goBack() {
  if (router.options.history.state && router.options.history.state.back) router.back()
  else router.push('/')
}

onMounted(load)
</script>

<style scoped>
.page-container {
  min-height: 100vh;
  padding: 56px 16px 32px;
  background: var(--su-ground);
}

.sc-hero {
  padding: 24px 18px;
  border-radius: 18px;
  background: linear-gradient(160deg, #1e4d3a 0%, #2e6b52 100%);
  color: #fff;
  text-align: center;
}
.sc-hero__label {
  font-size: 12.5px;
  opacity: 0.8;
}
.sc-hero__number {
  margin-top: 8px;
  font-size: 44px;
  font-weight: 700;
  line-height: 1.1;
}
.sc-hero__unit {
  margin-left: 6px;
  font-size: 14px;
  font-weight: 500;
  opacity: 0.86;
}
.sc-hero__expiry {
  margin-top: 10px;
  font-size: 12px;
  opacity: 0.78;
}

.sc-scope {
  margin-top: 14px;
  padding: 14px;
  border-radius: 14px;
  background: var(--su-surface);
  box-shadow: var(--su-shadow);
}
.sc-scope__row {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  font-size: 13px;
  line-height: 1.55;
  color: var(--su-text-1);
}
.sc-scope__row + .sc-scope__row {
  margin-top: 10px;
}
.sc-scope__row--muted {
  color: var(--su-text-3, #8a8a8a);
}

.sc-note {
  margin-top: 12px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--su-text-3, #8a8a8a);
}

.sc-cta {
  margin-top: 20px;
}

.sc-invalid {
  padding: 40px 20px;
  text-align: center;
}
.sc-invalid__icon {
  color: #c9a227;
}
.sc-invalid__title {
  margin-top: 12px;
  font-size: 16px;
  font-weight: 600;
  color: var(--su-text-1);
}
.sc-invalid__body {
  margin-top: 8px;
  font-size: 13px;
  line-height: 1.7;
  color: var(--su-text-2);
}
</style>
