/**
 * Vant 按需注册（替代 main.js 里的 app.use(Vant) + 全量 index.css）。
 *
 * 为什么：全量注册会把 Vant 的每个组件都塞进首屏 vendor-vant（197KB）+ 全量 CSS（194KB），
 * 而工程只用到下面这些。组件清单由模板扫描生成，新增组件时同步加一行即可。
 * 漏加的后果不是报错，而是那个标签退化成空壳 —— 由 scripts/check_vant_tags.mjs 兜底。
 */
import {
  ActionSheet,
  Button,
  Cell,
  CellGroup,
  Col,
  Dialog,
  DropdownItem,
  DropdownMenu,
  Empty,
  Field,
  Grid,
  GridItem,
  Icon,
  Image,
  List,
  Loading,
  NavBar,
  NoticeBar,
  Overlay,
  Popup,
  Progress,
  PullRefresh,
  Rate,
  Row,
  Skeleton,
  Swipe,
  SwipeItem,
  Switch,
  Tab,
  Tabs,
  Tag,
  Toast,
  Uploader,
} from 'vant'

// 按需样式：每个组件只带自己依赖的 CSS（base / icon / overlay 等由它自己 import）
import 'vant/es/action-sheet/style/index'
import 'vant/es/button/style/index'
import 'vant/es/cell/style/index'
import 'vant/es/cell-group/style/index'
import 'vant/es/col/style/index'
import 'vant/es/dialog/style/index'
import 'vant/es/dropdown-item/style/index'
import 'vant/es/dropdown-menu/style/index'
import 'vant/es/empty/style/index'
import 'vant/es/field/style/index'
import 'vant/es/grid/style/index'
import 'vant/es/grid-item/style/index'
import 'vant/es/icon/style/index'
import 'vant/es/image/style/index'
import 'vant/es/list/style/index'
import 'vant/es/loading/style/index'
import 'vant/es/nav-bar/style/index'
import 'vant/es/notice-bar/style/index'
import 'vant/es/overlay/style/index'
import 'vant/es/popup/style/index'
import 'vant/es/progress/style/index'
import 'vant/es/pull-refresh/style/index'
import 'vant/es/rate/style/index'
import 'vant/es/row/style/index'
import 'vant/es/skeleton/style/index'
import 'vant/es/swipe/style/index'
import 'vant/es/swipe-item/style/index'
import 'vant/es/switch/style/index'
import 'vant/es/tab/style/index'
import 'vant/es/tabs/style/index'
import 'vant/es/tag/style/index'
import 'vant/es/toast/style/index'
import 'vant/es/uploader/style/index'
// 必须最后：图标字体的本地覆盖要与 Vant 同 family，后声明的才生效。
import '@/styles/vant-icon-font.css'

export const VANT_COMPONENTS = [
  ActionSheet,
  Button,
  Cell,
  CellGroup,
  Col,
  Dialog,
  DropdownItem,
  DropdownMenu,
  Empty,
  Field,
  Grid,
  GridItem,
  Icon,
  Image,
  List,
  Loading,
  NavBar,
  NoticeBar,
  Overlay,
  Popup,
  Progress,
  PullRefresh,
  Rate,
  Row,
  Skeleton,
  Swipe,
  SwipeItem,
  Switch,
  Tab,
  Tabs,
  Tag,
  Toast,
  Uploader,
]
