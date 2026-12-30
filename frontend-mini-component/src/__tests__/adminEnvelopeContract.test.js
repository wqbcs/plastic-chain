/**
 * 管理后台「信封解包」契约回归测试（R13-T7）
 *
 * 背景（长期护栏，勿删）：
 *   src/api/index.js 的 axios 响应拦截器执行 `return unwrap(envelope)`，
 *   因此 `await http.get(url)` 拿到的**就是后端信封里的内层 data 本体**，
 *   src/api/*.js 全是 `return http.get(...)` 的薄封装，返回值同样是 data 本体。
 *   => 视图里再写一层 `res.data.x` 必然是 undefined（且不报错、静默空数据）。
 *   注意：C 端 frontend-mini-program 的 request() 返回完整信封，约定与此处相反，勿混用。
 *
 * 本文件覆盖的 8 处历史缺陷调用点：
 *   1. BigScreenView.vue         applySnapshot(res.data)                -> applySnapshot(res)
 *   2. CarbonFactorView.vue      res.data.coefficients                  -> res.coefficients
 *   3. NotificationBroadcast.vue res.data.count                         -> res.count
 *   4. NotificationBroadcast.vue stats = res.data                       -> stats = res
 *   5. ProcessingShopManage.vue  res.data.shops                         -> res.shops
 *   6. ProcessingShopManage.vue  data = res.data                        -> data = res
 *   7. ProcessingShopManage.vue  res.data.trace_code                    -> res.trace_code
 *   8. VerifyReviewView.vue      res.data.list / res.data.total         -> res.items / res.pagination.total
 *   9. ExchangeItemView.vue      supply_type 必填校验（R10-A，与后端 400 语义对齐）
 *
 * 测试策略：
 *   只 mock `@/api/index`（让 get/post 直接返回**后端真实 data 形态**，不再包一层 {data:...}），
 *   api/*.js 与视图组件都跑真实代码，因此断言的是「api 返回值 -> 视图状态 -> 渲染输出」的完整链路。
 *   由于本项目 vitest environment 为 node（无 jsdom / @vue/test-utils，刻意不新增测试依赖），
 *   这里用 Vue 官方的 createRenderer 自定义渲染器把组件挂载到内存节点树上——
 *   onMounted / 响应式更新 / 模板渲染全部真实执行，只是宿主节点是普通对象而非 DOM。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { createRenderer, defineComponent, h, nextTick } from 'vue'
import http from '@/api/index'
import { echarts } from '@/utils/echartsCore'
import { ElMessage } from 'element-plus'

import BigScreenView from '@/views/BigScreenView.vue'
import CarbonFactorView from '@/views/CarbonFactorView.vue'
import NotificationBroadcast from '@/views/NotificationBroadcast.vue'
import ProcessingShopManage from '@/views/ProcessingShopManage.vue'
import VerifyReviewView from '@/views/VerifyReviewView.vue'
import ExchangeItemView from '@/views/ExchangeItemView.vue'

// ===== mock：请求层（返回后端 data 本体，即拦截器 unwrap 之后的形态）=====
vi.mock('@/api/index', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}))

// ===== mock：Element Plus 只用到 ElMessage 与 ElMessageBox.confirm（组件走下面的桩）=====
vi.mock('element-plus', () => ({
  ElMessage: {
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    info: vi.fn(),
  },
  ElMessageBox: {
    confirm: vi.fn().mockResolvedValue(),
  },
}))

// ===== mock：ECharts 装配入口（大屏依赖，不做真实图表渲染）=====
// 指向 utils/echartsCore 而不是 'echarts'：整包从后台产物里移除后，
// 唯一还持有 echarts 的地方就是这个自己装配的核心文件。
vi.mock('@/utils/echartsCore', () => ({
  echarts: { init: vi.fn(() => ({ setOption: vi.fn(), dispose: vi.fn(), resize: vi.fn() })) },
}))

const mockHttp = vi.mocked(http)
const mockMessage = vi.mocked(ElMessage)

// ---------------------------------------------------------------------------
// 无 DOM 渲染器：把组件渲染成普通对象节点树 { tag, props, children, text }
// ---------------------------------------------------------------------------
function createHostNode(tag) {
  return { tag, props: {}, children: [], parent: null, text: '' }
}

function hostInsert(child, parent, anchor = null) {
  if (child.parent) {
    const siblings = child.parent.children
    const j = siblings.indexOf(child)
    if (j >= 0) siblings.splice(j, 1)
  }
  child.parent = parent
  const i = anchor ? parent.children.indexOf(anchor) : -1
  if (i >= 0) parent.children.splice(i, 0, child)
  else parent.children.push(child)
}

const { createApp } = createRenderer({
  createElement: (tag) => createHostNode(tag),
  createText: (text) => Object.assign(createHostNode('#text'), { text }),
  createComment: (text) => Object.assign(createHostNode('#comment'), { text }),
  setText: (node, text) => {
    node.text = text
  },
  setElementText: (node, text) => {
    node.text = text
    node.children = []
  },
  insert: hostInsert,
  remove: (child) => {
    const p = child.parent
    if (!p) return
    const i = p.children.indexOf(child)
    if (i >= 0) p.children.splice(i, 1)
    child.parent = null
  },
  patchProp: (el, key, prevValue, nextValue) => {
    el.props[key] = nextValue
  },
  parentNode: (node) => node.parent || null,
  nextSibling: (node) => {
    const p = node.parent
    if (!p) return null
    return p.children[p.children.indexOf(node) + 1] || null
  },
  querySelector: () => null,
  setScopeId: (el, id) => {
    el.props[id] = ''
  },
  cloneNode: (node) => ({ ...node, props: { ...node.props }, children: node.children.slice() }),
  insertStaticContent: (content, parent, anchor) => {
    const n = Object.assign(createHostNode('#static'), { text: String(content) })
    hostInsert(n, parent, anchor)
    return [n, n]
  },
})

// ---------------------------------------------------------------------------
// Element Plus 桩组件（注册后 resolveComponent 才能命中，避免插槽被当成普通元素强行求值）
//   leaf：只渲染自身 + 透传 attrs（可断言 props，如 el-table 的 data、el-pagination 的 total）
//   box ：渲染自身 + 默认插槽（容器类，需要让内部控件真实存在）
//   none：不渲染（列定义 / 弹窗 / 图标等，避免作用域插槽在无数据时被调用）
// ---------------------------------------------------------------------------
function kebab(name) {
  return name.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()
}
const leaf = (name) =>
  defineComponent({
    name,
    inheritAttrs: false,
    setup(_props, { attrs }) {
      return () => h(kebab(name), { ...attrs })
    },
  })
const box = (name) =>
  defineComponent({
    name,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      return () => h(kebab(name), { ...attrs }, slots.default ? slots.default() : [])
    },
  })
const none = (name) => defineComponent({ name, setup: () => () => null })

const STUBS = {
  ElTable: leaf('ElTable'),
  ElPagination: leaf('ElPagination'),
  ElInput: leaf('ElInput'),
  ElInputNumber: leaf('ElInputNumber'),
  ElSwitch: leaf('ElSwitch'),
  ElSelect: leaf('ElSelect'),
  ElCard: box('ElCard'),
  ElForm: box('ElForm'),
  ElFormItem: box('ElFormItem'),
  ElButton: box('ElButton'),
  ElTag: box('ElTag'),
  ElTableColumn: none('ElTableColumn'),
  ElOption: none('ElOption'),
  ElDialog: none('ElDialog'),
  ElDrawer: none('ElDrawer'),
  ElCascader: none('ElCascader'),
  ElAlert: none('ElAlert'),
  ElRadioGroup: none('ElRadioGroup'),
  ElRadio: none('ElRadio'),
  ElIcon: none('ElIcon'),
}

// ---------------------------------------------------------------------------
// 挂载 / 查询辅助
// ---------------------------------------------------------------------------
async function flush() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve()
    await nextTick()
  }
  await new Promise((r) => setTimeout(r, 0))
  await nextTick()
}

async function mountView(Component) {
  const errors = []
  const root = createHostNode('#root')
  const app = createApp(Component)
  app.config.errorHandler = (err) => errors.push(err)
  app.config.warnHandler = () => {} // 屏蔽「未注册组件/指令」告警，不影响断言
  // 注册 v-loading 指令桩：真实 Element Plus 未注入，组件模板里的 v-loading
  // 若找不到指令会在挂载时因 dir.mounted 为 undefined 而抛错，这里用空实现兜底。
  app.directive('loading', {
    beforeMount() {},
    mounted() {},
    updated() {},
    unmounted() {},
  })
  Object.entries(STUBS).forEach(([name, comp]) => app.component(name, comp))
  const vm = app.mount(root)
  // `<script setup>` 的顶层绑定默认**不**挂到公共实例上（runtime-core 的 hasSetupBinding
  // 会因 setupState.__isScriptSetup 直接短路），组件又没有 defineExpose。
  // 这里取内部实例的 setupState（已 proxyRefs，ref 自动解包）来断言那些
  // 「只进状态、没进模板」的字段（如 shops）与交互函数（openProduct/submitProduct）。
  const setup = (vm && vm.$ && vm.$.setupState) || {}
  await flush()
  return { root, app, vm, setup, errors }
}

function findAll(node, tag, out = []) {
  if (!node) return out
  if (node.tag === tag) out.push(node)
  ;(node.children || []).forEach((c) => findAll(c, tag, out))
  return out
}
function find(node, tag) {
  return findAll(node, tag)[0] || null
}
function textOf(node) {
  if (!node) return ''
  if (node.tag === '#comment') return ''
  if (node.children && node.children.length) return node.children.map(textOf).join('')
  return node.text || ''
}
/** 表格渲染出的行数据（视图真正拿到手的东西） */
function tableRows(root) {
  const t = find(root, 'el-table')
  return (t && t.props.data) || []
}
/** 分页组件上的 total（服务端总数是否落到了视图） */
function pagerTotal(root) {
  const p = find(root, 'el-pagination')
  return p ? p.props.total : undefined
}
/** 按按钮文案找到对应的桩按钮 */
function buttonByText(root, label) {
  return findAll(root, 'el-button').find((b) => textOf(b).trim() === label) || null
}

