<template>
  <PageContainer title="通知群发">
    <el-card shadow="never" class="form-card">
      <el-form :model="form" label-width="100px">
        <el-form-item label="事件类型">
          <el-select v-model="form.event_type" style="width: 240px">
            <el-option v-for="t in types" :key="t.value" :label="t.label" :value="t.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="标题" required>
          <el-input v-model="form.title" placeholder="通知标题" style="max-width: 420px" />
        </el-form-item>
        <el-form-item label="正文">
          <el-input
            v-model="form.body"
            type="textarea"
            :rows="3"
            placeholder="通知内容"
            style="max-width: 420px"
          />
        </el-form-item>
        <el-form-item label="接收范围">
          <el-radio-group v-model="form.scope">
            <el-radio value="all">全体用户</el-radio>
            <el-radio value="specific">指定用户</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.scope === 'specific'" label="用户ID">
          <el-input
            v-model="audienceText"
            type="textarea"
            :rows="2"
            placeholder="逗号分隔的用户 ID，如 1,2,3"
            style="max-width: 420px"
          />
          <div class="audience-hint">
            已识别 {{ validAudienceIds.length }} 个有效 ID
            <template v-if="invalidCount > 0">，{{ invalidCount }} 个格式无效</template>
          </div>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="sending" @click="onSend">发送</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never" class="stat-card">
      <template #header>
        <div class="stat-header">
          <span>平台送达统计</span>
          <el-button :loading="statsLoading" @click="onRefreshStats">刷新统计</el-button>
        </div>
      </template>
      <div v-loading="statsLoading" class="stat-row">
        <div class="stat-item">
          <div class="stat-num">{{ stats.total || 0 }}</div>
          <div class="stat-label">累计通知</div>
        </div>
        <div class="stat-item">
          <div class="stat-num">{{ stats.read || 0 }}</div>
          <div class="stat-label">已读</div>
        </div>
        <div class="stat-item">
          <div class="stat-num">{{ unread }}</div>
          <div class="stat-label">未读</div>
        </div>
      </div>
    </el-card>
  </PageContainer>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import * as notifyApi from '@/api/notification'

const types = [
  { value: 'contest_start', label: '赛事开始' },
  { value: 'deposit_success', label: '投递成功' },
  { value: 'rank_changed', label: '排名变化' },
  { value: 'verify_pass', label: '核验通过' },
  { value: 'issue_reported', label: '异常上报' },
]

const form = ref({ event_type: 'contest_start', title: '', body: '', scope: 'all' })
const audienceText = ref('')
const sending = ref(false)
const stats = ref({})
const statsLoading = ref(false)

const unread = computed(() => (Number(stats.value.total) || 0) - (Number(stats.value.read) || 0))

function parseAudience() {
  if (form.value.scope !== 'specific') return []
  return validAudienceIds.value
}

const audienceParts = computed(() =>
  audienceText.value.split(',').map((s) => s.trim()).filter(Boolean),
)
const validAudienceIds = computed(() =>
  audienceParts.value.map(Number).filter((n) => Number.isInteger(n) && n > 0),
)
const invalidCount = computed(() => audienceParts.value.length - validAudienceIds.value.length)
const typeLabel = computed(
  () => types.find((t) => t.value === form.value.event_type)?.label || form.value.event_type,
)

async function onSend() {
  if (!form.value.title.trim()) {
    ElMessage.warning('请填写标题')
    return
  }
  if (form.value.scope === 'specific' && validAudienceIds.value.length === 0) {
    ElMessage.warning('请填写有效的用户 ID')
    return
  }
  const scopeText =
    form.value.scope === 'specific' ? `指定用户（${validAudienceIds.value.length} 个 ID）` : '全体用户'
  try {
    await ElMessageBox.confirm(
      `将向 ${scopeText} 发送一条「${typeLabel.value}」通知：\n标题：${form.value.title.trim()}`,
      '确认群发',
      { confirmButtonText: '发送', cancelButtonText: '再检查一下', type: 'warning' },
    )
  } catch {
    return
  }
  sending.value = true
  try {
    const payload = {
      audience: parseAudience(),
      event_type: form.value.event_type,
      title: form.value.title.trim(),
      body: form.value.body.trim(),
    }
    const res = await notifyApi.broadcastNotification(payload)
    const count = (res && res.count) || 0
    ElMessage.success(`已发送给 ${count} 位用户`)
    form.value.title = ''
    form.value.body = ''
    onRefreshStats()
  } catch (e) {
    /* 拦截器已统一提示 */
  } finally {
    sending.value = false
  }
}

async function onRefreshStats() {
  statsLoading.value = true
  try {
    const res = await notifyApi.getNotificationAdminStats()
    stats.value = res || {}
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    statsLoading.value = false
  }
}

onMounted(onRefreshStats)
</script>

<style scoped>
.form-card {
  margin-bottom: 16px;
}
.audience-hint {
  margin-top: 6px;
  font-size: 12px;
  color: var(--su-text-3);
}
.stat-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.stat-row {
  display: flex;
  gap: 40px;
}
.stat-item {
  text-align: center;
}
.stat-num {
  font-size: 28px;
  font-weight: 700;
  color: var(--su-primary);
}
.stat-label {
  font-size: 13px;
  color: var(--su-text-3);
}
</style>
