import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
// 只引真实用到的图标。此前是 `import * as ElementPlusIconsVue` + 循环全量注册，
// 整个图标包（3.2MB 源码）都会进 bundle，而侧边栏菜单的 18 个图标是用字符串
// `<component :is="item.icon" />` 解析的，必须保持「全局注册」这条路 ——
// 所以这里显式列出、逐个注册，既不整包引入，也不改模板。
// 只在某个 SFC 里局部 import 使用（:icon="Plus" 这类）的图标**不要**放进来——门禁会判它白占体积。
// 模板里 el-icon 包裹的组件名、以及菜单数据里以字符串写的图标名，都走全局解析，必须在 ICONS 里。
// 新增图标时：在下面加 import + 加进 ICONS；名字不存在 / 忘了注册 / 注册了没用，
// 三种情况都会被 scripts/check_ep_icons.mjs 拦住。
import {
  ArrowDown,
  Bell,
  ChatDotRound,
  Coin,
  DataLine,
  DocumentChecked,
  Goods,
  Histogram,
  List,
  Location,
  Odometer,
  OfficeBuilding,
  School,
  Setting,
  Shop,
  Sort,
  Stamp,
  Trophy,
  User,
  VideoPause,
} from '@element-plus/icons-vue'
import App from './App.vue'
import router from './router'
import './styles.css'

const ICONS = {
  ArrowDown,
  Bell,
  ChatDotRound,
  Coin,
  DataLine,
  DocumentChecked,
  Goods,
  Histogram,
  List,
  Location,
  Odometer,
  OfficeBuilding,
  School,
  Setting,
  Shop,
  Sort,
  Stamp,
  Trophy,
  User,
  VideoPause,
}

const app = createApp(App)

for (const [name, component] of Object.entries(ICONS)) {
  app.component(name, component)
}

app.use(createPinia())
app.use(router)
app.use(ElementPlus)
app.mount('#app')
