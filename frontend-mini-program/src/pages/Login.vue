<template>
  <div class="login-page">
    <van-nav-bar :title="t('login.title')" :border="false" fixed />

    <view class="login-hero">
      <view class="login-logo">
        <van-icon name="flower-o" size="44" color="#fff" />
      </view>
      <view class="hero-title">{{ t('app.name') }}</view>
    </view>

    <view class="login-container">
      <view class="login-title">{{ t('login.subtitle') }}</view>
      <view class="login-subtitle">{{ t('login.tagline') }}</view>

      <van-button
        round
        color="var(--su-primary)"
        icon="wechat"
        @click="handleWechatLogin"
        class="login-primary-btn"
      >
        {{ t('login.wechat_login') }}
      </van-button>

      <view v-if="demoMode" class="login-demo-note">
        {{ t('login.demo_notice') }}
      </view>

      <van-cell-group inset class="login-privacy">
        <van-cell :title="t('login.privacy')" :value="t('login.agree')" is-link to="#" />
      </van-cell-group>
    </view>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, Dialog } from 'vant'
import api from '@/api'
import { useI18nStore } from '@/locale/i18n'
import { hasWechatLogin, obtainLoginCode } from '@/utils/loginIdentity'
import { userFacingError } from '@/utils/apiFailure'

const router = useRouter()
const { t } = useI18nStore()

// H5 无微信容器时走本机持久化的 guest 身份，必须在界面上如实标注。
const demoMode = ref(!hasWechatLogin())

async function handleWechatLogin() {
  try {
    showToast(t('login.login_loading'))

    // 小程序容器内走 wx.login；H5 演示环境使用本机持久化 guest code，
    // 同一设备重复登录必须落到同一账号（旧实现用时间戳，每次都是新用户）。
    const { code, demo } = await obtainLoginCode()
    demoMode.value = demo

    await api.wechatLogin(code)
    
    const me = await api.getUserMe()
    // GET /users/me 返回 { user }，昵称从 user 层取。
    const user = me && me.user
    showToast(`${t('login.login_success')}，${(user && user.nickname) || ''}！`)
    
    router.push('/')
  } catch (err) {
    Dialog.confirm({
      title: t('login.login_failed'),
      // 不直传 err.message：英文原文会让人以为是密码输错，实际可能是服务没起来
      message: userFacingError(err, t, 'login.retry'),
    }).then(() => {})
  }
}
</script>

<style scoped>
.login-demo-note { margin-top: 12px; font-size: 12px; line-height: 1.5; opacity: 0.85; }
</style>

<style scoped>
.login-page {
  min-height: 100vh;
  background: linear-gradient(160deg, var(--su-primary-deep) 0%, var(--su-primary) 55%, var(--su-primary) 100%);
  padding-bottom: 32px;
}
.login-hero {
  text-align: center;
  color: #fff;
  padding: 56px 20px 40px;
}
.login-logo {
  display: inline-flex;
  width: 88px;
  height: 88px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.16);
  align-items: center;
  justify-content: center;
  margin-bottom: 16px;
}
.hero-title {
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 0.04em;
}
.login-container {
  background: var(--su-surface);
  border-radius: var(--su-radius-card) var(--su-radius-card) 0 0;
  padding: 28px 20px 32px;
  text-align: center;
  color: var(--su-text-1);
  min-height: 60vh;
}
.login-title {
  font-size: 22px;
  font-weight: 700;
  margin-bottom: 8px;
}
.login-subtitle {
  font-size: 14px;
  color: var(--su-text-2);
}
.login-primary-btn {
  width: 100%;
  height: 44px;
  margin-top: 28px;
  border-radius: var(--su-radius-btn);
}
.login-privacy {
  margin-top: 20px;
}
.login-demo-note {
  margin-top: 12px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--su-text-2);
}
</style>