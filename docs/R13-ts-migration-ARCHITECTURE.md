# 塑链 R13 P0 先决波次第②项 · 双前端 TypeScript 全量迁移

## 架构方案与任务分解（Architecture + Task Decomposition）

> 文档角色：标准 SOP「架构设计 + 任务分解」步。本次**仅产出设计文档，不写业务代码**。
> 作者：架构师 高见远（software-architect-2） · 语言：中文 · 最后更新：R13 先决波次

---

## 0. 范围、目标与硬约束复述

### 0.1 目标

将塑链两个纯 JavaScript 前端**全量、增量、可验证地**迁移到 TypeScript：

| 前端 | 目录 | 技术栈 | 规模 | 现有单测 |
|------|------|--------|------|----------|
| **C 端小程序** | `frontend-mini-program/` | Vue3 + Vant 4 + Pinia + vue-router4 + vitest | ~150 文件 | **184** 用例（jsdom，`--coverage` 门禁 70/55/65/70） |
| **管理后台** | `frontend-mini-component/` | Vue3 + Element Plus + Pinia + vitest | ~84 文件 | **31** 用例（node 环境，**无覆盖率门禁**） |

最终态：`strict: true`（含 `noUnusedLocals`/`noImplicitAny` 等），CI 以 `vue-tsc --noEmit` 作类型门禁。

### 0.2 硬约束（不可违背，来自主理人任务书）

| # | 约束 | 设计对策 |
|---|------|----------|
| 1 | **pnpm only**（npm 已损坏） | 所有命令走 `C:/nvm4w/nodejs/pnpm`；CI 已用 `pnpm/action-setup`，不引入 npm |
| 2 | **零新增运行时依赖** | 仅 `devDependencies`（`typescript`、`vue-tsc`、覆盖率 provider、`unplugin-*` 构建期插件等），不进生产 bundle |
| 3 | **迁移期保运行（allowJs 桥接）** | `allowJs: true` + 增量迁移；任意中间态 `pnpm test`/`pnpm build` 仍绿 |
| 4 | **不破坏现有测试与 CI** | 现有 184 / 31 vitest 用例必须继续通过；后端 `-race` 门禁不受影响 |
| 5 | **strict 目标可分阶段** | 最终 `strict: true`，但可分阶段开启（先 `noImplicitAny` 后逐步 strict） |

### 0.3 现状发现（已实地核查，影响设计）

- **C 端已引入 `typescript@^7.0.2`**，但现有 `frontend-mini-program/tsconfig.json` 是**无效占位配置**：`include` 仅 `src/**/*.ts`、`*.d.ts`、`*.tsx`（当前 src 无任何 `.ts`，故实际**什么都不检查**）；且 `jsx: "react-jsx"`（对 Vue 错误）、`noImplicitAny: false`、`allowJs` 未开、`noEmit` 未开。**本方案将整体重写该 tsconfig。**
- **后台无任何 `typescript`/`tsconfig`/`*.vue` shim**，且 `devDependencies` 仅有 `@vitejs/plugin-vue`、`vite`、`vitest`——**连覆盖率 provider 都没有**，无法度量/强制 ≥80%。
- C 端已有 `src/shims-vue.d.ts` 与 `src/vite-env.d.d.ts`（后者命名非标准，应为 `vite-env.d.ts`）。
- 两前端 `vite.config.js` 均已配置 `@` → `src` 别名；CI `frontend-quality` job 已用 matrix 跑双前端 `install→test→build`。

---

## 1. 迁移总策略（分阶段路线图）

### 1.1 分阶段设计原则

- **自底向上、依赖倒置**：先叶子（utils / 类型声明），后 composables / components，最后 pages / stores / API 层收口。上层依赖下层已稳定类型。
- **每个阶段结束都可独立验证**：`pnpm test` 绿 + `vue-tsc` 对该阶段已迁移文件零报错 + `pnpm build` 绿。
- **strict 分阶段开启**：见 §1.3。

### 1.2 阶段明细表

