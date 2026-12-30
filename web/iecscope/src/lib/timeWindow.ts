// 时间窗口与粒度计算工具。
//
// 与 app/iecscope 后端契约保持一致：
// - 曲线降采样：interval >= 1s，单页 pageSize <= 10000，前端按游标分页拉取完整曲线；
// - 累计量/模拟量统计：interval >= 1m，窗口数 <= 2000，
//   点位级还要求 窗口数 × 点位数 <= 20000；
// - 计数统计：小时/天窗口 <= 2000，月/年按天展开 <= 3660，
//   按点位分组时 窗口数 × 点位数 <= 20000。
//
// 注意：Go 的 time.ParseDuration 不支持 "d"，所有间隔必须换算成 h/m/s。

export interface IntervalChoice {
  label: string
  ms: number
  go: string
}

// 与后端 scope.go 常量保持一致，避免两边上限漂移。
export const STATS_MAX_WINDOWS = 2000
export const STATS_MAX_SAMPLES = 20000

const SECOND = 1000
const MINUTE = 60 * SECOND
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

// SERIES_INTERVALS 曲线降采样可选窗口，按升序排列。
export const SERIES_INTERVALS: IntervalChoice[] = [
  { label: '1 秒', ms: 1 * SECOND, go: '1s' },
  { label: '5 秒', ms: 5 * SECOND, go: '5s' },
  { label: '10 秒', ms: 10 * SECOND, go: '10s' },
  { label: '30 秒', ms: 30 * SECOND, go: '30s' },
  { label: '1 分钟', ms: 1 * MINUTE, go: '1m' },
  { label: '5 分钟', ms: 5 * MINUTE, go: '5m' },
  { label: '15 分钟', ms: 15 * MINUTE, go: '15m' },
  { label: '30 分钟', ms: 30 * MINUTE, go: '30m' },
  { label: '1 小时', ms: 1 * HOUR, go: '1h' },
  { label: '2 小时', ms: 2 * HOUR, go: '2h' },
  { label: '6 小时', ms: 6 * HOUR, go: '6h' },
  { label: '12 小时', ms: 12 * HOUR, go: '12h' },
  { label: '1 天', ms: 1 * DAY, go: '24h' },
  { label: '7 天', ms: 7 * DAY, go: '168h' },
  { label: '30 天', ms: 30 * DAY, go: '720h' },
]

// STATS_INTERVALS 统计接口可选窗口，沿用曲线降采样档位（最小 1 分钟）。
export const STATS_INTERVALS: IntervalChoice[] = SERIES_INTERVALS.filter(
  (item) => item.ms >= MINUTE,
)

// ACTIVITY_WINDOWS 类型统计活跃判定窗口选项（相对当前时间）。
export const ACTIVITY_WINDOWS: IntervalChoice[] = [
  { label: '1 分钟', ms: 1 * MINUTE, go: '1m' },
  { label: '5 分钟', ms: 5 * MINUTE, go: '5m' },
  { label: '15 分钟', ms: 15 * MINUTE, go: '15m' },
  { label: '1 小时', ms: 1 * HOUR, go: '1h' },
]

// GRANULARITIES 计数统计时间粒度，值与 proto TimeGranularity 一致。
export const GRANULARITIES = [
  { label: '小时', value: 1 },
  { label: '天', value: 2 },
  { label: '月', value: 3 },
  { label: '年', value: 4 },
] as const

export function intervalLabel(ms: number): string {
  const found = SERIES_INTERVALS.find((item) => item.ms === ms)
  if (found) return found.label
  if (ms >= DAY) return `${Math.round(ms / DAY)} 天`
  if (ms >= HOUR) return `${Math.round(ms / HOUR)} 小时`
  return `${Math.round(ms / MINUTE)} 分钟`
}

export function intervalByGo(go: string): IntervalChoice | undefined {
  return [...SERIES_INTERVALS].find((item) => item.go === go)
}

// windowCount 计算时间范围内的窗口数，与后端 countWindows 口径一致（+1）。
export function windowCount(spanMs: number, intervalMs: number): number {
  if (spanMs <= 0 || intervalMs <= 0) return 0
  return Math.floor(spanMs / intervalMs) + 1
}

