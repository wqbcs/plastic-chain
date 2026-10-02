<template>
  <van-nav-bar title="异常上报" left-text="返回" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="report-page">
    <van-cell-group inset>
      <van-field
        v-model="pointId"
        label="回收点ID"
        placeholder="回收点 ID"
        type="number"
        :border="false"
      />
      <van-field
        v-model="desc"
        label="问题描述"
        type="textarea"
        placeholder="描述现场异常情况"
        rows="4"
        :border="false"
      />
    </van-cell-group>
    <van-button type="warning" block round class="submit" :loading="loading" @click="onSubmit">
      提交上报
    </van-button>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { reportIssue } from '@/api/verifier'

const router = useRouter()
const pointId = ref('')
const desc = ref('')
const loading = ref(false)

function onBack() {
  router.back()
}

async function onSubmit() {
  const pid = Number(pointId.value)
  if (!pid || !desc.value.trim()) {
    Toast('请填写回收点与问题描述')
    return
  }
  loading.value = true
  try {
    await reportIssue(pid, desc.value.trim())
    Toast('异常已上报')
    desc.value = ''
  } catch (e) {
    Toast('上报失败')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.report-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding: 20rpx 0;
}
.submit {
  margin: 24rpx 24rpx 0;
  width: calc(100% - 48rpx);
}
</style>
