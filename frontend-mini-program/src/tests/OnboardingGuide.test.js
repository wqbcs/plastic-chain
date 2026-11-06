/**
 * OnboardingGuide.test.js - 新手 3 步引导组件单测
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import OnboardingGuide from '@/components/OnboardingGuide.vue'
import { DEFAULT_ONBOARDING_STEPS } from '@/config/onboarding'
import { useI18nStore } from '@/locale/i18n'

beforeEach(() => {
  setActivePinia(createPinia())
  useI18nStore().setLocale('zh-CN')
})

describe('OnboardingGuide.vue', () => {
  it('✓ 渲染第 1 步文案与步数圆点', () => {
    const wrapper = mount(OnboardingGuide, {
      props: { steps: DEFAULT_ONBOARDING_STEPS },
    })
    expect(wrapper.text()).toContain(DEFAULT_ONBOARDING_STEPS[0].title)
    expect(wrapper.findAll('.dot')).toHaveLength(3)
  })

  it('✓ 点击「下一步」推进到第 2 步', async () => {
    const wrapper = mount(OnboardingGuide, {
      props: { steps: DEFAULT_ONBOARDING_STEPS },
    })
    expect(wrapper.text()).toContain(DEFAULT_ONBOARDING_STEPS[0].title)
    await wrapper.find('.onboarding-next').trigger('click')
    expect(wrapper.text()).toContain(DEFAULT_ONBOARDING_STEPS[1].title)
  })

  it('✓ 最后一步点击「完成」emit finish', async () => {
    const wrapper = mount(OnboardingGuide, {
      props: { steps: DEFAULT_ONBOARDING_STEPS },
    })
    const next = wrapper.find('.onboarding-next')
    await next.trigger('click') // -> step 2
    await next.trigger('click') // -> step 3
    expect(wrapper.text()).toContain(DEFAULT_ONBOARDING_STEPS[2].title)
    await next.trigger('click') // finish
    expect(wrapper.emitted('finish')).toBeTruthy()
    expect(wrapper.emitted('finish')).toHaveLength(1)
  })

  it('✓ 点击「跳过」emit skip', async () => {
    const wrapper = mount(OnboardingGuide, {
      props: { steps: DEFAULT_ONBOARDING_STEPS },
    })
    await wrapper.find('.onboarding-skip').trigger('click')
    expect(wrapper.emitted('skip')).toBeTruthy()
  })

  it('✓ 空步骤时不崩溃', () => {
    const wrapper = mount(OnboardingGuide, { props: { steps: [] } })
    expect(wrapper.findAll('.dot')).toHaveLength(0)
  })
})
