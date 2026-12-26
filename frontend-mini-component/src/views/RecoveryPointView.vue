<template>
  <PageContainer title="回收点管理" :subtitle="`共 ${points.length} 个回收点`">
    <el-table :data="points" v-loading="loading" empty-text="暂无回收点">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="名称" />
      <el-table-column prop="address" label="地址" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 'ACTIVE' ? 'success' : 'info'">{{ row.status === 'ACTIVE' ? '启用' : '停用' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="lat" label="纬度" width="120" />
      <el-table-column prop="lng" label="经度" width="120" />
      <el-table-column prop="opening_hours" label="营业时间" width="150" />
    </el-table>
  </PageContainer>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import * as adminApi from '@/api/admin'

const loading = ref(false)
const points = ref([])

async function load() {
  loading.value = true
  try {
    const data = await adminApi.listRecoveryPoints()
    points.value = (data && data.recovery_points) || []
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