// ---------------------------------------------------------------------------
// 环境：WebSocket（大屏用）
// ---------------------------------------------------------------------------
class FakeWebSocket {
  constructor(url) {
    this.url = url
  }
  send() {}
  close() {}
}
let realWebSocket

beforeEach(() => {
  vi.clearAllMocks()
  realWebSocket = globalThis.WebSocket
  globalThis.WebSocket = FakeWebSocket
  mockHttp.get.mockResolvedValue({})
  mockHttp.post.mockResolvedValue({})
  mockHttp.put.mockResolvedValue({})
  mockHttp.delete.mockResolvedValue({})
})

afterEach(() => {
  globalThis.WebSocket = realWebSocket
})

// ===========================================================================
// 缺陷 1 —— BigScreenView：applySnapshot 必须吃 res 本体
// ===========================================================================
describe('BigScreenView · GET /admin/bigscreen/snapshot 返回 snapshot 本体', () => {
  const SNAPSHOT = {
    teams: [
      { team_name: '甲队', total_carbon_reduction_kg: 12.5, tier: 'S' },
      { team_name: '乙队', total_carbon_reduction_kg: 8.25, tier: 'A' },
    ],
    personal: [
      { nickname: 'u1', score: 5.5, tier: 'S' },
      { nickname: 'u2', score: 3.25, tier: 'A' },
      { nickname: 'u3', score: 1, tier: 'B' },
    ],
    participants: 128,
    total_carbon_kg: 42.35,
    frozen: true,
    freeze_label: '决赛封榜',
    freeze_countdown_sec: 90,
  }

  it('正常数据：快照直接落到个人榜 / 参与人数 / 累计减排 / 封榜信息', async () => {
    mockHttp.get.mockResolvedValue(SNAPSHOT)

    const { root } = await mountView(BigScreenView)

    expect(mockHttp.get).toHaveBeenCalledWith('/admin/bigscreen/snapshot', {
      params: { scope: 'all', metric: 'carbon', limit: 10 },
    })
    expect(tableRows(root)).toHaveLength(3)
    expect(tableRows(root)[0].nickname).toBe('u1')
    const text = textOf(root)
    expect(text).toContain('参与人数 128')
    expect(text).toContain('累计减排 42.4 kg') // Number(...).toFixed(1)
    expect(text).toContain('决赛封榜')
    expect(text).toContain('距封榜 90s')

    // 回归：团队榜柱体必须取后端 total_carbon_reduction_kg（碳减排 kg），
    // 误取不存在的 score 会让柱体值为 undefined、柱子不可见（只剩类目轴）。
    const chartInst = vi.mocked(echarts.init).mock.results[0].value
    const opt = chartInst.setOption.mock.calls.at(-1)[0]
    expect(opt.series[0].data.map((d) => d.value)).toEqual([12.5, 8.25])
  })

  it('空 / 异常快照：不抛错，降级为空榜单与 0 值', async () => {
    mockHttp.get.mockResolvedValue(null)

    const { root, errors } = await mountView(BigScreenView)

    expect(errors).toEqual([])
    expect(tableRows(root)).toHaveLength(0)
    expect(textOf(root)).toContain('参与人数 0')
  })

  it('请求失败：静默降级（WS 兜底），不向上抛错', async () => {
    mockHttp.get.mockRejectedValue(new Error('timeout'))

    const { root, errors } = await mountView(BigScreenView)

    expect(errors).toEqual([])
    expect(tableRows(root)).toHaveLength(0)
  })

  it('本地已有上一张快照时，HTTP 失败也先渲染本地快照，不白屏', async () => {
    const cached = {
      teams: [],
      personal: [{ nickname: 'u9', score: 9.9 }],
      participants: 9,
      total_carbon_kg: 9.9,
    }
    const store = { 'admin_bigscreen_latest': JSON.stringify(cached) }
    globalThis.localStorage = {
      getItem: (k) => store[k] ?? null,
      setItem: (k, v) => { store[k] = v },
      removeItem: (k) => { delete store[k] },
    }
    mockHttp.get.mockRejectedValue(new Error('timeout'))

    const { root, errors } = await mountView(BigScreenView)

    expect(errors).toEqual([])
    expect(tableRows(root)[0].nickname).toBe('u9')
    delete globalThis.localStorage
  })
})