| 阶段 | 名称 | 迁移范围 | 该阶段结束时的「可交付 / 可验证态」 |
|------|------|----------|--------------------------------------|
| **阶段 0** | 工具链 / shims 底座 | 两前端 `tsconfig.json`、`env.d.ts`/`shims-vue.d.ts`、`vue-tsc` 接入、补齐 devDeps、CI 增加 typecheck 步骤（报告态） | `vue-tsc --noEmit` 可运行且不报错（此时仅 `.d.ts`、已迁移 `.ts` 被查；JS 因 `checkJs:false` 被桥接）；`pnpm test`/`pnpm build` 绿 |
| **阶段 1** | 叶子 utils + 全局类型声明 | `utils/*.js` → `.ts`；顶点 **试点模块**；全局契约类型（`Envelope`/`ApiError`/领域类型） | 试点模块 `vue-tsc` 零报错 + 其 vitest 仍绿；全局类型被导出供后续阶段复用 |
| **阶段 2** | composables | `composables/*.js` → `.ts`（C 端 `useResource.js`；后台 `useECharts.js`） | composables 类型化 + 引用方（pages）仍能编译 |
| **阶段 3** | 通用 components | `components/*.vue` 加 `lang="ts"`（C 端 14 个；后台 `PageContainer.vue`） | 组件 `defineProps`/`defineEmits` 泛型化，被 pages 正常引用 |
| **阶段 4** | pages / views | `pages/*.vue`（C 端 23）/ `views/*.vue`（后台 20+）加 `lang="ts"` | 页面级 `script setup` 全类型化；`pnpm test`/`build` 绿 |
| **阶段 5** | Pinia stores | `store/*.js` → `.ts`（C 端 `index/gamification/notification/verifier`；后台 `auth/dashboard`） | store state/actions/返回值类型化；`storeToRefs` 推断收敛 |
| **阶段 6** | API 层 + 全局类型收口 | 两前端 `api/*.js` → `.ts`；响应类型**收窄**（见 §附录 A）；置 `strict: true` | 全量 `strict` 通过；API 返回类型与页面消费严格对齐；CI typecheck 转**硬阻断** |

### 1.3 分阶段 strict 策略（核心，避免一上来全量 strict 阻断）

`tsconfig` 全程 `allowJs: true`、`checkJs: false`、`noEmit: true`。按阶段渐进翻转开关：

| 阶段 | `strict` | `noImplicitAny` | `noUnusedLocals`/`noUnusedParameters` | 说明 |
|------|----------|-----------------|----------------------------------------|------|
| 0 | `false` | `false` | `false` | 仅跑通 `vue-tsc`，不强制任何严格项 |
| 1–2 | `false` | `true` | `false` | 先消 `any` 隐患（叶子层最受益） |
| 3–4 | `true` | `true` | `false` | 开启 `strict` 全家桶，但允许未用变量以兼容迁移期 |
| 5–6 | `true` | `true` | `true` | 最终态：全开，零容忍 |

> 翻开关的**唯一契机**：当某阶段全部目标文件 `vue-tsc` 零报错且单测绿，再翻转下一档——保证「每档切换都不会让 CI 长时间全红」。

### 1.4 阶段流程图（mermaid）

```mermaid
flowchart LR
  P0[阶段0<br/>工具链/shims] --> P1[阶段1<br/>叶子 utils + 全局类型<br/>· 试点 dispatch.js / envelope.js]
  P1 --> P2[阶段2<br/>composables]
  P1 --> P3[阶段3<br/>通用 components]
  P2 --> P4[阶段4<br/>pages / views]
  P3 --> P4
  P1 --> P5[阶段5<br/>Pinia stores]
  P4 --> P6[阶段6<br/>API 层 + 全局类型收口]
  P5 --> P6
  P6 --> H[最终态<br/>strict:true + CI 硬阻断]
```

---

## 2. 工具链与依赖

### 2.1 需新增的 devDependencies（零运行时，均为 devDependency）

| 包 | 建议版本范围 | 加给 | 用途 | 是否新增 |
|----|--------------|------|------|----------|
| `typescript` | `^5.6.3`（**推荐**，见 R8 风险）或维持 `^7.0.2` | C 端（已存，建议降）、后台（新增） | 类型系统内核 | C 端已有 / 后台新增 |
| `vue-tsc` | `^2.1.10` | 两前端 | SFC + TS 类型检查（`--noEmit`） | 两前端均新增 |
| `@vue/tsconfig` | `^0.7.0` | 两前端（可选） | 官方推荐 base 配置复用 | 新增（可选） |
| `@vitest/coverage-v8` | `^2.1.9` | **仅后台** | 补齐覆盖率 provider（现状缺失） | 后台新增 |
| `unplugin-vue-components` | `^0.27.0` | 两前端（推荐·最顶配） | 自动生成 `components.d.ts`，让 `van-*`/`el-*` 组件获得类型 | 新增（可选） |
| `unplugin-auto-import` | `^0.18.0` | 两前端（推荐·最顶配） | 自动生成 `auto-imports.d.ts`（`ref`/`computed` 等免手写 import 且带类型） | 新增（可选） |
| `vant` / `element-plus` | 维持现状 | — | 自带类型，无需额外处理 | 已为运行时依赖 |
| `@vitejs/plugin-vue` | 维持现状 | — | SFC 编译（已具备） | 已具备 |

