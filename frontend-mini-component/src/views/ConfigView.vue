<template>
  <PageContainer title="系统配置">
    <el-table :data="configs" v-loading="loading">
      <el-table-column prop="config_key" label="配置项" width="240" />
      <el-table-column prop="description" label="说明" />
      <el-table-column label="值" min-width="200">
        <template #default="{ row }">
          <el-input v-model="row.config_value" size="small" @change="onChange(row)" />
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无配置" @retry="load" />
      </template>
    </el-table>
  </PageContainer>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'

const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const configs = ref([])

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await adminApi.listConfigs()
    configs.value = (data && data.configs) || []
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

async function onChange(row) {
  try {
    await adminApi.updateConfig(row.config_key, row.config_value)
    ElMessage.success(`配置 ${row.config_key} 已更新`)
  } catch (e) {
    /* 拦截器已提示 */
    load() // 还原
  }
}

onMounted(load)
</script>
