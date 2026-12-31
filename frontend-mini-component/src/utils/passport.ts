/**
 * passport.ts - 批次护照「证据状态」的展示推导
 *
 * 为什么单独抽出来：这些徽标是运营判断「这本护照能不能拿去答辩 / 给客户看」的
 * 唯一依据。把「有没有盖章」这类判定散在模板的 v-if 里，改一处漏一处，最后
 * 页面上出现的结论没人能复述。这里每个函数都只回答一个事实，并明确区分
 * 「没有」和「不该有」——两者在屏幕上长得像，在责任上完全不同。
 */

export interface EvidenceBadge {
  /** 语义化 key，用于测试与埋点，不用于展示 */
  key: 'seal' | 'eidas' | 'registry' | 'cert'
  label: string
  /** element-plus tag 的 type */
  type: 'success' | 'info' | 'warning' | 'danger'
  /** 悬停解释：为什么是这个结论 */
  hint: string
}

/** 盖了章的批次状态（后端只在这两个状态下下发 seal_hash） */
const SEALED_STATUSES = ['DONE', 'SHIPPED']

export function sealBadge(passport: { seal_hash?: string; status?: string }): EvidenceBadge {
  const sealed = !!passport.seal_hash
  const finished = SEALED_STATUSES.includes(passport.status || '')

  if (sealed) {
    return {
      key: 'seal',
      label: '已盖章',
      type: 'success',
      hint: '证书印章哈希已随护照下发，消费者扫码可离线验签',
    }
  }
  if (finished) {
    // 完成/发货的批次却拿不到印章，是数据异常而不是「还没到那一步」
    return {
      key: 'seal',
      label: '缺印章',
      type: 'danger',
      hint: '批次已完成但护照没有印章哈希：签发链路可能中断，需重签后再对外',
    }
  }
  return {
    key: 'seal',
    label: '待盖章',
    type: 'info',
    hint: '批次尚未完成，盖章发生在 DONE 之后',
  }
}

export function eidasBadge(passport: { eidas_seal_hash?: string }): EvidenceBadge {
  if (passport.eidas_seal_hash) {
    return {
      key: 'eidas',
      label: 'eIDAS 已加盖',
      type: 'success',
      hint: '已叠加 eIDAS 高级电子印章，可在 EU 侧验签',
    }
  }
  // 「未加盖」不是错误：eIDAS 只在部署配置了印章服务时才有，缺它说明是纯国内部署
  return {
    key: 'eidas',
    label: '无 eIDAS',
    type: 'info',
    hint: '本部署未启用 eIDAS 印章服务，护照仅含国内印章',
  }
}

export function registryBadge(passport: { registry_id?: string }): EvidenceBadge {
  if (passport.registry_id) {
    return {
      key: 'registry',
      label: 'DPP 已注册',
      type: 'success',
      hint: `EU DPP 注册号 ${passport.registry_id}`,
    }
  }
  return {
    key: 'registry',
    label: '未注册 DPP',
    type: 'info',
    hint: '尚未推送到 EU DPP 注册局；对外声明「已注册」前必须完成这一步',
  }
}

export function certBadge(passport: { cert_no?: string; cert_type?: string }): EvidenceBadge {
  if (passport.cert_no) {
    return {
      key: 'cert',
      label: passport.cert_type ? `证书 ${passport.cert_type}` : '有证书',
      type: 'success',
      hint: `证书编号 ${passport.cert_no}`,
    }
  }
  return {
    key: 'cert',
    label: '无证书',
    type: 'info',
    hint: '该批次未挂第三方认证证书',
  }
}

/** 一把把所有徽标按固定顺序给出：顺序稳定，截图对比才不会莫名其妙地变 */
export function evidenceBadges(passport: {
  seal_hash?: string
  status?: string
  eidas_seal_hash?: string
  registry_id?: string
  cert_no?: string
  cert_type?: string
}): EvidenceBadge[] {
  return [
    sealBadge(passport),
    eidasBadge(passport),
    registryBadge(passport),
    certBadge(passport),
  ]
}

/** 离线签名层状态的中文与色调（五态，见 service.SigState*） */
export function signatureText(state?: string): { label: string; type: 'success' | 'info' | 'warning' | 'danger' } {
  switch (state) {
    case 'valid':
      return { label: '签名有效', type: 'success' }
    case 'absent':
      return { label: '无签名（历史数据）', type: 'info' }
    case 'not_configured':
      return { label: '本部署未配密钥', type: 'warning' }
    case 'unknown_kid':
      return { label: '未知密钥 ID', type: 'warning' }
    case 'invalid':
      return { label: '签名无效', type: 'danger' }
    default:
      return { label: '未知', type: 'info' }
  }
}

/** 单层校验结论（seal / eidas / content）。
 *  与后端 VerifyDPP 扁平契约对齐：valid 是该层布尔结论；status 仅 eIDAS 下发
 *  （ok / fail / indeterminate / absent）。indeterminate（没法验）不得标绿，
 *  absent（本就没盖）也不当失败标红，如实区分「没验」和「验不过」。 */
export function layerText(layer?: { valid?: boolean; status?: string }): {
  label: string
  type: 'success' | 'info' | 'warning' | 'danger'
} {
  if (!layer || layer.valid === undefined) return { label: '未返回', type: 'info' }
  if (layer.valid) return { label: '通过', type: 'success' }
  const status = (layer.status || '').toLowerCase()
  if (status === 'absent') return { label: '未应用', type: 'warning' }
  if (status === 'indeterminate') return { label: '不可验', type: 'warning' }
  return { label: '不通过', type: 'danger' }
}

/** 一条合规规则失败项：后台只展示稳定的层与规则 ID 码。
 *  后端 dppval 的 message 是英文诊断文案，规则文案本地化归后端/backlog，前端不直显，
 *  避免把内部英文报错抛给运营人员。 */
export function ruleLabel(rule?: { id?: string; layer?: string }): string {
  if (!rule) return '未知规则'
  const layer = rule.layer || '?'
  const id = rule.id || '?'
  return `[${layer}] ${id}`
}