// ===========================================================================
// 缺陷 2 —— CarbonFactorView：{ coefficients: [...] }
// ===========================================================================
describe('CarbonFactorView · GET /admin/carbon-coefficients 返回 { coefficients }', () => {
  it('正常数据：coefficients 直接落到表格', async () => {
    mockHttp.get.mockResolvedValue({
      coefficients: [
        { material_type: 'PET', recycle_reduction_factor: 2.52, source: 'TIANGONG' },
        { material_type: 'HDPE', recycle_reduction_factor: 1.8, source: 'IPCC' },
      ],
    })

    const { root } = await mountView(CarbonFactorView)

    expect(mockHttp.get).toHaveBeenCalledWith('/admin/carbon-coefficients')
    expect(tableRows(root)).toHaveLength(2)
    expect(tableRows(root)[0].material_type).toBe('PET')
  })

  it('缺字段：降级为空表格，不抛错', async () => {
    mockHttp.get.mockResolvedValue({})

    const { root, errors } = await mountView(CarbonFactorView)

    expect(errors).toEqual([])
    expect(tableRows(root)).toHaveLength(0)
  })

  it('data 为 null：不得因取 .data 而抛 TypeError（load 无 catch，异常会冒泡）', async () => {
    mockHttp.get.mockResolvedValue(null)

    const { root, errors } = await mountView(CarbonFactorView)

    expect(errors).toEqual([])
    expect(tableRows(root)).toHaveLength(0)
  })

  it('CO-8 编辑已落库行：走 PUT 按材质更新，不重复 POST', async () => {
    mockHttp.get.mockResolvedValue({
      coefficients: [
        { id: 7, material_type: 'PET', recycle_reduction_factor: 2.52, source: 'TIANGONG', is_active: true },
      ],
    })

    const { root, setup } = await mountView(CarbonFactorView)
    setup.openEdit(tableRows(root)[0])
    await setup.onSave()

    expect(mockHttp.put).toHaveBeenCalledWith(
      '/admin/carbon-coefficients/PET',
      expect.objectContaining({ material_type: 'PET', id: 7 }),
    )
    expect(mockHttp.post).not.toHaveBeenCalled()
  })

  it('CO-8 内置未落库行保存：走 POST 首次落库，不走 PUT', async () => {
    mockHttp.get.mockResolvedValue({
      coefficients: [
        { material_type: 'HDPE', recycle_reduction_factor: 1.8, source: 'BUILTIN', is_active: true },
      ],
    })

    const { root, setup } = await mountView(CarbonFactorView)
    setup.openEdit(tableRows(root)[0])
    await setup.onSave()

    expect(mockHttp.post).toHaveBeenCalledWith(
      '/admin/carbon-coefficients',
      expect.objectContaining({ material_type: 'HDPE' }),
    )
    expect(mockHttp.put).not.toHaveBeenCalled()
  })
})

