<template>
  <!-- UX-6 无障碍：键盘用户按下的第一个 Tab 命中「跳至主内容」，
       避免每页都要 Tab 穿过导航（国标基本级「跳过重复内容」）。 -->
  <a v-a11y-skip-link="'#main-content'" class="a11y-skip-link">{{ $t('a11y.skip_to_content') }}</a>
  <main id="main-content" tabindex="-1">
    <router-view />
  </main>
  <!-- OP-3 微动画层：全局覆盖，由 gamification store 的 fxQueue 驱动 -->
  <GameFx />
  <!-- UX-4 NPS·CSI 全局满意度调研弹层（登录态 + 30 天节流） -->
  <SatisfactionSurvey />
  <!-- UX-6 全局无障碍工具栏 -->
  <A11yToolbar />
</template>

<script setup>
import { onMounted, onErrorCaptured, watch } from 'vue'
import { useRouter } from 'vue-router'
import { translate, useI18nStore } from '@/locale/i18n'
import api from './api'
import { captureError } from '@/utils/errorBoundary'
import GameFx from '@/components/GameFx.vue'
import SatisfactionSurvey from '@/components/SatisfactionSurvey.vue'
import A11yToolbar from '@/components/i18n/A11yToolbar.vue'
import { useGamificationStore } from '@/store/gamification'
import { setGameEventHandler } from '@/utils/ws'
import { useRouteAnnouncer, useAnnouncer } from '@/composables/useA11y'

const router = useRouter()
const gamificationStore = useGamificationStore()
const { assertive } = useAnnouncer()

// UX-6：SPA 切路由时页面不重载，读屏不会自动播报新标题，必须手动补
// （WCAG 4.1.3 状态消息 / 国标「页面有标题」）。
useRouteAnnouncer(router, { suffix: translate('app.name') })

// 语言切换后立即刷新当前页标题（afterEach 不会因 setLocale 再次触发）。
const i18nStore = useI18nStore()
watch(
  () => i18nStore.locale,
  () => {
    const to = router.currentRoute.value
    const meta = (to && to.meta) || {}
    const title = meta.titleKey ? translate(meta.titleKey) : meta.title
    if (!title) return
    if (typeof wx !== 'undefined' && wx && typeof wx.setNavigationBarTitle === 'function') {
      wx.setNavigationBarTitle({ title })
    } else if (typeof document !== 'undefined') {
      document.title = title
    }
  }
)

// 把后端 game_event 转发到 gamification store 的动画队列（OP-3 解耦）。
setGameEventHandler((evt) => gamificationStore.pushFx(evt))

// 页面级错误边界（等价于小程序 Page.onError）：捕获任意页面组件抛出的异常，
// 返回 false 阻止错误继续向上冒泡，避免整页崩溃。
onErrorCaptured((err, instance, info) => {
  captureError(err, { phase: 'page.onError', info })
  // UX-6：错误对读屏用户必须可感知，走 assertive 通道打断当前播报
  assertive(translate('app.page_error'))
  return false
})

onMounted(() => {
  // P0-4 Split-Token：access token 只在内存，硬刷新后为空。
  // 这里用 HttpOnly Cookie 里的 refresh token 静默换发，恢复会话。
  // 未登录时它安静返回 false，不报错也不跳转。
  api.bootstrap()

  // 换发失败（refresh 也过期/被撤销）时的统一出口：回登录页并记住来路。
  api.setUnauthorizedHandler(() => {
    const current = router && router.currentRoute && router.currentRoute.value
      ? router.currentRoute.value.fullPath
      : ''
    if (current === '/login') return
    router.replace({
      path: '/login',
      query: current ? { redirect: current } : {},
    })
  })

  // 路由解析 / 异步组件加载失败兜底
  if (router && typeof router.onError === 'function') {
    router.onError((err) => captureError(err, { phase: 'router.onError' }))
  }
})
</script>

