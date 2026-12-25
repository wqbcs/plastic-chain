<template>
  <van-nav-bar :title="t('verifyReport.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="report-page">
    <van-cell-group inset>
      <van-field
        v-model="pointId"
        :label="t('verifyReport.point_id_label')"
        :placeholder="t('verifyReport.point_id_placeholder')"
        type="number"
        :border="false"
      />
      <van-field
        v-model="desc"
        :label="t('verifyReport.desc_label')"
        type="textarea"
        :placeholder="t('verifyReport.desc_placeholder')"
        rows="4"
        :border="false"
      />
    </van-cell-group>
    <van-button type="warning" block round class="submit" :loading="loading" @click="onSubmit">
      {{ t('verifyReport.submit') }}
    </van-button>
  </view>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { reportIssue } from '@/api/verifier'
import { useI18nStore } from '@/locale/i18n'

const router = useRouter()
const { t } = useI18nStore()
const pointId = ref('')
const desc = ref('')
const loading = ref(false)

function onBack() {
  router.back()
}

async function onSubmit() {
  const pid = Number(pointId.value)
  if (!pid || !desc.value.trim()) {
    showToast(t('verifyReport.required'))
    return
  }
  loading.value = true
  try {
    await reportIssue(pid, desc.value.trim())
    showToast(t('verifyReport.success'))
    desc.value = ''
  } catch (e) {
    showToast(t('verifyReport.failed'))
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.report-page {
  min-height: 100vh;
  background: var(--su-ground);
  padding: 20rpx 0;
}
.submit {
  margin: 24rpx 24rpx 0;
  width: calc(100% - 48rpx);
}
</style>
