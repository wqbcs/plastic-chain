<template>
  <section class="a11y-settings" aria-labelledby="a11y-settings-title">
    <h2 id="a11y-settings-title" class="a11y-settings__title">无障碍与适老化</h2>

    <!-- 字号档位。
         刻意用原生 <input type="radio">：单选组的方向键漫游、
         读屏「第 N 项，共 M 项」计数、表单语义全部免费获得，
         比自造 role="radiogroup" 的 div 稳得多。 -->
    <fieldset class="a11y-settings__group">
      <legend class="a11y-settings__legend">字体大小</legend>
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
          {{ opt.label }}
        </span>
        <span class="a11y-settings__hint">{{ opt.hint }}</span>
      </label>
    </fieldset>

    <!-- 动效强度（WCAG 2.3.3 交互动画） -->
    <fieldset class="a11y-settings__group">
      <legend class="a11y-settings__legend">动画效果</legend>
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
        <span class="a11y-settings__label">{{ opt.label }}</span>
        <span class="a11y-settings__hint">{{ opt.hint }}</span>
      </label>
      <p v-if="motion === 'auto'" class="a11y-settings__resolved">
        当前跟随系统：{{ resolvedMotion === 'reduced' ? '已减弱' : '完整动效' }}
      </p>
    </fieldset>

    <!-- 实时预览：让用户在按下之前就看见效果，避免「选完再退出去看」 -->
    <div class="a11y-settings__preview" aria-live="off">
      <span class="a11y-settings__preview-tag">预览</span>
      <p class="a11y-settings__preview-text">本次投放可获得 120 积分，减碳 0.86 kg。</p>
    </div>
  </section>
</template>

<script setup>
import { useA11yPrefs, useAnnouncer } from '@/composables/useA11y'

const { profile, motion, resolvedMotion, setProfile, setMotion } = useA11yPrefs()
const { polite } = useAnnouncer()

const profileOptions = [
  { value: 'standard', label: '标准', hint: '默认字号', previewPx: 16 },
  { value: 'large', label: '大字号', hint: '放大 25%', previewPx: 20 },
  { value: 'elderly', label: '特大（适老）', hint: '放大 50%', previewPx: 24 },
]

const motionOptions = [
  { value: 'auto', label: '跟随系统', hint: '读取系统「减弱动态效果」设置' },
  { value: 'full', label: '完整动效', hint: '保留积分烟花等庆祝动画' },
  { value: 'reduced', label: '减弱动效', hint: '关闭动画，改为文字提示' },
]

function onProfile(value) {
  setProfile(value)
  const opt = profileOptions.find((o) => o.value === value)
  // 改字号是「看得见但读屏用户看不见」的变化，必须补播报（WCAG 4.1.3）
  polite(`字体大小已切换为${opt ? opt.label : value}`)
}

function onMotion(value) {
  setMotion(value)
  const opt = motionOptions.find((o) => o.value === value)
  polite(`动画效果已切换为${opt ? opt.label : value}`)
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
