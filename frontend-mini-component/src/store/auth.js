import { defineStore } from 'pinia'
import http from '@/api/index'
import * as authApi from '@/api/auth'

// 认证状态：token 持久化在 localStorage（key admin_console_auth）
export const useAuthStore = defineStore('auth', {
  state: () => ({
    admin: null, // { admin_id, role }
    initialized: false,
  }),
  getters: {
    isLoggedIn: (state) => {
      const t = http.getStoredTokens()
      return !!(t && t.access_token)
    },
    accessToken: () => {
      const t = http.getStoredTokens()
      return t ? t.access_token : ''
    },
    role: (state) => (state.admin ? state.admin.role : ''),
  },
  actions: {
    // 从本地存储恢复登录态（应用启动调用）
    init() {
      const tokens = http.getStoredTokens()
      if (tokens) {
        this.admin = tokens.admin || null
      }
      this.initialized = true
      return tokens
    },
    async login(username, password) {
      const data = await authApi.adminLogin(username, password)
      // data: { admin_id, role, access_token }；refresh_token 在 HttpOnly Cookie，不落 LS
      http.persistTokens({
        access_token: data.access_token,
        admin: { admin_id: data.admin_id, role: data.role },
        updated_at: Date.now(),
      })
      this.admin = { admin_id: data.admin_id, role: data.role }
      return data
    },
    async logout() {
      await authApi.logout()
      this.admin = null
    },
  },
})
