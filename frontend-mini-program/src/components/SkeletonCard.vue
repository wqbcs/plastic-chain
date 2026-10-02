<template>
  <!-- 加载中：卡片骨架占位；加载完成：渲染真实内容插槽 -->
  <div v-if="loading" class="skeleton-card" :class="{ 'skeleton-card--rounded': rounded }">
    <div class="skeleton-card__head">
      <van-skeleton
        :row="0"
        :title="showTitle"
        :avatar="showAvatar"
        :avatar-size="avatarSize"
        :loading="true"
        :animate="animate"
      />
    </div>
    <van-skeleton
      class="skeleton-card__body"
      :row="effectiveLines"
      :loading="true"
      :animate="animate"
    />
    <van-skeleton
      v-if="showFooter"
      class="skeleton-card__footer"
      :row="1"
      :loading="true"
      :animate="animate"
    />
  </div>
  <div v-else class="skeleton-card__content">
    <slot />
  </div>
</template>

<script setup>
/**
 * SkeletonCard - 卡片型骨架屏（Vant4 van-skeleton，零依赖）
 * 用于列表 / 详情首屏占位（OP-1 ③）：loading=true 显示卡片骨架，
 * 加载完成显示真实内容。可组合于回收订单、通知、排行等各项列表。
 */
import { computed } from 'vue'

const props = defineProps({
  loading: { type: Boolean, default: true },
  // 正文行数（默认 3）
  lines: { type: Number, default: 3 },
  showAvatar: { type: Boolean, default: false },
  showTitle: { type: Boolean, default: true },
  showFooter: { type: Boolean, default: false },
  rounded: { type: Boolean, default: true },
  animate: { type: Boolean, default: true },
  avatarSize: { type: String, default: '32px' },
})

const effectiveLines = computed(() => Math.max(1, Number(props.lines) || 1))
</script>

<style scoped>
.skeleton-card {
  width: 100%;
  box-sizing: border-box;
  padding: 12px;
  background: #fff;
}
.skeleton-card--rounded {
  border-radius: 12px;
}
.skeleton-card__head {
  margin-bottom: 10px;
}
.skeleton-card__body {
  margin-bottom: 10px;
}
.skeleton-card__footer {
  margin-top: 4px;
}
</style>