> **版本兼容警示（R8）**：C 端当前 `typescript@^7.0.2` 为非标准版本，`vue-tsc@2.x` 的 peer 通常指向 TS 5.x。**试点阶段第一件事就是验证 `vue-tsc` 在 TS 7.0.2 下能否正常检查 SFC**；若报错，将 `typescript` 锁定到 `^5.6.3`（纯 devDependency 调整，零运行时影响，可逆）。详见 §7。

### 2.2 各前端 `tsconfig.json` 关键字段规格

**统一基准确认**：`moduleResolution: "bundler"`、`target: "ESNext"`、`module: "ESNext"`、`isolatedModules: true`、`skipLibCheck: true`、`noEmit: true`、`allowJs: true`、`checkJs: false`、`types: ["vite/client"]`、`baseUrl: "."`、`paths: { "@/*": ["src/*"] }`、`jsx: "preserve"` + `jsxImportSource: "vue"`（覆盖 C 端错误的 `react-jsx`）。

**C 端 `frontend-mini-program/tsconfig.json`（重写草案）**

```json
{
  "compilerOptions": {
    "target": "ESNext",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "lib": ["ESNext", "DOM", "DOM.Iterable"],
    "types": ["vite/client"],
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] },
    "jsx": "preserve",
    "jsxImportSource": "vue",
    "useDefineForClassFields": true,
    "isolatedModules": true,
    "esModuleInterop": true,
    "forceConsistentCasingInFileNames": true,
    "skipLibCheck": true,
    "allowJs": true,
    "checkJs": false,
    "noEmit": true,
    "strict": false,
    "noImplicitAny": false,
    "noUnusedLocals": false,
    "noUnusedParameters": false,
    "resolveJsonModule": true
  },
  "include": [
    "src/**/*.ts",
    "src/**/*.d.ts",
    "src/**/*.vue",
    "src/**/*.js"
  ],
  "exclude": ["node_modules", "dist"]
}
```

**后台 `frontend-mini-component/tsconfig.json`（新增草案，与 C 端同构，仅去掉小程序专属 `wx` 全局依赖）**

```json
{
  "compilerOptions": {
    "target": "ESNext",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "lib": ["ESNext", "DOM", "DOM.Iterable"],
    "types": ["vite/client"],
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] },
    "jsx": "preserve",
    "jsxImportSource": "vue",
    "useDefineForClassFields": true,
    "isolatedModules": true,
    "esModuleInterop": true,
    "forceConsistentCasingInFileNames": true,
    "skipLibCheck": true,
    "allowJs": true,
    "checkJs": false,
    "noEmit": true,
    "strict": false,
    "noImplicitAny": false,
    "noUnusedLocals": false,
    "noUnusedParameters": false,
    "resolveJsonModule": true
  },
  "include": ["src/**/*.ts", "src/**/*.d.ts", "src/**/*.vue", "src/**/*.js"],
  "exclude": ["node_modules", "dist"]
}
```

> **`include` 同时覆盖 `.js` 与 `.vue`/` .ts` 是 allowJs 桥接的关键**：未迁移的 `.js` 因 `checkJs:false` 被 `vue-tsc` 忽略（不报错、不阻断），仅已迁移的 `.ts`/`.vue` 被严格检查 → 任意中间态 CI 仍绿。

### 2.3 `env.d.ts` / `shims-vue.d.ts` 内容草案

**C 端**：重命名 `vite-env.d.d.ts` → `src/env.d.ts`（或保留名但修正内容），并保留 `shims-vue.d.ts`：

```ts
// src/env.d.ts —— 标准 vite 客户端类型 + 模块声明
/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

declare module '*.svg' { const content: string; export default content }
declare module '*.png' { const content: string; export default content }
declare module '*.jpg' { const content: string; export default content }

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_APP_TITLE?: string
  readonly VITE_WS_BASE_URL?: string
}
interface ImportMeta { readonly env: ImportMetaEnv }

// 小程序全局对象（仅类型声明，运行期由微信基础库提供）
declare const wx: any
```

**后台**：新增 `src/env.d.ts`：

```ts
// src/env.d.ts
/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_APP_TITLE?: string
}
interface ImportMeta { readonly env: ImportMetaEnv }
```

> 若采用 §2.1 的 `unplugin-vue-components`/`unplugin-auto-import`（最顶配），`components.d.ts` 与 `auto-imports.d.ts` 会**自动生成并自包含 `*.vue`/组件类型声明**，可不再手写上述 `*.vue` shim；二者不冲突，可并存。