<style>
* {
  box-sizing: border-box;
}

/* uni-app 语义标签收口：view 等价块级容器，text 等价内联文本。
   浏览器对未知自定义元素默认按内联渲染，会让卡片/分组容器宽度塌缩。 */
view,
van-view {
  display: block;
}
text,
van-text {
  display: inline;
}

body {
  margin: 0;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', sans-serif;
  background-color: var(--su-ground);
  overflow-x: hidden;
}

/* Vant 4 主题变量覆盖
 *
 * UX-6 对比度修复（WCAG 1.4.3 AA ≥ 4.5:1，实测数据见 docs/R15-a11y-ARCHITECTURE.md §5）：
 *   旧 --van-primary-color #4CAF50 承载白字仅 2.78:1  ❌ → #2E7D32 得 5.13:1 ✅
 *   旧 --van-text-secondary #757575 在 #f5f5f5 上 4.23:1 ❌ → #616161 得 5.68:1 ✅
 *   新增 --brand-green 保留原品牌绿，仅用于大色块/图形（1.4.11 非文本 ≥3:1）
 * 这些值被 src/utils/a11y.js 的 THEME_TOKENS 与单测锁死，改浅会直接红灯。
 */
:root {
  /* 塑链设计语言语义令牌（单一真源，与 utils/a11y.js THEME_TOKENS 对齐） */
  --su-ground: #F4F1EA;        /* 暖米白页面底 */
  --su-surface: #FFFFFF;        /* 卡片底 */
  --su-primary: #1F4D33;        /* 深森林绿：主按钮/主卡/选中态 */
  --su-primary-deep: #173A26;   /* 主卡渐变暗部 */
  --su-primary-tint: #E7EFE8;  /* 浅绿底/标签底 */
  --su-accent: #E0A33C;         /* 琥珀金：积分/奖励/亮点（不作正文） */
  --su-text-1: #1E2A22;         /* 石墨黑绿：主标题/大数字 */
  --su-text-2: #5C6B61;         /* 灰绿：副标题/说明 */
  --su-text-3: #565D66;         /* 三级灰：占位/禁用。原 #9AA69D 白底只有 2.24:1，
                                   实测不达 WCAG 1.4.3（4.5:1），按 AC-8 调深 */
  --su-line: #E6E2D8;           /* 分隔线/描边 */
  --su-danger: #C62828;
  /* 需要提醒但还没到失败：清运超时、容量将满。取深琥珀（白底对比 6.1:1），
     不复用 --su-accent（那是装饰金，作正文对比不足）。 */
  --su-warn: #8A5200;
  --su-radius-card: 20px;
  --su-radius-btn: 14px;
  --su-radius-icon: 16px;
  --su-shadow: 0 8px 24px rgba(31, 77, 51, 0.10);

  --van-primary-color: var(--su-primary);
  --van-primary-light: var(--su-primary-tint);
  --van-text-primary: var(--su-text-1);
  --van-text-secondary: var(--su-text-2);
  --brand-green: #4CAF50;
  --van-danger-color: var(--su-danger);

  /* UX-7 适老化缩放变量（由 utils/a11yPrefs.js 在运行时覆盖）。
     这里给的是 standard 档的默认值，即使 JS 没跑起来页面也完全正常。
     四个场景递减放大的理由见 docs/R15-ux7-scaling-motion-ARCHITECTURE.md §3。 */
  --fs-scale: 1;      /* 正文，吃满倍率 */
  --control-scale: 1; /* 按钮/输入最小触控高度，跟随正文 */
  --icon-scale: 1;    /* 图标，略缓 */
  --layout-scale: 1;  /* 间距/圆角，最缓，防止撑破 375px 小屏 */
  --motion-scale: 1;  /* 1=完整动效，0=减弱 */

  /* Vant 4 字号变量接管：一处 calc，全站 Vant 组件跟着档位走，
     无需把成百上千个 px 逐个改成 rem（那是最容易翻车的迁移）。 */
  --van-font-size-xs: calc(10px * var(--fs-scale));
  --van-font-size-sm: calc(12px * var(--fs-scale));
  --van-font-size-md: calc(14px * var(--fs-scale));
  --van-font-size-lg: calc(16px * var(--fs-scale));
  --van-cell-font-size: calc(14px * var(--fs-scale));
  --van-button-default-font-size: calc(15px * var(--fs-scale));
  --van-button-normal-font-size: calc(14px * var(--fs-scale));
  /* 触控目标随字号长大，否则字大了按钮还是 44px 会显得挤且更难点 */
  --van-button-default-height: calc(44px * var(--control-scale));
  --van-button-small-height: calc(36px * var(--control-scale));
  --van-cell-line-height: calc(24px * var(--fs-scale));
}

