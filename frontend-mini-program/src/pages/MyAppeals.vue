<template>
  <van-nav-bar
    :title="t('appeals.title')"
    :left-text="t('common.back')"
    left-arrow
    :border="false"
    fixed
    @click-left="goBack"
  />

  <view class="page-container">
    <ErrorBoundary :error="error" @retry="load()">
      <SkeletonLoader :loading="loading && !items.length" :row="4">
        <!-- 申诉表单：从投递记录驳回卡跳入（带 order_id）。无订单上下文时只看历史工单。 -->
        <view v-if="formOrderId" class="appeal-card form-card">
          <view class="form-title">{{ t('appeals.go_submit') }}</view>

          <view class="form-row">
            <view class="form-label">{{ t('appeals.order_label') }} #{{ formOrderId }}</view>
          </view>

          <view class="form-label">{{ t('appeals.reason_label') }}</view>
          <view class="reason-group">
            <button
              v-for="reason in reasonCodes"
              :key="reason"
              type="button"
              class="reason-btn"
              :class="{ active: reasonCode === reason }"
              :aria-pressed="reasonCode === reason"
              @click="reasonCode = reason"
            >
              {{ t(`appeals.reason_${reasonKey(reason)}`) }}
            </button>
          </view>

          <van-field
            v-model="description"
            type="textarea"
            rows="3"
            maxlength="512"
            show-word-limit
            :placeholder="t('appeals.desc_placeholder')"
            class="form-field"
          />

          <van-button
            type="primary"
            block
            round
            :loading="submitting"
            :disabled="!canSubmit"
            @click="onSubmit"
          >
            {{ submitting ? t('appeals.submitting') : t('appeals.submit') }}
          </van-button>
        </view>

        <view class="appeals-list">
          <view v-for="item in items" :key="item.id" class="appeal-card">
            <view class="appeal-head">
              <view class="appeal-order">
                {{ t('appeals.order_label') }} #{{ item.order_id }}
              </view>
              <van-tag :type="statusTagType(item.status)" plain>
                {{ statusLabel(item.status) }}
              </van-tag>
            </view>

            <view class="appeal-row">
              <span class="row-label">{{ t('appeals.reason_label') }}</span>
              <span class="row-value">{{ reasonLabel(item.reason_code) }}</span>
            </view>
            <view v-if="item.description" class="appeal-desc">{{ item.description }}</view>

            <view class="appeal-row appeal-time">
              {{ t('appeals.created_at') }}：{{ formatTime(item.created_at) }}
            </view>

            <view v-if="item.resolution" class="appeal-resolution">
              <span class="row-label">{{ t('appeals.resolution_label') }}</span>
              <span class="row-value">{{ item.resolution }}</span>
            </view>
          </view>

          <view v-if="total > items.length" class="appeal-hint">
            {{ t('appeals.total_hint', { total: total, size: items.length }) }}
          </view>

          <van-empty
            v-if="!loading && !items.length"
            :description="t('appeals.empty')"
          />
        </view>
      </SkeletonLoader>
    </ErrorBoundary>
  </view>
</template>

<script setup>
/**
 * MyAppeals - FE-10 争议申诉（C 端）
 *
 * 行为：
 *   - 路由 query.order_id 存在且格式合法时，顶部展示申诉表单；订单是否可申诉（归属本人、
 *     处于被驳回状态、未重复申诉）由后端校验，前端只做正整数格式校验。
 *   - 提交成功后关闭表单并刷新列表；重复申诉、非驳回订单等冲突由后端校验，前端只回显提示。
 *   - 状态/理由码与后端 model.Appeal 保持一致：OPEN / RESOLVED / CLOSED。
 */
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast } from 'vant'
import { listAppeals, submitAppeal } from '@/api/appeal'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import SkeletonLoader from '@/components/SkeletonLoader.vue'
import { captureError } from '@/utils/errorBoundary'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()
const route = useRoute()
const router = useRouter()

const items = ref([])
const total = ref(0)
const loading = ref(false)
const submitting = ref(false)
const error = ref(null)

const reasonCodes = ['MATERIAL_MISMATCH', 'WEIGHT_DIFF', 'NOT_OFFSITE', 'OTHER']
const reasonCode = ref(null)
const description = ref('')

const formOrderId = computed(() => {
  const raw = String(route.query.order_id ?? '')
  if (!/^\d+$/.test(raw)) return null
  const n = Number(raw)
  return n > 0 ? n : null
})

