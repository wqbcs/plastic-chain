<template>
  <el-container class="admin-layout">
    <el-aside width="220px" class="admin-aside">
      <div class="brand">
        <span class="brand-logo">♻</span>
        <span class="brand-name">塑链 · 运营后台</span>
      </div>
      <el-menu :default-active="activeMenu" router class="admin-menu" background-color="#173a26" text-color="#c0c4cc" active-text-color="#ffffff">
        <el-menu-item v-for="item in menus" :key="item.path" :index="item.path">
          <el-icon><component :is="item.icon" /></el-icon>
          <span>{{ item.title }}</span>
        </el-menu-item>
      </el-menu>
    </el-aside>

    <el-container>
      <el-header class="admin-header">
        <div class="header-title">
          <span class="crumb-root">运营后台</span>
          <span class="crumb-sep">/</span>
          <span class="crumb-current">{{ currentTitle }}</span>
        </div>
        <el-dropdown @command="onCommand">
          <span class="header-user">
            {{ roleText }}
            <el-icon><ArrowDown /></el-icon>
          </span>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="logout">退出登录</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </el-header>

      <el-main class="admin-main">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { ElMessageBox } from 'element-plus'
import { useAuthStore } from '@/store/auth'
import { roleLabel } from '@/utils/constants'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const { admin } = storeToRefs(auth)

const menus = [
  { path: '/dashboard', title: '运营看板', icon: 'DataLine' },
  { path: '/users', title: '用户管理', icon: 'User' },
  { path: '/exchange-items', title: '兑换商品', icon: 'Goods' },
  { path: '/recovery-points', title: '回收点', icon: 'Location' },
  { path: '/orders', title: '兑换订单', icon: 'List' },
  { path: '/configs', title: '系统配置', icon: 'Setting' },
  { path: '/team-manage', title: '团队管理', icon: 'OfficeBuilding' },
  { path: '/carbon-factors', title: '碳因子管理', icon: 'Coin' },
  { path: '/notification-broadcast', title: '通知群发', icon: 'Bell' },
  { path: '/verify-review', title: '核验审核', icon: 'Stamp' },
  { path: '/bigscreen', title: '实时大屏', icon: 'Histogram' },
  { path: '/organization-manage', title: '组织管理', icon: 'School' },
  { path: '/contest-config', title: '赛事配置', icon: 'Trophy' },
  { path: '/processing-shop-manage', title: '加工坊协作', icon: 'Shop' },
  // 护照是这套系统对外最硬的凭证（离线可验签），运营却一直没地方看：
  // 印章、eIDAS、DPP 注册、证书四个状态全散在接口里。单独一页把它摆出来。
  { path: '/passports', title: '批次护照', icon: 'Tickets' },
  { path: '/dispatch-board', title: '调度看板', icon: 'Odometer' },
  { path: '/dispatch-list', title: '派单列表', icon: 'Sort' },
  { path: '/dispatch-audit', title: '改派审计', icon: 'DocumentChecked' },
  { path: '/satisfaction', title: '满意度调研', icon: 'ChatDotRound' },
  { path: '/appeals', title: '申诉工单', icon: 'WarningFilled' },
]

const activeMenu = computed(() => route.path)
const currentTitle = computed(() => route.meta.title || '运营管理')
const roleText = computed(() => (admin.value ? roleLabel(admin.value.role) : '未登录'))

async function onCommand(cmd) {
  if (cmd === 'logout') {
    try {
      await ElMessageBox.confirm('确认退出登录？', '提示', { type: 'warning' })
    } catch (e) {
      return
    }
    await auth.logout()
    router.replace({ name: 'login' })
  }
}
</script>

<style scoped>
.admin-layout {
  height: 100vh;
}
.admin-aside {
  background: linear-gradient(180deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
}
.brand {
  height: 56px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 16px;
  color: var(--su-surface);
  font-weight: 600;
}
.brand-logo {
  font-size: 22px;
}
.admin-menu {
  border-right: none;
}
.admin-header {
  background: var(--su-surface);
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-bottom: 1px solid var(--su-line);
}
.header-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--su-text-3);
  font-weight: 400;
}
.crumb-root {
  color: var(--su-text-3);
}
.crumb-sep {
  color: var(--su-line);
}
.crumb-current {
  color: var(--su-text-2);
  font-weight: 500;
}
.header-user {
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.admin-main {
  background: var(--su-ground);
  padding: 16px;
}
</style>
