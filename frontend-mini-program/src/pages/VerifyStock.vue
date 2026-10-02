<template>
  <van-nav-bar title="登记库存" left-text="返回" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="stock-page">
    <van-cell-group inset>
      <van-field
        v-model="pointId"
        label="回收点ID"
        placeholder="回收点 ID"
        type="number"
        :border="false"
      />
      <van-field
        v-model="weight"
        label="重量(kg)"
        placeholder="本次入库重量"
        type="digit"
        :border="false"
      />
    </van-cell-group>
    <van-button type="primary" block round class="submit" :loading="loading" @click="onSubmit">
      确认入库
    </van-button>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Toast } from 'vant'
import { registerStock } from '@/api/verifier'

const router = useRouter()
const pointId = ref('')
const weight = ref('')
const loading = ref(false)

function onBack() {
  router.back()
}

async function onSubmit() {
  const pid = Number(pointId.value)
  const kg = Number(weight.value)
  if (!pid || !(kg > 0)) {
    Toast('请填写正确的回收点与重量')
    return
  }
  loading.value = true
  try {
    await registerStock(pid, kg)
    Toast('库存已登记')
    weight.value = ''
  } catch (e) {
    Toast('登记失败')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.stock-page {
  min-height: 100vh;
  background: #f7f8fa;
  padding: 20rpx 0;
}
.submit {
  margin: 24rpx 24rpx 0;
  width: calc(100% - 48rpx);
}
</style>
