<template>
  <PageContainer title="团队管理" :subtitle="`共 ${total} 支团队`">
    <template #actions>
      <el-input
        v-model="keyword"
        placeholder="按团队名搜索"
        clearable
        style="width: 220px"
        :prefix-icon="Search"
        @keyup.enter="applyFilter"
        @clear="applyFilter"
        @input="onKeywordInput"
      />
      <el-select v-model="type" placeholder="类型" clearable style="width: 130px" @change="applyFilter">
        <el-option label="全部" value="" />
        <el-option label="班级" value="CLASS" />
        <el-option label="宿舍" value="DORM" />
        <el-option label="自由" value="FREE" />
      </el-select>
      <el-select v-model="status" placeholder="状态" clearable style="width: 130px" @change="applyFilter">
        <el-option label="全部" value="" />
        <el-option label="活跃" value="ACTIVE" />
        <el-option label="停用" value="INACTIVE" />
      </el-select>
      <el-select v-model="orderBy" placeholder="排序字段" style="width: 150px" @change="applyFilter">
        <el-option label="创建时间" value="created_at" />
        <el-option label="名称" value="name" />
        <el-option label="类型" value="type" />
        <el-option label="ID" value="id" />
      </el-select>
      <el-select v-model="orderDir" placeholder="方向" style="width: 120px" @change="applyFilter">
        <el-option label="降序" value="desc" />
        <el-option label="升序" value="asc" />
      </el-select>
      <el-button type="primary" :icon="Plus" @click="openCreate">新建团队</el-button>
    </template>

    <el-table :data="teams" v-loading="loading">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="团队名" min-width="130" show-overflow-tooltip />
      <el-table-column label="类型" width="90">
        <template #default="{ row }">{{ typeLabel(row.type) }}</template>
      </el-table-column>
      <el-table-column prop="captain_name" label="队长" min-width="120" show-overflow-tooltip />
      <el-table-column prop="member_count" label="人数" width="80" align="right" />
      <el-table-column label="总碳减排(kg)" width="120" align="right">
        <template #default="{ row }">{{ fmtKg(row.total_carbon_reduction_kg) }}</template>
      </el-table-column>
      <el-table-column label="等级" width="70">
        <template #default="{ row }">
          <el-tag :color="tierColor(row.tier)" effect="dark" size="small">{{ row.tier || 'D' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="season_score" label="赛季分" width="90" align="right" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 'ACTIVE' ? 'success' : 'info'" size="small">
            {{ statusLabel(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="220" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link @click="openMembers(row)">成员</el-button>
          <el-button type="primary" link @click="openEdit(row)">编辑</el-button>
          <el-button
            v-if="row.status === 'ACTIVE'"
            type="danger"
            link
            @click="onDeactivate(row)"
          >
            停用
          </el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无团队" @retry="load" />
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

    <!-- 新建 / 编辑 对话框 -->
    <el-dialog v-model="dialogVisible" :title="editId ? '编辑团队' : '新建团队'" width="460px">
      <el-form label-position="top">
        <el-form-item label="团队名" required>
          <el-input v-model="form.name" placeholder="如：计算机2301班" />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" style="width: 100%">
            <el-option label="班级" value="CLASS" />
            <el-option label="宿舍" value="DORM" />
            <el-option label="自由" value="FREE" />
          </el-select>
        </el-form-item>
        <el-form-item label="队长用户 ID（留空则无队长）">
          <el-input-number v-model="form.captain_user_id" :min="0" />
        </el-form-item>
        <el-form-item label="邀请码（留空自动生成）">
          <el-input v-model="form.invite_code" placeholder="留空自动生成" />
        </el-form-item>
        <el-form-item v-if="editId" label="状态">
          <el-select v-model="form.status" style="width: 100%">
            <el-option label="活跃" value="ACTIVE" />
            <el-option label="停用" value="INACTIVE" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">保存</el-button>
      </template>
    </el-dialog>

    <!-- 成员抽屉（含 P1-2 队长/移除占位） -->
    <el-drawer v-model="drawerVisible" title="团队成员" size="420px">
      <el-table :data="members" v-loading="membersLoading">
        <el-table-column label="排名" width="60">
          <template #default="{ row }">#{{ row.rank }}</template>
        </el-table-column>
        <el-table-column label="成员">
          <template #default="{ row }">
            <div>{{ row.nickname }}<el-tag v-if="row.is_captain" type="warning" size="small" style="margin-left:6px">队长</el-tag></div>
            <div class="sub">{{ row.carbon_reduction_kg }} kg CO₂</div>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="130">
          <template #default="{ row }">
            <el-button type="primary" link :disabled="row.is_captain" @click="onSetCaptain(row)">设队长</el-button>
            <el-button type="danger" link @click="onRemoveMember(row)">移除</el-button>
          </template>
        </el-table-column>
        <template #empty>
          <TableEmpty :loading="membersLoading" :error="membersError" empty-text="暂无成员" @retry="loadMembers(currentTeamId)" />
        </template>
      </el-table>
    </el-drawer>
  </PageContainer>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { Search, Plus } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as teamApi from '@/api/team'
import { fmtKg } from '@/utils/format'

const loading = ref(false)
// 团队表：加载失败时不能显示「暂无团队」（见 components/TableEmpty.vue）
const loadError = ref(false)
const teams = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const type = ref('')
const status = ref('')
const orderBy = ref('created_at')
const orderDir = ref('desc')

const dialogVisible = ref(false)
const editId = ref(0)
const submitting = ref(false)
const form = ref({ name: '', type: 'FREE', captain_user_id: 0, invite_code: '', status: 'ACTIVE' })

const drawerVisible = ref(false)
const membersLoading = ref(false)
const membersError = ref(false)
const members = ref([])
const currentTeamId = ref(0)

const TIER_COLOR = { S: '#f5a623', A: '#ee0a24', B: '#1989fa', C: '#07c160', D: '#969799' }
function tierColor(t) {
  return TIER_COLOR[t] || TIER_COLOR.D
}
function typeLabel(t) {
  return { CLASS: '班级', DORM: '宿舍', FREE: '自由', ORG: '组织' }[t] || t || '-'
}
function statusLabel(s) {
  return { ACTIVE: '活跃', INACTIVE: '停用' }[s] || s
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await teamApi.listTeams(page.value, pageSize.value, {
      keyword: keyword.value,
      type: type.value,
      status: status.value,
      orderBy: orderBy.value,
      orderDir: orderDir.value || 'desc',
    })
    // 后端返回 { total, teams }（见 R11 架构 §3.5）
    teams.value = data.teams || []
    total.value = data.total || 0
  } catch (e) {
    // 拦截器弹的 toast 会消失；这里留下持久痕迹，避免表格替接口说「没有团队」
    loadError.value = true
    teams.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

function applyFilter() {
  page.value = 1
  load()
}
let searchTimer = null
function onKeywordInput() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(applyFilter, 350)
}

function openCreate() {
  editId.value = 0
  form.value = { name: '', type: 'FREE', captain_user_id: 0, invite_code: '', status: 'ACTIVE' }
  dialogVisible.value = true
}
function openEdit(row) {
  editId.value = row.id
  form.value = {
    name: row.name,
    type: row.type,
    captain_user_id: row.captain_user_id || 0,
    invite_code: '',
    status: row.status,
  }
  dialogVisible.value = true
}

async function submit() {
  if (!form.value.name) {
    ElMessage.warning('请输入团队名')
    return
  }
  submitting.value = true
  try {
    const payload = {
      name: form.value.name,
      type: form.value.type,
      captain_user_id: form.value.captain_user_id || 0,
      invite_code: form.value.invite_code || '',
    }
    if (editId.value) {
      payload.status = form.value.status
      await teamApi.updateTeam(editId.value, payload)
      ElMessage.success('团队已更新')
    } else {
      await teamApi.createTeam(payload)
      ElMessage.success('团队已创建')
    }
    dialogVisible.value = false
    load()
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}

async function onDeactivate(row) {
  try {
    await ElMessageBox.confirm(`确认停用团队「${row.name}」？`, '提示', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    await teamApi.deactivateTeam(row.id)
    ElMessage.success('团队已停用')
    load()
  } catch (e) {
    /* 拦截器已提示 */
  }
}

async function openMembers(row) {
  currentTeamId.value = row.id
  drawerVisible.value = true
  await loadMembers(row.id)
}

// 成员抽屉单独取数：失败时抽屉里要写「没有取到数据」，不能写「暂无成员」
async function loadMembers(teamId) {
  membersLoading.value = true
  membersError.value = false
  try {
    const data = await teamApi.getTeamMembers(teamId)
    members.value = (data && data.members) || []
  } catch (e) {
    membersError.value = true
    members.value = []
  } finally {
    membersLoading.value = false
  }
}

// P1-2 队长管理 / 移除成员：后端 T4 仅暴露成员只读接口，此处先置占位提示。
function onSetCaptain(row) {
  ElMessage.info('P1-2 队长管理将在后续迭代开放')
}
function onRemoveMember(row) {
  ElMessage.info('P1-2 成员移除将在后续迭代开放')
}

onMounted(load)
</script>

<style scoped>
.pager {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
}
.sub {
  font-size: 12px;
  color: var(--su-text-3);
}
</style>
