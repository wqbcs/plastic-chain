<template>
  <!--
    表格空体统一出口：把「这次没取到数据」和「这里确实没有记录」分开。
    此前每个列表页都是 `catch (e) { /* 拦截器已提示 */ }`，失败后数组留空，
    表格照样写「暂无订单」——toast 三秒消失后，看屏的人得到的是一个假结论：
    「业务上没有订单」。这个组件的存在意义就是不让表格替接口撒谎。
  -->
  <div class="table-empty">
    <template v-if="error">
      <el-icon class="table-empty__icon"><WarningFilled /></el-icon>
      <div class="table-empty__title">没有取到数据</div>
      <div class="table-empty__hint">
        {{ hint || '不是「这里没有记录」，而是这次请求失败了。先确认服务在运行，再重试。' }}
      </div>
      <el-button v-if="retryable" type="primary" link :loading="retrying" @click="$emit('retry')">
        <el-icon><Refresh /></el-icon>
        <span class="table-empty__retry">重试</span>
      </el-button>
    </template>
    <div v-else-if="!loading" class="table-empty__title">{{ emptyText }}</div>
  </div>
</template>

<script setup>
defineProps({
  // true 表示这次加载失败了；false 才是「真的没有记录」
  error: { type: Boolean, default: false },
  // 正在加载时不要说话：否则 v-loading 遮罩下面还写着「暂无订单」，
  // 加载慢一点（实测弱网/端口不通可达 2.3s）就先给人看一句假结论。
  loading: { type: Boolean, default: false },
  // 空态文案沿用各页原有的说法（暂无订单 / 暂无用户 ……）
  emptyText: { type: String, default: '暂无数据' },
  // 错误态的补充说明，页面有更具体的信息（比如「接口返回 500」）时可以覆盖
  hint: { type: String, default: '' },
  retryable: { type: Boolean, default: true },
  retrying: { type: Boolean, default: false },
})
defineEmits(['retry'])
</script>

<style scoped>
.table-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 28px 16px;
  text-align: center;
}
.table-empty__icon {
  font-size: 26px;
  color: var(--el-color-warning);
}
.table-empty__title {
  font-size: 14px;
  color: var(--su-text-2);
}
.table-empty__hint {
  max-width: 420px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--su-text-3, var(--su-text-2));
}
.table-empty__retry {
  margin-left: 4px;
}
</style>
