<template>
  <PageContainer title="兑换订单管理" :subtitle="`共 ${total} 笔兑换订单`">
    <template #actions>
      <el-input
        v-model="keyword"
        placeholder="按订单号搜索"
        clearable
        style="width: 220px"
        :prefix-icon="Search"
        @keyup.enter="applyFilter"
        @clear="applyFilter"
        @input="onKeywordInput"
      />
      <el-select v-model="status" placeholder="状态" clearable style="width: 150px" @change="applyFilter">
        <el-option label="全部" value="" />
        <el-option label="待处理" value="PENDING" />
        <el-option label="已完成" value="COMPLETED" />
      </el-select>
      <el-select v-model="orderBy" placeholder="排序字段" style="width: 150px" @change="applyFilter">
        <el-option label="创建时间" value="created_at" />
        <el-option label="消耗积分" value="total_points" />
        <el-option label="状态" value="status" />
        <el-option label="ID" value="id" />
      </el-select>
      <el-select v-model="orderDir" placeholder="方向" style="width: 120px" @change="applyFilter">
        <el-option label="降序" value="desc" />
        <el-option label="升序" value="asc" />
      </el-select>
    </template>

    <el-table :data="orders" v-loading="loading">
      <el-table-column prop="id" label="订单号" width="100" />
      <el-table-column prop="user_id" label="用户" width="100" />
      <el-table-column prop="item_id" label="商品" width="100" />
      <el-table-column label="状态" width="120">
        <template #default="{ row }">
          <el-tag :type="statusTagType(row.status)" size="small">{{ statusLabel(row.status) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="total_points" label="消耗积分" width="110" />
      <el-table-column label="创建时间" min-width="160">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无订单" @retry="load" />
      </template>
    </el-table>

    <div class="pager">
      <el-pagination
        v-model:current-page="page"
        :page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="load"
      />
    </div>
  </PageContainer>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { Search } from '@element-plus/icons-vue'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { fmtDateTime } from '@/utils/format'
import { exchangeStatusLabel, exchangeStatusTag } from '@/utils/orderStatus'

const loading = ref(false)
// 这次加载是失败还是「真没数据」，由表格空体区分呈现（见 TableEmpty）
const loadError = ref(false)
const orders = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const status = ref('')
const orderBy = ref('created_at')
const orderDir = ref('desc')

// 兑换订单的状态表统一放 utils/orderStatus：这里原来只写了 { PENDING, COMPLETED }，
// 后端还有 CANCELLED（用户自己取消），落到这里会显示原始大写码。
const statusLabel = exchangeStatusLabel
const statusTagType = exchangeStatusTag

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await adminApi.listOrders(page.value, pageSize.value, {
      keyword: keyword.value,
      status: status.value,
      orderBy: orderBy.value,
      orderDir: orderDir.value || 'desc',
    })
    orders.value = data.items || []
    total.value = (data.pagination && data.pagination.total) || 0
  } catch (e) {
    // 拦截器已经弹过 toast，但 toast 会消失；这里必须留下持久痕迹，否则表格会替接口说「没有订单」
    loadError.value = true
    orders.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

// 任何搜索 / 筛选 / 排序变化：回到第 1 页并重新拉取（服务端 search/sort）
function applyFilter() {
  page.value = 1
  load()
}

// 搜索框输入防抖，避免每次按键都打服务端
let searchTimer = null
function onKeywordInput() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(applyFilter, 350)
}

onMounted(load)
</script>

<style scoped>
.pager {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
}
</style>
