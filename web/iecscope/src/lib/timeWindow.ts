// 时间窗口与粒度计算工具。
//
// 后端仅保留基础参数校验（interval >= 1m、单页 pageSize 上限），
// 不再按窗口数 × 点位数做规模拦截；前端自动规划用于选择合理窗口，
// 手动模式只校验最小窗口，不阻止大范围查询。
//
// 注意：Go 的 time.ParseDuration 不支持 "d"，所有间隔必须换算成 h/m/s。

export interface IntervalChoice {
  label: string
  ms: number
  go: string
}

// 自动规划统计窗口时的目标窗口数（仅用于选择合适档位，不作为拦截上限）。
const AUTO_PLAN_WINDOWS = 2000
// 自动规划计数粒度时的目标窗口数（仅用于选择合适粒度，不作为拦截上限）。
const AUTO_PLAN_COUNT_WINDOWS = 2000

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

// GRANULARITIES 计数统计时间粒度，小时/天/月/年值与 proto TimeGranularity 一致；
// 季度为前端展示粒度，请求后端时复用月粒度并在前端汇总。
export const GRANULARITIES = [
  { label: '小时', value: 1 },
  { label: '天', value: 2 },
  { label: '月', value: 3 },
  { label: '季度', value: 5 },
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
  ok: boolean
  reason?: string
}

// planStatsInterval 自动选择统计窗口（累计量/模拟量）。
export function planStatsInterval(spanMs: number): IntervalPlan {
  if (spanMs <= 0) {
    return { choice: null, windows: 0, ok: false, reason: '开始时间必须早于结束时间' }
  }
  const choice = pickInterval(spanMs, AUTO_PLAN_WINDOWS, STATS_INTERVALS, true)
  if (!choice) {
    return { choice: null, windows: 0, ok: false, reason: '当前时间范围无法规划统计窗口' }
  }
  return validateStatsIntervalChoice(spanMs, choice.ms)
}

// validateStatsIntervalChoice 校验指定间隔是否满足基础约束（仅要求不小于 1 分钟）。
export function validateStatsIntervalChoice(spanMs: number, intervalMs: number): IntervalPlan {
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
      ok: false,
      reason: '统计窗口不能小于 1 分钟',
    }
  }
  return { choice, windows: windowCount(spanMs, intervalMs), ok: true }
}

export interface GranularityPlan {
  granularity: number
  windows: number
  ok: boolean
  reason?: string
}

export function granularityLabel(value: number): string {
  return GRANULARITIES.find((item) => item.value === value)?.label ?? '未知'
}

// planCountGranularity 自动选择计数统计粒度。
// 月/年粒度按自然月/年窗口统计，这里仅用于自动选择合适粒度，不做规模拦截。
export function planCountGranularity(spanMs: number): GranularityPlan {
  if (spanMs <= 0) {
    return { granularity: 2, windows: 0, ok: false, reason: '开始时间必须早于结束时间' }
  }
  const hourWindows = Math.floor(spanMs / HOUR) + 1
  const dayWindows = Math.floor(spanMs / DAY) + 1
  const candidates: Array<{ g: number; windows: number }> = [
    { g: 1, windows: hourWindows },
    { g: 2, windows: dayWindows },
    { g: 3, windows: dayWindows },
    { g: 4, windows: dayWindows },
  ]
  for (const item of candidates) {
    if (item.windows <= AUTO_PLAN_COUNT_WINDOWS) {
      return { granularity: item.g, windows: item.windows, ok: true }
    }
  }
  const last = candidates[candidates.length - 1]
  return { granularity: last.g, windows: last.windows, ok: true }
}

// validateCountGranularity 校验手动选择的计数统计粒度（仅做基础合法性校验）。
export function validateCountGranularity(spanMs: number, granularity: number): GranularityPlan {
  if (spanMs <= 0) {
    return { granularity, windows: 0, ok: false, reason: '开始时间必须早于结束时间' }
  }
  const hourWindows = Math.floor(spanMs / HOUR) + 1
  const dayWindows = Math.floor(spanMs / DAY) + 1
  const windows = granularity === 1 ? hourWindows : dayWindows
  return { granularity, windows, ok: true }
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