const canSubmit = computed(() => Boolean(reasonCode.value) && !submitting.value)

function reasonKey(code) {
  const map = {
    MATERIAL_MISMATCH: 'material',
    WEIGHT_DIFF: 'weight',
    NOT_OFFSITE: 'not_offsite',
    OTHER: 'other',
  }
  return map[code] || 'other'
}

function reasonLabel(code) {
  return t(`appeals.reason_${reasonKey(code)}`)
}

function statusLabel(status) {
  const map = {
    OPEN: t('appeals.status_open'),
    RESOLVED: t('appeals.status_resolved'),
    CLOSED: t('appeals.status_closed'),
  }
  return map[status] || t('appeals.status_unknown')
}

function statusTagType(status) {
  const map = { OPEN: 'warning', RESOLVED: 'success', CLOSED: 'default' }
  return map[status] || 'default'
}

function formatTime(value) {
  if (!value) return '-'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString()
}

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await listAppeals({ page: 1, page_size: 50 })
    items.value = Array.isArray(res && res.items) ? res.items : []
    total.value = Number(res && res.pagination && res.pagination.total) || items.value.length
  } catch (e) {
    // 仅在手里还没有数据时才切错误面板；已有列表时刷新失败保留旧数据，只弹提示。
    if (!items.value.length) error.value = e
    else showToast(t('errorState.state_message'))
    captureError(e, { page: 'MyAppeals', phase: 'list' })
  } finally {
    loading.value = false
  }
}

async function onSubmit() {
  if (!canSubmit.value || !formOrderId.value) return
  submitting.value = true
  try {
    await submitAppeal({
      order_id: formOrderId.value,
      reason_code: reasonCode.value,
      description: description.value || '',
    })
    showToast(t('appeals.submit_ok'))
    reasonCode.value = null
    description.value = ''
    // 提交成功后关闭申诉表单：清掉 order_id，避免在同一订单上连续重复提交。
    router.replace({ query: { ...route.query, order_id: undefined } })
    await load()
  } catch (e) {
    showToast(t('appeals.submit_failed'))
    captureError(e, { page: 'MyAppeals', phase: 'submit' })
  } finally {
    submitting.value = false
  }
}

function goBack() {
  // 深链直开时历史栈可能为空，router.back() 无出口；沿用全局先例兜底回首页。
  if (router.options.history.state && router.options.history.state.back) {
    router.back()
  } else {
    router.push('/')
  }
}

onMounted(() => load())
</script>

<style scoped>
.page-container {
  min-height: 100vh;
  padding: 56px 12px 24px;
  background: var(--su-ground);
}

.appeals-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.appeal-card {
  background: var(--su-surface);
  border-radius: var(--su-radius-card);
  padding: 16px;
  box-shadow: var(--su-shadow);
}

.form-card {
  margin-bottom: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.form-title {
  font-size: 16px;
  font-weight: 700;
  color: var(--su-text-1);
}

.form-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--su-text-2);
}

.reason-group {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.reason-btn {
  border: 1px solid var(--su-line);
  background: var(--su-ground);
  color: var(--su-text-2);
  border-radius: 8px;
  padding: 8px 12px;
  font-size: 13px;
  transition: transform 0.08s ease;
}

.reason-btn:active {
  transform: scale(0.95);
}

.reason-btn.active {
  background: var(--su-primary, #07c160);
  border-color: var(--su-primary, #07c160);
  color: #fff;
}

.form-field {
  background: var(--su-ground);
  border-radius: 8px;
  padding: 2px 4px;
}

.appeal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.appeal-order {
  font-size: 14px;
  font-weight: 600;
  color: var(--su-text-1);
}

.appeal-row {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--su-text-2);
}

.appeal-desc {
  margin: 6px 0;
  font-size: 13px;
  color: var(--su-text-3);
  line-height: 1.5;
}

.appeal-time {
  margin-top: 8px;
  font-size: 12px;
  color: var(--su-text-3);
}

.appeal-hint {
  margin-top: 4px;
  font-size: 12px;
  color: var(--su-text-3);
  text-align: center;
}

.appeal-resolution {
  margin-top: 8px;
  display: flex;
  gap: 6px;
  font-size: 13px;
  color: var(--su-text-2);
}

.row-label {
  color: var(--su-text-3);
}

.row-value {
  color: var(--su-text-2);
}
</style>
