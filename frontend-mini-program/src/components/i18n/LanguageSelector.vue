/**
 * i18n 多语言选择器组件
 *
 * 功能：
 *  - 展示当前语言（国旗 + 名称）
 *  - 下拉选择其他语言
 *  - 切换后实时生效并持久化
 *
 * 用法：
 *   <LanguageSelector />
 */

<template>
  <van-popup
    v-model:show="showPicker"
    position="bottom"
    round
    :style="{ padding: '0' }"
    @close="showPicker = false"
  >
    <div class="language-picker">
      <div class="language-picker__header">
        <span class="language-picker__title">{{ $t('profile.language') }}</span>
        <van-icon name="cross" @click="showPicker = false" />
      </div>

      <div class="language-picker__list">
        <div
          v-for="code in availableLocales"
          :key="code"
          class="language-picker__item"
          :class="{ 'language-picker__item--active': code === currentLocale }"
          @click="selectLanguage(code)"
        >
          <span class="language-picker__flag">{{ LOCALES[code]?.flag }}</span>
          <span class="language-picker__name">{{ LOCALES[code]?.name }}</span>
          <van-icon
            v-if="code === currentLocale"
            name="success"
            class="language-picker__check"
          />
        </div>
      </div>
    </div>
  </van-popup>
</template>

<script setup>
import { ref } from 'vue'
import { useI18nStore, LOCALES } from '@/locale/i18n'
import { showToast } from 'vant'

const store = useI18nStore()
const { t } = store
const showPicker = ref(false)

const currentLocale = store.locale

/** 打开语言选择器 */
function openPicker() {
  showPicker.value = true
}

/** 选择语言 */
function selectLanguage(code) {
  store.setLocale(code)
  showPicker.value = false
  showToast({
    message: t('profile.language_switched', { name: LOCALES[code]?.name }),
    type: 'success',
    duration: 1500,
  })
}

// 暴露给父组件
defineExpose({
  openPicker,
})
</script>

<style scoped>
.language-picker {
  background: #ffffff;
  border-radius: 16px 16px 0 0;
  overflow: hidden;
}

.language-picker__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px;
  border-bottom: 1px solid #f0f0f0;
}

.language-picker__title {
  font-size: 16px;
  font-weight: 600;
  color: #1a1a1a;
}

.language-picker__list {
  padding: 8px 0;
}

.language-picker__item {
  display: flex;
  align-items: center;
  padding: 14px 16px;
  gap: 12px;
  cursor: pointer;
  transition: background 0.2s;
}

.language-picker__item:hover {
  background: #f8f8f8;
}

.language-picker__item--active {
  background: var(--su-primary-tint, #E7EFE8);
}

.language-picker__flag {
  font-size: 24px;
  line-height: 1;
}

.language-picker__name {
  flex: 1;
  font-size: 15px;
  color: #333;
}

.language-picker__check {
  color: var(--su-primary, #1F4D33);
  font-size: 18px;
}
</style>
