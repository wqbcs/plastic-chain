<template>
  <div class="carbon-factor">
    <el-card shadow="never">
      <template #header>
        <div class="card-head">
          <span>碳因子管理（CO-4 · 溯源）</span>
          <div>
            <el-button size="small" @click="onExport">导出</el-button>
            <el-button size="small" type="primary" @click="openCreate">新增因子</el-button>
          </div>
        </div>
      </template>

      <el-alert type="info" :closable="false" class="hint">
        每个塑料品类的碳减排因子均记录来源（BUILTIN / 天工 TIDAS / IPCC / 自定义）与标准版本，
        确保减排计算可追溯因子来源，不破坏既有计算链路。
      </el-alert>

      <el-table :data="rows" v-loading="loading" stripe border>
        <el-table-column prop="material_type" label="品类" width="120" />
        <el-table-column prop="recycle_reduction_factor" label="回收减排因子" width="130" />
        <el-table-column prop="transport_emission_factor" label="运输排放" width="110" />
        <el-table-column prop="processing_energy_factor" label="加工能耗" width="110" />
        <el-table-column prop="grid_electricity_emission" label="电网排放" width="110" />
        <el-table-column label="来源" width="130">
          <template #default="{ row }">
            <el-tag :type="sourceTag(row.source)" size="small">{{ row.source || 'BUILTIN' }}</el-tag>
            <div v-if="row.standard_version" class="sub">{{ row.standard_version }}</div>
          </template>
        </el-table-column>
        <el-table-column prop="is_active" label="启用" width="80">
          <template #default="{ row }">
            <el-switch v-model="row.is_active" disabled />
          </template>
        </el-table-column>
        <el-table-column label="操作" min-width="140">
          <template #default="{ row }">
            <el-button size="small" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" link type="primary" @click="onImportOne(row)">导入来源</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 编辑/新增对话框 -->
    <el-dialog v-model="dialogVisible" :title="editing ? '编辑碳因子' : '新增碳因子'" width="520px">
      <el-form :model="form" label-width="120px">
        <el-form-item label="品类">
          <el-input v-model="form.material_type" :disabled="editing" placeholder="如 PET / HDPE" />
        </el-form-item>
        <el-form-item label="回收减排因子">
          <el-input-number v-model="form.recycle_reduction_factor" :precision="4" :step="0.1" />
        </el-form-item>
        <el-form-item label="运输排放因子">
          <el-input-number v-model="form.transport_emission_factor" :precision="4" :step="0.01" />
        </el-form-item>
        <el-form-item label="加工能耗因子">
          <el-input-number v-model="form.processing_energy_factor" :precision="4" :step="0.01" />
        </el-form-item>
        <el-form-item label="电网排放因子">
          <el-input-number v-model="form.grid_electricity_emission" :precision="4" :step="0.01" />
        </el-form-item>
        <el-form-item label="来源">
          <el-select v-model="form.source">
            <el-option label="内置 BUILTIN" value="BUILTIN" />
            <el-option label="天工 TIDAS" value="TIANGONG" />
            <el-option label="IPCC" value="IPCC" />
            <el-option label="自定义 CUSTOM" value="CUSTOM" />
          </el-select>
        </el-form-item>
        <el-form-item label="标准版本">
          <el-input v-model="form.standard_version" placeholder="如 TIDAS v2.1 / IPCC 2006" />
        </el-form-item>
        <el-form-item label="来源链接">
          <el-input v-model="form.source_url" placeholder="https://..." />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.is_active" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onSave">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import {
  listCarbonCoefficients,
  upsertCarbonCoefficient,
  importCarbonCoefficients,
  exportCarbonCoefficients,
} from '@/api/carbon'

const rows = ref([])
const loading = ref(false)
const dialogVisible = ref(false)
const editing = ref(false)
const saving = ref(false)
const form = ref(emptyForm())

function emptyForm() {
  return {
    material_type: '',
    recycle_reduction_factor: 2.52,
    transport_emission_factor: 0.1,
    processing_energy_factor: 0.05,
    grid_electricity_emission: 0.5835,
    source: 'BUILTIN',
    standard_version: '',
    source_url: '',
    is_active: true,
  }
}

async function load() {
  loading.value = true
  try {
    const res = await listCarbonCoefficients()
    rows.value = (res && res.coefficients) || []
  } finally {
    loading.value = false
  }
}

function sourceTag(src) {
  if (src === 'TIANGONG' || src === 'IPCC') return 'success'
  if (src === 'CUSTOM') return 'warning'
  return 'info'
}

function openCreate() {
  editing.value = false
  form.value = emptyForm()
  dialogVisible.value = true
}

function openEdit(row) {
  editing.value = true
  form.value = { ...row }
  dialogVisible.value = true
}

async function onSave() {
  saving.value = true
  try {
    await upsertCarbonCoefficient(form.value)
    ElMessage.success('已保存')
    dialogVisible.value = false
    await load()
  } catch (e) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 从天工等 LCA 源导入单条（演示：填充来源字段后保存）
async function onImportOne(row) {
  try {
    await importCarbonCoefficients([{ ...row, source: row.source || 'TIANGONG' }])
    ElMessage.success('导入成功')
    await load()
  } catch (e) {
    ElMessage.error('导入失败')
  }
}

async function onExport() {
  try {
    await exportCarbonCoefficients()
    ElMessage.success('导出已开始')
  } catch (e) {
    ElMessage.error('导出失败')
  }
}

onMounted(load)
</script>

<style scoped>
.carbon-factor {
  padding: 16px;
}
.card-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.hint {
  margin-bottom: 12px;
}
.sub {
  font-size: 11px;
  color: var(--su-text-3);
}
</style>
