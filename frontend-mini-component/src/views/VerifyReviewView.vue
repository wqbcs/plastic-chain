<template>
  <PageContainer title="核验审核" :subtitle="`共 ${total} 条核验记录`">
    <el-alert type="info" :closable="false" class="hint">
      列出待核验的回收订单，供后台复核；核验员在 C 端核验员模式扫码完成实际核验与积分到账。本页用于运营抽查与异常追溯。
    </el-alert>

    <el-table :data="rows" v-loading="loading" stripe border class="table">
      <el-table-column prop="id" label="订单ID" width="90" />
      <el-table-column prop="user_id" label="用户ID" width="90" />
      <el-table-column prop="recovery_point_id" label="回收点" width="90" />
      <el-table-column prop="weight_kg" label="重量(kg)" width="100" />
      <el-table-column prop="status" label="状态" width="130">
        <template #default="{ row }">
          <el-tag :type="row.status === 'VERIFIED' ? 'success' : row.status === 'REJECTED' ? 'danger' : 'warning'" size="small">
            {{ statusLabel(row.status) }}
          </el-tag>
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
          <el-tag :type="current.status === 'VERIFIED' ? 'success' : current.status === 'REJECTED' ? 'danger' : 'warning'" size="small">
            {{ statusLabel(current.status) }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="核验码">{{ current.verify_code || '-' }}</el-descriptions-item>
        <el-descriptions-item label="提交时间">{{ fmtDateTime(current.created_at) }}</el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { ref, onMounted } from 'vue'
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

const VERIFY_STATUS = { PENDING_VERIFY: '待核验', VERIFIED: '已通过', REJECTED: '已驳回' }
function statusLabel(s) {
  return VERIFY_STATUS[s] || s
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const res = await adminApi.listRecyclingOrders('PENDING_VERIFY', page.value, pageSize.value)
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
.pager {
  margin-top: 16px;
  justify-content: flex-end;
}
</style>