// ===========================================================================
// 缺陷 3 / 4 —— NotificationBroadcast
// ===========================================================================
describe('NotificationBroadcast · 群发与统计', () => {
  it('缺陷4 正常数据：GET /admin/notifications/stats 返回 stats 本体并渲染', async () => {
    mockHttp.get.mockResolvedValue({ total: 120, read: 45 })

    const { root } = await mountView(NotificationBroadcast)

    expect(mockHttp.get).toHaveBeenCalledWith('/admin/notifications/stats')
    const nums = findAll(root, 'div')
      .filter((n) => n.props.class === 'stat-num')
      .map((n) => textOf(n))
    expect(nums).toEqual(['120', '45', '75']) // 累计 / 已读 / 未读
  })

  it('缺陷4 空统计：降级为 0 / 0 / 0，不抛错', async () => {
    mockHttp.get.mockResolvedValue(null)

    const { root, errors } = await mountView(NotificationBroadcast)

    expect(errors).toEqual([])
    const nums = findAll(root, 'div')
      .filter((n) => n.props.class === 'stat-num')
      .map((n) => textOf(n))
    expect(nums).toEqual(['0', '0', '0'])
  })

  it('缺陷3 正常数据：POST /admin/notifications/broadcast 返回 { count } 并提示真实人数', async () => {
    mockHttp.get.mockResolvedValue({ total: 1, read: 1 })
    mockHttp.post.mockResolvedValue({ count: 7 })

    const { root } = await mountView(NotificationBroadcast)

    // 填标题（第一个 el-input 即「标题」），再点「发送」
    const titleInput = findAll(root, 'el-input')[0]
    titleInput.props['onUpdate:modelValue']('冲刺营开赛通知')
    await flush()
    await buttonByText(root, '发送').props.onClick()
    await flush()

    expect(mockHttp.post).toHaveBeenCalledWith('/admin/notifications/broadcast', {
      audience: [],
      event_type: 'contest_start',
      title: '冲刺营开赛通知',
      body: '',
    })
    expect(mockMessage.success).toHaveBeenCalledWith('已发送给 7 位用户')
  })

  it('缺陷3 异常返回：无 count 时降级为 0，不抛错', async () => {
    mockHttp.get.mockResolvedValue({ total: 1, read: 1 })
    mockHttp.post.mockResolvedValue({})

    const { root, errors } = await mountView(NotificationBroadcast)
    findAll(root, 'el-input')[0].props['onUpdate:modelValue']('标题')
    await flush()
    await buttonByText(root, '发送').props.onClick()
    await flush()

    expect(errors).toEqual([])
    expect(mockMessage.success).toHaveBeenCalledWith('已发送给 0 位用户')
  })
})

