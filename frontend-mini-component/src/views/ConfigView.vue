<template>
  <PageContainer title="系统配置">
    <el-table :data="configs" v-loading="loading" empty-text="暂无配置">
      <el-table-column prop="config_key" label="配置项" width="240" />
      <el-table-column prop="description" label="说明" />
      <el-table-column label="值" min-width="200">
        <template #default="{ row }">
          <el-input v-model="row.config_value" size="small" @change="onChange(row)" />
        </template>
      </el-table-column>
    </el-table>
  </PageContainer>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import * as adminApi from '@/api/admin'

const loading = ref(false)
const configs = ref([])

async function load() {
  loading.value = true
  try {
    const data = await adminApi.listConfigs()
    configs.value = (data && data.configs) || []
  } catch (e) {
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
