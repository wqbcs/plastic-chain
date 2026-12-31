<template>
  <PageContainer title="派单列表" :subtitle="`共 ${total} 条派单`">
    <template #actions>
      <el-select v-model="filterStatus" placeholder="全部状态" clearable style="width: 160px" @change="applyFilter">
        <el-option v-for="s in statusOptions" :key="s.value" :label="s.label" :value="s.value" />
      </el-select>
      <el-button @click="applyFilter">查询</el-button>
    </template>

    <el-table v-loading="loading" :data="tasks" border stripe style="width: 100%">
      <el-table-column prop="id" label="派单ID" width="100" />
      <el-table-column prop="source_order_id" label="关联订单" width="120" />
      <el-table-column prop="user_id" label="用户" width="100" />
      <el-table-column prop="assigned_point_id" label="指派回收点" width="120" />
      <el-table-column label="指派距离(km)" width="140" align="right">
        <template #default="{ row }">
          <el-tooltip :disabled="!distanceHint(row.assigned_distance_m)" :content="distanceHint(row.assigned_distance_m)" placement="top">
            <span class="metric">{{ formatKm(row.assigned_distance_m) }}<span v-if="distanceHint(row.assigned_distance_m)" class="cell-note">同点位</span></span>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column label="隐性碳减排(kg)" width="170" align="right">
        <template #default="{ row }">
          <el-tooltip :disabled="!savedCarbonHint(row)" :content="savedCarbonHint(row)" placement="top">
            <span class="metric">{{ formatNum(row.saved_carbon_kg) }}<span v-if="savedCarbonHint(row)" class="cell-note">无节省</span></span>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="140">
        <template #default="{ row }">
          <el-tag :type="statusTagType(row.status)">{{ statusLabel(row.status) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="创建时间" min-width="170">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <el-tooltip :disabled="row.status !== 'MANUAL_OVERRIDE'" content="已手动改派，不可再次改派">
            <el-button size="small" type="warning" :disabled="row.status === 'MANUAL_OVERRIDE'" @click="openReassign(row)">
              改派
            </el-button>
          </el-tooltip>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无派单" @retry="load" />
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

    <!-- 改派 -->
    <el-dialog v-model="reassignVisible" title="手动改派" width="420px">
      <el-form label-width="90px">
        <el-form-item label="当前回收点">
          <el-tag>{{ currentTask.assigned_point_id }}</el-tag>
        </el-form-item>
        <el-form-item label="新回收点ID">
          <el-input-number v-model="reassignForm.newPointID" :min="1" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="reassignForm.note" type="textarea" placeholder="改派原因（审计留痕）" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="reassignVisible = false">取消</el-button>
        <el-button type="warning" :loading="submitting" @click="submitReassign">确认改派</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import { listDispatchTasks, reassignDispatchTask } from '@/api/dispatch'
import { fmtDateTime } from '@/utils/format'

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
function formatKm(m) {
  return ((Number(m) || 0) / 1000).toFixed(2)
}
function formatNum(v) {
  return (Number(v) || 0).toFixed(2)
}

// 0.00 在这张表里有两种完全不同的含义，不说清就会被读成「没算」：
//   距离 0 —— 下单坐标与指派点位重合（用户就站在点位门口投的）；
//   碳减排 0 —— 指派点恰好是候选集合里最远的那个，相对基准没有任何节省
//   （saved = (基准 - 指派) × 重量 × 运输因子，钳到 0 后就是 0）。
function distanceHint(m) {
  return Number(m) === 0 ? '下单坐标与点位重合' : ''
}
function savedCarbonHint(row) {
  const saved = Number(row.saved_carbon_kg) || 0
  if (saved > 0) return ''
  return `指派点为候选中最远（${formatKm(row.assigned_distance_m)} km），相对基准无节省`
}

const tasks = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const filterStatus = ref('')
const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const submitting = ref(false)

const reassignVisible = ref(false)
const currentTask = reactive({ id: 0, assigned_point_id: 0 })
const reassignForm = reactive({ newPointID: 1, note: '' })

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

function openReassign(row) {
  currentTask.id = row.id
  currentTask.assigned_point_id = row.assigned_point_id
  reassignForm.newPointID = row.assigned_point_id
  reassignForm.note = ''
  reassignVisible.value = true
}
async function submitReassign() {
  if (!reassignForm.newPointID) {
    ElMessage.warning('请输入新回收点ID')
    return
  }
  submitting.value = true
  try {
    await reassignDispatchTask(currentTask.id, reassignForm.newPointID, reassignForm.note)
    ElMessage.success('改派成功')
    reassignVisible.value = false
    load()
  } catch (e) {
    /* 拦截器已统一提示 */
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.pager {
  margin-top: 12px;
  justify-content: flex-end;
  display: flex;
}
.cell-note {
  margin-left: 6px;
  font-size: 11px;
  color: var(--su-text-3);
}
.metric {
  font-variant-numeric: tabular-nums;
}
</style>