// ===========================================================================
// 缺陷 5 / 6 / 7 —— ProcessingShopManage
// ===========================================================================
describe('ProcessingShopManage · 加工坊 / 批次 / 成品录入', () => {
  const SHOPS = { shops: [{ id: 1, name: '甲加工坊' }, { id: 2, name: '乙加工坊' }] }
  const BATCHES = {
    items: [
      { id: 11, batch_no: 'B-001', material_type: 'PET', status: 'PENDING' },
      { id: 12, batch_no: 'B-002', material_type: 'HDPE', status: 'PRODUCING' },
      { id: 13, batch_no: 'B-003', material_type: 'PET', status: 'DONE' },
    ],
    pagination: { page: 1, page_size: 20, total: 57, total_pages: 3 },
  }

  function mockShopApis(shops, batches) {
    mockHttp.get.mockImplementation((url) => {
      if (url === '/admin/processing-shops') return Promise.resolve(shops)
      if (url === '/admin/processing-batches') return Promise.resolve(batches)
      return Promise.resolve({})
    })
  }

  it('缺陷6 正常数据：GET /admin/processing-batches 的 items / pagination.total 落到表格与分页', async () => {
    mockShopApis(SHOPS, BATCHES)

    const { root } = await mountView(ProcessingShopManage)

    expect(mockHttp.get).toHaveBeenCalledWith('/admin/processing-batches', {
      params: { page: 1, page_size: 20 },
    })
    expect(tableRows(root)).toHaveLength(3)
    expect(tableRows(root)[0].batch_no).toBe('B-001')
    expect(pagerTotal(root)).toBe(57)
  })

  it('缺陷5 正常数据：GET /admin/processing-shops 的 shops 落到下拉数据源', async () => {
    mockShopApis(SHOPS, BATCHES)

    const { setup } = await mountView(ProcessingShopManage)

    expect(mockHttp.get).toHaveBeenCalledWith('/admin/processing-shops')
    expect(setup.shops).toHaveLength(2)
    expect(setup.shops[0].name).toBe('甲加工坊')
  })

  it('缺陷5/6 空数据：shops / items / total 全部安全降级，不抛错', async () => {
    mockShopApis({}, {})

    const { root, setup, errors } = await mountView(ProcessingShopManage)

    expect(errors).toEqual([])
    expect(setup.shops).toEqual([])
    expect(tableRows(root)).toHaveLength(0)
    expect(pagerTotal(root)).toBe(0)
  })

  it('缺陷7 正常数据：POST /admin/processing-batches/:id/product 返回 { trace_code } 并回显溯源码', async () => {
    mockShopApis(SHOPS, BATCHES)
    mockHttp.post.mockResolvedValue({ trace_code: 'TRACE-2026-0001', status: 'DONE' })

    const { setup } = await mountView(ProcessingShopManage)
    setup.openProduct({ id: 12, status: 'PRODUCING', product_name: '再生颗粒', material_type: 'PET' })
    await setup.submitProduct()
    await flush()

    expect(mockHttp.post).toHaveBeenCalledWith(
      '/admin/processing-batches/12/product',
      expect.objectContaining({ product_name: '再生颗粒', material_type: 'PET' })
    )
    expect(mockMessage.success).toHaveBeenCalledWith('录入成功，溯源码：TRACE-2026-0001')
  })

  it('缺陷7 异常返回：无 trace_code 时提示降级为「录入成功」，不抛错', async () => {
    mockShopApis(SHOPS, BATCHES)
    mockHttp.post.mockResolvedValue({})

    const { setup, errors } = await mountView(ProcessingShopManage)
    setup.openProduct({ id: 12, status: 'PRODUCING' })
    await setup.submitProduct()
    await flush()

    expect(errors).toEqual([])
    expect(mockMessage.success).toHaveBeenCalledWith('录入成功')
  })
})

