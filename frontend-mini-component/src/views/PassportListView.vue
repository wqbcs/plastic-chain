<template>
  <PageContainer title="批次护照" :subtitle="subtitle">
    <template #actions>
      <el-select
        v-model="orgId"
        placeholder="选择加工坊组织"
        filterable
        style="width: 240px"
        @change="loadPassports"
      >
        <el-option v-for="o in orgs" :key="o.id" :label="o.name" :value="o.id" />
      </el-select>
      <el-button :disabled="!orgId" :loading="loading" @click="loadPassports">刷新</el-button>
    </template>

    <!-- 没选组织就先说清楚为什么是空的：护照按组织隔离，不做跨组织越权列举 -->
    <el-empty v-if="!orgId" description="先选择一家加工坊组织：护照按组织隔离，避免跨组织越权查看" />

    <template v-else>
      <el-table v-loading="loading" :data="passports" border stripe style="width: 100%">
        <el-table-column prop="batch_no" label="批次号" width="170" />
        <el-table-column label="产品" min-width="140">
          <template #default="{ row }">
            {{ row.product_name_display || row.product_name }}
            <div v-if="row.product_id" class="sub">GTIN {{ row.product_id }}</div>
          </template>
        </el-table-column>
        <el-table-column label="物料" width="90">
          <template #default="{ row }">{{ row.material_type_display || row.material_type }}</template>
        </el-table-column>
        <el-table-column label="入料/成品(kg)" width="130">
          <template #default="{ row }">{{ fmtKg(row.input_kg) }} / {{ fmtKg(row.output_kg) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="96">
          <template #default="{ row }">
            <el-tag :type="statusTagType(row.status)">{{ row.status_display || statusLabel(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <!-- 证据徽标：这一列是运营判断「这本护照能不能对外」的全部依据 -->
        <el-table-column label="证据" min-width="300">
          <template #default="{ row }">
            <div class="badges">
              <el-tooltip v-for="b in evidenceBadges(row)" :key="b.key" :content="b.hint" placement="top">
                <el-tag :type="b.type" size="small" effect="light">{{ b.label }}</el-tag>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="170">
          <template #default="{ row }">{{ fmtDateTime(row.updated_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openDetail(row)">详情</el-button>
            <el-button size="small" type="primary" @click="openVerify(row)">校验</el-button>
          </template>
        </el-table-column>
        <template #empty>
          <TableEmpty :loading="loading" :error="loadError" empty-text="该组织暂无批次护照" @retry="loadPassports" />
        </template>
      </el-table>
    </template>

    <!-- 详情抽屉 -->
    <el-drawer v-model="detailVisible" :title="`护照 ${current?.batch_no || ''}`" size="520px">
      <div v-if="current" class="detail">
        <el-descriptions :column="1" border size="small">
          <el-descriptions-item label="产品">{{ current.product_name_display || current.product_name }}</el-descriptions-item>
          <el-descriptions-item label="物料">{{ current.material_type_display || current.material_type }}</el-descriptions-item>
          <el-descriptions-item label="入料 / 成品">{{ fmtKg(current.input_kg) }} kg / {{ fmtKg(current.output_kg) }} kg</el-descriptions-item>
          <el-descriptions-item label="再生料占比">{{ current.recycled_content_pct }}%</el-descriptions-item>
          <el-descriptions-item label="碳足迹">{{ fmtKg(current.carbon_footprint_kg) }} kgCO₂e</el-descriptions-item>
          <el-descriptions-item label="DPP 注册号">{{ current.registry_id || '未注册' }}</el-descriptions-item>
          <el-descriptions-item label="印章算法">{{ current.algo || '—' }}</el-descriptions-item>
          <el-descriptions-item label="印章哈希">
            <code class="hash">{{ current.seal_hash || '—' }}</code>
          </el-descriptions-item>
          <el-descriptions-item label="eIDAS 印章">
            <code class="hash">{{ current.eidas_seal_hash || '—' }}</code>
          </el-descriptions-item>
          <el-descriptions-item label="证书">{{ current.cert_no || '—' }}</el-descriptions-item>
        </el-descriptions>

        <div class="verify-block">
          <div class="verify-head">
            <span>联合校验（与消费者扫码同一套判定）</span>
            <el-button size="small" :loading="verifying" @click="runVerify">重新校验</el-button>
          </div>
          <el-alert v-if="verifyError" type="warning" :closable="false" show-icon title="校验接口没有返回结果">
            <template #default>
              <span class="verify-hint">此时不要对外声称「已验证」——没拿到结论就等于没验证。</span>
            </template>
          </el-alert>
          <div v-else-if="verifyResult" class="verify-layers">
            <div class="verify-row">
              <span class="verify-name">整体</span>
              <el-tag :type="verifyResult.valid ? 'success' : 'danger'" size="small">
                {{ verifyResult.valid ? '通过' : '未通过' }}
              </el-tag>
            </div>
            <div class="verify-row">
              <span class="verify-name">印章（seal）</span>
              <el-tag :type="layerText({ valid: verifyResult.seal_valid }).type" size="small">{{ layerText({ valid: verifyResult.seal_valid }).label }}</el-tag>
            </div>
            <div class="verify-row">
              <span class="verify-name">eIDAS</span>
              <el-tag :type="layerText({ valid: verifyResult.eidas_valid, status: verifyResult.eidas_status }).type" size="small">{{ layerText({ valid: verifyResult.eidas_valid, status: verifyResult.eidas_status }).label }}</el-tag>
            </div>
            <div class="verify-row">
              <span class="verify-name">内容一致性</span>
              <el-tag :type="layerText({ valid: verifyResult.content_valid }).type" size="small">{{ layerText({ valid: verifyResult.content_valid }).label }}</el-tag>
            </div>
            <div class="verify-row">
              <span class="verify-name">离线签名</span>
              <el-tag :type="signatureText(verifyResult.signature?.state).type" size="small">
                {{ signatureText(verifyResult.signature?.state).label }}
              </el-tag>
            </div>
            <ul v-if="verifyResult.conformance_errors?.length" class="verify-rules">
              <li v-for="(r, i) in verifyResult.conformance_errors" :key="i">{{ ruleLabel(r) }}</li>
            </ul>
          </div>
          <div v-else class="verify-hint">点「重新校验」拉取一次真实结论。</div>
        </div>
      </div>
    </el-drawer>
  </PageContainer>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import { listOrganizations } from '@/api/organization'
import { getPassport, listPassportsByOrg, verifyPassport } from '@/api/passport'
import { fmtDateTime, fmtKg } from '@/utils/format'
import { evidenceBadges, layerText, ruleLabel, signatureText } from '@/utils/passport'

const STATUS_LABEL = { PENDING: '待生产', PRODUCING: '生产中', DONE: '已完成', SHIPPED: '已发货' }
function statusLabel(s) {
  return STATUS_LABEL[s] || s
}
function statusTagType(s) {
  return { PENDING: 'info', PRODUCING: 'warning', DONE: 'success', SHIPPED: 'primary' }[s] || 'info'
}

const orgs = ref([])
const orgId = ref(null)
const passports = ref([])
const loading = ref(false)
// 失败与「真的没有」由空体分开呈现：一屏 0 条最容易被当成「业务没跑起来」
const loadError = ref(false)

const detailVisible = ref(false)
const current = ref(null)
const verifyResult = ref(null)
const verifyError = ref(false)
const verifying = ref(false)

const subtitle = computed(() => {
  const org = orgs.value.find((o) => o.id === orgId.value)
  if (!org) return '按组织查看批次护照与证据状态'
  return `${org.name} · 共 ${passports.value.length} 本护照`
})

async function loadOrgs() {
  try {
    const { items } = await listOrganizations(1, 100)
    orgs.value = items || []
    if (orgs.value.length === 1) {
      orgId.value = orgs.value[0].id
      await loadPassports()
    }
  } catch (e) {
    orgs.value = []
  }
}

async function loadPassports() {
  if (!orgId.value) return
  loading.value = true
  loadError.value = false
  try {
    passports.value = await listPassportsByOrg(orgId.value)
  } catch (e) {
    passports.value = []
    loadError.value = true
  } finally {
    loading.value = false
  }
}

async function openDetail(row) {
  current.value = row
  detailVisible.value = true
  verifyResult.value = null
  verifyError.value = false
  // 列表项与详情可能不同步（列表是快照），详情以单本查询为准
  try {
    const fresh = await getPassport(row.batch_no)
    if (fresh) current.value = fresh
  } catch (e) {
    /* 取不到就用列表里的快照，但校验区会自行报「没拿到结论」 */
  }
  await runVerify()
}

async function openVerify(row) {
  current.value = row
  detailVisible.value = true
  verifyResult.value = null
  verifyError.value = false
  await runVerify()
}

async function runVerify() {
  if (!current.value) return
  verifying.value = true
  verifyError.value = false
  try {
    verifyResult.value = await verifyPassport(current.value.batch_no)
  } catch (e) {
    verifyResult.value = null
    verifyError.value = true
  } finally {
    verifying.value = false
  }
}

onMounted(loadOrgs)
</script>

<style scoped>
.sub {
  color: var(--su-text-3);
  font-size: 12px;
}
.badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.detail {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.hash {
  word-break: break-all;
  font-size: 12px;
}
.verify-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.verify-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-weight: 600;
}
.verify-layers {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.verify-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.verify-name {
  color: var(--su-text-3);
  font-size: 13px;
}
.verify-rules {
  margin: 4px 0 0;
  padding-left: 18px;
  color: var(--su-warn);
  font-size: 12px;
}
.verify-hint {
  color: var(--su-text-3);
  font-size: 13px;
}
</style>
