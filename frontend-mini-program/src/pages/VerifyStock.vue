<template>
  <van-nav-bar :title="t('verifyStock.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="stock-page">
    <van-cell-group inset>
      <van-field
        v-model="pointId"
        :label="t('verifyReport.point_id_label')"
        :placeholder="t('verifyReport.point_id_placeholder')"
        type="number"
        :border="false"
      />
      <van-field
        v-model="weight"
        :label="t('verifyStock.weight_label')"
        :placeholder="t('verifyStock.weight_placeholder')"
        type="digit"
        :border="false"
      />
    </van-cell-group>
    <van-button type="primary" block round class="submit" :loading="loading" @click="onSubmit">
      {{ t('verifyStock.submit') }}
    </van-button>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { registerStock } from '@/api/verifier'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()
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
    showToast(t('verifyStock.required'))
    return
  }
  loading.value = true
  try {
    await registerStock(pid, kg)
    showToast(t('verifyStock.success'))
    weight.value = ''
  } catch (e) {
    showToast(t('verifyStock.failed'))
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.stock-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 20rpx 0;
}
.submit {
  margin: 24rpx 24rpx 0;
  width: calc(100% - 48rpx);
}
</style>