// ===========================================================================
// 缺陷 8 —— VerifyReviewView：层级 + 字段名双重错误
// ===========================================================================
describe('VerifyReviewView · GET /admin/recycling-orders 返回 { items, pagination }', () => {
  it('正常数据：items 落到表格、pagination.total 落到分页', async () => {
    mockHttp.get.mockResolvedValue({
      items: [
        { id: 1, user_id: 10, status: 'PENDING_VERIFY', verify_code: 'A1' },
        { id: 2, user_id: 11, status: 'PENDING_VERIFY', verify_code: 'A2' },
        { id: 3, user_id: 12, status: 'PENDING_VERIFY', verify_code: 'A3' },
      ],
      pagination: { page: 1, page_size: 20, total: 42, total_pages: 3 },
    })

    const { root } = await mountView(VerifyReviewView)

    expect(mockHttp.get).toHaveBeenCalledWith('/admin/recycling-orders', {
      params: { status: 'PENDING_VERIFY', page: 1, page_size: 20 },
    })
    expect(tableRows(root)).toHaveLength(3)
    expect(tableRows(root)[0].verify_code).toBe('A1')
    expect(pagerTotal(root)).toBe(42)
  })

  it('字段名护栏：只认 items / pagination.total，绝不回退到后端不存在的 list / 顶层 total', async () => {
    mockHttp.get.mockResolvedValue({
      items: [{ id: 9, verify_code: 'Z9' }],
      pagination: { total: 5 },
      // 下面两个字段后端根本不返回，这里放进来是为了钉死「不许再读它们」
      list: [{ id: 111 }, { id: 222 }],
      total: 999,
    })

    const { root } = await mountView(VerifyReviewView)

    expect(tableRows(root)).toHaveLength(1)
    expect(tableRows(root)[0].id).toBe(9)
    expect(pagerTotal(root)).toBe(5)
  })

  it('空 / 异常数据：降级为空表格与 total=0，不抛错', async () => {
    mockHttp.get.mockResolvedValue({ items: [], pagination: {} })
    const first = await mountView(VerifyReviewView)
    expect(first.errors).toEqual([])
    expect(tableRows(first.root)).toHaveLength(0)
    expect(pagerTotal(first.root)).toBe(0)

    mockHttp.get.mockResolvedValue(null)
    const second = await mountView(VerifyReviewView)
    expect(second.errors).toEqual([])
    expect(tableRows(second.root)).toHaveLength(0)
    expect(pagerTotal(second.root)).toBe(0)
  })

  it('SP-8：风险单 risk_level/risk_score 落到行数据，供风险徽章渲染', async () => {
    mockHttp.get.mockResolvedValue({
      items: [
        { id: 1, user_id: 10, status: 'PENDING_VERIFY', risk_level: 'RISK', risk_score: 60, risk_flags: '["WEIGHT_OUTLIER"]' },
        { id: 2, user_id: 11, status: 'VERIFIED', risk_level: 'OK', risk_score: 0 },
      ],
      pagination: { total: 2 },
    })
    const { root } = await mountView(VerifyReviewView)
    const rows = tableRows(root)
    expect(rows).toHaveLength(2)
    expect(rows[0].risk_level).toBe('RISK')
    expect(rows[0].risk_score).toBe(60)
    expect(rows[1].risk_level).toBe('OK')
  })
})

