<template>
  <van-nav-bar :title="t('verifyStock.title')" :left-text="t('common.back')" left-arrow @click-left="onBack" safe-area-inset-top />
  <view class="stock-page">
    <van-cell-group inset>
      <!-- 点位不再让回收员手填：登录即绑定值班点位，手填只会把库存记到别人的点上 -->
      <van-cell :title="t('verifyStock.point_label')" :value="pointLabel" :border="false" />
      <!-- 登记库存这件事的决策依据是这个点现在还剩多少容量。
           以前这一屏只有一个裸输入框，回收员不知道收不收得下、要不要叫清运，
           只能凭感觉往里填。库存走 /m/point（按令牌查自己绑的点位）：
           C 端公开列表只返回真实数据源的点位，演示点会被过滤掉。 -->
      <van-cell :title="stockText" :label="capacityLabel" :border="false" />
      <van-cell v-if="clearedLabel" :title="clearedLabel" :border="false" />
      <!-- type="digit" 在 Vant 4 里是「整数键盘」：Field 会调用 formatNumber(value, false, false)，
           小数点后面的内容被直接切掉 —— 实测输入 1.5 变成 1，库存少记 0.5kg，
           而这一屏记的重量会直接影响碳核算与积分。要允许小数必须用 number。 -->
      <van-field
        v-model="weight"
        :label="t('verifyStock.weight_label')"
        :placeholder="t('verifyStock.weight_placeholder')"
        type="number"
        :min="0"
        :border="false"
      />
    </van-cell-group>
    <view v-if="overCapacityText" class="capacity-warn">{{ overCapacityText }}</view>
    <view v-if="!store.recoveryPointId" class="unbound-tip">{{ t('verifyStock.point_unbound') }}</view>
    <van-button type="primary" block round class="submit" :loading="loading" :disabled="!store.recoveryPointId" @click="onSubmit">
      {{ t('verifyStock.submit') }}
    </van-button>
    <view v-if="lastResult" class="result-tip" :class="{ 'is-over': overCapacityText }">{{ lastResult }}</view>
  </view>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { showToast } from 'vant'
import { registerStock, getMyPoint } from '@/api/verifier'
import { useI18nStore } from '@/locale/i18n'
import { useVerifierStore } from '@/store/verifier'
import { stockHeadline, capacityHeadline, clearedHeadline, overCapacityOf, afterSubmitText } from '@/utils/verifyStock'

const router = useRouter()
const { t } = useI18nStore()
const store = useVerifierStore()
const weight = ref('')
const loading = ref(false)
/** 本点位库存快照（current_stock_kg / capacity_per_day_kg / cleared_days_ago） */
const point = ref(null)
const stockState = ref('loading') // loading | ready | unknown
const lastResult = ref('')

/** 展示用点位名：有名字用名字，只有 ID 时退回 #ID，都没有则由未绑定提示兜底。 */
const pointLabel = computed(() => {
  if (store.recoveryPointName) return store.recoveryPointName
  return store.recoveryPointId ? `#${store.recoveryPointId}` : ''
})

const stockText = computed(() => stockHeadline(point.value, stockState.value, t))
const capacityLabel = computed(() => capacityHeadline(point.value, t))
const clearedLabel = computed(() => clearedHeadline(point.value, t))

/** 本次入库后会不会超日容量。超了不拦人，只提醒叫车 —— 现场拦下来只会让料没处放。 */
const overCapacityText = computed(() => overCapacityOf(point.value, weight.value, t))

async function loadPoint() {
  const pid = Number(store.recoveryPointId) || 0
  if (!pid) { stockState.value = 'unknown'; return }
  // 未登录时没有 M 令牌，发出去只会 401，直接按「读不到」处理
  if (!store.token) { stockState.value = 'unknown'; return }
  try {
    point.value = await getMyPoint(pid)
    stockState.value = 'ready'
  } catch (e) {
    // 库存读不到不该挡住登记：登记本身走 /m/stock，与这条只读请求无关
    stockState.value = 'unknown'
  }
}

onMounted(loadPoint)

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
    lastResult.value = ''
    // 重新读一次真实库存再回显：自己算 current + kg 会在并发入库时撒谎，
    // 而这一屏的唯一价值就是「现在到底有多少」。
    await loadPoint()
    lastResult.value = afterSubmitText(kg, point.value, t)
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
.capacity-warn {
  margin: 12px 16px 0;
  padding: 10px 12px;
  border-radius: var(--su-radius-card);
  background: var(--su-accent-soft, rgba(214, 136, 40, 0.12));
  color: var(--su-text-2);
  font-size: 13px;
  line-height: 1.5;
}
.result-tip {
  margin: 12px 16px 0;
  padding: 10px 12px;
  border-radius: var(--su-radius-card);
  background: var(--su-primary-soft, rgba(20, 61, 43, 0.08));
  color: var(--su-text-1);
  font-size: 13px;
  line-height: 1.5;
}
.submit {
  margin: 12px 16px 0;
  width: calc(100% - 32px);
}
</style>
