# R15 · UX-6 无障碍（Accessibility）调研与架构设计

> 兑现既有路线图 **UX-5「无障碍 / 适老化」**，按 `docs/R14-improvement-roadmap.md` §UX-6 已纠正的技术路径实施。
> 状态：设计 + 实施（本轮交付 UX-6 核心能力层；UX-7 适老化主题变量下一轮）。
> 日期：2026-08-10。

---

## 1. 为什么这一项必须做（痛点来源）

| # | 痛点 | 证据 | 后果 |
|---|---|---|---|
| P1 | C 端 20 页 / 33 组件，**零 `aria-label`、零 `aria-role`** | `grep -r "aria-" src/` 仅 `ErrorBoundary.vue` 一处 `role="alert"` | 读屏用户听到的是「按钮 按钮 按钮」，无法完成「拍照识别 → 提交投放 → 查看积分」主流程 |
| P2 | 弹层（`SatisfactionSurvey` / `GameFx` / Vant `van-popup`）**无焦点管理** | 组件源码无 focus 相关代码 | 键盘 Tab 会穿透到被遮罩的底层页面，WCAG 2.4.3 焦点顺序失败 |
| P3 | 路由切换 / 异步加载 / 错误恢复 **无状态播报** | 全站无 `aria-live` | WCAG 4.1.3 状态消息失败；读屏用户不知道页面已变 |
| P4 | **主题色对比度不达标（本轮实测发现，见 §5）** | 见下表实测数据 | WCAG 1.4.3 失败，色弱/强光下不可读 |
| P5 | OP-3 微动画**没有关闭开关** | `GameFx.vue` 无条件播放 | 前庭敏感用户不适；WCAG 2.3.3 失败 |

**赛事贴合**：WCAG 2.1 AA 是政务对接与多数「数字包容 / ESG」赛道的硬门槛；国标 **GB/T 45395-2025《信息技术 小程序应用无障碍技术要求》** 已于 2025 年发布，基本级 19 项是可直接引用的验收口径。

---

## 2. 开源调研（先找轮子，再决定造不造）

| 方案 | 地址 | 许可 | 结论 |
|---|---|---|---|
| **focus-trap** + **tabbable** | github.com/focus-trap/focus-trap | MIT | ⭐ **算法参考，不直接依赖**。3.2M 周下载，业界事实标准。其核心（`containerGroups` / `firstTabbableNode` / `checkFocusIn` 拉回焦点 / trap stack 嵌套栈 / `returnFocus`）是我们精简实现的蓝本。**不引依赖的原因见 §3 硬约束**，且它 5.5KB + 强依赖 `document`。 |
| **@vue-a11y/announcer** | github.com/vue-a11y/vue-announcer | MIT | ⭐ **API 语义参考**。`polite` / `assertive` 双区域 + `useAnnouncer()` 组合式 API 的设计被我们完整对齐（同名同签名），便于将来替换。 |
| **vue-a11y-utils** | github.com/vue-a11y/vue-a11y-utils | MIT | ⭐ **参考 `useId` / `ariaToAttrs`**。其 `ariaToAttrs` 把驼峰对象转 `aria-*` 属性的思路直接复用。 |
| **vue-a11y-directives** | github.com/vue-a11y/vue-a11y-directives | MIT | ⭐ **指令命名对齐**：`v-a11y-trap-focus` / `v-a11y-focus-return` / `v-a11y-skip-link` 全部同名，降低团队学习成本。 |
| **axe-core** | github.com/dequelabs/axe-core | **MPL-2.0** | ✅ 仅**管理后台**用作 devDependency（有真实 DOM）；**不得进 C 端运行时产物**，规避 MPL 传染。本轮不引入。 |
| Sienna / a11y-control / a11ize（overlay widget） | — | 各异 | ❌ **已在 R14 硬性否决**：实现机制是「根 DOM 挂 CSS 类 + localStorage」，**全部依赖 `document`**。微信小程序双线程架构逻辑层无 DOM，一行都用不了。 |
| 微信官方 `aria-component` | developers.weixin.qq.com | 官方 | ✅ **目标产物**。基础库 ≥2.7.1，Skyline/WebView 双支持，属性名为 `aria-role` / `aria-label` / `aria-hidden`。 |