// pickInterval 选择满足窗口上限的最小间隔。
// allowExtend=true 时，若内置档位不够大会自动按小时向上扩展（曲线场景）。
export function pickInterval(
  spanMs: number,
  maxWindows: number,
  choices: IntervalChoice[],
  allowExtend = false,
): IntervalChoice | null {
  if (spanMs <= 0) return null
  const need = Math.max(1, Math.ceil(spanMs / Math.max(1, maxWindows - 1)))
  const found = choices.find((item) => item.ms >= need)
  if (found) return found
  if (!allowExtend) return null
  const ms = Math.ceil(need / HOUR) * HOUR
  return { label: intervalLabel(ms), ms, go: `${Math.round(ms / HOUR)}h` }
}

export interface SeriesDownsamplePlan {
  interval: IntervalChoice
  windows: number
}

// planSeriesDownsample 为曲线自动降采样选择窗口。
// targetWindows 控制自动模式的目标渲染点数；手动模式不受总窗口数限制，由前端游标分页拉取。
export function planSeriesDownsample(spanMs: number, targetWindows = 2000): SeriesDownsamplePlan | null {
  const choice = pickInterval(spanMs, targetWindows, SERIES_INTERVALS, true)
  if (!choice) return null
  return { interval: choice, windows: windowCount(spanMs, choice.ms) }
}

export interface IntervalPlan {
  choice: IntervalChoice | null
  windows: number
  limit: number
  ok: boolean
  reason?: string
}

function intervalLimit(pointCount: number, requirePoint: boolean): number {
  if (!requirePoint || pointCount <= 0) return STATS_MAX_WINDOWS
  return Math.max(1, Math.min(STATS_MAX_WINDOWS, Math.floor(STATS_MAX_SAMPLES / pointCount)))
}

// planStatsInterval 自动选择统计窗口（累计量/模拟量）。
export function planStatsInterval(
  spanMs: number,
  pointCount: number,
  requirePoint: boolean,
): IntervalPlan {
  if (spanMs <= 0) {
    return { choice: null, windows: 0, limit: 0, ok: false, reason: '开始时间必须早于结束时间' }
  }
  const limit = intervalLimit(pointCount, requirePoint)
  // 点位级范围查询（未指定 pointIds）无法在前端得知点位数，后端按实际点位数校验
  // 窗口数 × 点位数 ≤ 20000；自动规划可能给出会被后端拒绝的小窗口，要求先切手动窗口。
  if (requirePoint && pointCount <= 0) {
    return {
      choice: null,
      windows: 0,
      limit,
      ok: false,
      reason: '按场站/链路/设备/业务类型范围统计点位级数据时无法预知点位数，请切换为手动统计窗口，或指定最多 200 个点位 ID',
    }
  }
  const choice = pickInterval(spanMs, limit, STATS_INTERVALS, true)
  if (!choice) {
    return { choice: null, windows: 0, limit, ok: false, reason: '当前时间范围无法规划统计窗口' }
  }
  return validateStatsIntervalChoice(spanMs, choice.ms, pointCount, requirePoint)
}

// validateStatsIntervalChoice 校验指定间隔是否满足后端约束。
export function validateStatsIntervalChoice(
  spanMs: number,
  intervalMs: number,
  pointCount: number,
  requirePoint: boolean,
): IntervalPlan {
  const limit = intervalLimit(pointCount, requirePoint)
  // 自动规划超出内置档位时会按小时向上扩展，这里补出展示与请求用的 choice。
  const choice: IntervalChoice = SERIES_INTERVALS.find((item) => item.ms === intervalMs) ?? {
    label: intervalLabel(intervalMs),
    ms: intervalMs,
    go: `${Math.round(intervalMs / HOUR)}h`,
  }
  if (intervalMs < MINUTE) {
    return {
      choice,
      windows: windowCount(spanMs, intervalMs),
      limit,
      ok: false,
      reason: '统计窗口不能小于 1 分钟',
    }
  }
  const windows = windowCount(spanMs, intervalMs)
  if (windows > STATS_MAX_WINDOWS) {
    return {
      choice,
      windows,
      limit,
      ok: false,
      reason: `按当前窗口会产生 ${windows} 个窗口，超过接口上限 ${STATS_MAX_WINDOWS}，请调大窗口或缩小时间范围`,
    }
  }
  if (requirePoint && pointCount > 0 && windows * pointCount > STATS_MAX_SAMPLES) {
    return {
      choice,
      windows,
      limit,
      ok: false,
      reason: `窗口数 × 点位数 = ${windows} × ${pointCount} = ${windows * pointCount}，超过上限 ${STATS_MAX_SAMPLES}，请调大窗口、减少点位或缩小范围`,
    }
  }
  return { choice, windows, limit, ok: true }
}

