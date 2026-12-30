export interface ParsedPointAddress {
  linkId: string
  coa: string
  ioa: string
}

export interface PointAddressCheck {
  /** point_id 解析结果；为空或格式非法时为 null */
  parsed: ParsedPointAddress | null
  relationCoa: string
  relationIoa: string
  /** point_id 非空但不是 <linkId>_<coa>_<ioa> 格式 */
  invalidFormat: boolean
  /** point_id 可解析且与关系库 coa/ioa 不一致 */
  mismatch: boolean
}

/** 解析点位 ID：<linkId>_<coa>_<ioa>（linkId 不含下划线，coa/ioa 为十进制）。 */
export function parsePointAddress(pointId?: string): ParsedPointAddress | null {
  const text = String(pointId ?? '').trim()
  if (!text) return null
  const parts = text.split('_')
  if (parts.length !== 3) return null
  const [linkId, coa, ioa] = parts
  if (!linkId || !/^\d+$/.test(coa) || !/^\d+$/.test(ioa)) return null
  return { linkId, coa, ioa }
}

/** 校验关系库 coa/ioa 是否与点位 ID 中编码的地址一致。 */
export function checkPointAddress(pointId?: string, coa?: number, ioa?: number): PointAddressCheck {
  const parsed = parsePointAddress(pointId)
  const relationCoa = coa === undefined || coa === null ? '' : String(coa)
  const relationIoa = ioa === undefined || ioa === null ? '' : String(ioa)
  const hasPointId = String(pointId ?? '').trim() !== ''
  const comparable = relationCoa !== '' && relationIoa !== ''
  return {
    parsed,
    relationCoa,
    relationIoa,
    invalidFormat: hasPointId && !parsed,
    mismatch: !!parsed && comparable && (parsed.coa !== relationCoa || parsed.ioa !== relationIoa),
  }
}

export function pointAddressIssue(check: PointAddressCheck): string {
  if (check.invalidFormat) return '点位ID格式异常'
  if (check.mismatch) return '地址不一致'
  return ''
}

export function pointAddressTooltip(check: PointAddressCheck): string {
  if (check.invalidFormat) {
    return '点位ID 应为 <linkId>_<coa>_<ioa> 格式'
  }
  if (check.mismatch) {
    return `关系库 COA=${check.relationCoa}、IOA=${check.relationIoa}；点位ID 中 COA=${check.parsed?.coa}、IOA=${check.parsed?.ioa}`
  }
  return ''
}

export function pointAddressDescription(check: PointAddressCheck): string {
  if (check.invalidFormat) {
    return '点位ID 应为 <linkId>_<coa>_<ioa> 格式，当前值无法解析出 COA / IOA。'
  }
  return `关系库 COA=${check.relationCoa}、IOA=${check.relationIoa}；点位ID 中 COA=${check.parsed?.coa}、IOA=${check.parsed?.ioa}。`
}