### 调研结论：**造一个「薄适配层」，而不是造轮子**

我们不重写 focus-trap 的全部能力（Shadow DOM、正 tabindex 跨容器、`isolateSubtrees`），只实现 **WAI-ARIA APG dialog 模式**所需的最小正确子集，并在**没有 `document` 的运行时优雅降级为 no-op**。这层薄适配是任何现成库都提供不了的（它们全都硬依赖 DOM）。

---

## 3. 硬约束（写死在实现里）

1. **零运行时依赖** — `src/utils/a11y.js` 不 import 任何 npm 包。
2. **`document` 可选** — 所有 DOM 访问走 `hasDOM()` 守卫；无 DOM 时 API 仍可调用、返回安全值、不抛异常（小程序逻辑层 / SSR / 单测无 jsdom 场景）。
3. **双端一次书写** — `ariaProps()` 同时产出 W3C（`role` / `aria-label`）与微信（`aria-role` / `aria-label`）属性，同一份模板两端生效。
4. **降级不破功能** — 低基础库版本忽略未知属性即可，不得让缺失 ARIA 影响业务逻辑。
5. **绝不引入依赖 `document` 的第三方 a11y 库**（R14 §A1 结论）。

---

## 4. 模块设计

```
src/utils/a11y.js            零依赖核心（无 Vue 依赖，可被非组件代码调用）
  ├─ hasDOM()                运行时能力探测
  ├─ useId(prefix)           稳定唯一 ID（对齐 vue-a11y-utils）
  ├─ ariaToAttrs(obj)        { hidden:true } → { 'aria-hidden':'true' }
  ├─ ariaProps(spec)         双端属性生成（W3C + 微信 aria-role）
  ├─ contrastRatio(a,b)      WCAG 相对亮度对比度计算（供单测断言主题色）
  ├─ meetsContrast(a,b,lvl)  AA/AAA/大字号/非文本 阈值判定
  ├─ getTabbables(container) tabbable 选择器（参考 tabbable，精简）
  ├─ Announcer 单例          polite / assertive 双 aria-live 区域
  │    ├─ announce(msg,opt)
  │    └─ destroy()
  ├─ createFocusTrap(el,opt) 精简 focus-trap（trap stack / 环绕 / Esc / returnFocus）
  └─ 5 个指令
       v-a11y-label          自动补 aria-label + role（双端）
       v-a11y-trap-focus     值为真时激活焦点陷阱
       v-a11y-focus-return   卸载时把焦点还给触发元素
       v-a11y-skip-link      跳至主内容（键盘用户第一个 Tab）
       v-a11y-autofocus      挂载后聚焦（带 preventScroll）

src/composables/useA11y.js   Vue 组合式封装
  ├─ useAnnouncer()          { announce, polite, assertive }（对齐 @vue-a11y/announcer）
  ├─ useFocusTrap(elRef,act) ref + watch 自动 activate/deactivate
  ├─ useRouteAnnouncer(r)    路由 afterEach 播报页面标题（WCAG 4.1.3）
  └─ useId(prefix)           re-export
```

### 4.1 Announcer（对齐 @vue-a11y/announcer）

两个常驻的视觉隐藏容器（`clip-path` 方案，不用 `display:none`——那样读屏也读不到）：

```html
<div aria-live="polite"    aria-atomic="true" class="a11y-sr-only"></div>
<div aria-live="assertive" aria-atomic="true" class="a11y-sr-only"></div>
```

关键实现细节（来自 `@vue-a11y/announcer` 与 NVDA/VoiceOver 实测经验）：
- **先清空再写入**（`textContent=''` → `setTimeout(…,50)` 写入）。同一文本连续写入两次，读屏不会重复播报，必须先清空触发 mutation。
- `polite` 用于常规状态（加载完成、提交成功）；`assertive` 仅用于错误与阻断（会打断当前播报）。
- 无 DOM 时进入 **buffer 模式**：把消息推入队列并触发 `onAnnounce` 回调，小程序侧可接 `wx.showToast` 或自定义播报组件。

