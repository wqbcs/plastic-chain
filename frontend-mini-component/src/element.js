// 后台的 Element Plus 按需装配：只装模板里真的写了的组件。
//
// 为什么是手写登记，而不是 unplugin-vue-components 自动解析：
// 本机 pnpm 建软链直接失败（Failed to create symlink … os error 2），自动解析插件装不上；
// 更重要的是，官方自动解析是「构建期魔法」——模板里写错一个组件名，构建绿、测试绿、
// 页面静默少一块。显式登记 + scripts/check_ep_tags.mjs 对账，能把这件事变成红灯。
//
// 两条纪律：
// 1. 模板里出现新的 el-*，必须在这里登记组件、并补对应的 theme-chalk 样式。
//    漏登记组件 = 那块 UI 静默消失；漏登记样式 = 组件在、长得像没穿衣服。
// 2. 样式按文件列，不用 element-plus/dist/index.css（那是整包，按需就没意义了）。
//
// 图标不在这里：模板里用 el-icon 包裹的大写组件名，以及菜单数据里的字符串图标名，
// 都走全局注册，由 src/main.js 的 ICONS 清单负责（scripts/check_ep_icons.mjs 守）。
import {
  ElAlert,
  ElAside,
  ElButton,
  ElCard,
  ElCascader,
  ElCol,
  ElConfigProvider,
  ElContainer,
  ElDatePicker,
  ElDescriptions,
  ElDescriptionsItem,
  ElDialog,
  ElDivider,
  ElDrawer,
  ElDropdown,
  ElDropdownItem,
  ElDropdownMenu,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElHeader,
  ElIcon,
  ElInput,
  ElInputNumber,
  ElLoading,
  ElMain,
  ElMenu,
  ElMenuItem,
  ElOption,
  ElPagination,
  ElProgress,
  ElRadio,
  ElRadioButton,
  ElRadioGroup,
  ElRow,
  ElSelect,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
  ElTooltip,
} from 'element-plus'

// 顺序不影响行为，分组只为可读：容器/布局、表单、数据展示、反馈、其它。
const COMPONENTS = {
  // 容器与布局
  ElContainer,
  ElHeader,
  ElAside,
  ElMain,
  ElRow,
  ElCol,
  ElDivider,
  ElCard,
  ElConfigProvider,
  // 表单与输入
  ElForm,
  ElFormItem,
  ElInput,
  ElInputNumber,
  ElSelect,
  ElOption,
  ElSwitch,
  ElRadio,
  ElRadioButton,
  ElRadioGroup,
  ElCascader,
  ElDatePicker,
  ElButton,
  // 数据展示
  ElTable,
  ElTableColumn,
  ElDescriptions,
  ElDescriptionsItem,
  ElPagination,
  ElProgress,
  ElTag,
  ElEmpty,
  // 反馈与浮层
  ElDialog,
  ElDrawer,
  ElDropdown,
  ElDropdownMenu,
  ElDropdownItem,
  ElMenu,
  ElMenuItem,
  ElTooltip,
  ElAlert,
  ElIcon,
}

export const REGISTERED_COMPONENTS = Object.keys(COMPONENTS)

// v-loading 是后台表格的通用遮罩，指令不在组件表里，单独挂。
export const REGISTERED_DIRECTIVES = ['loading']

export function installElement(app) {
  for (const [name, component] of Object.entries(COMPONENTS)) {
    app.component(name, component)
  }
  app.directive('loading', ElLoading.directive)
}
