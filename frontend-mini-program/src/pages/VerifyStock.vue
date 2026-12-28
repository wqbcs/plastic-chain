<template>
  <van-nav-bar :title="t('verifyStock.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="stock-page">
    <van-cell-group inset>
      <!-- 点位不再让回收员手填：登录即绑定值班点位，手填只会把库存记到别人的点上 -->
      <van-cell :title="t('verifyStock.point_label')" :value="pointLabel" :border="false" />
      <van-field
        v-model="weight"
        :label="t('verifyStock.weight_label')"
        :placeholder="t('verifyStock.weight_placeholder')"
        type="digit"
        :border="false"
      />
    </van-cell-group>
    <view v-if="!store.recoveryPointId" class="unbound-tip">{{ t('verifyStock.point_unbound') }}</view>
    <van-button type="primary" block round class="submit" :loading="loading" :disabled="!store.recoveryPointId" @click="onSubmit">
      {{ t('verifyStock.submit') }}
    </van-button>
  </view>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { registerStock } from '@/api/verifier'
import { useI18nStore } from '@/locale/i18n'
import { useVerifierStore } from '@/store/verifier'

const router = useRouter()
const { t } = useI18nStore()
const store = useVerifierStore()
const weight = ref('')
const loading = ref(false)

/** 展示用点位名：有名字用名字，只有 ID 时退回 #ID，都没有则留空由未绑定提示兜底。 */
const pointLabel = computed(() => {
  if (store.recoveryPointName) return store.recoveryPointName
  return store.recoveryPointId ? `#${store.recoveryPointId}` : ''
})

function onBack() {
  router.back()
}

async function onSubmit() {
  // 以登录绑定的点位为准；store 里没有就说明这个账号还没绑点位，不能猜。
  const pid = Number(store.recoveryPointId) || 0
  const kg = Number(weight.value)
  if (!pid) {
    showToast(t('verifyStock.point_unbound'))
    return
  }
  if (!(kg > 0)) {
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
