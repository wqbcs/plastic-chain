<template>
  <van-nav-bar :title="t('verifyReport.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="report-page">
    <van-cell-group inset>
      <!-- 点位取登录绑定的值班点位：让回收员手填 ID 既记不住也容易记错点位 -->
      <van-cell :title="t('verifyReport.point_label')" :value="pointLabel" :border="false" />
      <van-field
        v-model="desc"
        :label="t('verifyReport.desc_label')"
        type="textarea"
        :placeholder="t('verifyReport.desc_placeholder')"
        rows="4"
        :border="false"
      />
    </van-cell-group>
    <view v-if="!store.recoveryPointId" class="unbound-tip">{{ t('verifyReport.point_unbound') }}</view>
    <van-button type="primary" block round class="submit" :loading="loading" :disabled="!store.recoveryPointId" @click="onSubmit">
      {{ t('verifyReport.submit') }}
    </van-button>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { reportIssue } from '@/api/verifier'
import { useI18nStore } from '@/locale/i18n'
import { useVerifierStore } from '@/store/verifier'

const router = useRouter()
const { t } = useI18nStore()
const store = useVerifierStore()
const desc = ref('')
const loading = ref(false)

const pointLabel = computed(() => {
  if (store.recoveryPointName) return store.recoveryPointName
  return store.recoveryPointId ? `#${store.recoveryPointId}` : ''
})

function onBack() {
  router.back()
}

async function onSubmit() {
  const pid = Number(store.recoveryPointId) || 0
  if (!pid) {
    showToast(t('verifyReport.point_unbound'))
    return
  }
  if (!desc.value.trim()) {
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
  padding: 10px 0;
}
.unbound-tip {
  margin: 12px 16px 0;
  padding: 10px 12px;
  border-radius: var(--su-radius-card);
  background: var(--su-accent-soft, rgba(214, 136, 40, 0.12));
  color: var(--su-text-2);
  font-size: 13px;
  line-height: 1.5;
}
.submit {
  margin: 12px 16px 0;
  width: calc(100% - 32px);
}
</style>