// ===========================================================================
// R10-A —— ExchangeItemView：supply_type 必填（前端先拒，语义同后端 400）
// ===========================================================================
describe('ExchangeItemView · supply_type 必填校验', () => {
  it('未选 supply_type：不发起 POST，直接提示必填', async () => {
    const { setup, errors } = await mountView(ExchangeItemView)

    setup.openCreate()
    setup.form.name = '测试商品'
    setup.form.supply_type = ''
    await setup.submit()
    await flush()

    expect(mockHttp.post).not.toHaveBeenCalled()
    expect(mockMessage.warning).toHaveBeenCalledWith('请选择供给类型（PARTNER_PICKUP 或 VIRTUAL）')
    expect(errors).toEqual([])
  })

  it('已选 VIRTUAL：payload 显式携带 supply_type，不靠后端默认值', async () => {
    const { setup } = await mountView(ExchangeItemView)

    setup.openCreate()
    setup.form.name = '测试商品'
    setup.form.supply_type = 'VIRTUAL'
    await setup.submit()
    await flush()

    expect(mockHttp.post).toHaveBeenCalledTimes(1)
    expect(mockHttp.post).toHaveBeenCalledWith(
      '/admin/exchange-items',
      expect.objectContaining({ name: '测试商品', supply_type: 'VIRTUAL' }),
    )
  })
})

