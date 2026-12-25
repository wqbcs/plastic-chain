<template>
  <view class="verifier-page">
    <!-- 品牌头部 -->
    <header class="v-brand">
      <view class="v-brand-logo">
        <svg viewBox="0 0 24 24" width="26" height="26" fill="none" stroke="#1F4D33" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z" />
          <path d="M9 12l2 2 4-4" />
        </svg>
      </view>
      <view class="v-brand-text">
        <div class="v-brand-title">{{ t('verifierHome.title') }}</div>
        <div class="v-brand-sub">{{ t('verifierHome.tagline') }}</div>
      </view>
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

      <section class="action-grid">
        <div class="action-card primary" @click="goScan">
          <van-icon name="scan" size="34" />
          <div class="action-name">{{ t('verifierHome.action_scan') }}</div>
          <div class="action-desc">{{ t('verifierHome.action_scan_desc') }}</div>
        </div>
        <div class="action-card" @click="goStock">
          <van-icon name="records" size="34" />
          <div class="action-name">{{ t('verifierHome.action_stock') }}</div>
          <div class="action-desc">{{ t('verifierHome.action_stock_desc') }}</div>
        </div>
        <div class="action-card warn" @click="goReport">
          <van-icon name="warning-o" size="34" />
          <div class="action-name">{{ t('verifierHome.action_report') }}</div>
          <div class="action-desc">{{ t('verifierHome.action_report_desc') }}</div>
        </div>
      </section>
    </template>
  </view>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const store = useVerifierStore()
const { t } = useI18nStore()
const phone = ref('')
const password = ref('')
const showPwd = ref(false)

const roleLabel = computed(() =>
  store.role === 'manager' ? t('verifierHome.role_manager') : store.role || '-'
)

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
</script>

<style scoped>
.verifier-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding-bottom: 32px;
}

/* 品牌头部 */
.v-brand {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 40px 20px 56px;
  background: linear-gradient(160deg, var(--su-primary-deep) 0%, var(--su-primary) 60%);
}
.v-brand-logo {
  display: inline-flex;
  width: 52px;
  height: 52px;
  border-radius: var(--su-radius-icon);
  background: var(--su-surface);
  align-items: center;
  justify-content: center;
  box-shadow: var(--su-shadow);
  flex: none;
}
.v-brand-title {
  font-size: 21px;
  font-weight: 700;
  color: #fff;
  letter-spacing: 0.03em;
}
.v-brand-sub {
  margin-top: 4px;
  font-size: 13px;
  color: rgba(255, 255, 255, 0.78);
}

/* 登录卡片 */
.v-card {
  position: relative;
  margin: -28px 16px 0;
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

/* 已登录欢迎卡 */
.v-welcome {
  position: relative;
  margin: -28px 16px 0;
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

.action-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
  padding: 24px 16px 0;
}
.action-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 28px 10px;
  text-align: center;
  box-shadow: var(--su-shadow);
  cursor: pointer;
}
.action-card.primary {
  color: var(--su-primary);
}
.action-card.warn {
  color: var(--su-accent);
}
.action-name {
  margin-top: 10px;
  font-size: 15px;
  font-weight: 600;
  color: var(--su-text-1);
}
.action-desc {
  margin-top: 4px;
  font-size: 11px;
  color: var(--su-text-3);
}
</style>