### 4.2 FocusTrap（精简 focus-trap）

对齐 focus-trap 的行为契约：

| 阶段 | 行为 |
|---|---|
| activate | 记录 `document.activeElement` → 聚焦 `initialFocus` / 首个 tabbable / `fallbackFocus`（容器加 `tabindex=-1`）；压入 trap stack 并暂停上一个 trap |
| active | `Tab` 到末尾 → 环绕到首个；`Shift+Tab` 到首个 → 环绕到末尾；`focusin` 逃逸 → 拉回 |
| Escape | `escapeDeactivates`（默认 true）时停用 |
| deactivate | 出栈、恢复上一个 trap、`returnFocus` 回触发元素（`preventScroll`） |

**不实现**（明确划界，避免半成品幻觉）：Shadow DOM 穿透、正 `tabindex` 的跨容器排序、`clickOutsideDeactivates` 的指针拦截、`isolateSubtrees`。这些在本项目弹层场景不需要；需要时再引 focus-trap 真身。

tabbable 选择器（精简自 `tabbable`）：

```
a[href], area[href], button, input, select, textarea, details>summary,
iframe, object, embed, audio[controls], video[controls],
[contenteditable]:not([contenteditable="false"]), [tabindex]
```
过滤：`disabled` / `[hidden]` / `[inert]` / `aria-hidden="true"`（含祖先）/ `tabindex < 0` / 计算尺寸为 0。

---

## 5. 🔴 本轮实测发现：主题色对比度不达标

用本模块的 `contrastRatio()` 对 `App.vue` 现有主题变量实测（WCAG 2.1 相对亮度公式）：

| 用途 | 当前值 | 对比度 | 阈值 | 判定 |
|---|---|---|---|---|
| 次要文字 `--van-text-secondary` `#757575` on 页面底 `#f5f5f5` | | **4.23:1** | 4.5 (1.4.3 AA) | ❌ **不达标** |
| 次要文字 `#757575` on 卡片白底 `#fff` | | 4.61:1 | 4.5 | ⚠️ 勉强 |
| 主色按钮：白字 on `--van-primary-color` `#4CAF50` | | **2.78:1** | 4.5 | ❌ **严重不达标** |
| 错误文字 `#f44336` on `#fff` | | **3.68:1** | 4.5 | ❌ **不达标** |
| 主文字 `#212121` on `#f5f5f5` | | 14.77:1 | 4.5 | ✅ |

**修复方案（保留品牌绿色调，仅压暗到达标）**：

| 变量 | 旧值 | 新值 | 新对比度 |
|---|---|---|---|
| `--van-text-secondary` | `#757575` | `#616161` | 5.68:1（页面底）/ 6.19:1（白底）✅ |
| `--van-primary-color`（**按钮/文字承载色**） | `#4CAF50` | `#2E7D32` | 白字 5.13:1 ✅ |
| 新增 `--brand-green`（**装饰/大色块**保留原品牌绿） | — | `#4CAF50` | 非文本 1.4.11 场景使用 |
| 错误文字色 | `#f44336` | `#C62828` | 5.62:1 ✅ |

> 这条是"细节优化"里含金量最高的一项：**不改一行业务逻辑，全站可读性直接过线**，且有可复算的数字作为赛事答辩证据。单测里用 `meetsContrast()` 把这些阈值**锁死**，将来有人改回浅色会直接红灯。

---

## 6. 验收口径（可量化）