// ===========================================================================
// 回归护栏：unwrap 语义 —— http.get 的解析值上不存在 .data
// ===========================================================================
describe('回归护栏 · 请求层 unwrap 语义', () => {
  it('响应拦截器把信封解成 data 本体，解析值上没有 .data 这一层', async () => {
    const actual = await vi.importActual('@/api/index')
    const handlers = actual.default.instance.interceptors.response.handlers
    expect(handlers.length).toBeGreaterThan(0)

    const parsed = handlers[0].fulfilled({
      data: {
        code: 0,
        message: 'ok',
        data: { items: [{ id: 1 }], pagination: { total: 3 } },
      },
    })

    expect(parsed).toEqual({ items: [{ id: 1 }], pagination: { total: 3 } })
    expect(parsed).not.toHaveProperty('data')
    expect(Object.prototype.hasOwnProperty.call(parsed, 'data')).toBe(false)
    // 反例钉死：业务侧写 res.data.items 只会拿到 undefined
    expect(parsed.data).toBeUndefined()
  })

  it('api/*.js 薄封装原样透传 data 本体，同样不带 .data', async () => {
    const carbon = await import('@/api/carbon')
    const notification = await import('@/api/notification')
    const processingShop = await import('@/api/processingShop')
    const admin = await import('@/api/admin')

    const cases = [
      [() => carbon.listCarbonCoefficients(), 'get', { coefficients: [{ material_type: 'PET' }] }],
      [() => carbon.updateCarbonCoefficient('PET', { material_type: 'PET', is_active: true }), 'put', { coefficient: { material_type: 'PET' } }],
      [() => notification.getNotificationAdminStats(), 'get', { total: 3, read: 1 }],
      [() => processingShop.listProcessingShops(), 'get', { shops: [{ id: 1 }] }],
      [() => admin.listRecyclingOrders(), 'get', { items: [{ id: 1 }], pagination: { total: 1 } }],
      [() => admin.listRiskOrders('RISK'), 'get', { items: [{ id: 1 }], pagination: { total: 1 } }],
      [() => admin.getRiskOverview(), 'get', { by_level: { RISK: 1, WATCH: 2, OK: 10 } }],
      [() => admin.listAppeals('OPEN'), 'get', { items: [{ id: 1 }], pagination: { total: 1 } }],
      [() => admin.getAppealOverview(), 'get', { by_status: { OPEN: 2, RESOLVED: 1 } }],
      [() => admin.resolveAppeal(1, 'RESOLVED', '维持原判定'), 'post', { id: 1, status: 'RESOLVED' }],
      [() => notification.broadcastNotification({}), 'post', { count: 4 }],
      [() => processingShop.recordProduct(1, {}), 'post', { trace_code: 'T-1', status: 'DONE' }],
    ]

    for (const [call, method, shaped] of cases) {
      mockHttp[method].mockResolvedValueOnce(shaped)
      const res = await call()
      expect(res).toBe(shaped)
      expect(res).not.toHaveProperty('data')
    }
  })
})
