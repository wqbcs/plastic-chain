/**
 * i18n 无障碍快捷设置面板
 *
 * 功能：
 *  - 字号调节（标准/大/超大）
 *  - 动效开关
 *  - 高对比度模式
 *  - 语言切换入口
 *
 * 对标：
 *  - 微信读书无障碍设置
 *  - 支付宝适老化模式
 *  - Apple VoiceOver 辅助功能
 */

<template>
  <van-popup
    :show="show"
    position="bottom"
    round
    :style="{ padding: '0' }"
    @update:show="$emit('update:show', $event)"
  >
    <div class="a11y-panel">
      <div class="a11y-panel__header">
        <span class="a11y-panel__title">{{ $t('profile.a11y') }}</span>
        <van-icon name="cross" @click="$emit('update:show', false)" />
      </div>

      <div class="a11y-panel__content">
        <!-- 字号调节 -->
        <div class="a11y-panel__section">
          <div class="a11y-panel__section-title">{{ $t('profile.large_text') }}</div>
          <div class="a11y-panel__options">
            <button
              v-for="profile in PROFILES"
              :key="profile"
              class="a11y-panel__btn"
              :class="{ 'a11y-panel__btn--active': profile === currentProfile }"
              @click="setProfile(profile)"
            >
              {{ getProfileLabel(profile) }}
            </button>
          </div>
        </div>

        <!-- 动效开关 -->
        <div class="a11y-panel__section">
          <div class="a11y-panel__section-title">{{ $t('profile.reduced_motion') }}</div>
          <van-switch
            :model-value="isReducedMotion"
            @change="toggleMotion"
            active-color="var(--su-primary, #1F4D33)"
          />
        </div>

        <!-- 语言切换 -->
        <div class="a11y-panel__section">
          <div class="a11y-panel__section-title">{{ $t('profile.language') }}</div>
          <div class="a11y-panel__language-row">
            <button
              v-for="code in availableLocales"
              :key="code"
              class="a11y-panel__lang-btn"
              :class="{ 'a11y-panel__lang-btn--active': code === currentLocale }"
              @click="setLocale(code)"
            >
              <span class="a11y-panel__lang-flag">{{ LOCALES[code]?.flag }}</span>
              <span class="a11y-panel__lang-name">{{ LOCALES[code]?.name }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </van-popup>
</template>

<script setup>
import { computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'
import {
  PROFILES,
  getA11yPrefs,
  setProfile as setA11yProfile,
  setMotion,
  isReducedMotion,
} from '@/utils/a11yPrefs'
import { LOCALES } from '@/locale/i18n'

const store = useI18nStore()
const { t } = store

const props = defineProps({
  show: {
    type: Boolean,
    default: false,
  },
})

const emit = defineEmits(['update:show'])

const currentLocale = store.locale
const currentProfile = computed(() => getA11yPrefs().profile)
const availableLocales = store.availableLocales

function getProfileLabel(profile) {
  const key = { standard: 'a11y.short_standard', large: 'a11y.short_large', elderly: 'a11y.short_elderly' }[profile]
  return key ? t(key) : profile
}

function setProfile(profile) {
  setA11yProfile(profile)
}

function toggleMotion(value) {
  setMotion(value ? 'reduced' : 'full')
}

function setLocale(code) {
  store.setLocale(code)
  emit('update:show', false)
}
</script>

<style scoped>
.a11y-panel {
  background: #ffffff;
  border-radius: 16px 16px 0 0;
  overflow: hidden;
}

.a11y-panel__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px;
  border-bottom: 1px solid #f0f0f0;
}

.a11y-panel__title {
  font-size: 17px;
  font-weight: 600;
  color: #1a1a1a;
}

.a11y-panel__content {
  padding: 16px;
}

.a11y-panel__section {
  margin-bottom: 24px;
}

.a11y-panel__section:last-child {
  margin-bottom: 0;
}

.a11y-panel__section-title {
  font-size: 14px;
  color: #666;
  margin-bottom: 12px;
}

.a11y-panel__options {
  display: flex;
  gap: 8px;
}

.a11y-panel__btn {
  flex: 1;
  padding: 10px 0;
  border: 1px solid #e0e0e0;
  border-radius: 8px;
  background: #fff;
  font-size: 14px;
  color: #333;
  cursor: pointer;
  transition: all 0.2s;
}

.a11y-panel__btn:hover {
  border-color: var(--su-primary, #1F4D33);
  color: var(--su-primary, #1F4D33);
}

.a11y-panel__btn--active {
  background: var(--su-primary, #1F4D33);
  border-color: var(--su-primary, #1F4D33);
  color: #fff;
}

.a11y-panel__language-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.a11y-panel__lang-btn {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  border: 1px solid #e0e0e0;
  border-radius: 8px;
  background: #fff;
  font-size: 13px;
  color: #333;
  cursor: pointer;
  transition: all 0.2s;
}

.a11y-panel__lang-btn:hover {
  border-color: var(--su-primary, #1F4D33);
}

.a11y-panel__lang-btn--active {
  background: var(--su-primary-tint, #E7EFE8);
  border-color: var(--su-primary, #1F4D33);
  color: var(--su-primary, #1F4D33);
}

.a11y-panel__lang-flag {
  font-size: 18px;
}

.a11y-panel__lang-name {
  font-size: 12px;
}
</style>
