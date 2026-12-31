<template>
  <PageContainer title="兑换商品管理" :subtitle="`共 ${total} 件兑换商品`">
    <template #actions>
      <el-button type="primary" :icon="Plus" @click="openCreate">新建商品</el-button>
      <el-input
        v-model="keyword"
        placeholder="按名称搜索"
        clearable
        style="width: 200px"
        :prefix-icon="Search"
        @keyup.enter="applyFilter"
        @clear="applyFilter"
        @input="onKeywordInput"
      />
      <el-select v-model="category" placeholder="分类" clearable style="width: 150px" @change="onCategoryChange">
        <el-option label="全部" value="" />
        <el-option v-for="c in categories" :key="c.value" :label="c.label" :value="c.value" />
      </el-select>
      <el-select v-model="categoryL2" placeholder="二级类目" clearable style="width: 150px" :disabled="!category" @change="applyFilter">
        <el-option label="全部" value="" />
        <el-option v-for="c in categoryL2Options" :key="c.value" :label="c.label" :value="c.value" />
      </el-select>
      <el-select v-model="isActive" placeholder="上架状态" clearable style="width: 150px" @change="applyFilter">
        <el-option label="仅上架（默认）" value="" />
        <el-option label="仅上架" value="true" />
        <el-option label="仅下架" value="false" />
        <el-option label="全部" value="all" />
      </el-select>
      <el-select v-model="orderBy" placeholder="排序字段" style="width: 150px" @change="applyFilter">
        <el-option label="排序" value="sort_order" />
        <el-option label="创建时间" value="created_at" />
        <el-option label="所需积分" value="required_points" />
        <el-option label="库存" value="stock_quantity" />
        <el-option label="ID" value="id" />
      </el-select>
      <el-select v-model="orderDir" placeholder="方向" style="width: 120px" @change="applyFilter">
        <el-option label="升序" value="asc" />
        <el-option label="降序" value="desc" />
      </el-select>
    </template>

    <el-table :data="items" v-loading="loading">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="名称" min-width="150" show-overflow-tooltip />
      <el-table-column label="分类" width="110">
        <template #default="{ row }">{{ row.category_label || categoryLabel(row.category) }}</template>
      </el-table-column>
      <el-table-column label="二级类目" width="120">
        <template #default="{ row }">{{ row.category_l2_label || categoryL2Label(row.category_l2) }}</template>
      </el-table-column>
      <el-table-column prop="required_points" label="所需积分" width="110" align="right" />
      <el-table-column prop="stock_quantity" label="库存" width="90" align="right" />
      <el-table-column label="供给类型" width="140">
        <template #default="{ row }">{{ supplyTypeLabel(row.supply_type) }}</template>
      </el-table-column>
      <el-table-column prop="sort_order" label="排序" width="80" align="right" />
      <el-table-column label="上架状态" width="100">
        <template #default="{ row }">
          <el-tag v-if="row.is_active" type="success" size="small">上架</el-tag>
          <el-tag v-else type="info" size="small">已下架</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="220" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link @click="openEdit(row)">编辑</el-button>
          <el-button type="danger" link @click="remove(row)">删除</el-button>
          <el-button v-if="!row.is_active" type="success" link @click="restore(row)">上架/恢复</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <TableEmpty :loading="loading" :error="loadError" empty-text="暂无商品" @retry="load" />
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

    <el-drawer v-model="drawerVisible" :title="isEdit ? '编辑商品' : '新建商品'" size="420px">
      <el-form label-position="top">
        <el-form-item label="商品名称">
          <el-input v-model="form.name" placeholder="请输入名称" />
        </el-form-item>
        <el-form-item label="分类（一级 / 二级）">
          <el-cascader
            :model-value="categoryCascader"
            :options="cascaderOptions"
            :props="{ expandTrigger: 'hover' }"
            placeholder="选择分类"
            style="width: 100%"
            @change="onCascaderChange"
          />
        </el-form-item>
        <el-form-item label="所需积分">
          <el-input-number v-model="form.required_points" :min="0" />
        </el-form-item>
        <el-form-item label="库存数量">
          <el-input-number v-model="form.stock_quantity" :min="0" />
        </el-form-item>
        <el-form-item label="供给类型（必填）">
          <el-select v-model="form.supply_type" placeholder="请选择供给类型" style="width: 100%">
            <el-option
              v-for="opt in supplyTypeOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
          <div class="form-hint">SELF_OP（自营实物）需采购与成本台账，暂不开放。</div>
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort_order" :min="0" />
        </el-form-item>
        <el-form-item label="物料成分">
          <!-- C 端没有商品图时，占位标签就是这块文案；不填则退回商品名前 6 字。 -->
          <el-input v-model="form.material" placeholder="如 100%再生PET（留空用系统默认）" />
          <div class="form-hint">展示在 C 端无图占位与详情页，尽量写清楚主成分。</div>
        </el-form-item>
        <el-form-item label="图片 URL（P0 文本输入）">
          <el-input v-model="form.image_url" placeholder="https://..." />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="3" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawerVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">保存</el-button>
      </template>
    </el-drawer>
  </PageContainer>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { Plus, Search } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import * as adminApi from '@/api/admin'
