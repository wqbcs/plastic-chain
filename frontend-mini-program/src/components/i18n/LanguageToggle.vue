/**
 * i18n 语言快捷切换图标组件
 *
 * 功能：
 *  - 展示当前语言国旗
 *  - 点击打开语言选择器
 *  - 可配置大小和位置
 *
 * 用法：
 *   <LanguageToggle ref="toggleRef" />
 *   <!-- 在按钮中调用 -->
 *   <van-button @click="toggleRef.openPicker()">切换语言</van-button>
 */

<template>
  <div class="language-toggle" :class="[{ 'language-toggle--compact': compact }]" @click="openPicker">
    <span class="language-toggle__flag">{{ LOCALES[currentLocale]?.flag || '🇨🇳' }}</span>
    <span v-if="!compact" class="language-toggle__name">{{ LOCALES[currentLocale]?.name }}</span>
  </div>

  <LanguageSelector ref="selectorRef" />
</template>

<script setup>
import { ref } from 'vue'
import { useI18nStore, LOCALES } from '@/locale/i18n'
import LanguageSelector from './LanguageSelector.vue'

const store = useI18nStore()

const props = defineProps({
  /** 紧凑模式：仅显示国旗 */
  compact: {
    type: Boolean,
    default: false,
  },
})

const selectorRef = ref(null)
const currentLocale = store.locale

function openPicker() {
  selectorRef.value?.openPicker()
}

defineExpose({
  openPicker,
})
</script>

<style scoped>
.language-toggle {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  background: #ffffff;
  border-radius: 20px;
  border: 1px solid #e0e0e0;
  cursor: pointer;
  transition: all 0.2s;
  user-select: none;
}

.language-toggle:hover {
  background: #f5f5f5;
  border-color: #2E7D32;
}

.language-toggle:active {
  transform: scale(0.96);
}

.language-toggle--compact {
  padding: 6px 8px;
}

.language-toggle__flag {
  font-size: 20px;
  line-height: 1;
}

.language-toggle--compact .language-toggle__flag {
  font-size: 18px;
}

.language-toggle__name {
  font-size: 13px;
  color: #333;
  font-weight: 500;
}
</style>
