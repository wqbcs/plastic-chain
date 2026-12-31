<template>
  <PageContainer title="核验审核" :subtitle="`${statusCountText} · 共 ${total} 条`">
    <el-alert type="info" :closable="false" class="hint">
      列出回收订单供后台复核；核验员在 C 端核验员模式扫码完成实际核验与积分到账。本页用于运营抽查与异常追溯。
    </el-alert>

    <!-- 状态页签：此前只列「待核验」，于是系统自动关单（EXPIRED）和已驳回的单
         在这一页彻底看不见 —— 自动关闭成了没人能复核的静默动作。 -->
    <el-radio-group v-model="statusFilter" class="status-tabs" @change="onFilterChange">
      <el-radio-button v-for="opt in STATUS_TABS" :key="opt.value" :value="opt.value">
        {{ opt.label }}
      </el-radio-button>
    </el-radio-group>

    <el-alert
      v-if="statusFilter === 'EXPIRED'"
      type="warning"
      :closable="false"
      show-icon
      class="hint"
      title="这些单是系统自动关闭的"
      description="投递后超过核销宽限期仍没人核销，系统会把单关闭并把料退回未计入。用户侧显示「已关闭」并可重新投递；这里用于对账与追查「为什么这个点位总是核不上」。"
    />

    <el-table :data="rows" v-loading="loading" stripe border class="table">
      <el-table-column prop="id" label="订单ID" width="90" />
      <el-table-column prop="user_id" label="用户ID" width="90" />
      <el-table-column label="回收点" width="110">
        <template #default="{ row }">
          <span :class="{ 'cell-sentinel': !row.recovery_point_id }">{{ pointText(row) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="重量(kg)" width="100">
        <template #default="{ row }">{{ fmtKg(row.weight_kg) }}</template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="130">
        <template #default="{ row }">
          <el-tag :type="tagTypeOf(row.status)" size="small">
            {{ statusLabel(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="风险" width="116">
        <template #default="{ row }">
          <el-tag v-if="riskTagTypeOf(row) !== 'info'" :type="riskTagTypeOf(row)" size="small">
            {{ riskLabel(row) }}
          </el-tag>
          <span v-else class="notes notes--empty">正常</span>
        </template>
      </el-table-column>
      <el-table-column label="说明" min-width="200">
        <template #default="{ row }">
          <!-- notes 是拒绝原因 / 系统关单说明的唯一落点（表里没有 reject_reason 列）。
               不展示它，运营只能看到「已驳回」三个字，等于把原因丢掉了。 -->
          <span v-if="row.notes" class="notes">{{ row.notes }}</span>
          <span v-else class="notes notes--empty">—</span>
        </template>
      </el-table-column>
      <el-table-column prop="verify_code" label="核验码" width="140" />
      <el-table-column label="提交时间" min-width="160">
        <template #default="{ row }">{{ fmtDateTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button size="small" link type="primary" @click="onDetail(row)">详情</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无待核验记录" @retry="load" />
      </template>
    </el-table>

    <el-pagination
      class="pager"
      layout="prev, pager, next, total"
      :total="total"
      :page-size="pageSize"
      v-model:current-page="page"
      @current-change="load"
    />

    <el-dialog v-model="detailVisible" title="订单详情" width="460px">
      <el-descriptions v-if="current" :column="1" border size="small">
        <el-descriptions-item label="订单ID">{{ current.id }}</el-descriptions-item>
        <el-descriptions-item label="用户ID">{{ current.user_id }}</el-descriptions-item>
        <el-descriptions-item label="回收点">{{ current ? pointText(current) : '-' }}</el-descriptions-item>
        <el-descriptions-item label="重量(kg)">{{ current.weight_kg }}</el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag :type="tagTypeOf(current.status)" size="small">
            {{ statusLabel(current.status) }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="风险判定">
          <el-tag :type="riskTagTypeOf(current)" size="small">{{ riskLabel(current) }}</el-tag>
          <span v-if="current.risk_flags" class="notes"> · {{ current.risk_flags }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="原因 / 说明">{{ current.notes || '-' }}</el-descriptions-item>
        <el-descriptions-item label="核验码">{{ current.verify_code || '-' }}</el-descriptions-item>
        <el-descriptions-item label="提交时间">{{ fmtDateTime(current.created_at) }}</el-descriptions-item>
      </el-descriptions>
    </el-dialog>
  </PageContainer>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { fmtDateTime, fmtKg } from '@/utils/format'
import { recoveryPointText } from '@/utils/sentinel'
import {
  RECYCLING_STATUS_TABS,
  pickRecyclingStatus,
  recyclingStatusLabel,
  recyclingStatusTag,
} from '@/utils/orderStatus'

const rows = ref([])
const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const detailVisible = ref(false)
const current = ref(null)

// 状态文案与页签口径来自 utils/orderStatus，和看板「近期订单」共用一份，
// 免得同一批回收订单在两个页面上叫两个名字。
const statusLabel = recyclingStatusLabel
const tagTypeOf = recyclingStatusTag

const STATUS_TABS = RECYCLING_STATUS_TABS
const route = useRoute()
// 看板的「待核验回收单」行动条会带着 ?status=PENDING_VERIFY 跳进来：进来就该是
// 筛好的那一页，不该让人再点一次页签。脏 URL 由 pickRecyclingStatus 退回默认。
// 这里的 `route` 允许为空：视图在无路由器环境下（契约测试的自定义渲染器）也能挂载。
const statusFilter = ref(pickRecyclingStatus(route ? route.query.status : undefined))
const statusCountText = computed(
  () => STATUS_TABS.find((t) => t.value === statusFilter.value)?.label || '',
)

function onFilterChange() {
  page.value = 1
  load()
}

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const res = await adminApi.listRecyclingOrders(statusFilter.value, page.value, pageSize.value)
    rows.value = (res && res.items) || []
    total.value = (res && res.pagination && res.pagination.total) || 0
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

function onDetail(row) {
  current.value = row
  detailVisible.value = true
}

// 回收点列：`recovery_point_id = 0` 是「投递时没选点位」的哨兵值。
// 转换规则在 utils/sentinel.ts（带测试），这里只转调。
const pointText = recoveryPointText

// SP-8 风险徽章：RISK 红、WATCH 橙、其余（含未扫描的存量行）按正常弱化显示。
function riskTagTypeOf(row) {
  if (row && row.risk_level === 'RISK') return 'danger'
  if (row && row.risk_level === 'WATCH') return 'warning'
  return 'info'
}

function riskLabel(row) {
  if (!row) return '正常'
  if (row.risk_level === 'RISK') return row.risk_score != null ? `风险 ${row.risk_score}` : '风险'
  if (row.risk_level === 'WATCH') return row.risk_score != null ? `留意 ${row.risk_score}` : '留意'
  return '正常'
}

onMounted(load)
</script>

<style scoped>
.hint {
  margin-bottom: 12px;
}
.table {
  margin-top: 8px;
}
.status-tabs {
  margin-bottom: 12px;
}
.notes {
  color: var(--el-text-color-regular);
  font-size: 13px;
}
.notes--empty {
  color: var(--el-text-color-placeholder);
}
/* 「未绑定点位」不是错误值，是这批单子的真实状态：弱化颜色，但别让它和
   正常点位名混成一个颜色，否则运营一眼看不出哪些单还挂在半路。 */
.cell-sentinel {
  color: var(--el-color-warning);
}
.pager {
  margin-top: 16px;
  justify-content: flex-end;
}
</style>