### 2.4 `vue-tsc` 接入方式

两前端 `package.json` 各增 `typecheck` script（**不增运行时依赖**）：

```jsonc
// frontend-mini-program/package.json (scripts 增项)
"typecheck": "vue-tsc --noEmit -p tsconfig.json"

// frontend-mini-component/package.json (scripts 增项 + 补齐 coverage 脚本)
"typecheck": "vue-tsc --noEmit -p tsconfig.json",
"test:coverage": "vitest run --coverage"
```

CI 调用：`pnpm exec vue-tsc --noEmit -p tsconfig.json`（见 §3）。

### 2.5 allowJs 桥接机制（约束 3 的工程落地）

```
允许 .js 与 .ts/.vue 长期共存
  └─ tsconfig: allowJs:true + checkJs:false
       ├─ 未迁移 .js：vite 照常转译运行（pnpm build/test 不受影响）
       └─ vue-tsc 不检查 .js（checkJs:false）→ 不报错、不阻断
迁移单元 = 单个文件 .js → .ts（或 .vue 加 lang="ts"）
  └─ 迁移即配真实类型；迁移完成才纳入 strict 检查范围
逃逸舱：个别难迁移文件可临时加 // @ts-nocheck（仅过渡期，阶段6清零）
```

---

## 3. CI typecheck 步骤

### 3.1 在现有 `frontend-quality` job 增加 typecheck（YAML 草案）

在现有 `Build` 步骤**之前**插入；采用 `continue-on-error: true`（报告态，详见 §3.2）。

```yaml
      # —— 新增：TypeScript 类型门禁（vue-tsc）——
      - name: Type check (vue-tsc)
        if: matrix.app == 'frontend-mini-program' || matrix.app == 'frontend-mini-component'
        working-directory: ${{ matrix.app }}
        run: pnpm exec vue-tsc --noEmit -p tsconfig.json
        continue-on-error: true   # 阶段 A：仅报告，不阻断其他 PR
```

> 不新建独立 job 也能满足需求；若主理人希望类型门禁有独立状态徽标，可改为独立 `typecheck` job（同样 matrix 双前端），逻辑等价。二者择一即可，本文默认「并入 frontend-quality」以最小改动。

### 3.2 分阶段阻断策略（避免一上来全量 strict 拖垮其他 PR）

| 时期 | CI 配置 | 行为 | 退出门槛 |
|------|----------|------|----------|
| **阶段 0–4（迁移中）** | `continue-on-error: true` | typecheck 失败仅打印报告，job 仍成功 | 不阻断 PR（允许存量 `any`/类型缺失） |
| **阶段 5（stores 收口）** | `continue-on-error: true` + 阈值统计 | 报告「已迁移文件 0 报错率」，人工看板跟踪 | 不阻断，但要求新增 `.ts` 必须 0 报错 |
| **阶段 6（全量 strict）** | `continue-on-error: false` | 类型门禁硬阻断 | 任一类型错误即红；`required` 聚合门禁失败 |

> 切换时机硬指标：**当阶段 6 全部目标文件 `vue-tsc` 本地零报错、且单测绿 ≥ 连续 3 次 PR**，由主理人拍板翻 `continue-on-error: false`。

### 3.3 与现有门禁的兼容性

- 后端 `go-quality`（`-race`、gosec）**完全不动**（本次只动前端）。
- C 端 `--coverage` 门禁（70/55/65/70）保持不变至阶段 6；阶段 6 后提升（见 §5）。
- 后台补 `@vitest/coverage-v8` 后，新增 `test:coverage` 步骤（门禁阈值在 §5 设定）。

---

## 4. 首试点模块选择 + 有序任务列表 T1..Tn

### 4.1 试点选择依据

选 **最小、复用最高、风险最低的叶子纯函数模块**：无 Vue/DOM 依赖、被单测全覆盖、且处于关键契约链路上。

| 前端 | 试点模块 | 体量 | 单测 | 选因 |
|------|----------|------|------|------|
| **C 端** | `src/utils/dispatch.js` | 4 个纯函数，29 行 | `dispatch.test.js` 全覆盖 | 纯函数、零依赖、`orderResponse.dispatch.candidates` 契约源头 |
| **后台** | `src/utils/envelope.js` | 3 个导出（`ApiError`/`unwrap`/`isPaginated`），28 行 | `envelope.test.js` 全覆盖 | **后台「res 即 data」契约的核心**（`unwrap` 被 api 拦截器调用） |

### 4.2 C 端试点：`dispatch.js` 完整文件清单 + 类型定义草案 + 验证方式

**文件清单（迁移单元）**

