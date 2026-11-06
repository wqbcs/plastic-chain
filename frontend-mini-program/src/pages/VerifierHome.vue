<template>
  <van-nav-bar :title="t('verifierHome.title')" safe-area-inset-top>
    <template #right>
      <van-button v-if="store.isLoggedIn()" size="small" type="default" plain @click="onLogout">
        {{ t('verifierHome.logout') }}
      </van-button>
    </template>
  </van-nav-bar>

  <view class="verifier-page">
    <!-- 未登录：登录表单 -->
    <van-cell-group v-if="!store.isLoggedIn()" inset class="login-card">
      <van-field
        v-model="phone"
        :label="t('verifierHome.phone_label')"
        :placeholder="t('verifierHome.phone_placeholder')"
        type="tel"
        :border="false"
      />
      <van-field
        v-model="password"
        :label="t('verifierHome.password_label')"
        :placeholder="t('verifierHome.password_placeholder')"
        type="password"
        :border="false"
      />
      <van-button
        type="primary"
        block
        round
        class="login-btn"
        :loading="store.loading"
        @click="onLogin"
      >
        {{ t('verifierHome.login') }}
      </van-button>
    </van-cell-group>

    <!-- 已登录：功能入口 -->
    <template v-else>
      <van-cell-group inset class="welcome">
        <van-cell :title="t('verifierHome.role_label')" :value="roleLabel" />
        <van-cell v-if="lastVerifyText" :title="t('verifierHome.recent_verify')" :label="lastVerifyText" />
      </van-cell-group>

      <section class="action-grid">
        <div class="action-card primary" @click="goScan">
          <van-icon name="scan" size="36" />
          <div class="action-name">{{ t('verifierHome.action_scan') }}</div>
          <div class="action-desc">{{ t('verifierHome.action_scan_desc') }}</div>
        </div>
        <div class="action-card" @click="goStock">
          <van-icon name="records" size="36" />
          <div class="action-name">{{ t('verifierHome.action_stock') }}</div>
          <div class="action-desc">{{ t('verifierHome.action_stock_desc') }}</div>
        </div>
        <div class="action-card warn" @click="goReport">
          <van-icon name="warning-o" size="36" />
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
import { Toast } from 'vant'
import { useVerifierStore } from '@/store/verifier'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const store = useVerifierStore()
const { t } = useI18nStore()
const phone = ref('')
const password = ref('')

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
    Toast(t('verifierHome.missing_credentials'))
    return
  }
  try {
    await store.login(phone.value, password.value)
    Toast(t('verifierHome.login_success'))
  } catch (e) {
    Toast(t('verifierHome.login_failed'))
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
  Toast(t('verifierHome.logged_out'))
}
</script>

<style scoped>
.verifier-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding: 20rpx 0;
}
.login-card {
  margin-top: 24rpx;
}
.login-btn {
  margin: 24rpx 24rpx 0;
  width: calc(100% - 48rpx);
}
.welcome {
  margin-top: 24rpx;
}
.action-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16rpx;
  padding: 24rpx 16rpx;
}
.action-card {
  background: #fff;
  border-radius: 14px;
  padding: 28rpx 10rpx;
  text-align: center;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
  cursor: pointer;
}
.action-card.primary {
  color: #2e7d32;
}
.action-card.warn {
  color: #ed6a0c;
}
.action-name {
  margin-top: 10rpx;
  font-size: 15px;
  font-weight: 600;
}
.action-desc {
  margin-top: 4rpx;
  font-size: 11px;
  color: #969799;
}
</style>
