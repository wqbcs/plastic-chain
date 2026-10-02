// 前端枚举常量（与后端契约对齐；category 后端未返回可选值，前端先固化）

/** 兑换商品类目（一级 / 二级共用结构）。 */
export interface ItemCategory {
  value: string
  label: string
}

/** 兑换商品分类枚举（一级类目）。 */
export const ITEM_CATEGORIES: readonly ItemCategory[] = [
  { value: 'creative', label: '文创' },
  { value: 'eco_bag', label: '环保袋' },
  { value: 'stationery', label: '文具套装' },
  { value: 'other', label: '其他' },
]

/** 根据一级类目 value 取中文 label，未知 / 空值回退为「未分类」。 */
export function categoryLabel(value?: string | null): string {
  const found = ITEM_CATEGORIES.find((c) => c.value === value)
  return found ? found.label : value || '未分类'
}

/** 二级类目（CO-2）：按一级类目分组，驱动 el-cascader 的二级选项。 */
export interface CategoryL2Group {
  [key: string]: readonly ItemCategory[]
}

/** 二级类目（CO-2）：按一级类目分组，驱动 el-cascader 的二级选项。
 * 与后端 ExchangeItem.category_l2（自由字符串）对齐，运营在后台维护。 */
export const CATEGORY_L2: CategoryL2Group = {
  creative: [
    { value: 'tote_bag', label: '托特包' },
    { value: 'notebook', label: '手账本' },
    { value: 'poster', label: '海报' },
  ],
  eco_bag: [
    { value: 'foldable', label: '折叠袋' },
    { value: 'canvas', label: '帆布袋' },
  ],
  stationery: [
    { value: 'pen', label: '再生笔' },
    { value: 'eraser', label: '橡皮' },
  ],
  other: [{ value: 'misc', label: '杂项' }],
}

/** 根据二级类目 value 取中文 label，遍历所有分组；未知 / 空值回退为「未细分」。 */
export function categoryL2Label(value?: string | null): string {
  if (!value) return '未细分'
  for (const list of Object.values(CATEGORY_L2)) {
    const found = list.find((c) => c.value === value)
    if (found) return found.label
  }
  return value
}

/** 角色展示映射。 */
export const ROLE_LABELS: Record<string, string> = {
  admin: '管理员',
  SUPER_ADMIN: '超级管理员',
}

/** 根据角色取中文展示名，未知 / 空值回退为「未知」。 */
export function roleLabel(role?: string | null): string {
  return ROLE_LABELS[role || ''] || role || '未知'
}
