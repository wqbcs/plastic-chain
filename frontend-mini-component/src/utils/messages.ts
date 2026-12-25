// 后端业务提示文案本地化：后端 errcode 目前返回英文 message，前端在提示层统一映射为中文。
// 映射不到的英文文案回退为通用中文，避免把内部英文报错直接抛给运营人员。

const BACKEND_MESSAGE_ZH: Record<string, string> = {
  'resource not found': '资源不存在',
  'recognition confidence too low, manual review needed': '识别置信度过低，请人工复核',
  'insufficient stock': '库存不足',
  'insufficient points': '积分不足',
  'pickup code expired': '提货码已过期',
  'authentication required': '请先登录',
  'token expired, please refresh': '登录已过期，请重新登录',
  'invalid token signature': '登录凭证无效',
  'invalid refresh token': '刷新凭证无效',
  'account is frozen': '账号已被冻结',
  'invalid username or password': '用户名或密码错误',
  'access forbidden': '无操作权限',
  'permission denied': '权限不足',
  'admin access required': '需要管理员权限',
  'can only view own recovery point data': '仅可查看本回收点数据',
  'bad request parameter': '请求参数有误',
  'missing required parameter': '缺少必填参数',
  'invite code is invalid or expired': '邀请码无效或已过期',
  'cannot use your own invite code': '不能使用自己的邀请码',
  'verification code has expired, please resubmit': '核验码已过期，请重新提交',
  'order has already been verified or rejected': '订单已核验或已驳回',
  'verification code is invalid': '核验码无效',
  'production batch not found': '批次不存在',
  'invalid batch status transition': '批次状态不允许该操作',
  'certificate not found': '证书不存在',
  'operator not bound to a processing shop': '当前账号尚未绑定加工坊',
  'invalid or missing api key': '接口密钥无效或缺失',
  'invalid or expired share token': '分享链接无效或已过期',
  'database error': '系统繁忙，请稍后再试',
  'AI service error': 'AI 识别服务异常',
  'message queue error': '消息队列异常',
  'internal error': '系统繁忙，请稍后再试',
  'refresh failed': '登录状态已失效，请重新登录',
  // 后台处理器常见英文报错
  'failed to compute carbon summary': '碳减排汇总计算失败',
  'failed to load dispatch board': '调度看板加载失败',
  'failed to list dispatch tasks': '派单列表加载失败',
  'failed to build dashboard snapshot': '看板快照加载失败',
  'failed to list recovery points': '回收点列表加载失败',
  'failed to list configs': '配置列表加载失败',
  'failed to list items': '商品列表加载失败',
  'failed to list orders': '订单列表加载失败',
  'failed to list recycling orders': '核验订单列表加载失败',
  'failed to list organizations': '组织列表加载失败',
  'failed to list contests': '赛事列表加载失败',
  'failed to list notifications': '通知列表加载失败',
  'broadcast failed': '群发失败',
  'unknown event_type': '未知通知类型',
  'invalid request body': '请求内容有误',
  'missing value': '缺少参数值',
  'item not found': '商品不存在',
  'passport not found': '溯源凭证不存在',
  'invalid body': '请求内容有误',
}

function hasCJK(text: string): boolean {
  return /[一-鿿]/.test(text)
}

/** 把后端原始 message 本地化：命中映射用中文；已是中文原样返回；其余英文回退通用提示。 */
export function localizeMessage(raw?: string | null): string {
  const msg = (raw || '').trim()
  if (!msg) return '操作失败，请稍后再试'
  if (BACKEND_MESSAGE_ZH[msg.toLowerCase()]) return BACKEND_MESSAGE_ZH[msg.toLowerCase()]
  if (hasCJK(msg)) return msg
  return '操作失败，请稍后再试'
}