```
frontend-mini-program/src/utils/dispatch.js   →  dispatch.ts   （重命名 + 加类型）
frontend-mini-program/src/utils/dispatch.ts      （新增，含完整类型；.js 删除）
frontend-mini-program/src/types/dispatch.ts      （可选：抽取领域类型，供阶段6 API 复用）
frontend-mini-program/tsconfig.json             （阶段0已就位：allowJs+checkJs:false）
frontend-mini-program/vitest.config.js          （不改；.ts 由 vite/esbuild 透明转译）
```

**类型定义草案（`src/utils/dispatch.ts`）**

```ts
// 与 backend DispatchService.Recommend 候选结构一致
export interface RecoveryCandidate {
  point_id: string | number
  name: string
  distance_m: number
  remaining_kg: number
  lat: number
  lng: number
}

/** 取 Top-N 候选（默认 3）。空/非数组安全降级为 []。 */
export function pickTopCandidates(list: RecoveryCandidate[] = [], n: number = 3): RecoveryCandidate[] {
  if (!Array.isArray(list)) return []
  const k = Number.isFinite(n) && n > 0 ? n : 3
  return list.slice(0, k)
}

/** 距离格式化：<1000m 显示米，否则 km（保留 1 位）。 */
export function formatDistanceMeters(m: number = 0): string {
  const v = Number(m) || 0
  if (v < 1000) return `${Math.round(v)} m`
  return `${(v / 1000).toFixed(1)} km`
}

/** 剩余容量格式化（kg，保留 1 位）。 */
export function formatRemainingKg(kg: number = 0): string {
  const v = Number(kg) || 0
  return `${v.toFixed(1)} kg`
}

/** 是否还有可用候选。 */
export function hasAvailableCandidates(list: unknown[] = []): boolean {
  return Array.isArray(list) && list.length > 0
}
```

> 保留 `list = []` 默认参数与 `Array.isArray` 守卫，**运行时行为与原 JS 完全一致** → `dispatch.test.js` 无需改动即绿。

**验证方式（试点Done条件）**

```bash
# 1) 单测仍绿（最重要：证明迁移未改行为）
cd frontend-mini-program && C:/nvm4w/nodejs/pnpm test dispatch

# 2) 该模块 vue-tsc 零报错
C:/nvm4w/nodejs/pnpm exec vue-tsc --noEmit -p tsconfig.json
# 期望：exit 0，无 dispatch.ts 相关错误

# 3) 构建仍绿（allowJs 桥接下 .js 与 .ts 共存可构建）
C:/nvm4w/nodejs/pnpm build
```

### 4.3 后台试点：`envelope.js`（简述，与 C 端同构）

```ts
// src/utils/envelope.ts
export interface Envelope<T = unknown> {
  code: number
  message?: string
  data: T
}

export class ApiError extends Error {
  code: number
  data: unknown
  constructor(code: number, message?: string, data?: unknown) {
    super(message || '请求失败')
    this.name = 'ApiError'
    this.code = code
    this.data = data
  }
}

/** 解包信封：成功返回 data；失败抛 ApiError。 */
export function unwrap<T = unknown>(envelope: unknown): T {
  if (!envelope || typeof envelope !== 'object') throw new ApiError(-1, '响应格式异常')
  const env = envelope as Envelope<T>
  if (env.code === 0) return env.data
  throw new ApiError(env.code, env.message, env.data)
}

/** 是否为分页响应。 */
export function isPaginated(data: unknown): data is { items: unknown[]; pagination: unknown } {
  return !!(data && Array.isArray((data as any).items) && (data as any).pagination)
}
```

验证：`cd frontend-mini-component && pnpm test envelope` 绿 + `pnpm exec vue-tsc --noEmit -p tsconfig.json` 对 `envelope.ts` 零报错。

### 4.4 全量迁移宏观任务分解（按阶段，标注依赖顺序）

