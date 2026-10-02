<!-- ButtonGroup.vue - Reusable component per "不要重复造轮子" principle -->
<!-- Reference: Vant Button API https://vant-contrib.gitee.io/vant/#/zh-CN/v4/button -->
<template>
  <van-button-group :class="['button-group', extraClass]">
    <slot></slot>
  </van-button-group>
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
  padding: 16px;
}
</style>