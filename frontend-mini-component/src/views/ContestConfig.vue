<template>
  <PageContainer title="赛事配置中心" :subtitle="`共 ${total} 条赛事配置`">
    <template #actions>
      <el-button type="primary" :icon="Plus" @click="openCreate">新建赛事</el-button>
      <el-input
        v-model="keyword"
        placeholder="按名称搜索"
        clearable
        style="width: 200px"
        :prefix-icon="Search"
        @keyup.enter="applyFilter"
        @clear="applyFilter"
      />
      <el-select v-model="status" placeholder="状态" clearable style="width: 140px" @change="applyFilter">
        <el-option label="全部" value="" />
        <el-option label="草稿" value="DRAFT" />
        <el-option label="已发布" value="ACTIVE" />
      </el-select>
    </template>

    <el-table :data="rows" v-loading="loading">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="名称" />
      <el-table-column prop="scene" label="场景" width="140" />
      <el-table-column prop="metric" label="指标" width="100" />
      <el-table-column label="赛季" min-width="180">
        <template #default="{ row }">{{ fmtTime(row.season_start) }} ~ {{ fmtTime(row.season_end) }}</template>
      </el-table-column>
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag v-if="row.status === 'ACTIVE'" type="success" size="small">已发布</el-tag>
          <el-tag v-else type="info" size="small">草稿</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="320" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link @click="openEdit(row)">编辑</el-button>
          <el-button type="warning" link @click="onGenerate(row)">生成大屏</el-button>
          <el-button type="success" link @click="onClone(row)">克隆</el-button>
          <el-button type="danger" link @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无赛事" @retry="load" />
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

    <el-drawer v-model="drawerVisible" :title="isEdit ? '编辑赛事' : '新建赛事'" size="460px">
      <el-form label-position="top">
        <el-form-item label="赛事名称">
          <el-input v-model="form.name" placeholder="请输入名称" />
        </el-form-item>
        <el-form-item label="场景">
          <el-select v-model="form.scene" style="width: 100%">
            <el-option label="校园减碳" value="CAMPUS_CARBON" />
            <el-option label="班级/宿舍" value="CLASS_DORM" />
            <el-option label="企业 ESG" value="ENTERPRISE_ESG" />
            <el-option label="政府减碳" value="GOV_CARBON" />
          </el-select>
        </el-form-item>
        <el-form-item label="排名指标">
          <el-radio-group v-model="form.metric">
            <el-radio value="carbon">碳减排</el-radio>
            <el-radio value="points">积分</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="赛季开始">
          <el-date-picker v-model="form.season_start" type="datetime" style="width: 100%" />
        </el-form-item>
        <el-form-item label="赛季结束">
          <el-date-picker v-model="form.season_end" type="datetime" style="width: 100%" />
        </el-form-item>
        <el-form-item label="奖励积分">
          <el-input-number v-model="form.reward_points" :min="0" />
        </el-form-item>
        <el-form-item label="奖励类型">
          <el-select v-model="form.reward_type" style="width: 100%">
            <el-option label="积分" value="POINTS" />
            <el-option label="实物" value="PRODUCT" />
          </el-select>
        </el-form-item>
        <el-form-item label="证书引用">
          <el-input v-model="form.certificate_ref" placeholder="复用已生成的证书导出引用" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="form.status" style="width: 100%">
            <el-option label="草稿" value="DRAFT" />
            <el-option label="已发布" value="ACTIVE" />
          </el-select>
        </el-form-item>
        <el-form-item label="参赛组织（多选）">
          <el-select v-model="form.organization_ids" multiple filterable style="width: 100%" placeholder="选择参赛组织">
            <el-option v-for="o in orgOptions" :key="o.id" :label="o.name" :value="o.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">保存</el-button>
      </template>
    </el-drawer>
  </PageContainer>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { Plus, Search } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as contestApi from '@/api/contest'
import * as orgApi from '@/api/organization'

const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const rows = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const status = ref('')

const drawerVisible = ref(false)
const isEdit = ref(false)
const submitting = ref(false)
const editingId = ref(null)
const orgOptions = ref([])

const emptyForm = () => ({
  name: '',
  scene: 'CAMPUS_CARBON',
  metric: 'carbon',
  season_start: null,
  season_end: null,
  reward_points: 0,
  reward_type: 'POINTS',
  certificate_ref: '',
  status: 'DRAFT',
  organization_ids: [],
})
const form = reactive(emptyForm())

function fmtTime(v) {
  if (!v) return '—'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return String(v)
  return d.toLocaleString()
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await contestApi.listContests(page.value, pageSize.value, {
      keyword: keyword.value,
      status: status.value,
    })
    rows.value = data.items || []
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

async function ensureOrgs() {
  if (orgOptions.value.length) return
  try {
    const data = await orgApi.listOrganizations(1, 200, {})
    orgOptions.value = data.items || []
  } catch (e) {
    /* 忽略 */
  }
}

function openCreate() {
  isEdit.value = false
  editingId.value = null
  Object.assign(form, emptyForm())
  drawerVisible.value = true
  ensureOrgs()
}

function openEdit(row) {
  isEdit.value = true
  editingId.value = row.id
  Object.assign(form, {
    name: row.name,
    scene: row.scene || 'CAMPUS_CARBON',
    metric: row.metric || 'carbon',
    season_start: row.season_start || null,
    season_end: row.season_end || null,
    reward_points: row.reward_points || 0,
    reward_type: row.reward_type || 'POINTS',
    certificate_ref: row.certificate_ref || '',
    status: row.status || 'DRAFT',
    organization_ids: [],
  })
  drawerVisible.value = true
  ensureOrgs()
}

async function submit() {
  if (!form.name || !form.scene) {
    ElMessage.warning('请填写名称与场景')
    return
  }
  submitting.value = true
  try {
    const payload = {
      name: form.name,
      scene: form.scene,
      metric: form.metric,
      season_start: form.season_start ? new Date(form.season_start).toISOString() : '',
      season_end: form.season_end ? new Date(form.season_end).toISOString() : '',
      reward_points: form.reward_points,
      reward_type: form.reward_type,
      certificate_ref: form.certificate_ref,
      status: form.status,
      organization_ids: form.organization_ids,
    }
    if (isEdit.value) {
      await contestApi.updateContest(editingId.value, payload)
      ElMessage.success('更新成功')
    } else {
      await contestApi.createContest(payload)
      ElMessage.success('创建成功')
    }
    drawerVisible.value = false
    load()
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}

async function onGenerate(row) {
  try {
    await contestApi.generateBigScreen(row.id)
    ElMessage.success('大屏已生成')
  } catch (e) {
    /* 拦截器已提示 */
  }
}

async function onClone(row) {
  try {
    await contestApi.cloneContest(row.id)
    ElMessage.success('已克隆')
    load()
  } catch (e) {
    /* 拦截器已提示 */
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`确认删除赛事「${row.name}」？`, '提示', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    await contestApi.deleteContest(row.id)
    ElMessage.success('已删除')
    load()
  } catch (e) {
    /* 拦截器已提示 */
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
</style>
