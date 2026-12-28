export function toGatewayTime(value: string): string {
  if (!value) return ''
  const normalized = value.replace('T', ' ')
  return normalized.length === 16 ? `${normalized}:00` : normalized
}

/**
 * 管理类时间展示：关系库/任务元数据接口可能返回微秒时间（如 2026-12-22 11:13:42.567938），
 * 前端展示统一裁剪到秒级 yyyy-MM-dd HH:mm:ss，不修改接口原始值。
 * 时序库 ts 等需要原精度的时间字段不走此函数，继续使用后端原始字符串。
 */
export function formatDisplayTime(value?: string | number | null, fallback = '-'): string {
  if (value === null || value === undefined) return fallback
  const text = String(value).trim()
  if (!text) return fallback
  const normalized = text.replace('T', ' ')
  const match = normalized.match(/^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?$/)
  return match ? match[1] : normalized
}

export function nowGatewayTime(): string {
  return formatGatewayTime(new Date())
}

export function formatGatewayTime(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

export function hoursAgoGateway(hours: number): string {
  return formatGatewayTime(new Date(Date.now() - hours * 3600_000))
}

// 返回今天 00:00:00（当天开始）
export function todayStartGateway(): string {
  const now = new Date()
  now.setHours(0, 0, 0, 0)
  return formatGatewayTime(now)
}

// 返回今天 23:59:59（当天结束）
export function todayEndGateway(): string {
  const now = new Date()
  now.setHours(23, 59, 59, 999)
  return formatGatewayTime(now)
}

// 返回今天 00:00（datetime-local 格式，用于前端 input）
export function todayStartLocal(): string {
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}T00:00`
}

// 返回今天 23:59（datetime-local 格式，用于前端 input）
export function todayEndLocal(): string {
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}T23:59`
}

export const UNASSIGNED_CODE = '__unassigned__'

// 未分配保留值统一展示为「未分配」，其他空值按 fallback 展示。
export function displayUnassigned(value?: string, fallback = '-'): string {
  if (!value) return fallback
  return value === UNASSIGNED_CODE ? '未分配' : value
}

// 详情 JSON 展示：将 deviceId / businessType 的未分配保留值转为中文，不修改原始响应对象。
export function formatDetailForDisplay(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(formatDetailForDisplay)
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {}
    for (const [key, val] of Object.entries(value as Record<string, unknown>)) {
      if ((key === 'deviceId' || key === 'businessType') && val === UNASSIGNED_CODE) {
        out[key] = '未分配'
      } else {
        out[key] = formatDetailForDisplay(val)
      }
    }
    return out
  }
  return value
}

export function formatNumber(value: number | string | null | undefined): string {
  const num = typeof value === 'number' ? value : Number(value ?? 0)
  if (!Number.isFinite(num)) return '-'
  if (Number.isInteger(num)) return num.toLocaleString('zh-CN')
  return num.toLocaleString('zh-CN', { maximumFractionDigits: 4 })
}

export function shortId(value: string, max = 28): string {
  if (!value) return '-'
  return value.length <= max ? value : `${value.slice(0, max - 1)}…`
}

// 任务/耗时展示：毫秒 / 秒 / 分秒，方便直接阅读，无需人工换算。
export function formatDurationMs(value: number | string | null | undefined): string {
  const ms = Number(value ?? 0)
  if (!Number.isFinite(ms) || ms < 0) return '-'
  if (ms < 1000) return `${Math.round(ms)} ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)} 秒`
  const minutes = Math.floor(ms / 60_000)
  const seconds = (ms % 60_000) / 1000
  return `${minutes} 分 ${seconds.toFixed(1)} 秒`
}

// 滚动耗时展示：不足 1 小时展示 mm:ss，超过 1 小时展示 hh:mm:ss。
export function formatElapsedClock(ms: number | null | undefined): string {
  const value = Number(ms ?? 0)
  if (!Number.isFinite(value) || value < 0) return '00:00'
  const totalSeconds = Math.floor(value / 1000)
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  if (hours > 0) return `${pad(hours)}:${pad(minutes)}:${pad(seconds)}`
  return `${pad(minutes)}:${pad(seconds)}`
}

// 任务进度百分比：总量未知或非法时返回 null，避免除零与超过 100%。
export function computeProgressPercent(
  done: number | string | null | undefined,
  total: number | string | null | undefined,
): number | null {
  const doneNum = Number(done ?? 0)
  const totalNum = Number(total ?? 0)
  if (!Number.isFinite(doneNum) || !Number.isFinite(totalNum) || totalNum <= 0) return null
  if (doneNum <= 0) return 0
  if (doneNum >= totalNum) return 100
  // 未完成时向下取 0.1，避免四舍五入后提前显示 100%。
  return Math.max(0, Math.min(99.9, Math.floor((doneNum / totalNum) * 1000) / 10))
}

export function formatProgressPercent(percent: number | null | undefined): string {
  if (percent === null || percent === undefined || !Number.isFinite(percent)) return '-'
  const clamped = Math.min(100, Math.max(0, percent))
  if (clamped <= 0) return '0%'
  if (clamped >= 100) return '100%'
  const truncated = Math.floor(clamped * 10) / 10
  if (truncated <= 0) return '<0.1%'
  return `${Number.isInteger(truncated) ? truncated : truncated.toFixed(1)}%`
}
