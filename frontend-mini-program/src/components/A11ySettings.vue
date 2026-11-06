<template>
  <section class="a11y-settings" aria-labelledby="a11y-settings-title">
    <h2 id="a11y-settings-title" class="a11y-settings__title">{{ t('a11ySettings.title') }}</h2>

    <!-- 字号档位。
         刻意用原生 <input type="radio">：单选组的方向键漫游、
         读屏「第 N 项，共 M 项」计数、表单语义全部免费获得，
         比自造 role="radiogroup" 的 div 稳得多。 -->
    <fieldset class="a11y-settings__group">
      <legend class="a11y-settings__legend">{{ t('a11ySettings.font_size') }}</legend>
      <label
        v-for="opt in profileOptions"
        :key="opt.value"
        class="a11y-settings__option"
        :class="{ 'is-active': profile === opt.value }"
      >
        <input
          type="radio"
          name="a11y-profile"
          class="a11y-settings__radio"
          :value="opt.value"
          :checked="profile === opt.value"
          @change="onProfile(opt.value)"
        />
        <span class="a11y-settings__label" :style="{ fontSize: opt.previewPx + 'px' }">
          {{ t(opt.labelKey) }}
        </span>
        <span class="a11y-settings__hint">{{ t(opt.hintKey) }}</span>
      </label>
    </fieldset>

    <!-- 动效强度（WCAG 2.3.3 交互动画） -->
    <fieldset class="a11y-settings__group">
      <legend class="a11y-settings__legend">{{ t('a11ySettings.motion_section') }}</legend>
      <label
        v-for="opt in motionOptions"
        :key="opt.value"
        class="a11y-settings__option"
        :class="{ 'is-active': motion === opt.value }"
      >
        <input
          type="radio"
          name="a11y-motion"
          class="a11y-settings__radio"
          :value="opt.value"
          :checked="motion === opt.value"
          @change="onMotion(opt.value)"
        />
        <span class="a11y-settings__label">{{ t(opt.labelKey) }}</span>
        <span class="a11y-settings__hint">{{ t(opt.hintKey) }}</span>
      </label>
      <p v-if="motion === 'auto'" class="a11y-settings__resolved">
        {{ t('a11ySettings.follow_system', {
          mode: t(resolvedMotion === 'reduced' ? 'a11ySettings.resolved_reduced' : 'a11ySettings.resolved_full'),
        }) }}
      </p>
    </fieldset>

    <!-- 实时预览：让用户在按下之前就看见效果，避免「选完再退出去看」 -->
    <div class="a11y-settings__preview" aria-live="off">
      <span class="a11y-settings__preview-tag">{{ t('a11ySettings.preview_tag') }}</span>
      <p class="a11y-settings__preview-text">{{ t('a11ySettings.preview_text') }}</p>
    </div>
  </section>
</template>

<script setup>
import { useA11yPrefs, useAnnouncer } from '@/composables/useA11y'
import { useI18nStore } from '@/locale/i18n'

const { profile, motion, resolvedMotion, setProfile, setMotion } = useA11yPrefs()
const { polite } = useAnnouncer()
const { t } = useI18nStore()

const profileOptions = [
  { value: 'standard', labelKey: 'a11ySettings.font_standard', hintKey: 'a11ySettings.font_standard_hint', previewPx: 16 },
  { value: 'large', labelKey: 'a11ySettings.font_large', hintKey: 'a11ySettings.font_large_hint', previewPx: 20 },
  { value: 'elderly', labelKey: 'a11ySettings.font_elderly', hintKey: 'a11ySettings.font_elderly_hint', previewPx: 24 },
]

const motionOptions = [
  { value: 'auto', labelKey: 'a11ySettings.motion_auto', hintKey: 'a11ySettings.motion_auto_hint' },
  { value: 'full', labelKey: 'a11ySettings.motion_full', hintKey: 'a11ySettings.motion_full_hint' },
  { value: 'reduced', labelKey: 'a11ySettings.motion_reduced', hintKey: 'a11ySettings.motion_reduced_hint' },
]

function onProfile(value) {
  setProfile(value)
  const opt = profileOptions.find((o) => o.value === value)
  // 改字号是「看得见但读屏用户看不见」的变化，必须补播报（WCAG 4.1.3）
  polite(t('a11ySettings.profile_announce', { label: opt ? t(opt.labelKey) : value }))
}

function onMotion(value) {
  setMotion(value)
  const opt = motionOptions.find((o) => o.value === value)
  polite(t('a11ySettings.motion_announce', { label: opt ? t(opt.labelKey) : value }))
}
</script>

<style scoped>
.a11y-settings {
  padding: 16px;
  background: #fff;
  border-radius: 12px;
}
.a11y-settings__title {
  margin: 0 0 12px;
  font-size: calc(18px * var(--fs-scale, 1));
  color: var(--van-text-primary, #212121);
}
.a11y-settings__group {
  margin: 0 0 16px;
  padding: 0;
  border: none;
}
.a11y-settings__legend {
  padding: 0;
  margin-bottom: 8px;
  font-size: calc(14px * var(--fs-scale, 1));
  color: var(--van-text-secondary, #616161);
}
.a11y-settings__option {
  display: flex;
  align-items: center;
  gap: 10px;
  /* 触控目标 ≥44px，并随 control 场景一起放大 */
  min-height: calc(44px * var(--control-scale, 1));
  padding: 8px 4px;
  border-bottom: 1px solid #eee;
  cursor: pointer;
}
.a11y-settings__option.is-active {
  background: var(--van-primary-light, #e8f5e9);
  border-radius: 8px;
}
.a11y-settings__radio {
  /* 原生控件放大，别让适老用户去戳 13px 的小圆点 */
  width: calc(20px * var(--control-scale, 1));
  height: calc(20px * var(--control-scale, 1));
  accent-color: var(--van-primary-color, #2e7d32);
  flex: none;
}
.a11y-settings__label {
  color: var(--van-text-primary, #212121);
  font-weight: 600;
}
.a11y-settings__hint {
  margin-left: auto;
  font-size: calc(12px * var(--fs-scale, 1));
  color: var(--van-text-secondary, #616161);
}
.a11y-settings__resolved {
  margin: 8px 0 0;
  font-size: calc(12px * var(--fs-scale, 1));
  color: var(--van-text-secondary, #616161);
}
.a11y-settings__preview {
  padding: 12px;
  border: 1px dashed #cfd8dc;
  border-radius: 8px;
}
.a11y-settings__preview-tag {
  display: inline-block;
  margin-bottom: 6px;
  padding: 2px 8px;
  border-radius: 4px;
  background: var(--van-primary-light, #e8f5e9);
  color: var(--van-primary-color, #2e7d32);
  font-size: calc(12px * var(--fs-scale, 1));
}
.a11y-settings__preview-text {
  margin: 0;
  font-size: calc(16px * var(--fs-scale, 1));
  line-height: 1.6;
  color: var(--van-text-primary, #212121);
}
.a11y-settings__option:focus-within {
  outline: 3px solid var(--van-primary-color, #2e7d32);
  outline-offset: 2px;
  border-radius: 8px;
}
</style>
