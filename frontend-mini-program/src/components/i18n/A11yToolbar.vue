/**
 * 全局无障碍快捷工具栏
 *
 * 功能：
 *  - 字号调节（标准/大/超大）
 *  - 动效开关
 *  - 高对比度模式
 *  - 语言切换
 *  - 返回顶部
 *
 * 设计原则：
 *  - 悬浮按钮，不遮挡主要内容
 *  - 键盘可访问
 *  - 支持屏幕阅读器
 *  - 符合 WCAG 2.1 AA
 */

<template>
  <div class="a11y-toolbar" role="toolbar" :aria-label="$t('a11y.toolbar')">
    <!-- 主按钮：打开/关闭面板 -->
    <button
      class="a11y-toolbar__toggle"
      :class="{ 'a11y-toolbar__toggle--open': isOpen }"
      @click="togglePanel"
      :aria-expanded="isOpen"
      :aria-label="isOpen ? $t('a11y.close_settings') : $t('a11y.open_settings')"
    >
      <span class="a11y-toolbar__icon" aria-hidden="true">♿</span>
    </button>

    <!-- 快捷操作栏 -->
    <div v-if="showQuickActions" class="a11y-toolbar__quick">
      <button
        class="a11y-toolbar__btn"
        @click="increaseFontSize"
        :aria-label="$t('a11y.increase_text')"
      >
        <span aria-hidden="true">A+</span>
      </button>
      <button
        class="a11y-toolbar__btn"
        @click="decreaseFontSize"
        :aria-label="$t('a11y.decrease_text')"
      >
        <span aria-hidden="true">A-</span>
      </button>
      <button
        class="a11y-toolbar__btn"
        @click="toggleMotion"
        :aria-label="isReducedMotion ? $t('a11y.enable_motion') : $t('a11y.reduce_motion')"
      >
        <span aria-hidden="true">{{ isReducedMotion ? '◐' : '◑' }}</span>
      </button>
      <button
        class="a11y-toolbar__btn"
        @click="goToTop"
        :aria-label="$t('a11y.back_to_top')"
      >
        <span aria-hidden="true">↑</span>
      </button>
    </div>

    <!-- 设置面板 -->
    <Transition name="slide">
      <div v-if="isOpen" class="a11y-toolbar__panel" role="dialog" aria-modal="true" :aria-label="$t('a11y.settings')">
        <div class="a11y-toolbar__panel-header">
          <span class="a11y-toolbar__panel-title">{{ $t('a11y.settings') }}</span>
          <button class="a11y-toolbar__close" @click="closePanel" :aria-label="$t('a11y.close')">
            <van-icon name="cross" />
          </button>
        </div>

        <div class="a11y-toolbar__panel-content">
          <!-- 字号调节 -->
          <div class="a11y-toolbar__section">
            <div class="a11y-toolbar__section-title">{{ $t('profile.large_text') }}</div>
            <div class="a11y-toolbar__options">
              <button
                v-for="profile in PROFILES"
                :key="profile"
                class="a11y-toolbar__option"
                :class="{ 'a11y-toolbar__option--active': profile === currentProfile }"
                @click="setProfile(profile)"
              >
                {{ getProfileLabel(profile) }}
              </button>
            </div>
          </div>

          <!-- 动效开关 -->
          <div class="a11y-toolbar__section">
            <div class="a11y-toolbar__section-title">{{ $t('profile.reduced_motion') }}</div>
            <van-switch
              :model-value="isReducedMotion"
              @change="toggleMotion"
              active-color="var(--su-primary, #1F4D33)"
            />
          </div>

          <!-- 语言切换 -->
          <div class="a11y-toolbar__section">
            <div class="a11y-toolbar__section-title">{{ $t('profile.language') }}</div>
            <div class="a11y-toolbar__languages">
              <button
                v-for="code in availableLocales"
                :key="code"
                class="a11y-toolbar__lang"
                :class="{ 'a11y-toolbar__lang--active': code === currentLocale }"
                @click="setLocale(code)"
              >
                <span class="a11y-toolbar__lang-flag">{{ LOCALES[code]?.flag }}</span>
                <span class="a11y-toolbar__lang-name">{{ LOCALES[code]?.name }}</span>
              </button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useI18nStore, LOCALES } from '@/locale/i18n'
import {
  PROFILES,
  getA11yPrefs,
  setProfile as setA11yProfile,
  setMotion,
  isReducedMotion,
  cycleProfile,
} from '@/utils/a11yPrefs'

const store = useI18nStore()
const { t } = store

const isOpen = ref(false)
const showQuickActions = ref(false)

const currentLocale = store.locale
const availableLocales = store.availableLocales
const currentProfile = computed(() => getA11yPrefs().profile)

function togglePanel() {
  isOpen.value = !isOpen.value
  if (isOpen.value) {
    showQuickActions.value = false
  }
}