| 任务 | 对应阶段 | 范围 / 交付物 | 依赖 | 优先级 |
|------|----------|----------------|------|--------|
| **T1 工具链底座** | 阶段 0 | 两前端 tsconfig 重写/新增；env.d.ts/shims；补 devDeps（`vue-tsc` 等）；CI 增加 typecheck（报告态）；pnpm 命令速查 | — | P0 |
| **T2 叶子 utils + 全局契约类型** | 阶段 1 | 试点 `dispatch.ts`/`envelope.ts`；其余 `utils/*.js`→`.ts`；全局 `Envelope`/`ApiError`/领域类型（见附录 A）；`noImplicitAny:true` | T1 | P0 |
| **T3 composables 迁移** | 阶段 2 | `useResource.js`→`.ts`；`useECharts.js`→`.ts` | T2 | P1 |
| **T4 通用 components 迁移** | 阶段 3 | C 端 14 个 `components/*.vue` + 后台 `PageContainer.vue` 加 `lang="ts"`；`defineProps`/`defineEmits` 泛型化 | T2 | P1 |
| **T5 pages/views 迁移** | 阶段 4 | C 端 `pages/*.vue`(23) + 后台 `views/*.vue`(20+) 加 `lang="ts"`；`strict:true` 开启（不含 unused） | T3, T4 | P1 |
| **T6 Pinia stores 迁移** | 阶段 5 | 两前端 `store/*.js`→`.ts`；state/actions/返回类型化；`storeToRefs` 收敛 | T2 | P1 |
| **T7 API 层 + 全局类型收口** | 阶段 6 | 两前端 `api/*.js`→`.ts`；响应类型**收窄**（C 端 `request()`→`Envelope<T>`，业务返 `T`；后台 `request<T>()`→`T` 即 data）；`noUnusedLocals/Params:true`；清零 `@ts-nocheck` | T2, T5, T6 | P0 |
| **T8 覆盖率加固 + strict 全开 + CI 硬阻断切换** | 收尾 | 后台补 coverage provider + 阈值；C 端阈值提至 ≥80；存量 `@ts-nocheck` 清零；CI `continue-on-error:false` | T2–T7 | P0 |

> 试点（`dispatch.ts`/`envelope.ts`）作为 **T2 的首个 PR** 落地，验证工具链后在 T2 内横向铺开其余 utils。

### 4.5 任务依赖图（mermaid）

```mermaid
graph LR
  T1[T1 工具链底座] --> T2[T2 叶子 utils + 契约类型]
  T2 --> T3[T3 composables]
  T2 --> T4[T4 通用 components]
  T2 --> T6[T6 Pinia stores]
  T2 --> T7[T7 API层收口]
  T3 --> T5[T5 pages/views]
  T4 --> T5
  T5 --> T7
  T6 --> T7
  T7 --> T8[T8 覆盖率加固 + 硬阻断]
  T5 --> T8
  T6 --> T8
```

---

## 5. 覆盖率 ≥80% 路径

### 5.1 现状

| 前端 | 语句覆盖率 |  configured 阈值 | 缺口 |
|------|-----------|------------------|------|
| C 端 | **~86.9%**（实测，高于 80） | 70/55/65/70 | 实测已达标；但**配置阈值仅 70**，未强制 80 |
| 后台 | **未知（无 coverage provider）** | 无 | 必须补 `@vitest/coverage-v8` + 配置才能度量 |

### 5.2 后台补齐覆盖率（任务 T8 子项）

- 加 `devDependency`：`@vitest/coverage-v8@^2.1.9`（零运行时）。
- `vitest.config.js` 增 `coverage` 块，**对齐 C 端策略** `all: false`（仅统计被执行文件，使阈值对「已测代码」真实），provider `v8`，reporter `text-summary,json`。
- 阶段 6 前阈值设为与 C 端当前一致（70/55/65/70），避免误阻断；阶段 8 提至 **statements/lines ≥80、branches ≥65、functions ≥75**。

### 5.3 需补测试以稳住 ≥80% 的模块（列为后续任务，本次不实现）

类型化会暴露此前被 `any` 掩藏的未覆盖分支，下列模块在收口期需补测：

| 前端 | 需补测模块 | 原因 |
|------|------------|------|
| 后台 | `api/admin.js`、`api/auth.js`、`api/carbon.js`、`api/contest.js`、`api/dispatch.js`、`api/notification.js`、`api/organization.js`、`api/processingShop.js`、`api/team.js` | 当前仅 `admin/dashboard/envelope` 3 个测试文件；API 层一旦 strict 化，未覆盖分支会被计入 |
| 后台 | `views/*`（20+）、`store/auth.js`、`store/dashboard.js` | 几乎零单测；若 `coverage.all:true` 会被拖垮 → 先 `all:false`，逐步补 |
| C 端 | `api/certificate.js`、`api/gamification.js`、`api/league.js`、`api/map.js`、`api/notification.js`、`api/team.js`、`api/verifier.js` | 现有 184 用例集中在页面/工具，API 子模块覆盖薄 |
| C 端 | `pages/Verifier*`(4)、`pages/League`、`pages/Team*` | 业务复杂、分支多，strict 后回归风险高 |

> 策略：**迁移与补测解耦**——迁移阶段只保证「已存在单测的模块类型化后测试仍绿」；补测作为 T8 及后续独立任务，避免迁移 PR 膨胀。

### 5.4 阈值提升时机

