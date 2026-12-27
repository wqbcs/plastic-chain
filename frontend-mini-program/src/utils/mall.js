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

/** 提交兑换前的门槛：实物必须选自提点，虚拟权益不需要。 */
export function pickupGate({ requiresPickup, hasPickupPoint }) {
  if (!requiresPickup) return 'ok'
  return hasPickupPoint ? 'ok' : 'pickup_required'
}

/** 虚拟权益不需要自提点；其余（合作点位 / 自营）都必须选。 */
export function requiresPickupPoint(supplyType) {
  return String(supplyType || '') !== 'VIRTUAL'
}

/**
 * 无商品图时的占位文案：只取主成分。
 * 非 iOS 是三列网格，每格只有 60 来 px 宽，"95% rPET + 5% 硅胶" 这种全称会挤成三行小字。
 */
export function primaryMaterial(product) {
  const raw = String((product && product.material) || '').split('+')[0].trim()
  return raw || String((product && product.name) || '').slice(0, 6)
}
