<template>
  <van-nav-bar title="核验员工作台" safe-area-inset-top>
    <template #right>
      <van-button v-if="store.isLoggedIn()" size="small" type="default" plain @click="onLogout">
        退出
      </van-button>
    </template>
  </van-nav-bar>

  <view class="verifier-page">
    <!-- 未登录：登录表单 -->
    <van-cell-group v-if="!store.isLoggedIn()" inset class="login-card">
      <van-field
        v-model="phone"
        label="手机号"
        placeholder="回收点联系手机号"
        type="tel"
        :border="false"
      />
      <van-field
        v-model="password"
        label="密码"
        placeholder="登录密码"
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
        登录
      </van-button>
    </van-cell-group>

    <!-- 已登录：功能入口 -->
    <template v-else>
      <van-cell-group inset class="welcome">
        <van-cell title="核准身份" :value="roleLabel" />
        <van-cell v-if="lastVerifyText" :title="'最近核验'" :label="lastVerifyText" />
      </van-cell-group>

      <section class="action-grid">
        <div class="action-card primary" @click="goScan">
          <van-icon name="scan" size="36" />
          <div class="action-name">扫码核验</div>
          <div class="action-desc">扫描用户投递码</div>
        </div>
        <div class="action-card" @click="goStock">
          <van-icon name="records" size="36" />
          <div class="action-name">登记库存</div>
          <div class="action-desc">回收重量入库</div>
        </div>
        <div class="action-card warn" @click="goReport">
          <van-icon name="warning-o" size="36" />
          <div class="action-name">异常上报</div>
          <div class="action-desc">上报现场问题</div>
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
import { reportIssue } from '@/api/verifier'

const router = useRouter()
const store = useVerifierStore()
const phone = ref('')
const password = ref('')
const reportDesc = ref('')
const reportPointId = ref(0)

const roleLabel = computed(() => (store.role === 'manager' ? '回收点管理员' : store.role || '-'))

const lastVerifyText = computed(() => {
  const r = store.lastResult
  if (!r) return ''
  if (r.status === 'VERIFIED') return `订单 #${r.order_id} 已核验 +${r.points || 0} 分`
  if (r.status === 'REJECTED') return `订单已拒绝`
  return `订单 #${r.order_id || '-'}`
})

async function onLogin() {
  if (!phone.value || !password.value) {
    Toast('请填写手机号和密码')
    return
  }
  try {
    await store.login(phone.value, password.value)
    Toast('登录成功')
  } catch (e) {
    Toast('登录失败：账号或密码错误')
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

async function submitReport() {
  if (!reportPointId.value || !reportDesc.value) {
    Toast('请填写回收点与描述')
    return
  }
  try {
    await reportIssue(reportPointId.value, reportDesc.value)
    Toast('异常已上报')
    reportDesc.value = ''
  } catch (e) {
    Toast('上报失败')
  }
}

function onLogout() {
  store.logout()
  Toast('已退出')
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
