// 前端枚举常量（与后端契约对齐）

/** 兑换商品类目（一级 / 二级共用结构）。 */
export interface ItemCategory {
  value: string
  label: string
}

// ⚠️ 下面两套码必须与 backend/internal/model/exchange_category.go 的词表逐字一致。
// 为什么这次全量改过：原先是 creative / eco_bag / stationery / other 这套「前端自造码」，
// 而数据库里存的是 ART / OFFICE / HOME / LIMITED —— 两个词表一个字都不重合，
// categoryLabel('ART') 查不到就回落，后台商品列表于是把 ART、KEYCHAIN 直接印给运营看。
// 谁改词表都要同步改另一边；scripts/check_exchange_categories.py 会比对两端，走散即报红。

/** 兑换商品分类枚举（一级类目）。 */
export const ITEM_CATEGORIES: readonly ItemCategory[] = [
  { value: 'ART', label: '文创周边' },
  { value: 'OFFICE', label: '办公用品' },
  { value: 'HOME', label: '家居生活' },
  { value: 'LIMITED', label: '联名限定' },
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
 * 与后端 ExchangeItem.category_l2 同源（exchange_category.go 的 ExchangeCategoryL2Labels）。 */
export const CATEGORY_L2: CategoryL2Group = {
  ART: [
    { value: 'KEYCHAIN', label: '钥匙扣' },
    { value: 'DIGITAL', label: '数字权益' },
    { value: 'COASTER', label: '杯垫' },
  ],
  OFFICE: [
    { value: 'DESK', label: '桌面收纳' },
    { value: 'DRINKWARE', label: '饮具' },
  ],
  HOME: [
    { value: 'KITCHEN', label: '厨房用具' },
    { value: 'GARDEN', label: '园艺' },
  ],
  LIMITED: [{ value: 'BAG', label: '包袋' }],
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
