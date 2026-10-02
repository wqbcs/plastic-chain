import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import { config } from 'vant'
import App from './App.vue'
import router from './router'

// Vant 4 配置 - 按需导入，国际化设置等
config({
  theme: {
    colors: {
      primary: '#4CAF50',
      primaryLight: '#E8F5E9',
      textPrimary: '#212121',
      textSecondary: '#757571'
    }
  },
  ripple: true // 启用涟漪效果
})

const app = createApp(App)
app.use(createPinia())
app.use(router, { mode: 'history', base: import.meta.env.BASE_URL })
app.mount('#app')

export default app