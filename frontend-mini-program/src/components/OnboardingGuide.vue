<template>
  <!-- 新手引导浮层：覆盖全屏，点击遮罩或「跳过」可中断（不阻断主流程） -->
  <van-overlay :show="true" class="onboarding-overlay" @click="onSkip">
    <div class="onboarding-card" @click.stop>
      <div class="onboarding-skip" role="button" @click="onSkip">{{ t('common.skip') }}</div>

      <div class="onboarding-icon">
        <van-icon :name="current.icon" size="52" />
      </div>

      <h2 class="onboarding-title">{{ current.title }}</h2>
      <p class="onboarding-desc">{{ current.desc }}</p>

      <div class="onboarding-dots">
        <span
          v-for="(s, i) in steps"
          :key="i"
          class="dot"
          :class="{ active: i === index, done: i < index }"
        />
      </div>

      <van-button type="primary" block round class="onboarding-next" @click="next">
        {{ isLast ? t('common.finish') : t('common.next') }}
      </van-button>
    </div>
  </van-overlay>
</template>

<script setup>
/**
 * OnboardingGuide - 新手 3 步引导浮层（UX-1）
 * 纯展示 + 本地状态推进；完成 emit('finish')，跳过 emit('skip')，由父组件
 * 负责写入本地标记（store.setOnboarded）与后端标记（api.markOnboarded）。
 */
import { ref, computed } from 'vue'
import { useI18nStore } from '@/locale/i18n'

const { t } = useI18nStore()

const props = defineProps({
  steps: {
    type: Array,
    default: () => [],
  },
})

const emit = defineEmits(['finish', 'skip'])

const index = ref(0)
const current = computed(() => props.steps[index.value] || { title: '', desc: '', icon: 'question-o' })
const isLast = computed(() => index.value >= props.steps.length - 1)

function next() {
  if (isLast.value) {
    emit('finish')
  } else {
    index.value += 1
  }
}

function onSkip() {
  emit('skip')
}
</script>

<style scoped>
.onboarding-overlay {
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.55);
}
.onboarding-card {
  width: 80%;
  max-width: 340px;
  background: #fff;
  border-radius: 18px;
  padding: 28px 22px 22px;
  text-align: center;
  position: relative;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.2);
}
.onboarding-skip {
  position: absolute;
  top: 8px;
  right: 8px;
  /* 触控目标：原样式下只有 26×17，手指点不中；颜色 #9e9e9e 也只有 2.68:1（AC-8）。
     用 padding 撑到 44×44，视觉仍在右上角。 */
  min-width: 44px;
  min-height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  color: #565D66;
  cursor: pointer;
}
.onboarding-icon {
  color: #2e7d32;
  margin-bottom: 12px;
}
.onboarding-title {
  font-size: 19px;
  font-weight: 700;
  color: #212121;
  margin: 0 0 8px;
}
.onboarding-desc {
  font-size: 14px;
  line-height: 1.6;
  color: #616161;
  margin: 0 0 18px;
  min-height: 44px;
}
.onboarding-dots {
  display: flex;
  justify-content: center;
  gap: 8px;
  margin-bottom: 18px;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #e0e0e0;
  transition: all 0.2s;
}
.dot.active {
  background: #4caf50;
  width: 20px;
  border-radius: 4px;
}
.dot.done {
  background: #a5d6a7;
}
.onboarding-next {
  /* 白字压 #4caf50 只有 2.78:1；换成主色深绿（白字约 9:1） */
  background: var(--su-primary, #1f4d33);
  border-color: var(--su-primary, #1f4d33);
}
</style>
