export function toGatewayTime(value: string): string {
  if (!value) return ''
  const normalized = value.replace('T', ' ')
  return normalized.length === 16 ? `${normalized}:00` : normalized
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
