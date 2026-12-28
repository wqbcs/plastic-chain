<template>
  <PageContainer title="核验审核" :subtitle="`${statusCountText} · 共 ${total} 条`">
    <el-alert type="info" :closable="false" class="hint">
      列出回收订单供后台复核；核验员在 C 端核验员模式扫码完成实际核验与积分到账。本页用于运营抽查与异常追溯。
    </el-alert>

    <!-- 状态页签：此前只列「待核验」，于是系统自动关单（EXPIRED）和已驳回的单
         在这一页彻底看不见 —— 自动关闭成了没人能复核的静默动作。 -->
    <el-radio-group v-model="statusFilter" class="status-tabs" @change="onFilterChange">
      <el-radio-button v-for="opt in STATUS_TABS" :key="opt.value" :value="opt.value">
        {{ opt.label }}
      </el-radio-button>
    </el-radio-group>

    <el-alert
      v-if="statusFilter === 'EXPIRED'"
      type="warning"
      :closable="false"
      show-icon
      class="hint"
      title="这些单是系统自动关闭的"
      description="投递后超过核销宽限期仍没人核销，系统会把单关闭并把料退回未计入。用户侧显示「已关闭」并可重新投递；这里用于对账与追查「为什么这个点位总是核不上」。"
    />

    <el-table :data="rows" v-loading="loading" stripe border class="table">
      <el-table-column prop="id" label="订单ID" width="90" />
      <el-table-column prop="user_id" label="用户ID" width="90" />
      <el-table-column prop="recovery_point_id" label="回收点" width="90" />
      <el-table-column prop="weight_kg" label="重量(kg)" width="100" />
      <el-table-column prop="status" label="状态" width="130">
        <template #default="{ row }">
          <el-tag :type="tagTypeOf(row.status)" size="small">
            {{ statusLabel(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="说明" min-width="200">
        <template #default="{ row }">
          <!-- notes 是拒绝原因 / 系统关单说明的唯一落点（表里没有 reject_reason 列）。
               不展示它，运营只能看到「已驳回」三个字，等于把原因丢掉了。 -->
          <span v-if="row.notes" class="notes">{{ row.notes }}</span>
          <span v-else class="notes notes--empty">—</span>
        </template>
      </el-table-column>
      <el-table-column prop="verify_code" label="核验码" width="140" />
      <el-table-column label="提交时间" min-width="160">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button size="small" link type="primary" @click="onDetail(row)">详情</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无待核验记录" @retry="load" />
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

    <el-dialog v-model="detailVisible" title="订单详情" width="460px">
      <el-descriptions v-if="current" :column="1" border size="small">
        <el-descriptions-item label="订单ID">{{ current.id }}</el-descriptions-item>
        <el-descriptions-item label="用户ID">{{ current.user_id }}</el-descriptions-item>
        <el-descriptions-item label="回收点">{{ current.recovery_point_id }}</el-descriptions-item>
        <el-descriptions-item label="重量(kg)">{{ current.weight_kg }}</el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag :type="tagTypeOf(current.status)" size="small">
            {{ statusLabel(current.status) }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="原因 / 说明">{{ current.notes || '-' }}</el-descriptions-item>
        <el-descriptions-item label="核验码">{{ current.verify_code || '-' }}</el-descriptions-item>
        <el-descriptions-item label="提交时间">{{ fmtDateTime(current.created_at) }}</el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { fmtDateTime } from '@/utils/format'

const rows = ref([])
const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const detailVisible = ref(false)
const current = ref(null)

const VERIFY_STATUS = {
  PENDING_VERIFY: '待核验',
  VERIFIED: '已通过',
  REJECTED: '已驳回',
  // 与 C 端同一档口径：后台叫「已关闭」，说明里指明是超时未核销，
  // 避免运营把它读成「被人工关闭」。
  EXPIRED: '已关闭（超时）',
}
function statusLabel(s) {
  return VERIFY_STATUS[s] || s
}
function tagTypeOf(s) {
  if (s === 'VERIFIED') return 'success'
  if (s === 'REJECTED') return 'danger'
  if (s === 'EXPIRED') return 'info'
  return 'warning'
}

const STATUS_TABS = [
  { value: 'PENDING_VERIFY', label: '待核验' },
  { value: 'VERIFIED', label: '已通过' },
  { value: 'REJECTED', label: '已驳回' },
  { value: 'EXPIRED', label: '已关闭' },
]
const statusFilter = ref('PENDING_VERIFY')
const statusCountText = computed(
  () => STATUS_TABS.find((t) => t.value === statusFilter.value)?.label || '',
)

function onFilterChange() {
  page.value = 1
  load()
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const res = await adminApi.listRecyclingOrders(statusFilter.value, page.value, pageSize.value)
    rows.value = (res && res.items) || []
    total.value = (res && res.pagination && res.pagination.total) || 0
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

function onDetail(row) {
  current.value = row
  detailVisible.value = true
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
.pager {
  margin-top: 16px;
  justify-content: flex-end;
}
</style>
