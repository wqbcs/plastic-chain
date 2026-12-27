<!-- ButtonGroup.vue —— 按钮组容器。 -->
<!-- 注意：Vant 4 没有 ButtonGroup（那是 Vant 2 的组件），所以这里用普通 div 布局， -->
<!-- 内部按钮仍由调用方写成 van-button。 -->
<template>
  <div :class="['button-group', extraClass]">
    <slot></slot>
  </div>
</template>

<script setup>
import { defineProps } from 'vue'

defineProps({
  extraClass: {
    type: String,
    default: ''
  }
})
</script>

<style scoped>
.button-group {
  display: flex;
  gap: 8px;
  padding: 16px;
}
</style>