C 端在阶段 8 将 `vitest` 阈值从 70 提至 **80**（实测 86.9% 有余量）；后台在 provider 补齐、关键模块补测后同步设 80。提升前需确认 `vue-tsc` 已硬阻断，使「类型门禁 + 覆盖率门禁」双保险。

---

## 6. 风险与缓解

| # | 风险 | 影响 | 缓解措施 |
|---|------|------|----------|
| R1 | **Vant / Element Plus 组件类型陷阱** | `van-*`/`el-*` 在 `script setup` 下 props/emits 推断失败或 `any` | ① 采用 `unplugin-vue-components` + 对应 Resolver 自动生成 `components.d.ts`（最顶配）；② 至少保留 `*.vue` shim；③ `defineProps`/`defineEmits` 用泛型 `<Props, Emits>` 写法 |
| R2 | **`script setup` 迁移成本** | 23+20 个 `.vue` 需逐文件加 `lang="ts"` 并标注 props/emits | 阶段 4 批量处理；先 `strict` 不含 `noUnusedLocals`；模板区类型错误由 `vue-tsc` 精准定位 |
| R3 | **Pinia 增强** | `defineStore` setup 式 state/actions 类型推断不全，`storeToRefs` 失配 | 用 `defineStore('id', () => { ...; return { ... } })` 返回 `ref`/`computed` 即获推断；必要时显式标注 `Store` 接口；`storeToRefs` 自动收敛 |
| R4 | **API 响应类型收窄（关键契约）** | 误把后台 `res` 当 envelope（`res.data.x` 历史 bug）或 C 端业务返值多包一层 | 见附录 A：**后台 `request<T>(): Promise<T>`（res 即 data）**；**C 端 `request(): Promise<Envelope<T>>`，业务函数返 `T`**；类型层面杜绝 `res.data` 误用 |
| R5 | **第三方库无类型** | 个别依赖缺 `.d.ts` 致 `vue-tsc` 报 `Could not find a declaration file` | 在 `src/env.d.ts` 或 `src/shims-*.d.ts` 用 `declare module 'xxx' { const x: any; export default x }` 兜底；优先找 `@types/xxx`（仍属 devDep） |
| R6 | **中文路径对 tsc 的影响** | 仓库根含中文（`塑链`），Windows 本地可能路径解析异常 | CI runner 为 ubuntu（克隆后无中文路径）已免疫；本地开发确保 Node 22 + 文件系统 UTF-8；`tsconfig` 用相对 `include` 避免绝对中文路径；若本地异常，可在英文路径下 `pnpm` 工作区镜像 |
| R7 | **`checkJs` 误开导致存量 JS 全量报错** | 未迁移 `.js` 被严格检查，CI 瞬间全红，违背约束 3 | 全程 `checkJs: false`；迁移以「文件」为单元，绝不全局开 `checkJs`；仅对**已转 `.ts`** 的文件生效 |
| R8 | **`typescript@^7.0.2` 与 `vue-tsc` 版本兼容** | C 端已锁 TS 7.0.2，`vue-tsc@2.x` peer 通常指 TS 5.x，SFC 检查可能失败 | 试点 T1 首验；不兼容则 `typescript` 降至 `^5.6.3`（纯 devDep 调整，零运行时影响，可逆） |
| R9 | **`vue-tsc` 性能 / 大仓检查慢** | ~234 文件全量 `vue-tsc` 拖慢 CI | `noEmit` + `skipLibCheck:true`；CI 可加 `--incremental`/缓存 `tsconfig.tsbuildinfo`；阶段 0–4 因 `checkJs:false` 实际仅查少量 `.ts`，开销低 |
| R10 | **`// @ts-nocheck` 逃逸舱滥用** | 过渡期遗留技术债 | 建立「`@ts-nocheck` 计数器」：阶段 6 必须清零，CI 报告态可统计数量 |

---

## 7. 待明确事项（需主理人 / 用户拍板）

