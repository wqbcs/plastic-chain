// 后台表格里的「哨兵值」展示规则。
//
// 背景：库里几个外键用 0 表示「没有指向任何记录」，而 0 是个合法的 uint64，
// 于是每个表格都老老实实把 0 印出来——核验审核页「回收点 0」、改派审计页
// 「操作员 0」。运营看到的是数字，不是含义。
//
// 这些转换放 utils 而不是留在 SFC 里，是因为它们有明确的输入输出、值得被测试；
// 写在模板里就只剩「跑起来点一眼」这一种验证方式。

/** 核验审核页的「回收点」列：0 = 投递时没选点位，不是某个叫 0 的点位。 */
export function recoveryPointText(row: { recovery_point_id?: number | string; point_name?: string } | null): string {
  if (!row) return '-'
  const id = Number(row.recovery_point_id || 0)
  if (!Number.isFinite(id) || id <= 0) return '未绑定点位'
  return row.point_name || `#${id}`
}

/** 改派审计页的「操作员」列：0 = 系统自动指派，人工改派才写过管理员 id。 */
export function dispatchOperatorText(row: { operator_id?: number | string } | null): string {
  const id = Number((row && row.operator_id) || 0)
  if (!Number.isFinite(id) || id <= 0) return '系统自动'
  return `管理员 #${id}`
}
