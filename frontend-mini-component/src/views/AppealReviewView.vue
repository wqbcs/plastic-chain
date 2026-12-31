<template>
  <PageContainer title="申诉工单" :subtitle="`${statusCountText} · 共 ${total} 条`">
    <el-alert type="info" :closable="false" class="hint">
      用户对「未通过 / 积分争议」回收单发起的申诉在此受理裁决；裁决结论会通过站内信回告用户。OPEN 为待受理，RESOLVED 为已裁决，CLOSED 为已关闭。
    </el-alert>

    <el-radio-group v-model="statusFilter" class="status-tabs" @change="onFilterChange">
      <el-radio-button v-for="opt in STATUS_TABS" :key="opt.value" :value="opt.value">
        {{ opt.label }}
      </el-radio-button>
    </el-radio-group>

    <el-table :data="rows" v-loading="loading" stripe border class="table">
      <el-table-column prop="id" label="工单ID" width="90" />
      <el-table-column prop="order_id" label="订单ID" width="90" />
      <el-table-column prop="user_id" label="用户ID" width="90" />
      <el-table-column label="理由" width="120">
        <template #default="{ row }">{{ reasonLabel(row.reason_code) }}</template>
      </el-table-column>
      <el-table-column label="描述" min-width="220">
        <template #default="{ row }">
          <span v-if="row.description" class="notes">{{ row.description }}</span>
          <span v-else class="notes notes--empty">—</span>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="110">
        <template #default="{ row }">
          <el-tag :type="statusTagTypeOf(row.status)" size="small">
            {{ statusLabel(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="受理时限" width="160">
        <template #default="{ row }">
          <span :class="{ 'is-overdue': isOverdue(row) }">{{ fmtDateTime(row.due_at) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="提交时间" min-width="160">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button size="small" link type="primary" @click="onDetail(row)">受理</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无申诉工单" @retry="load" />
      </template>
    </el-table>

    <el-pagination
      class="pager"
      layout="prev, pager, next, total"
      :total="total"
      :page-size="pageSize"
      v-model:current-page="page"
      @current-change="load"
    />

    <el-dialog v-model="detailVisible" title="申诉详情与裁决" width="520px">
      <el-descriptions v-if="current" :column="1" border size="small" class="detail-desc">
        <el-descriptions-item label="工单ID">{{ current.id }}</el-descriptions-item>
        <el-descriptions-item label="订单ID">{{ current.order_id }}</el-descriptions-item>
        <el-descriptions-item label="用户ID">{{ current.user_id }}</el-descriptions-item>
        <el-descriptions-item label="申诉理由">{{ reasonLabel(current.reason_code) }}</el-descriptions-item>
        <el-descriptions-item label="问题描述">{{ current.description || '-' }}</el-descriptions-item>
        <el-descriptions-item label="提交时间">{{ fmtDateTime(current.created_at) }}</el-descriptions-item>
        <el-descriptions-item v-if="current.resolution" label="裁决结论">{{ current.resolution }}</el-descriptions-item>
      </el-descriptions>

      <el-form v-if="current && current.status === 'OPEN'" class="resolve-form" label-position="top">
        <el-form-item label="裁决结果">
          <el-radio-group v-model="resolveStatus">
            <el-radio-button value="RESOLVED">已裁决（维持 / 改判）</el-radio-button>
            <el-radio-button value="CLOSED">关闭（撤回 / 终止）</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="裁决说明（回告用户）">
          <el-input
            v-model="resolution"
            type="textarea"
            :rows="3"
            maxlength="512"
            show-word-limit
            placeholder="填写维持或改判的理由，用户会通过站内信收到本条结论"
          />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="detailVisible = false">取消</el-button>
        <el-button
          v-if="current && current.status === 'OPEN'"
          type="primary"
          :loading="submitting"
          @click="onResolve"
        >
          提交裁决
        </el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { fmtDateTime } from '@/utils/format'

const STATUS_TABS = [
  { value: '', label: '全部' },
  { value: 'OPEN', label: '待受理' },
  { value: 'RESOLVED', label: '已裁决' },
  { value: 'CLOSED', label: '已关闭' },
]

const REASON_LABELS = {
  MATERIAL_MISMATCH: '材质不符',
  WEIGHT_DIFF: '重量差异',
  NOT_OFFSITE: '未到点',
  OTHER: '其他',
}

const rows = ref([])
const loading = ref(false)
const loadError = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const detailVisible = ref(false)
const current = ref(null)
const submitting = ref(false)
const statusFilter = ref('')
const resolveStatus = ref('RESOLVED')
const resolution = ref('')

const statusCountText = computed(
  () => STATUS_TABS.find((t) => t.value === statusFilter.value)?.label || '',
)

function reasonLabel(code) {
  return REASON_LABELS[code] || code || '—'
}

function statusLabel(status) {
  return { OPEN: '待受理', RESOLVED: '已裁决', CLOSED: '已关闭' }[status] || status
}

function statusTagTypeOf(status) {
  if (status === 'OPEN') return 'warning'
  if (status === 'RESOLVED') return 'success'
  return 'info'
}

// 受理时限已过仍待受理：琥珀色提示，不做自动关闭（首版只高亮）。
function isOverdue(row) {
  if (!row || row.status !== 'OPEN' || !row.due_at) return false
  return new Date(row.due_at).getTime() < Date.now()
}

function onFilterChange() {
  page.value = 1
  load()
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const res = await adminApi.listAppeals(statusFilter.value, page.value, pageSize.value)
    rows.value = (res && res.items) || []
    total.value = (res && res.pagination && res.pagination.total) || 0
  } catch (e) {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

function onDetail(row) {
  current.value = row
  resolveStatus.value = 'RESOLVED'
  resolution.value = row.resolution || ''
  detailVisible.value = true
}

async function onResolve() {
  if (!current.value) return
  submitting.value = true
  try {
    await adminApi.resolveAppeal(current.value.id, resolveStatus.value, resolution.value)
    detailVisible.value = false
    await load()
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.hint {
  margin-bottom: 12px;
}
.table {
  margin-top: 8px;
}
.status-tabs {
  margin-bottom: 12px;
}
.notes {
  color: var(--el-text-color-regular);
  font-size: 13px;
}
.notes--empty {
  color: var(--el-text-color-placeholder);
}
.is-overdue {
  color: var(--el-color-danger);
}
.pager {
  margin-top: 16px;
  justify-content: flex-end;
}
.resolve-form {
  margin-top: 16px;
}
.detail-desc {
  margin-bottom: 8px;
}
</style>
