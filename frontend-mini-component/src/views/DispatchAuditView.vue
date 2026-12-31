<template>
  <PageContainer title="改派审计" :subtitle="`共 ${total} 条改派记录`">
    <template #actions>
      <el-select v-model="filterStatus" placeholder="全部状态" clearable style="width: 160px" @change="applyFilter">
        <el-option v-for="s in statusOptions" :key="s.value" :label="s.label" :value="s.value" />
      </el-select>
      <el-button @click="applyFilter">查询</el-button>
    </template>

    <el-alert
      class="audit-tip"
      type="info"
      :closable="false"
      title="审计说明：仅展示派单决策的留痕；人工改派记录含操作员，备注可能为空，系统自动指派记录一并留痕。"
    />

    <el-table v-loading="loading" :data="tasks" border stripe style="width: 100%; margin-top: 12px">
      <el-table-column prop="id" label="派单ID" width="100" />
      <el-table-column prop="source_order_id" label="关联订单" width="120" />
      <el-table-column prop="user_id" label="用户" width="90" />
      <el-table-column prop="assigned_point_id" label="指派回收点" width="110" />
      <el-table-column prop="status" label="状态" width="130">
        <template #default="{ row }">
          <el-tag :type="statusTagType(row.status)">{{ statusLabel(row.status) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作员" width="110">
        <template #default="{ row }">{{ operatorText(row) }}</template>
      </el-table-column>
      <el-table-column label="改派备注" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.note">{{ row.note }}</span>
          <span v-else class="muted">{{ isManual(row) ? '未填写' : '—' }}</span>
        </template>
      </el-table-column>
      <el-table-column label="时间" min-width="170">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" :empty-text="emptyText" @retry="load" />
      </template>
    </el-table>

    <div class="pager">
      <el-pagination
        background
        layout="total, prev, pager, next"
        :total="total"
        :page-size="pageSize"
        :current-page="page"
        @current-change="onPageChange"
      />
    </div>
  </PageContainer>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import { listDispatchTasks } from '@/api/dispatch'
import { fmtDateTime } from '@/utils/format'
import { dispatchOperatorText } from '@/utils/sentinel'

const statusOptions = [
  { label: '已指派', value: 'ASSIGNED' },
  { label: '手动改派', value: 'MANUAL_OVERRIDE' },
]

function statusLabel(s) {
  return statusOptions.find((o) => o.value === s)?.label || s
}
function statusTagType(s) {
  return { ASSIGNED: 'success', MANUAL_OVERRIDE: 'warning' }[s] || 'info'
}

// 操作员列：`operator_id = 0` 是「系统自动指派」（dispatch_tasks operator_id
// not null default 0），人工改派才写管理员 id。转换规则在 utils/sentinel.ts。
const operatorText = dispatchOperatorText

// 人工改派（operator_id > 0）但没留备注，要和「系统自动、本就无备注」区分开：
// 前者是审计该抓的风险信号，不能也用「—」占位。
function isManual(row) {
  return Number((row && row.operator_id) || 0) > 0
}

const tasks = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const filterStatus = ref('')
const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)

// 带筛选查空时，要和「系统本来就没有记录」区分，避免审计员误判条件太窄。
const emptyText = computed(() =>
  filterStatus.value ? '没有符合当前筛选条件的记录' : '暂无审计记录',
)

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await listDispatchTasks(page.value, pageSize.value, filterStatus.value)
    tasks.value = data.items || []
    total.value = (data.pagination && data.pagination.total) || 0
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

function applyFilter() {
  page.value = 1
  load()
}
function onPageChange(p) {
  page.value = p
  load()
}

onMounted(load)
</script>

<style scoped>
.audit-tip {
  margin-bottom: 12px;
}
.pager {
  margin-top: 12px;
  justify-content: flex-end;
  display: flex;
}
/* 空备注的占位：不能留成一片空白，否则「人工改派但没写理由」和
   「系统自动指派、本来就没有备注」看起来一模一样。 */
.muted {
  color: var(--el-text-color-placeholder);
}
</style>
