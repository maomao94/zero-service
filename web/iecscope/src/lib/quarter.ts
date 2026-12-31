import type { CountSample } from '../types'

/** 前端专有季度粒度编号，不与后端 TimeGranularity 契约冲突；请求后端时复用月粒度。 */
export const QUARTER_GRANULARITY = 5

/** 季度粒度请求后端时使用的月粒度编号。 */
const QUARTER_BACKEND_GRANULARITY = 3

export function isQuarterGranularity(value: number): boolean {
  return value === QUARTER_GRANULARITY
}

export function backendGranularityFor(value: number): number {
  return isQuarterGranularity(value) ? QUARTER_BACKEND_GRANULARITY : value
}

export interface QuarterBucket {
  ts: string
  bucket: string
}

/** 把月粒度时间桶起点映射到所属自然季度起点与标签（如 2026-Q1）。 */
export function quarterBucket(ts: string): QuarterBucket | null {
  const match = /^(\d{4})-(\d{2})/.exec(ts)
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[2])
  if (!year || month < 1 || month > 12) return null
  const quarter = Math.floor((month - 1) / 3) + 1
  const startMonth = (quarter - 1) * 3 + 1
  return {
    ts: `${year}-${String(startMonth).padStart(2, '0')}-01 00:00:00`,
    bucket: `${year}-Q${quarter}`,
  }
}

/** 将后端返回的月粒度计数样本汇总为季度样本，按分组维度分别求和。 */
export function aggregateCountSamplesToQuarter(samples: CountSample[]): CountSample[] {
  const merged = new Map<string, CountSample>()
  for (const sample of samples) {
    const quarter = quarterBucket(sample.ts)
    if (!quarter) continue
    const groupKey = [sample.stationId, sample.linkId, sample.pointId, sample.deviceId].join('\u0000')
    const key = `${quarter.ts}\u0000${groupKey}`
    const count = Number(sample.count) || 0
    const existing = merged.get(key)
    if (existing) {
      existing.count += count
      continue
    }
    merged.set(key, { ...sample, ts: quarter.ts, bucket: quarter.bucket, count })
  }
  return [...merged.values()].sort(
    (a, b) =>
      a.ts.localeCompare(b.ts) ||
      a.stationId.localeCompare(b.stationId) ||
      a.linkId.localeCompare(b.linkId) ||
      a.pointId.localeCompare(b.pointId) ||
      a.deviceId.localeCompare(b.deviceId),
  )
}
