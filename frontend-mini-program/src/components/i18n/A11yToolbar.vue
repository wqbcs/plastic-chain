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
 *  - 悬浮按钮会遮挡内容（fixed 定位 + 56px），所以向下滚动时靠边停靠，
 *    停靠期间 pointer-events: none —— 宁可少一个入口，也不能吞掉下面卡片的点击
 *  - 键盘可访问
 *  - 支持屏幕阅读器
 *  - 符合 WCAG 2.1 AA
 */

<template>
  <div
    class="a11y-toolbar"
    :class="{ 'a11y-toolbar--docked': isDocked }"
    role="toolbar"
    :aria-label="$t('a11y.toolbar')"
  >
    <!-- 主按钮：打开/关闭面板 -->
    <button
      class="a11y-toolbar__toggle"
      :class="{ 'a11y-toolbar__toggle--open': isOpen }"
      @click="togglePanel"
      :aria-expanded="isOpen"
      :aria-hidden="isDocked"
      :tabindex="isDocked ? -1 : 0"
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
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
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
    // 打开面板必须显形：停靠状态下按钮不可点，但按钮本身的 keydown 仍可能
    // 走到这里（例如读屏用户的激活手势），不能出现「面板开了、按钮不见了」。
    isDocked.value = false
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

// ---- 滚动时的「靠边停靠」-----------------------------------------------
// 这个圆钮是 fixed 定位的，正常情况下它就是悬在内容上面。地图页里它会正好
// 盖住点位卡片的导航圆钮 —— 于是「点了没反应」：点击被这个 56px 的按钮吃掉，
// 落在下面的箭头根本没收到事件。任何悬浮控件都有这个问题，只能靠「别挡路」解。
//
// 规则（与常见阅读类 App 的滚动返回一致）：
//   向下滚 → 收起（滑出右边缘，pointer-events: none，彻底不接事件）；
//   向上滚 → 出来；
//   回到顶部附近 → 一定出来（那是用户最可能找设置的位置）；
//   面板打开时 → 永远不收起（正在操作的东西不能自己跑掉）。
const DOCK_THRESHOLD = 8 // px：小于这个位移当作抖动，不做状态切换
const TOP_ZONE = 80 // px：贴顶区，重置为展开
const isDocked = ref(false)
let lastScrollY = 0

function onScroll() {
  const y = typeof window === "undefined" ? 0 : window.scrollY || 0
  showQuickActions.value = y > 100

  if (isOpen.value) {
    isDocked.value = false
    lastScrollY = y
    return
  }
  if (y < TOP_ZONE) {
    isDocked.value = false
    lastScrollY = y
    return
  }
  const delta = y - lastScrollY
  if (delta > DOCK_THRESHOLD) {
    isDocked.value = true
  } else if (delta < -DOCK_THRESHOLD) {
    isDocked.value = false
  }
  lastScrollY = y
}

onMounted(() => {
  if (typeof window === "undefined") return
  lastScrollY = window.scrollY || 0
  // passive：滚动回调里绝不阻塞合成器
  window.addEventListener("scroll", onScroll, { passive: true })
  // 任何一次主动打开面板都把它拉回来
  onScroll()
})

onBeforeUnmount(() => {
  if (typeof window === "undefined") return
  // 早前这里是裸的 addEventListener、没有卸载：每次挂载都往全局多挂一个，
  // HMR 或同页多次挂载时回调会累积（每个都改同一批状态，看不出错但确实在漏）。
  window.removeEventListener("scroll", onScroll)
})
</script>

<style scoped>
.a11y-toolbar {
  position: fixed;
  /* 页面有固定底栏（如核验员工作台的「扫码核验」通栏按钮）时，由页面把底栏高度
     写进 --su-bottom-bar-inset，这颗球就站到那条栏上方一指宽的位置。
     必须是「底栏高 + 12」而不是「底栏高 + 原偏移」：实拍量过，抬到 80px 间距时
     球会顶进上方的内容卡、压住卡里的「查批次」按钮右下角，把冲突从按钮挪到了内容上。
     没有底栏的页面变量是 0，max() 让它保持原来的 80px。

     而 80px 这个兜底本身就是错的：首页首屏实测球顶比邀请码卡下缘高 21px
     （clear = -21），球压住卡右下角的黄色箭头，且两者同为深绿、边界糊在一起。
     改成「距视口底 = 安全区 + 12」：首页（inset=0、无安全区）落到 24px，
     球顶从 708 降到 764，与卡底 729 让出 35px。env() 保证 iPhone 的
     home indicator 区不被压，外层 max(24px, …) 保证不会贴边。 */
  bottom: max(24px, calc(var(--su-bottom-bar-inset, 0px) + 12px + env(safe-area-inset-bottom, 0px)));
  right: 20px;
  /* 必须低于 Vant 弹层（overlay/popup 实测 2001）：这个钮原来写 9999，
     结果在扫码核销的「记录到点位」面板上盖住了第一项，点不到。
     模态优先于悬浮工具，所以压到弹层下面。 */
  z-index: 1900;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
  transition: transform 0.22s ease, opacity 0.22s ease;
}

/* 靠边停靠：滑出右边缘一点点，并且彻底不接事件。
   pointer-events: none 是这条修复的核心 —— 只是视觉上藏起来，
   点击照样会被它吞掉，那和没改一样。 */
.a11y-toolbar--docked {
  transform: translateX(calc(100% + 20px));
  opacity: 0;
  pointer-events: none;
}

@media (prefers-reduced-motion: reduce) {
  /* 用户要求减少动效：只淡出，不位移 */
  .a11y-toolbar {
    transition: opacity 0.15s ease;
  }
  .a11y-toolbar--docked {
    transform: none;
  }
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
  /* 白环 + 外阴影：这颗球要浮在任何底色上（包括和它同色的深绿邀请码卡）。
     原来只有一层淡绿阴影，落在同色卡旁边时边界糊在一起，看着像卡片缺了一角。
     白环比再加阴影更有效——它给球一条与周边无关的硬边界。 */
  box-shadow: 0 0 0 2px rgba(255, 255, 255, 0.92), 0 8px 24px rgba(31, 77, 51, 0.22);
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
