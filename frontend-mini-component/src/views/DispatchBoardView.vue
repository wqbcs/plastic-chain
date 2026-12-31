<template>
  <PageContainer title="调度看板">
    <template #actions>
      <el-date-picker
        v-model="date"
        type="date"
        placeholder="按日期筛选（默认今日）"
        value-format="YYYY-MM-DD"
        style="width: 220px"
        @change="loadBoard"
      />
      <el-button type="primary" @click="issueCert" :loading="issuing">出具全平台碳证</el-button>
    </template>

    <!-- 全平台隐性碳减排汇总 -->
    <el-card class="summary-card" shadow="never">
      <div class="summary-metric">
        <span class="summary-label">全平台隐性碳减排（kg）</span>
        <span class="summary-value">{{ formatNum(summary.saved_carbon_kg) }}</span>
      </div>
      <div class="summary-sub">
        <span>统计区间：{{ summary.from || '开服' }} ~ {{ summary.to || '至今' }}（全平台累计，不随上方日期筛选变化）</span>
        <el-button link type="primary" @click="loadSummary">刷新</el-button>
      </div>
    </el-card>

    <!-- 按回收点负载率 -->
    <el-table v-loading="loading" :data="boards" border stripe style="width: 100%; margin-top: 12px">
      <el-table-column prop="point_id" label="回收点ID" width="110" />
      <el-table-column prop="name" label="回收点" min-width="140" />
      <el-table-column label="负载率" width="240">
        <template #default="{ row }">
          <div class="load-cell">
            <el-progress
              :percentage="Math.min(100, Math.round(row.load_pct * 100))"
              :status="row.load_pct >= 0.9 ? 'exception' : row.load_pct >= 0.7 ? 'warning' : 'success'"
              :show-text="false"
            />
            <span class="load-pct">{{ Math.round(row.load_pct * 100) }}%</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column prop="today_assigned" label="今日指派" width="110" />
      <el-table-column prop="pending_verify" label="待核验" width="110" />
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无回收点" @retry="loadBoard" />
      </template>
    </el-table>
  </PageContainer>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import { getDispatchBoard, getCarbonSummary, issueTeamCert } from '@/api/dispatch'

const date = ref('')
const boards = ref([])
const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const issuing = ref(false)
const summary = ref({ saved_carbon_kg: 0, from: '', to: '' })

function formatNum(v) {
  const n = Number(v) || 0
  return n.toFixed(2)
}

async function loadBoard() {
  loading.value = true
  loadError.value = false
  try {
    const data = await getDispatchBoard(date.value)
    boards.value = ((data && data.boards) || []).slice().sort((a, b) => (b.load_pct || 0) - (a.load_pct || 0))
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

async function loadSummary() {
  try {
    const data = await getCarbonSummary()
    summary.value = {
      saved_carbon_kg: (data && data.saved_carbon_kg) || 0,
      from: (data && data.from) || '',
      to: (data && data.to) || '',
    }
  } catch (e) {
    /* 拦截器已提示 */
  }
}

async function issueCert() {
  try {
    await ElMessageBox.confirm(
      `将按全平台累计减排 ${formatNum(summary.value.saved_carbon_kg)} kg 出具一张平台碳证；重复出具会生成新的凭证记录。`,
      '出具全平台碳证',
      { confirmButtonText: '出具', cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  issuing.value = true
  try {
    const res = await issueTeamCert(null)
    const certNo = res && res.cert_no
    ElMessage.success(certNo ? `已出具全平台碳证：${certNo}` : '已出具全平台碳证')
    loadSummary()
  } catch (e) {
    /* 拦截器已统一提示 */
  } finally {
    issuing.value = false
  }
}

onMounted(() => {
  loadBoard()
  loadSummary()
})
</script>

<style scoped>
.summary-card {
  margin-bottom: 4px;
}
.summary-metric {
  display: flex;
  align-items: baseline;
  gap: 12px;
}
.summary-label {
  color: var(--su-text-2);
  font-size: 14px;
}
.summary-value {
  font-size: 28px;
  font-weight: 700;
  color: var(--su-primary);
}
.summary-sub {
  margin-top: 6px;
  color: var(--su-text-3);
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 12px;
}
.load-cell {
  display: flex;
  align-items: center;
  gap: 10px;
}
.load-cell .el-progress {
  flex: 1;
}
.load-pct {
  width: 44px;
  text-align: right;
  font-variant-numeric: tabular-nums;
  color: var(--su-text-1);
}
</style>
