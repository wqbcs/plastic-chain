<template>
  <PageContainer title="加工坊协作" :subtitle="`共 ${total} 家加工坊`">
    <template #actions>
      <el-button type="primary" :disabled="!!blockedReason" @click="openCreate">分配批次</el-button>
    </template>

    <!--
      前置条件不满足（账号没绑加工坊）时的说明条。
      原来遇到 403 会落进表格错态，写着「不是这里没有记录，而是这次请求失败了。
      先确认服务在运行，再重试」——服务好好的，重试也永远不会成功，
      真正的原因（这个账号没绑加工坊）只在一闪而过的 toast 里。
    -->
    <el-alert
      v-if="blockedReason"
      class="ps-alert"
      type="warning"
      :closable="false"
      show-icon
      title="当前账号还不能使用加工坊协作"
      :description="blockedReason"
    />

    <!-- 过滤 -->
    <div class="ps-filter">
      <el-input
        v-model="keyword"
        placeholder="批次号 / 物料 / 产品"
        clearable
        style="width: 240px"
        @keyup.enter="onSearch"
        @clear="onSearch"
      />
      <el-select v-model="filterStatus" placeholder="全部状态" clearable style="width: 160px" @change="onSearch">
        <el-option v-for="s in statusOptions" :key="s.value" :label="s.label" :value="s.value" />
      </el-select>
      <el-button @click="onSearch">查询</el-button>
    </div>

    <!-- 列表 -->
    <el-table v-loading="loading" :data="batches" border stripe style="width: 100%">
      <el-table-column prop="batch_no" label="批次号" width="160" />
      <el-table-column prop="material_type" label="物料" width="100" />
      <el-table-column prop="status" label="状态" width="110">
        <template #default="{ row }">
          <el-tag :type="statusTagType(row.status)">{{ statusLabel(row.status) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="原料(kg)" width="100">
        <template #default="{ row }">{{ fmtKg(row.input_kg) }}</template>
      </el-table-column>
      <el-table-column label="成品(kg)" width="100">
        <template #default="{ row }">{{ fmtKg(row.output_kg) }}</template>
      </el-table-column>
      <el-table-column prop="product_name" label="产品名" min-width="120" />
      <el-table-column prop="trace_code" label="溯源码" width="140" />
      <el-table-column label="更新时间" width="170">
        <template #default="{ row }">{{ fmtDateTime(row.updated_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="200" fixed="right">
        <template #default="{ row }">
          <el-button size="small" @click="openAdvance(row)" :disabled="row.status === 'SHIPPED'">推进</el-button>
          <el-button size="small" type="success" @click="openProduct(row)" :disabled="row.status === 'DONE' || row.status === 'SHIPPED'">成品录入</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty
          :loading="loading"
          :error="loadError"
          :retryable="!blockedReason"
          :empty-text="blockedReason ? '尚未绑定加工坊' : '暂无批次'"
          @retry="loadBatches"
        />
      </template>
    </el-table>

    <el-pagination
      class="ps-pager"
      background
      layout="total, prev, pager, next"
      :total="total"
      :page-size="pageSize"
      :current-page="page"
      @current-change="onPageChange"
    />

    <!-- 分配批次 -->
    <el-dialog v-model="createVisible" title="分配批次" width="460px">
      <el-form :model="createForm" label-width="90px">
        <el-form-item label="物料类型">
          <el-input v-model="createForm.material_type" placeholder="如 PET" />
        </el-form-item>
        <el-form-item label="产品名">
          <el-input v-model="createForm.product_name" placeholder="如 再生颗粒" />
        </el-form-item>
        <el-form-item label="回收单ID">
          <el-input-number v-model="createForm.recycling_order_id" :min="0" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="createForm.remark" type="textarea" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitCreate">确定</el-button>
      </template>
    </el-dialog>

    <!-- 状态推进 -->
    <el-dialog v-model="advanceVisible" title="状态推进" width="420px">
      <el-form :model="advanceForm" label-width="90px">
        <el-form-item label="当前状态">
          <el-tag :type="statusTagType(currentBatch.status)">{{ statusLabel(currentBatch.status) }}</el-tag>
        </el-form-item>
        <el-form-item label="目标状态">
          <el-select v-model="advanceForm.to_status" placeholder="选择目标状态">
            <el-option v-for="s in nextStatuses(currentBatch.status)" :key="s" :label="statusLabel(s)" :value="s" />
          </el-select>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="advanceForm.remark" type="textarea" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="advanceVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitAdvance">确定</el-button>
      </template>
    </el-dialog>

    <!-- 成品录入 -->
    <el-dialog v-model="productVisible" title="成品录入" width="420px">
      <el-form :model="productForm" label-width="90px">
        <el-form-item label="原料重量(kg)">
          <el-input-number v-model="productForm.input_kg" :min="0" :step="0.1" :precision="2" />
        </el-form-item>
        <el-form-item label="成品重量(kg)">
          <el-input-number v-model="productForm.output_kg" :min="0" :step="0.1" :precision="2" />
        </el-form-item>
        <el-form-item label="产品名">
          <el-input v-model="productForm.product_name" />
        </el-form-item>
        <el-form-item label="物料类型">
          <el-input v-model="productForm.material_type" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="productVisible = false">取消</el-button>
        <el-button type="success" :loading="submitting" @click="submitProduct">录入并生成溯源码</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import {
  listProcessingShops,
  listProcessingBatches,
  createProcessingBatch,
  advanceBatch,
  recordProduct,
} from '@/api/processingShop'
import { fmtDateTime, fmtKg } from '@/utils/format'

const statusOptions = [
  { label: '待生产', value: 'PENDING' },
  { label: '生产中', value: 'PRODUCING' },
  { label: '已完成', value: 'DONE' },
  { label: '已发货', value: 'SHIPPED' },
]

function statusLabel(s) {
  return statusOptions.find((o) => o.value === s)?.label || s
}
function statusTagType(s) {
  return { PENDING: 'info', PRODUCING: 'warning', DONE: 'success', SHIPPED: 'primary' }[s] || 'info'
}
function nextStatuses(current) {
  const order = ['PENDING', 'PRODUCING', 'DONE', 'SHIPPED']
  const i = order.indexOf(current)
  return i >= 0 && i < order.length - 1 ? [order[i + 1]] : []
}

const shops = ref([])
const batches = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const filterStatus = ref('')
const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
// 前置条件不满足（403 operator not bound to a processing shop）：不是故障，
// 是「这个账号还没绑加工坊」。为空串表示前置条件正常。
const blockedReason = ref('')
const submitting = ref(false)

const createVisible = ref(false)
const advanceVisible = ref(false)
const productVisible = ref(false)
const currentBatch = reactive({ id: 0, status: '' })

const createForm = reactive({ material_type: '', product_name: '', recycling_order_id: 0, remark: '' })
const advanceForm = reactive({ to_status: '', remark: '' })
const productForm = reactive({ input_kg: 0, output_kg: 0, product_name: '', material_type: '' })

async function loadShops() {
  try {
    const res = await listProcessingShops()
    shops.value = (res && res.shops) || []
  } catch (e) {
    /* 下拉失败不影响列表 */
  }
}

async function loadBatches() {
  loading.value = true
  loadError.value = false
  try {
    const res = await listProcessingBatches(page.value, pageSize.value, {
      status: filterStatus.value,
      keyword: keyword.value,
    })
    const data = res || {}
    batches.value = data.items || []
    total.value = (data.pagination && data.pagination.total) || 0
    blockedReason.value = ''
  } catch (e) {
    const status = e && e.response ? e.response.status : 0
    const raw = (e && e.response && e.response.data && e.response.data.message) || ''
    // 403 + 后端明确说「账号未绑定加工坊」：这是前置条件，不是服务故障。
    // 若当成普通失败，运营会照着「先确认服务在运行」去查一个根本没坏的服务。
    if (status === 403 && /operator not bound to a processing shop/i.test(String(raw))) {
      blockedReason.value =
        '这个账号还没有绑定任何加工坊，所以拿不到批次列表。请用已绑定加工坊的账号登录，或先在「组织管理」里完成绑定。'
      batches.value = []
      total.value = 0
      loadError.value = false
    } else {
      loadError.value = true
    }
    /* 拦截器已统一提示 */
  } finally {
    loading.value = false
  }
}

function onSearch() {
  page.value = 1
  loadBatches()
}
function onPageChange(p) {
  page.value = p
  loadBatches()
}

function openCreate() {
  Object.assign(createForm, { material_type: '', product_name: '', recycling_order_id: 0, remark: '' })
  createVisible.value = true
}
async function submitCreate() {
  submitting.value = true
  try {
    await createProcessingBatch({ ...createForm })
    ElMessage.success('批次已分配')
    createVisible.value = false
    loadBatches()
  } catch (e) {
    /* 拦截器已统一提示 */
  } finally {
    submitting.value = false
  }
}

function openAdvance(row) {
  currentBatch.id = row.id
  currentBatch.status = row.status
  const next = nextStatuses(row.status)
  advanceForm.to_status = next[0] || ''
  advanceForm.remark = ''
  advanceVisible.value = true
}
async function submitAdvance() {
  if (!advanceForm.to_status) {
    ElMessage.warning('请选择目标状态')
    return
  }
  submitting.value = true
  try {
    await advanceBatch(currentBatch.id, advanceForm.to_status, advanceForm.remark)
    ElMessage.success('状态已更新')
    advanceVisible.value = false
    loadBatches()
  } catch (e) {
    /* 拦截器已统一提示 */
  } finally {
    submitting.value = false
  }
}

function openProduct(row) {
  currentBatch.id = row.id
  currentBatch.status = row.status
  Object.assign(productForm, { input_kg: 0, output_kg: 0, product_name: row.product_name || '', material_type: row.material_type || '' })
  productVisible.value = true
}
async function submitProduct() {
  submitting.value = true
  try {
    const res = await recordProduct(currentBatch.id, { ...productForm })
    const trace = res && res.trace_code
    ElMessage.success(trace ? `录入成功，溯源码：${trace}` : '录入成功')
    productVisible.value = false
    loadBatches()
  } catch (e) {
    /* 拦截器已统一提示 */
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  loadShops()
  loadBatches()
})
</script>

<style scoped>
.ps-filter {
  display: flex;
  gap: 8px;
  margin-bottom: 12px;
}
.ps-alert {
  margin-bottom: 12px;
}
.ps-pager {
  margin-top: 12px;
  justify-content: flex-end;
}
</style>
