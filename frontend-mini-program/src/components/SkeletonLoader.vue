<template>
  <!-- 加载中：骨架屏占位；加载完成：渲染真实内容插槽 -->
  <van-skeleton
    v-if="loading"
    :row="row"
    :title="title"
    :avatar="avatar"
    :loading="loading"
    :animate="animate"
    class="skeleton-loader"
  />
  <div v-else class="skeleton-content">
    <slot />
  </div>
</template>

<script setup>
/**
 * SkeletonLoader - 骨架屏包裹组件（Vant4 van-skeleton）
 * 用于数据密集列表/详情：loading=true 显示骨架，加载完成显示真实内容。
 * 组件本身不依赖 vant 运行时注册，可独立在测试环境渲染。
 */
defineProps({
  loading: {
    type: Boolean,
    default: true
  },
  row: {
    type: Number,
    default: 3
  },
  title: {
    type: Boolean,
    default: false
  },
  avatar: {
    type: Boolean,
    default: false
  },
  animate: {
    type: Boolean,
    default: true
  }
})
</script>

<style scoped>
.skeleton-loader {
  padding: 12px;
}
.skeleton-content {
  width: 100%;
}
</style>
