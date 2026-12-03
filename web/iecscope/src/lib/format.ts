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
