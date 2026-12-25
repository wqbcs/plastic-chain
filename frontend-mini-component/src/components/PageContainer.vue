<template>
  <div class="page-container">
    <div class="page-header">
      <div class="page-heading">
        <div class="page-title">{{ title }}</div>
        <div v-if="subtitle" class="page-subtitle">{{ subtitle }}</div>
      </div>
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
  subtitle: { type: String, default: '' },
})
</script>

<style scoped>
.page-container {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.page-header {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.page-heading {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.page-title {
  font-size: 20px;
  font-weight: 700;
  color: var(--su-text-1);
}
.page-subtitle {
  font-size: 13px;
  color: var(--su-text-2);
}
.page-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.page-body {
  min-height: 200px;
  border-radius: var(--su-radius-card, 16px);
}
</style>
