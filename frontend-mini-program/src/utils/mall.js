/**
 * 积分商城的判定规则，从 Mall.vue 里抽出来单独测。
 *
 * 为什么不在页面里直接写 if：原来 Mall.test.js 的四条用例全是
 * 「const product = {stock: 10}; expect(product.stock).toBeGreaterThan(0)」这种
 * 断言自己造常量的写法 —— 页面逻辑怎么改它都是绿的，属于纯装饰性测试。
 * 判定一旦抽成纯函数，用例才真的能拦住回归。
 */

/** 进入商品详情前的门槛。顺序固定：先看登录，再看积分。 */
export function redeemGate({ loggedIn, balance, requiredPoints }) {
  // 未登录时缓存里没有 user，积分算出来是 0；先比积分会把「没登录」说成「积分不足」。
  if (!loggedIn) return 'login'
  if (Number(requiredPoints) > Number(balance || 0)) return 'points'
  return 'ok'
}

/**
 * 积分不够时还差多少分，够则返回 0。
 *
 * 为什么要有：商城页把「260 分」和「当前 90 分」并排放在同一张卡里，按钮却和
 * 兑得起的那几件长得一模一样（实心主色「立即兑换」），点下去只弹一句「积分不足」。
 * 用户被拒一次才知道差多少。提前把差额印在按钮上，才算把账说清楚。
 */
export function pointsShortfall(requiredPoints, balance) {
  const need = Math.max(0, Math.ceil(Number(requiredPoints) || 0))
  const have = Math.max(0, Math.floor(Number(balance) || 0))
  return need > have ? need - have : 0
}

/**
 * 「还要投几趟」：差额 ÷ 一趟到账分，向上取整。
 *
 * 为什么是趟数而不是分数：外部审美判「差 170 分是死路，不是状态」——只报差距、
 * 不指路，学生看完只知道「你不够」，不知道下一步该干什么。把差额翻译成他熟悉
 * 的动作单位（一趟投递），这个数才变成能用的。
 *
 * perTripPoints 由后端 `/recycling-orders/preview` 现算（不在这里写死 10 分/kg）：
 * 积分公式带碳加成，写死就会和真实到账越飘越远。拿不到分值或非正数时返回 0，
 * 调用方退回不带趟数的文案——宁可少说一句，也不编一个假精度。
 */
export function tripsToAfford(shortfall, perTripPoints) {
  const gap = Number(shortfall)
  const per = Number(perTripPoints)
  if (!Number.isFinite(gap) || gap <= 0) return 0
  if (!Number.isFinite(per) || per <= 0) return 0
  return Math.ceil(gap / per)
}

/** 提交兑换前的门槛：实物必须选自提点，虚拟权益不需要。 */export function pickupGate({ requiresPickup, hasPickupPoint }) {
  if (!requiresPickup) return 'ok'
  return hasPickupPoint ? 'ok' : 'pickup_required'
}

/** 虚拟权益不需要自提点；其余（合作点位 / 自营）都必须选。 */
export function requiresPickupPoint(supplyType) {
  return String(supplyType || '') !== 'VIRTUAL'
}

/**
 * 兑换请求里的 pickup_point_id。
 *
 * 后端按 supply_type 判守卫（mall_handler.go:157）：VIRTUAL 允许 0，
 * 实物不传会 400。前端**不能**为了凑字段塞假点位——历史 bug 就是这么来的。
 * 虚拟商品即便用户之前选过点，也传 0，避免订单挂上一个无意义的自提点。
 */
export function pickupPointIdFor(supplyType, selectedPoint) {
  if (!requiresPickupPoint(supplyType)) return 0
  const id = selectedPoint && selectedPoint.id
  return typeof id === 'number' || typeof id === 'string' ? Number(id) || 0 : 0
}

/**
 * 商品栅格列数：按可用宽度算，不按机型猜。
 *
 * 旧实现 `isIOS ? 2 : 3` 在 390 宽的安卓/桌面 H5 上会排出 3~4 列，
 * 每格只剩 100 出头，商品名竖着折行、「立即兑换」被压成两行。
 * 一列至少 150px 才放得下「4 字名称 + 积分 + 按钮」。
 */
export function gridColumnsFor(width, { minCell = 150, chrome = 44, min = 2, max = 4 } = {}) {
  const usable = Math.max(0, Number(width) || 0) - chrome
  const cols = Math.floor(usable / minCell)
  if (!Number.isFinite(cols)) return min
  return Math.min(max, Math.max(min, cols))
}

/**
 * 无商品图时的占位文案：只取主成分。
 * 栅格在手机上通常是两列（每格约 160px），"95% rPET + 5% 硅胶" 这种全称会挤成三行小字。
 */
export function primaryMaterial(product) {
  const raw = String((product && product.material) || '').split('+')[0].trim()
  return raw || String((product && product.name) || '').slice(0, 6)
}
/**
 * isSampleItem — 这件商品是不是演示/示例数据。
 *
 * 判据只看 data_source（后端 exchange_items.data_source，00010 落列），
 * **不看名字前缀**：名字是运营文案，改一次名就失去标记；
 * 反过来「[演示] 」这种前缀印在商品名上，商城在用户眼里就是假的。
 */
export function isSampleItem(item) {
  return !!(item && item.data_source === 'DEMO')
}
/**
 * categoryText — 商品详情的「品类」一栏该显示什么。
 *
 * 原先是 `detailProduct.category_l2 || detailProduct.category`，直接把库里的
 * ART / KEYCHAIN 这类原始码印给用户——用户读的是代码，不是品类。
 *
 * 现在优先用后端 AfterFind 派生的中文名（category_l2_label / category_label，
 * 词表在 backend/internal/model/exchange_category.go）。两个 label 都缺时
 * （老接口、缓存里的旧结构）才回落原始码：宁可露出码，也不编一个假的品类名。
 */
export function categoryText(product) {
  const p = product || {}
  const l2 = String(p.category_l2_label || '').trim()
  if (l2) return l2
  const l1 = String(p.category_label || '').trim()
  if (l1) return l1
  const rawL2 = String(p.category_l2 || '').trim()
  if (rawL2) return rawL2
  return String(p.category || '').trim()
}
