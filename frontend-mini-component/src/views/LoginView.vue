<template>
  <div class="login-wrap">
    <el-card class="login-card">
      <div class="login-head">
        <span class="logo">♻</span>
        <h2>塑链 · 运营管理后台</h2>
        <p class="sub">循环数字孪生系统 · 运营控制台</p>
      </div>
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent>
        <el-form-item label="管理员账号" prop="username">
          <el-input v-model="form.username" placeholder="请输入账号" :prefix-icon="User" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            placeholder="请输入密码"
            :prefix-icon="Lock"
            @keyup.enter="onSubmit"
          />
        </el-form-item>
        <el-button type="primary" :loading="loading" class="submit-btn" @click="onSubmit">
          登录
        </el-button>
      </el-form>
    </el-card>
  </div>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { User, Lock } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '@/store/auth'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const formRef = ref(null)
const loading = ref(false)
const form = reactive({ username: '', password: '' })
const rules = {
  username: [{ required: true, message: '请输入账号', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

async function onSubmit() {
  if (!formRef.value) return
  await formRef.value.validate(async (valid) => {
    if (!valid) return
    loading.value = true
    try {
      await auth.login(form.username, form.password)
      ElMessage.success('登录成功')
      const redirect = route.query.redirect || '/dashboard'
      router.replace(redirect)
    } catch (e) {
      // 错误已由拦截器统一提示
    } finally {
      loading.value = false
    }
  })
}
</script>

<style scoped>
.login-wrap {
  height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, var(--su-primary-deep) 0%, var(--su-primary) 100%);
}
.login-card {
  width: 380px;
  padding: 8px 12px;
}
.login-head {
  text-align: center;
  margin-bottom: 12px;
}
.logo {
  font-size: 36px;
}
.login-head h2 {
  margin: 8px 0 4px;
  font-size: 20px;
}
.sub {
  margin: 0;
  color: var(--su-text-3);
  font-size: 13px;
}
.submit-btn {
  width: 100%;
}
</style>