1. **是否接受分阶段 strict？** 本方案默认接受（§1.3）。若主理人要求「一步到位全 strict」，需接受更长不可构建窗口（违背约束 3 精神），请确认。
2. **typecheck 何时转硬阻断？** 默认阶段 6 末、连续 3 次 PR 零报错后翻转 `continue-on-error: false`（§3.2）。请确认切换门槛（按 PR 次数 / 按文件覆盖率 / 指定日期）。
3. **优先 C 端还是后台？** 两前端可并行（不同工程师），但建议**后台先行补齐工具链/coverage**（现状最薄弱），C 端因已有 `typescript` 可更快进入试点。请确认资源编排。
4. **TypeScript 版本定标**：维持 `^7.0.2`（非标准）还是降至 `^5.6.3`（与 `vue-tsc@2.x` 黄金组合）？取决于 R8 试点验证结果，建议默认降至 5.6.3。
5. **覆盖率目标阈值**：最终定为 statements/lines ≥80、branches ≥65、functions ≥75（对齐主流最顶配）？还是 C 端维持当前实测 86.9% 之上、后台先 70 后 80？
6. **是否采用 `unplugin-vue-components`/`unplugin-auto-import`（最顶配组件类型）**？会增加 vite 配置与生成 `*.d.ts`，但能根除 R1。请确认取舍（最小方案仅用手写 `*.vue` shim 亦可）。
7. **`wx` 全局对象类型**：C 端 `wx.*` 当前以 `declare const wx: any` 兜底；是否要引入 `@types/wechat-miniprogram`（devDep）获得精确小程序 API 类型？

---

## 附录 A：关键契约类型草案（classDiagram mermaid）

> 这是「必须谨慎类型化的关键契约」的单一事实来源，供 T2/T7 直接落地。

```mermaid
classDiagram
  class Envelope~T~ {
    +number code
    +string message
    +T data
  }
  class ApiError {
    +number code
    +unknown data
    +constructor(code, message?, data?)
  }
  class CEndRequest {
    +Promise~Envelope~T~~ request(options): 返回信封
    +Promise~T~ submitRecyclingOrder(data): 返回内层 data
    +Promise~T~ getUserMe(): 返回内层 data
  }
  class AdminRequest {
    +Promise~T~ request(method, url, opts): 拦截器已 unwrap，返回 data
    +Promise~T~ get(url, opts): 返回 data（非信封）
  }
  class RecoveryCandidate {
    +string|number point_id
    +string name
    +number distance_m
    +number remaining_kg
    +number lat
    +number lng
  }
  class SubmitRecyclingOrderResult {
    +DispatchPlan dispatch
  }
  class DispatchPlan {
    +RecoveryCandidate[] candidates
  }
  class MainStore {
    +Ref~object~ userInfo
    +Ref~number~ totalRecycled
    +Ref~boolean~ onboarded
    +setOnboarded(v): void
  }

  Envelope <|-- CEndRequest : request 返信封
  SubmitRecyclingOrderResult "1" *-- "1" DispatchPlan : dispatch
  DispatchPlan "1" *-- "0..*" RecoveryCandidate : candidates
  CEndRequest ..> SubmitRecyclingOrderResult : submitRecyclingOrder 返内层(data)
  AdminRequest ..> Envelope : 内部 unwrap 后仅暴露 data
  ApiError ..> AdminRequest : unwrap 失败抛出
  MainStore ..> RecoveryCandidate : 预选回收点
```

**契约要点速记（防止回归）**

- **后台**：`request<T>(): Promise<T>`，`res` 已是 `data` → **`res.data.x` 是错误写法**（类型上 `T` 无 `.data` 信封字段）。`unwrap` 在拦截器内完成。
- **C 端**：`request(): Promise<Envelope<T>>`（信封）；各业务函数返回 `T`（已 `res.data`）→ `orderResponse.dispatch.candidates` 正确（**不是** `orderResponse.data.dispatch`）。
- **Pinia**：setup 式 `defineStore` 返回 `ref`/`computed` 即获推断；消费侧用 `storeToRefs` 取响应式。

---

## 附录 B：命令速查（pnpm only）

```bash
# 安装（CI 已用 pnpm/action-setup，本地同）
C:/nvm4w/nodejs/pnpm install --prefer-offline

# 类型检查（门禁命令）
cd frontend-mini-program && C:/nvm4w/nodejs/pnpm exec vue-tsc --noEmit -p tsconfig.json
cd frontend-mini-component && C:/nvm4w/nodejs/pnpm exec vue-tsc --noEmit -p tsconfig.json

# 单测（保绿）
C:/nvm4w/nodejs/pnpm test                # C 端 / 后台
C:/nvm4w/nodejs/pnpm test dispatch        # C 端试点
C:/nvm4w/nodejs/pnpm test envelope        # 后台试点
C:/nvm4w/nodejs/pnpm exec vitest run --coverage   # 带覆盖率

# 构建（保绿）
C:/nvm4w/nodejs/pnpm build
```

---

> 设计原则落地自检：✅ 最顶配质量（strict + 组件类型 + 契约收窄）｜✅ 增量可验证（allowJs 桥接 + 每阶段 Done 条件）｜✅ 不图省事（分阶段 strict、试点先行、风险逐条缓解）｜✅ 不破坏现有门禁（零运行时依赖、test/build 全程保绿、后端不动）。