/* 根字号驱动：所有用 rem 的地方自动跟随档位（WCAG 1.4.4 文本可放大） */
html {
  font-size: calc(16px * var(--fs-scale));
}
body {
  font-size: 1rem;
}

/* UX-7 反缩放逃生舱：极少数不该放大的元素（如固定尺寸角标、二维码旁注）
   加 .a11y-no-scale 即可锁回物理像素。参考 LingYanSi/blog#153 的 disableZoomFont 思路。 */
.a11y-no-scale {
  font-size: 14px !important;
}

/* UX-7 减弱动效全局闸门（WCAG 2.3.3 交互动画）。
   两条通路：① 用户在应用内手动选「减弱」→ data-a11y-motion='reduced'
            ② 用户没表态但系统开了减弱 → 媒体查询兜底
   一律用 0.001ms 而不是 animation:none：animationend/transitionend 仍会派发，
   依赖这些事件收尾的组件不会被静默挂死。 */
[data-a11y-motion='reduced'] *,
[data-a11y-motion='reduced'] *::before,
[data-a11y-motion='reduced'] *::after {
  animation-duration: 0.001ms !important;
  animation-iteration-count: 1 !important;
  transition-duration: 0.001ms !important;
  scroll-behavior: auto !important;
}

@media (prefers-reduced-motion: reduce) {
  :root:not([data-a11y-motion='full']) *,
  :root:not([data-a11y-motion='full']) *::before,
  :root:not([data-a11y-motion='full']) *::after {
    animation-duration: 0.001ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.001ms !important;
    scroll-behavior: auto !important;
  }
}

/* 适老档补偿：字放大后行距与间距要跟上，否则文字会挤成一团（WCAG 1.4.12 文本间距） */
[data-a11y-profile='large'] body,
[data-a11y-profile='elderly'] body {
  line-height: 1.7;
  letter-spacing: 0.02em;
}
/* 放大后宁可横向滚动，也不要把文字压糊或截断 */
[data-a11y-profile='elderly'] img {
  max-width: 100%;
  height: auto;
}

/* UX-6 跳转链接：平时视觉隐藏（不能用 display:none，否则读屏也读不到），
   获得键盘焦点时显形。 */
.a11y-skip-link {
  position: absolute;
  left: 8px;
  top: -60px;
  z-index: 10000;
  padding: 10px 16px;
  min-height: 44px; /* 触控目标 ≥ 44×44px */
  line-height: 24px;
  border-radius: 0 0 8px 8px;
  background: var(--su-primary);
  color: #fff;
  font-size: 14px;
  text-decoration: none;
  transition: top 0.2s ease;
}
.a11y-skip-link:focus {
  top: 0;
  outline: 3px solid #ffb300;
  outline-offset: 2px;
}

/* UX-6 可见焦点指示（WCAG 2.4.7）：只对键盘焦点生效，不干扰鼠标点击。 */
:focus-visible {
  outline: 3px solid var(--su-primary);
  outline-offset: 2px;
}

#main-content:focus {
  outline: none;
}
</style>