| 编号 | 验收项 | 判定方式 |
|---|---|---|
| A1 | `contrastRatio` 计算与 WCAG 参考值一致（黑白 = 21:1） | 单测 |
| A2 | 主题令牌全部满足 AA 4.5:1 | 单测断言（回归护栏） |
| A3 | Announcer 先清空再写入，polite/assertive 分流 | 单测（fake timers） |
| A4 | FocusTrap Tab 环绕 / Shift+Tab 反向环绕 / Esc 停用 / returnFocus | 单测（jsdom） |
| A5 | 嵌套 trap：内层激活时外层暂停，内层停用后外层恢复 | 单测 |
| A6 | 无 `document` 环境（`hasDOM()===false`）全部 API 不抛异常 | 单测（stub globalThis） |
| A7 | `ariaProps` 同时产出 `role` 与 `aria-role` | 单测 |
| A8 | 图标按钮补 `aria-label` | 组件单测 |
| A9 | 全量前端测试保持全绿（≥220） | `vitest run` |

真机验收（下一轮 UX-7 一并执行）：VoiceOver / TalkBack 闭眼走通「拍照识别 → 提交投放 → 查看积分」。

---

## 7. 与国标 GB/T 45395-2025 基本级的映射

| 国标基本级要求 | 本轮实现 |
|---|---|
| 非文本内容有替代文本 | `v-a11y-label` + 图标按钮 `aria-label` |
| 信息不仅以颜色传达 | 状态色 + 文字双编码（组件改造） |
| 文本对比度 | §5 令牌修复 + 单测锁死 |
| 键盘可达 / 无焦点陷阱（非预期） | `createFocusTrap` 提供**预期内**陷阱与正确释放 |
| 焦点顺序合理 | `getTabbables` 按 DOM 序 + 正 tabindex 优先 |
| 状态消息可被感知 | `Announcer` aria-live |
| 页面有标题 | `useRouteAnnouncer` 播报路由标题 |
| 跳过重复内容 | `v-a11y-skip-link` |

---

## 8. 分期

- **UX-6（已交付）**：a11y.js + useA11y.js + main.js 注册 + 主题令牌修复 + ErrorBoundary/RetryButton 改造 + 单测。
- **UX-7（已交付，见 §9）**：字号档位缩放 + 减弱动效。
- **下一轮**：管理后台接 axe-core（devDependency）自动化扫描。

---

## 9. UX-7 · 字号缩放与减弱动效

### 9.1 开源调研

| 项目 | 读到什么 | 取舍 |
|------|----------|------|
| **NutUI-React `src/utils/scale-f.ts`**（京东，React 版 NutUI） | 档位不是一个标量倍率，而是 **`profile × scene` 二维比例表**；派发方式是往 `documentElement` 写 CSS 变量；执行前有 `canUseDom` 守卫 | ✅ **核心架构照搬**。档位名 `standard/large/elderly` 也沿用 |
| **《h5 适老化终极方案》**（LingYanSi/blog#153） | ① 必须留"反缩放逃生舱"，否则图表刻度/水印会被一起放大成灾难；② **Android 拿不到系统字体倍率**，别硬猜 | ✅ 两条全采纳 |
| **`uni-fontSync`**（Gitee，uni-app 插件） | iOS 的 `fontSizeSetting` 返回的是**绝对磅值**（如 24），不是倍率，必须除以基准值 16 归一化 | ✅ 采纳，见 `WX_BASE_FONT_SIZE` |

**结论**：三份实现各解决了问题的一角，但没有任何一个能直接用——
NutUI-React 是 React 且强依赖 DOM，`uni-fontSync` 绑死 uni-app runtime。
继续沿用 R14 §A1 的判决：**造薄适配层，对齐算法，不引依赖。**

### 9.2 比例表（`SCENE_RATIO`）

|  | standard | large | elderly |
|--|----------|-------|---------|
| `font` | 1.0 | **1.25** | **1.5** |
| `control`（按钮/输入框高度、触控目标） | 1.0 | **1.25** | **1.5** |
| `icon` | 1.0 | 1.2 | 1.4 |
| `layout`（间距/圆角/栅格） | 1.0 | 1.125 | 1.25 |

