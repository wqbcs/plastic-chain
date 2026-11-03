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

const router = useRouter()
const { t } = useI18nStore()

async function handleWechatLogin() {
  try {
    showToast(t('login.login_loading'))
    
    // 模拟获取 code - 真实小程序中通过 wx.login 获取
    const mockCode = 'mock_wechat_code_' + Date.now()
    
    await api.wechatLogin(mockCode)
    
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

<style scoped>.login-page { min-height: 100vh; background: linear-gradient(135deg, #4CAF50 0%, #66BB6A 100%); padding-top: 80px; .login-container { text-align: center; color: white; padding: 0 20px 40px; .login-logo { display: inline-block; width: 100px; height: 100px; border-radius: 50%; background: rgba(255, 255, 255, 0.2); display: flex; align-items: center; justify-content: center; margin-bottom: 20px; backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px); }.login-title { font-size: 28px; font-weight: bold; margin-bottom: 10px; text-shadow: 0 2px 4px rgba(0,0,0,0.2); }.login-subtitle { font-size: 14px; opacity: 0.9; }}}</style>