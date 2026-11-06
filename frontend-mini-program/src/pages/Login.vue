<template>
  <div class="login-page">
    <van-nav-bar :title="t('login.title')" :border="false" fixed />

    <view class="login-container">
      <view class="login-logo">
        <van-icon name="leaf-o" size="80" color="#4CAF50" />
      </view>
      <view class="login-title">{{ t('login.subtitle') }}</view>
      <view class="login-subtitle">{{ t('login.tagline') }}</view>

      <van-button
        round
        color="#4CAF50"
        icon="wechat"
        @click="handleWechatLogin"
        style="width: 100%; height: 44px; margin-top: 30px;"
      >
        {{ t('login.wechat_login') }}
      </van-button>

      <view v-if="demoMode" class="login-demo-note">
        {{ t('login.demo_notice') }}
      </view>

      <van-cell-group inset style="margin-top: 20px;">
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
      message: err.message || t('login.retry')
    }).then(() => {})
  }
}
</script>

<style scoped>
.login-demo-note { margin-top: 12px; font-size: 12px; line-height: 1.5; opacity: 0.85; }
</style>

<style scoped>.login-page { min-height: 100vh; background: linear-gradient(135deg, #4CAF50 0%, #66BB6A 100%); padding-top: 80px; .login-container { text-align: center; color: white; padding: 0 20px 40px; .login-logo { display: inline-block; width: 100px; height: 100px; border-radius: 50%; background: rgba(255, 255, 255, 0.2); display: flex; align-items: center; justify-content: center; margin-bottom: 20px; backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px); }.login-title { font-size: 28px; font-weight: bold; margin-bottom: 10px; text-shadow: 0 2px 4px rgba(0,0,0,0.2); }.login-subtitle { font-size: 14px; opacity: 0.9; }}}</style>