**为什么要递减而不是整体等比**：WCAG 1.4.4 要求文本可放大到 200% 而不丢失内容或功能。
若把 padding/margin 也乘 1.5，375px 宽的机型上横向空间会被吃光，卡片文字换行成"一列竖字"——
放大了却更难读，等于没做。因此：**字号和触控目标吃满倍率（这两项直接决定"看不看得清、点不点得中"），
装饰性的图标和布局按需递减。**

护栏（写在 `a11yPrefs.test.js`）：`standard` 全 1 · `elderly > large > standard` ·
`font ≥ icon ≥ layout` · `control == font` · `elderly.font ≥ 1.5`。

### 9.3 CSS 变量契约

| 变量 | 含义 |
|------|------|
| `--fs-scale` | 字号倍率，驱动 `html{font-size:calc(16px * var(--fs-scale))}` 及 Vant 字号令牌 |
| `--control-scale` | 控件高度倍率 |
| `--icon-scale` | 图标倍率 |
| `--layout-scale` | 间距倍率 |
| `--motion-scale` | `1` = 完整动效，`0` = 减弱 |

外加两个属性选择器锚点：`data-a11y-profile`、`data-a11y-motion`。

### 9.4 减弱动效的两条硬规矩

1. **闸门用 `animation-duration: 0.001ms`，绝不用 `none`。**
   `none` 会让 `animationend`/`transitionend` 永不触发，任何靠这两个事件推进的状态机会静默卡死
   （本项目 `GameFx` 的队列消费正是这种结构）。
2. **"去动效，留信息"。** reduced 模式下 `GameFx` 不渲染粒子，但保留数值文本、
   追加 `polite()` 播报、并把停留时长 500ms → 1500ms。
   动效的功能是争取注意力；拿掉它就必须用**时间 + 文字 + 播报**三者补偿。

生效路径两条，且应用内设置优先级更高：

```css
[data-a11y-motion='reduced'] * { animation-duration: .001ms !important; ... }
@media (prefers-reduced-motion: reduce) {
  :root:not([data-a11y-motion='full']) * { animation-duration: .001ms !important; ... }
}
```

`:not([data-a11y-motion='full'])` 是关键——用户在系统开了"减弱动效"但在本应用显式选了
"完整动效"时，应当尊重后者（应用内设置是更具体的意图表达）。

### 9.5 系统探测的降级策略

```
persisted (本地已存)  >  system detect (仅微信端可信)  >  standard
```

- 微信端：`wx.getSystemInfoSync().fontSizeSetting`（绝对磅值）`/ 16` → 倍率 → 按
  `≥1.375 ⇒ elderly`、`≥1.125 ⇒ large` 映射档位。
- H5 / Android：一律返回 `null`。宁可让用户自己在设置面板里选，也不要给一个猜错的档位——
  猜错比不猜更糟，因为用户会以为"这应用不支持"。
- `motion` 默认 `auto`，订阅 `matchMedia('(prefers-reduced-motion: reduce)')` 的
  `change` 事件实时跟随（兼容老浏览器的 `addListener`）。

### 9.6 设置面板为什么用原生 radio

`A11ySettings.vue` 用 `<fieldset>/<legend>/<input type="radio" name="...">`，
而不是 Vant 的 `<van-radio-group>` 或自绘 `<div role="radiogroup">`：

- 键盘方向键在选项间循环、Home/End 跳首尾、读屏播报"单选按钮组 · 字体大小 · 3 项中的第 2 项"——
  **这些行为浏览器原生免费提供**；自绘方案需要手写 `role`/`aria-checked`/`tabindex` roving 一整套，
  且各家读屏兼容性参差。
- 这正是 WAI-ARIA 第一准则（First Rule of ARIA Use）：**能用原生语义元素就别用 ARIA。**

### 9.7 初始化时机

`initA11yPrefs()` 在 `main.js` 中于 `app.use(createPinia())` / `app.mount('#app')`
**之前**调用。若放在 mount 之后，首屏会先按 1.0 渲染再跳到 1.5，产生明显的字号闪变（FOUC）——
对适老化用户尤其突兀。
