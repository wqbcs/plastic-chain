<template>
  <PageContainer title="回收点管理" :subtitle="subtitle">
    <template #actions>
      <el-button :icon="Plus" @click="openCreatePoint">新建点位</el-button>
      <el-button :icon="Refresh" @click="load">刷新</el-button>
    </template>

    <el-alert
      v-if="gap.blocked > 0"
      class="verifier-alert"
      type="warning"
      :closable="false"
      show-icon
      title="有回收点不能核销"
      :description="`${gap.blocked} 个点位还没有可登录的核验员账号。核验员是「已投递 → 积分」的唯一执行者，没配的点位收进来的货会永远停在进行中。`"
    />

    <el-table :data="points" v-loading="loading">
      <el-table-column prop="id" label="ID" width="64" />
      <el-table-column prop="name" label="名称" min-width="190" />
      <el-table-column prop="address" label="地址" min-width="190" />
      <el-table-column label="状态" width="86">
        <template #default="{ row }">
          <el-tag :type="row.status === 'ACTIVE' ? 'success' : 'info'" size="small">
            {{ row.status === 'ACTIVE' ? '启用' : '停用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="核验员" width="150">
        <template #default="{ row }">
          <el-tag :type="verifierStatus(row).tagType" size="small">{{ verifierStatus(row).label }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="opening_hours" label="营业时间" width="120" />
      <!-- 坐标列去掉：这一页要做的事是「把点位配成能核销」，坐标在点位地图页看更合适；
           塞在这里既换行又会被右侧固定操作列压住。 -->
      <el-table-column label="操作" width="230" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openBind(row)">
            {{ verifierStatus(row).state === 'missing' ? '配置核验员' : '重置 / 改绑' }}
          </el-button>
          <!-- 停用 / 启用：停用后 C 端不再把这个点当可投递目的地，历史订单与库存一律不动，
               所以「启用」是零成本还原。按钮必须常驻——只在启用态给「停用」的话，
               停用后按钮消失，点位就永远回不来了。 -->
          <el-button
            link
            :type="row.status === 'ACTIVE' ? 'danger' : 'success'"
            @click="togglePointStatus(row)"
          >
            {{ row.status === 'ACTIVE' ? '停用' : '启用' }}
          </el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无回收点" @retry="load" />
      </template>
    </el-table>

    <!-- 新建点位：后端 CreateRecoveryPoint 一直存在，界面此前没有入口，
         空库时「真实点位永远进不来」，也就谈不上给它配核验员。 -->
    <el-drawer v-model="pointDrawer" title="新建回收点" size="420px">
      <el-form label-position="top">
        <el-form-item label="名称（至少 2 字）">
          <el-input v-model="pointForm.name" placeholder="例如：兰工坪校区东门回收点" />
        </el-form-item>
        <el-form-item label="地址（至少 4 字）">
          <el-input v-model="pointForm.address" placeholder="线下能被辨认的完整地址" />
        </el-form-item>
        <el-form-item label="纬度 lat">
          <el-input-number v-model="pointForm.lat" :precision="6" :step="0.001" :controls="false" style="width: 100%" />
        </el-form-item>
        <el-form-item label="经度 lng">
          <el-input-number v-model="pointForm.lng" :precision="6" :step="0.001" :controls="false" style="width: 100%" />
        </el-form-item>
        <el-form-item label="营业时间">
          <el-input v-model="pointForm.opening_hours" placeholder="08:00-20:00" />
        </el-form-item>
        <el-form-item label="日容量 kg">
          <el-input-number v-model="pointForm.capacity_per_day_kg" :min="1" />
        </el-form-item>
        <div class="form-hint">坐标必须是点位真实经纬度（0,0 在几内亚湾，后端会拒绝）。</div>
      </el-form>
      <template #footer>
        <el-button @click="pointDrawer = false">取消</el-button>
        <el-button type="primary" :loading="pointSaving" @click="submitPoint">创建</el-button>
      </template>
    </el-drawer>

    <!-- 配置核验员：造账号 + 绑点位 + 一次性交回初始口令 -->
    <el-drawer v-model="bindDrawer" :title="bindTitle" size="440px">
      <el-form label-position="top">
        <el-form-item label="点位">
          <el-input :model-value="bindTarget?.name || ''" disabled />
        </el-form-item>
        <el-form-item label="核验员手机号（M 端登录账号）">
          <el-input v-model="bindForm.phone" placeholder="例如：13900000001" />
        </el-form-item>
        <el-form-item label="初始口令（留空自动生成 12 位）">
          <el-input v-model="bindForm.password" placeholder="至少 8 位；留空由系统生成" show-password />
        </el-form-item>
        <el-form-item label="重置已有口令">
          <el-switch v-model="bindForm.reset_password" />
          <div class="form-hint">只在核验员忘记口令时打开；否则不会动他正在用的口令。</div>
        </el-form-item>
        <div class="form-hint">{{ bindHint }}</div>
      </el-form>

      <el-alert
        v-if="issuedPassword"
        class="issued"
        type="success"
        :closable="false"
        show-icon
        title="初始口令（只显示这一次）"
      >
        <div class="issued__pwd">{{ issuedPassword }}</div>
        <div class="issued__tip">请立即交给点位负责人；关闭后无法再取，遗失只能重置。</div>
      </el-alert>

      <template #footer>
        <el-button @click="bindDrawer = false">关闭</el-button>
        <el-button type="primary" :loading="bindSaving" @click="submitBind">保存</el-button>
      </template>
    </el-drawer>
  </PageContainer>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { Plus, Refresh } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { verifierStatus, verifierGap, isPlausiblePhone } from '@/utils/verifier'

const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const points = ref([])

const gap = computed(() => verifierGap(points.value))
const inactiveCount = computed(
  () => points.value.filter((p) => String(p.status || 'ACTIVE').toUpperCase() !== 'ACTIVE').length,
)
const subtitle = computed(() => {
  const g = gap.value
  if (!g.total) return '共 0 个回收点'
  // 列表列全量（含停用），所以「共 N 个」必须把停用数说清楚，
  // 否则运营看到的数字和 C 端可见点位数永远对不上。
  const parts = [`共 ${g.total} 个回收点`]
  if (inactiveCount.value) parts.push(`${inactiveCount.value} 个已停用`)
  parts.push(`${g.bound} 个可核销`)
  if (g.blocked) parts.push(`${g.blocked} 个待配置核验员`)
  return parts.join(' · ')
})

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await adminApi.listRecoveryPoints()
    points.value = (data && data.recovery_points) || []
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
  } finally {
    loading.value = false
  }
}

// —— 新建点位 ——
const pointDrawer = ref(false)
const pointSaving = ref(false)
const emptyPointForm = () => ({
  name: '',
  address: '',
  lat: 36.0611,
  lng: 103.8343,
  opening_hours: '08:00-20:00',
  capacity_per_day_kg: 100,
})
const pointForm = reactive(emptyPointForm())

function openCreatePoint() {
  Object.assign(pointForm, emptyPointForm())
  pointDrawer.value = true
}

async function submitPoint() {
  if (pointForm.name.trim().length < 2) {
    ElMessage.warning('名称至少 2 个字，线下才认得出来')
    return
  }
  if (pointForm.address.trim().length < 4) {
    ElMessage.warning('地址至少 4 个字')
    return
  }
  if (!pointForm.lat || !pointForm.lng) {
    ElMessage.warning('请填写点位真实经纬度')
    return
  }
  pointSaving.value = true
  try {
    await adminApi.createRecoveryPoint({
      name: pointForm.name.trim(),
      address: pointForm.address.trim(),
      lat: pointForm.lat,
      lng: pointForm.lng,
      opening_hours: pointForm.opening_hours.trim(),
      capacity_per_day_kg: pointForm.capacity_per_day_kg,
      status: 'ACTIVE',
    })
    ElMessage.success('已创建，接着给它配一个核验员才能核销')
    pointDrawer.value = false
    await load()
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    pointSaving.value = false
  }
}

// —— 停用 / 启用点位 ——
// 用 confirm 而不是「点一下就切」：停用会让 C 端立刻看不到这个点位，
// 用户手上的旧页面刷新后目标点就消失，这是会影响到线下的动作，值得一次确认。
async function togglePointStatus(row) {
  const active = row.status === 'ACTIVE'
  const nextStatus = active ? 'INACTIVE' : 'ACTIVE'
  const tip = active
    ? `停用后，C 端「附近回收点」不再显示「${row.name}」，用户也不能再投递到这里。历史订单、库存、核验员绑定都保留，随时可以重新启用。`
    : `启用后「${row.name}」重新出现在 C 端附近回收点里，可以接收投递了。`
  try {
    await ElMessageBox.confirm(tip, active ? '停用回收点' : '启用回收点', {
      confirmButtonText: active ? '停用' : '启用',
      cancelButtonText: '取消',
      type: active ? 'warning' : 'info',
    })
  } catch {
    return
  }
  try {
    await adminApi.updateRecoveryPointStatus(row.id, nextStatus)
    ElMessage.success(active ? '已停用，C 端不再显示该点位' : '已启用，C 端可见')
    await load()
  } catch (e) {
    /* 拦截器已提示 */
  }
}

// —— 配置核验员 ——
const bindDrawer = ref(false)
const bindSaving = ref(false)
const bindTarget = ref(null)
const issuedPassword = ref('')
const bindForm = reactive({ phone: '', password: '', reset_password: false })

const bindTitle = computed(() => {
  const name = bindTarget.value?.name || ''
  return name ? `配置核验员 · ${name}` : '配置核验员'
})
const bindHint = computed(() => {
  const s = verifierStatus(bindTarget.value || {})
  if (s.state === 'half') return '当前绑定不完整（只有手机号或只有账号），保存后会补齐两边。'
  if (s.state === 'bound') return `当前核验员手机号：${s.label}。改号会同时把点位上的登录手机号换成新号码。`
  return '保存后核验员用这个手机号 + 口令在小程序「核验员」页登录，扫码即可核销。'
})

function openBind(row) {
  bindTarget.value = row
  issuedPassword.value = ''
  bindForm.phone = String(row.contact_phone || '')
  bindForm.password = ''
  bindForm.reset_password = verifierStatus(row).state === 'half'
  bindDrawer.value = true
}

async function submitBind() {
  if (!isPlausiblePhone(bindForm.phone)) {
    ElMessage.warning('手机号只接受 5-20 位数字')
    return
  }
  if (bindForm.password && bindForm.password.length < 8) {
    ElMessage.warning('口令至少 8 位')
    return
  }
  bindSaving.value = true
  try {
    const payload = { phone: bindForm.phone.trim() }
    if (bindForm.password) payload.password = bindForm.password
    if (bindForm.reset_password) payload.reset_password = true
    const res = await adminApi.bindPointVerifier(bindTarget.value.id, payload)
    issuedPassword.value = res.initial_password || ''
    if (issuedPassword.value) {
      ElMessage.success('已保存，请把初始口令交给点位负责人')
    } else {
      ElMessage.success(res.created ? '已创建核验员' : '已绑定（口令未变更）')
    }
    await load()
  } catch (e) {
    /* 拦截器已提示：常见是「一号多点」或「该手机号是平台管理员」 */
  } finally {
    bindSaving.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.verifier-alert {
  margin-bottom: 12px;
}

.form-hint {
  margin-top: 4px;
  color: var(--su-text-muted, #6b7280);
  font-size: 12px;
  line-height: 1.5;
}

.issued {
  margin-top: 8px;
}

.issued__pwd {
  margin-top: 4px;
  font-size: 20px;
  font-weight: 600;
  letter-spacing: 1px;
  font-family: 'SFMono-Regular', Consolas, monospace;
}

.issued__tip {
  margin-top: 6px;
  font-size: 12px;
  opacity: 0.85;
}
</style>