import { ITEM_CATEGORIES, CATEGORY_L2, categoryLabel, categoryL2Label } from '@/utils/constants'

const loading = ref(false)
// 这次加载失败还是真没数据，由表格空体区分呈现（见 components/TableEmpty.vue）
const loadError = ref(false)
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const category = ref('')
const categoryL2 = ref('')
const isActive = ref('')
const orderBy = ref('sort_order')
const orderDir = ref('asc')

const drawerVisible = ref(false)
const isEdit = ref(false)
const submitting = ref(false)
const categories = ITEM_CATEGORIES
const editingId = ref(null)

// 供给类型：只放行后端 parseSupplyType 允许的两个枚举。
// SELF_OP 虽然在后端枚举里合法，但采购/成本台账未落地时创建会被 400 拒绝，
// 因此这里不给选项，避免运营提交后才看到报错。
const supplyTypeOptions = [
  { value: 'PARTNER_PICKUP', label: '合作点位（实物）' },
  { value: 'VIRTUAL', label: '虚拟权益' },
]
function supplyTypeLabel(value) {
  const found = supplyTypeOptions.find((o) => o.value === value)
  return found ? found.label : value || '未设置'
}

// 二级类目选项（随一级类目联动）
const categoryL2Options = ref([])
function onCategoryChange() {
  categoryL2.value = ''
  categoryL2Options.value = (CATEGORY_L2[category.value] || []).map((c) => ({ ...c }))
  applyFilter()
}

// 一级 + 二级 级联选项（驱动 el-cascader）
const cascaderOptions = categories.map((c) => ({
  value: c.value,
  label: c.label,
  children: (CATEGORY_L2[c.value] || []).map((s) => ({ value: s.value, label: s.label })),
}))
// 表单当前级联值 [一级, 二级]
const categoryCascader = computed(() => (form.category_l2 ? [form.category, form.category_l2] : (form.category ? [form.category] : [])))
function onCascaderChange(val) {
  if (Array.isArray(val) && val.length) {
    form.category = val[0]
    form.category_l2 = val[1] || ''
  } else {
    form.category = ''
    form.category_l2 = ''
  }
}

const emptyForm = () => ({
  name: '',
  // 新建商品不给默认品类：默认填 OFFICE 会让运营以为分类已经选好，
  // 结果上线一个品类错误的商品。留空强制走一遍级联选择。
  category: '',
  category_l2: '',
  material: '',
  required_points: 0,
  stock_quantity: 0,
  supply_type: '',
  sort_order: 0,
  image_url: '',
  description: '',
})
const form = reactive(emptyForm())

async function load() {
  loading.value = true
  loadError.value = false
  try {
    const data = await adminApi.listExchangeItems(page.value, pageSize.value, {
      keyword: keyword.value,
      category: category.value,
      categoryL2: categoryL2.value,
      isActive: isActive.value,
      orderBy: orderBy.value,
      orderDir: orderDir.value || 'asc',
    })
    items.value = data.items || []
    total.value = (data.pagination && data.pagination.total) || 0
  } catch (e) {
    loadError.value = true
    /* 拦截器已提示 */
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

function openCreate() {
  isEdit.value = false
  editingId.value = null
  Object.assign(form, emptyForm())
  drawerVisible.value = true
}

function openEdit(row) {
  isEdit.value = true
  editingId.value = row.id
  Object.assign(form, {
    name: row.name,
    category: row.category || '',
    category_l2: row.category_l2 || '',
    material: row.material || '',
    required_points: row.required_points,
    stock_quantity: row.stock_quantity,
    supply_type: row.supply_type || '',
    sort_order: row.sort_order || 0,
    image_url: row.image_url || '',
    description: row.description || '',
  })
  drawerVisible.value = true
}

async function submit() {
  if (!form.name) {
    ElMessage.warning('请输入商品名称')
    return
  }
  // 与后端 parseSupplyType 的 400 语义对齐：缺失即拒绝，不靠默认值兜底。
  if (!form.supply_type) {
    ElMessage.warning('请选择供给类型（PARTNER_PICKUP 或 VIRTUAL）')
    return
  }
  submitting.value = true
  try {
    if (isEdit.value) {
      await adminApi.updateExchangeItem(editingId.value, { ...form })
      ElMessage.success('更新成功')
    } else {
      await adminApi.createExchangeItem({ ...form })
      ElMessage.success('创建成功')
    }
    drawerVisible.value = false
    load()
  } catch (e) {
    /* 拦截器已提示 */
  } finally {
    submitting.value = false
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`确认删除商品「${row.name}」？`, '提示', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    await adminApi.deleteExchangeItem(row.id)
    ElMessage.success('已删除')
    load()
  } catch (e) {
    /* 拦截器已提示 */
  }
}

// 恢复下架商品（is_active = true），不进编辑抽屉
async function restore(row) {
  try {
    await adminApi.updateExchangeItem(row.id, { is_active: true })
    ElMessage.success('已上架')
    load()
  } catch (e) {
    /* 拦截器已提示 */
  }
}

onMounted(load)
</script>

<style scoped>
.pager {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
}
.form-hint {
  margin-top: 4px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.4;
}
</style>
