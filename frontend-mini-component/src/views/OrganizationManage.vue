<template>
  <PageContainer title="组织管理" :subtitle="`共 ${total} 家组织`">
    <template #actions>
      <el-button type="primary" :icon="Plus" @click="openCreate">新建组织</el-button>
      <el-input
        v-model="keyword"
        placeholder="按名称搜索"
        clearable
        style="width: 200px"
        :prefix-icon="Search"
        @keyup.enter="applyFilter"
        @clear="applyFilter"
      />
        <el-select v-model="type" placeholder="类型" clearable style="width: 140px" @change="applyFilter">
          <el-option label="全部" value="" />
          <el-option label="学校" value="SCHOOL" />
          <el-option label="机构" value="ORG" />
          <el-option label="企业" value="ENTERPRISE" />
          <el-option label="加工坊" value="PROCESSING_SHOP" />
          <el-option label="社区" value="COMMUNITY" />
          <el-option label="政府" value="GOVERNMENT" />
        </el-select>
    </template>

    <el-table :data="rows" v-loading="loading">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="名称" />
      <el-table-column label="类型" width="120">
        <template #default="{ row }">{{ typeLabel(row.type) }}</template>
      </el-table-column>
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag v-if="row.status === 'ACTIVE'" type="success" size="small">启用</el-tag>
          <el-tag v-else type="info" size="small">停用</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="160" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link @click="openEdit(row)">编辑</el-button>
          <el-button type="danger" link @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无组织" @retry="load" />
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

    <el-drawer v-model="drawerVisible" :title="isEdit ? '编辑组织' : '新建组织'" size="420px">
      <el-form label-position="top">
        <el-form-item label="组织名称">
          <el-input v-model="form.name" placeholder="请输入名称" />
        </el-form-item>
        <el-form-item label="类型">
        <el-select v-model="form.type" placeholder="选择类型" style="width: 100%">
          <el-option label="学校" value="SCHOOL" />
          <el-option label="机构" value="ORG" />
          <el-option label="企业" value="ENTERPRISE" />
          <el-option label="加工坊" value="PROCESSING_SHOP" />
          <el-option label="社区" value="COMMUNITY" />
          <el-option label="政府" value="GOVERNMENT" />
        </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="form.status" style="width: 100%">
            <el-option label="启用" value="ACTIVE" />
            <el-option label="停用" value="INACTIVE" />
          </el-select>
        </el-form-item>

        <!-- 生产者认证分区（CO-3）：仅加工坊 / 企业可标记 -->
        <template v-if="isCertifiableType">
          <el-divider content-position="left">生产者认证</el-divider>
          <el-form-item label="已认证">
            <el-switch v-model="form.certified" />
          </el-form-item>
          <el-form-item label="认证类型">
            <el-select v-model="form.cert_type" placeholder="选择认证类型" clearable style="width: 100%" :disabled="!form.certified">
              <el-option label="RCS" value="RCS" />
              <el-option label="GRS" value="GRS" />
              <el-option label="企业自查" value="企业自查" />
              <el-option label="ESG" value="ESG" />
            </el-select>
          </el-form-item>
          <el-form-item label="证书编号">
            <el-input v-model="form.cert_no" placeholder="请输入证书编号" :disabled="!form.certified" />
          </el-form-item>
          <el-form-item label="发证日期">
            <el-date-picker
              v-model="form.cert_issued_at"
              type="date"
              placeholder="选择发证日期"
              value-format="YYYY-MM-DD"
              style="width: 100%"
              :disabled="!form.certified"
            />
          </el-form-item>
          <el-form-item label="有效期至">
            <el-date-picker
              v-model="form.cert_expires_at"
              type="date"
              placeholder="选择有效期（留空=长期）"
              value-format="YYYY-MM-DD"
              style="width: 100%"
              :disabled="!form.certified"
            />
          </el-form-item>
          <el-form-item label="认证徽标 URL">
            <el-input v-model="form.cert_logo_url" placeholder="https://...（留空不展示）" />
          </el-form-item>
          <el-form-item label="工厂参观视频 URL">
            <el-input v-model="form.factory_tour_url" placeholder="https://...（留空隐藏，P1）" />
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">保存</el-button>
      </template>
    </el-drawer>
  </PageContainer>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { Plus, Search } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as orgApi from '@/api/organization'

const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const rows = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const type = ref('')

const drawerVisible = ref(false)
const isEdit = ref(false)
const submitting = ref(false)
const editingId = ref(null)

const emptyForm = () => ({
  name: '',
  type: 'SCHOOL',
  status: 'ACTIVE',
  // CO-3 生产者认证字段
  certified: false,
  cert_type: '',
  cert_no: '',
  cert_issued_at: '',
  cert_expires_at: '',
  cert_logo_url: '',
  factory_tour_url: '',
})
const form = reactive(emptyForm())

const ORG_TYPE = { SCHOOL: '学校', ORG: '机构', ENTERPRISE: '企业', PROCESSING_SHOP: '加工坊', COMMUNITY: '社区', GOVERNMENT: '政府' }
function typeLabel(t) {
  return ORG_TYPE[t] || t || '-'
}

// 仅加工坊 / 企业可标记生产者认证（与后端类型白名单一致）
const isCertifiableType = computed(
  () => form.type === 'PROCESSING_SHOP' || form.type === 'ENTERPRISE',
)

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await orgApi.listOrganizations(page.value, pageSize.value, {
      keyword: keyword.value,
      type: type.value,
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

function openCreate() {
  isEdit.value = false
  editingId.value = null
  Object.assign(form, emptyForm())
  drawerVisible.value = true
}

function openEdit(row) {
  isEdit.value = true
  editingId.value = row.id
  Object.assign(form, {
    name: row.name,
    type: row.type || 'SCHOOL',
    status: row.status || 'ACTIVE',
    certified: !!row.certified,
    cert_type: row.cert_type || '',
    cert_no: row.cert_no || '',
    cert_issued_at: row.cert_issued_at ? String(row.cert_issued_at).slice(0, 10) : '',
    cert_expires_at: row.cert_expires_at ? String(row.cert_expires_at).slice(0, 10) : '',
    cert_logo_url: row.cert_logo_url || '',
    factory_tour_url: row.factory_tour_url || '',
  })
  drawerVisible.value = true
}

// buildPayload 组装提交载荷：日期留空时传 null（避免空串导致后端绑定失败）。
function buildPayload() {
  return {
    name: form.name,
    type: form.type,
    status: form.status,
    certified: form.certified,
    cert_type: form.cert_type,
    cert_no: form.cert_no,
    cert_issued_at: form.cert_issued_at || null,
    cert_expires_at: form.cert_expires_at || null,
    cert_logo_url: form.cert_logo_url,
    factory_tour_url: form.factory_tour_url,
  }
}

async function submit() {
  if (!form.name) {
    ElMessage.warning('请输入组织名称')
    return
  }
  submitting.value = true
  try {
    if (isEdit.value) {
      await orgApi.updateOrganization(editingId.value, buildPayload())
      ElMessage.success('更新成功')
    } else {
      await orgApi.createOrganization(buildPayload())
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

async function remove(row) {
  try {
    await ElMessageBox.confirm(`确认删除组织「${row.name}」？`, '提示', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    await orgApi.deleteOrganization(row.id)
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