function closePanel() {
  isOpen.value = false
}

function getProfileLabel(profile) {
  const key = { standard: 'a11y.short_standard', large: 'a11y.short_large', elderly: 'a11y.short_elderly' }[profile]
  return key ? t(key) : profile
}

function setProfile(profile) {
  setA11yProfile(profile)
}

function increaseFontSize() {
  cycleProfile()
}

function decreaseFontSize() {
  const profiles = ['elderly', 'large', 'standard']
  const idx = profiles.indexOf(currentProfile.value)
  if (idx > 0) {
    setA11yProfile(profiles[idx - 1])
  }
}

function toggleMotion(value) {
  setMotion(value ? 'reduced' : 'full')
}

function setLocale(code) {
  store.setLocale(code)
  isOpen.value = false
}

function goToTop() {
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

// 监听滚动显示快捷按钮
if (typeof window !== 'undefined') {
  window.addEventListener('scroll', () => {
    showQuickActions.value = window.scrollY > 100
  })
}
</script>

<style scoped>
.a11y-toolbar {
  position: fixed;
  bottom: 80px;
  right: 20px;
  z-index: 9999;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
}

.a11y-toolbar__toggle {
  width: 56px;
  height: 56px;
  border-radius: 50%;
  background: var(--su-primary, #1F4D33);
  color: #fff;
  border: none;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: var(--su-shadow, 0 8px 24px rgba(31, 77, 51, 0.1));
  transition: all 0.3s ease;
}

.a11y-toolbar__toggle:hover {
  background: var(--su-primary-deep, #173A26);
  transform: scale(1.05);
}

.a11y-toolbar__toggle:active {
  transform: scale(0.95);
}

.a11y-toolbar__toggle--open {
  background: var(--su-primary-deep, #173A26);
  transform: rotate(45deg);
}

.a11y-toolbar__icon {
  font-size: 24px;
}

.a11y-toolbar__quick {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 8px;
}

.a11y-toolbar__btn {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: #fff;
  border: 1px solid #e0e0e0;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 16px;
  font-weight: 600;
  color: #333;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
  transition: all 0.2s;
}

.a11y-toolbar__btn:hover {
  background: #f5f5f5;
  border-color: var(--su-primary, #1F4D33);
  color: var(--su-primary, #1F4D33);
}

.a11y-toolbar__panel {
  position: absolute;
  bottom: 70px;
  right: 0;
  width: 280px;
  background: #fff;
  border-radius: 16px;
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.15);
  overflow: hidden;
}

.a11y-toolbar__panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px;
  border-bottom: 1px solid #f0f0f0;
}

.a11y-toolbar__panel-title {
  font-size: 16px;
  font-weight: 600;
  color: #1a1a1a;
}

.a11y-toolbar__close {
  background: none;
  border: none;
  cursor: pointer;
  color: #666;
  padding: 4px;
}

.a11y-toolbar__panel-content {
  padding: 16px;
}

.a11y-toolbar__section {
  margin-bottom: 20px;
}

.a11y-toolbar__section:last-child {
  margin-bottom: 0;
}

.a11y-toolbar__section-title {
  font-size: 13px;
  color: #666;
  margin-bottom: 10px;
}

.a11y-toolbar__options {
  display: flex;
  gap: 8px;
}

.a11y-toolbar__option {
  flex: 1;
  padding: 10px 0;
  border: 1px solid #e0e0e0;
  border-radius: 8px;
  background: #fff;
  font-size: 13px;
  color: #333;
  cursor: pointer;
  transition: all 0.2s;
}

.a11y-toolbar__option:hover {
  border-color: var(--su-primary, #1F4D33);
  color: var(--su-primary, #1F4D33);
}

.a11y-toolbar__option--active {
  background: var(--su-primary, #1F4D33);
  border-color: var(--su-primary, #1F4D33);
  color: #fff;
}

.a11y-toolbar__languages {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.a11y-toolbar__lang {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  border: 1px solid #e0e0e0;
  border-radius: 8px;
  background: #fff;
  font-size: 12px;
  color: #333;
  cursor: pointer;
  transition: all 0.2s;
}

.a11y-toolbar__lang:hover {
  border-color: var(--su-primary, #1F4D33);
}

.a11y-toolbar__lang--active {
  background: var(--su-primary-tint, #E7EFE8);
  border-color: var(--su-primary, #1F4D33);
  color: var(--su-primary, #1F4D33);
}

.a11y-toolbar__lang-flag {
  font-size: 18px;
}

.a11y-toolbar__lang-name {
  font-size: 11px;
}

/* 动画 */
.slide-enter-active,
.slide-leave-active {
  transition: all 0.3s ease;
}

.slide-enter-from,
.slide-leave-to {
  opacity: 0;
  transform: translateY(20px);
}
</style>
