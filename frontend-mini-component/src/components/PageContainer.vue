<template>
  <div class="page-container">
    <div class="page-header">
      <div class="page-title">{{ title }}</div>
      <div class="page-actions">
        <slot name="actions" />
      </div>
    </div>
    <el-card shadow="never" class="page-body">
      <slot />
    </el-card>
  </div>
</template>

<script setup>
defineProps({
  title: { type: String, default: '' },
})
</script>

<style scoped>
.page-container {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.page-title {
  font-size: 18px;
  font-weight: 600;
}
.page-body {
  min-height: 200px;
}
</style>