export interface GranularityPlan {
  granularity: number
  windows: number
  limit: number
  ok: boolean
  reason?: string
}

export function granularityLabel(value: number): string {
  return GRANULARITIES.find((item) => item.value === value)?.label ?? '未知'
}

// planCountGranularity 自动选择计数统计粒度。
// 月/年粒度后端按天窗口展开，因此窗口数统一按天估算。
export function planCountGranularity(
  spanMs: number,
  pointCount: number,
  requirePoint: boolean,
): GranularityPlan {
  if (spanMs <= 0) {
    return { granularity: 2, windows: 0, limit: 0, ok: false, reason: '开始时间必须早于结束时间' }
  }
  const hourWindows = Math.floor(spanMs / HOUR) + 1
  const dayWindows = Math.floor(spanMs / DAY) + 1
  const candidates: Array<{ g: number; windows: number; limit: number }> = [
    { g: 1, windows: hourWindows, limit: STATS_MAX_WINDOWS },
    { g: 2, windows: dayWindows, limit: STATS_MAX_WINDOWS },
    { g: 3, windows: dayWindows, limit: 3660 },
    { g: 4, windows: dayWindows, limit: 3660 },
  ]
  for (const item of candidates) {
    if (item.windows > item.limit) continue
    if (requirePoint && pointCount > 0 && item.windows * pointCount > STATS_MAX_SAMPLES) continue
    return { granularity: item.g, windows: item.windows, limit: item.limit, ok: true }
  }
  const last = candidates[candidates.length - 1]
  let reason = ''
  if (last.windows > last.limit) {
    reason = `时间跨度约 ${last.windows} 天，超过计数统计最大 ${last.limit} 天窗口，请缩小范围`
  } else if (requirePoint && pointCount > 0) {
    reason = `窗口数 × 点位数 = ${last.windows} × ${pointCount} = ${last.windows * pointCount}，超过上限 ${STATS_MAX_SAMPLES}，请减少点位或缩小时间范围`
  } else {
    reason = '当前时间范围超过计数统计上限，请缩小范围'
  }
  return { granularity: last.g, windows: last.windows, limit: last.limit, ok: false, reason }
}

// validateCountGranularity 校验手动选择的计数统计粒度。
export function validateCountGranularity(
  spanMs: number,
  granularity: number,
  pointCount: number,
  requirePoint: boolean,
): GranularityPlan {
  const hourWindows = Math.floor(spanMs / HOUR) + 1
  const dayWindows = Math.floor(spanMs / DAY) + 1
  const windows = granularity === 1 ? hourWindows : dayWindows
  const limit = granularity === 1 || granularity === 2 ? STATS_MAX_WINDOWS : 3660
  if (windows > limit) {
    return {
      granularity,
      windows,
      limit,
      ok: false,
      reason: `按${granularityLabel(granularity)}粒度会产生 ${windows} 个窗口，超过上限 ${limit}，请调大粒度或缩小范围`,
    }
  }
  if (requirePoint && pointCount > 0 && windows * pointCount > STATS_MAX_SAMPLES) {
    return {
      granularity,
      windows,
      limit,
      ok: false,
      reason: `窗口数 × 点位数 = ${windows} × ${pointCount} = ${windows * pointCount}，超过上限 ${STATS_MAX_SAMPLES}，请减少点位或调大粒度`,
    }
  }
  return { granularity, windows, limit, ok: true }
}

// parseTsMs 解析后端时间文本为毫秒时间戳。
// 兼容微秒精度（截断到毫秒）与空格分隔的时间格式（Safari 兼容处理）。
export function parseTsMs(ts: string): number {
  if (!ts) return NaN
  const normalized = ts.replace(' ', 'T').replace(/(\.\d{3})\d+$/, '$1')
  return new Date(normalized).getTime()
}

// formatSpan 人类可读的时间跨度。
export function formatSpan(spanMs: number): string {
  if (spanMs <= 0) return '-'
  if (spanMs >= DAY) return `${(spanMs / DAY).toFixed(spanMs % DAY === 0 ? 0 : 1)} 天`
  if (spanMs >= HOUR) return `${(spanMs / HOUR).toFixed(spanMs % HOUR === 0 ? 0 : 1)} 小时`
  return `${Math.max(1, Math.round(spanMs / MINUTE))} 分钟`
}
