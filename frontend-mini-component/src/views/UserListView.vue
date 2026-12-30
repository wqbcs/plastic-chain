<template>
  <PageContainer title="用户管理" :subtitle="`共 ${total} 位注册用户`">
    <template #actions>
      <el-input
        v-model="keyword"
        placeholder="按昵称/手机号搜索"
        clearable
        style="width: 240px"
        :prefix-icon="Search"
        @keyup.enter="applyFilter"
        @clear="applyFilter"
        @input="onKeywordInput"
      />
      <el-select v-model="orderBy" placeholder="排序字段" style="width: 150px" @change="applyFilter">
        <el-option label="注册时间" value="created_at" />
        <el-option label="积分" value="points_balance" />
        <el-option label="等级" value="carbon_level" />
        <el-option label="ID" value="id" />
      </el-select>
      <el-select v-model="orderDir" placeholder="方向" style="width: 120px" @change="applyFilter">
        <el-option label="降序" value="desc" />
        <el-option label="升序" value="asc" />
      </el-select>
      <el-select v-model="status" placeholder="状态" clearable style="width: 140px" @change="applyFilter">
        <el-option label="全部" value="" />
        <el-option label="ACTIVE" value="ACTIVE" />
        <el-option label="INACTIVE" value="INACTIVE" />
      </el-select>
    </template>

    <el-table :data="users" v-loading="loading">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="nickname" label="昵称" />
      <el-table-column label="手机号">
        <template #default="{ row }">
          <span v-if="row.phone">{{ row.phone }}</span>
          <!-- 整列空白会被读成「加载失败」或「手机号都是空的但没人管」；说清楚就是没绑 -->
          <span v-else class="cell-muted">未绑定</span>
        </template>
      </el-table-column>
      <el-table-column prop="points_balance" label="积分" width="100" align="right" />
      <el-table-column prop="carbon_level" label="等级" width="110">
        <template #default="{ row }">
          <el-tag v-if="row.carbon_level" :type="levelTagType(row.carbon_level)" size="small" effect="plain">{{ tierLabel(row.carbon_level) }}</el-tag>
          <span v-else class="cell-muted">—</span>
        </template>
      </el-table-column>
      <el-table-column label="注册时间" min-width="160">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link @click="openAdjust(row)">调整积分</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无用户" @retry="load" />
      </template>
    </el-table>

    <div class="pager">
      <el-pagination
        v-model:current-page="page"
        :page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="load"
      />
    </div>

    <el-dialog v-model="dialogVisible" title="调整用户积分" width="420px">
      <el-form label-position="top">
        <el-form-item label="目标用户">
          <span>#{{ currentUser.id }} {{ currentUser.nickname || '' }}</span>
        </el-form-item>
        <el-form-item label="积分变动（正加负减）">
          <el-input-number v-model="amount" :min="-100000" :max="100000" />
        </el-form-item>
        <el-form-item label="备注说明">
          <el-input v-model="description" type="textarea" :rows="3" placeholder="如：客诉补偿 / 活动奖励" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitAdjust">确认</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { Search } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { fmtDateTime } from '@/utils/format'

const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const users = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const status = ref('')
const orderBy = ref('created_at')
const orderDir = ref('desc')

const dialogVisible = ref(false)
const currentUser = ref({})
const amount = ref(0)
const description = ref('')
const submitting = ref(false)

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await adminApi.listUsers(page.value, pageSize.value, {
      keyword: keyword.value,
      status: status.value,
      orderBy: orderBy.value,
      orderDir: orderDir.value || 'desc',
    })
    users.value = data.items || []
    total.value = (data.pagination && data.pagination.total) || 0
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

// 任何搜索 / 筛选 / 排序变化：回到第 1 页并重新拉取（服务端 search/sort）
function applyFilter() {
  page.value = 1
  load()
}

const TIER_LABEL = { BRONZE: '青铜', SILVER: '白银', GOLD: '黄金' }

function tierLabel(level) {
  const k = String(level || '').toUpperCase()
  return TIER_LABEL[k] || level || '-'
}

function levelTagType(level) {
  if (!level) return 'info'
  const lvl = String(level).toUpperCase()
  if (lvl === 'GOLD') return 'warning'
  if (lvl === 'SILVER') return 'info'
  return 'success'
}

// 搜索框输入防抖，避免每次按键都打服务端
let searchTimer = null
function onKeywordInput() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(applyFilter, 350)
}

function openAdjust(row) {
  currentUser.value = row
  amount.value = 0
  description.value = ''
  dialogVisible.value = true
}

async function submitAdjust() {
  if (!amount.value) {
    ElMessage.warning('请输入积分变动值')
    return
  }
  submitting.value = true
  try {
    await adminApi.adjustUserPoints(currentUser.value.id, amount.value, description.value)
    ElMessage.success('积分调整成功')
    dialogVisible.value = false
    load()
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.pager {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
}
.cell-muted {
  color: var(--su-text-3);
  font-size: 12px;
}
</style>
