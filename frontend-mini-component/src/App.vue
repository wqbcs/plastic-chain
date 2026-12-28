<template>
  <!-- 语言包挂在这里：组件库不再全量注册（main.js 不再 app.use(ElementPlus, { locale })），
       分页「条/页」、日期面板、确认框「确定/取消」这些内置文案要靠 ConfigProvider 下发。
       全量注册时这条兜底是隐式的，按需之后必须显式，否则中文界面里会突然冒出英文。 -->
  <el-config-provider :locale="zhCn">
    <router-view />
  </el-config-provider>
</template>

<script setup>
import zhCn from 'element-plus/es/locale/lang/zh-cn'
// 根组件：语言上下文 + 路由出口
</script>
