// 服务管理（Docker 运行节点）相关类型与纯格式化工具。
// 与 app/podengine/podengine.proto 契约字段保持一致，供列表页与详情视图共用。

export interface PodNode {
  name: string
  host: string
  isLocal: boolean
  available: boolean
  error: string
  containerCount: number | string
  runningCount: number | string
}

export interface PortBinding {
  hostIp: string
  hostPort: number
  containerPort: number
  protocol: string
}

export interface MountItem {
  type: string
  source: string
  target: string
  readOnly: boolean
}

export interface PodItem {
  id: string
  name: string
  node: string
  phase: string | number
  createTime: string
  image: string
  imageId: string
  command: string
  ports?: PortBinding[]
  labels?: Record<string, string>
  state: string
  status: string
  networkMode: string
  mounts?: MountItem[]
  exitCode: number
  stats?: ContainerStats
}

export interface ContainerState {
  running: boolean
  terminated: boolean
  waiting: boolean
  oomKilled: boolean
  reason: string
  message: string
  startedTime: string
  finishedTime: string
  exitCode: number
}

export interface ContainerDetail {
  id: string
  name: string
  image: string
  imageId: string
  command: string
  entrypoint?: string[]
  args?: string[]
  state?: ContainerState
  ports?: PortBinding[]
  env?: Record<string, string>
  resources?: Record<string, string>
  mounts?: MountItem[]
  ipAddress: string
  gateway: string
  restartCount: number
}

export interface PodDetail {
  id: string
  name: string
  node: string
  phase: string | number
  state?: string
  status?: string
  image?: string
  imageId?: string
  restartPolicy?: string
  containers?: ContainerDetail[]
  labels?: Record<string, string>
  networkMode: string
  networkName?: string
  creationTime: string
  startTime: string
  finishedTime?: string
}

export interface ContainerStats {
  containerId: string
  containerName: string
  cpuUsagePercent: number
  cpuUsageTotal: number | string
  memoryUsage: number | string
  memoryLimit: number | string
  memoryUsagePercent: number
  networkRxBytes: number | string
  networkTxBytes: number | string
  storageReadBytes: number | string
  storageWriteBytes: number | string
  timestamp: string
}

export interface ImageItem {
  id: string
  references?: string[]
  digests?: string[]
  size: number | string
  containers?: number | string
  dangling?: boolean
  createdAt: string
  labels?: Record<string, string>
}

export type DeleteTarget =
  | { kind: 'pod'; record: PodItem }
  | { kind: 'image'; record: ImageItem }

export const PHASE_ORDER = [
  'POD_PHASE_UNKNOWN',
  'POD_PHASE_PENDING',
  'POD_PHASE_RUNNING',
  'POD_PHASE_STOPPED',
  'POD_PHASE_FAILED',
  'POD_PHASE_PAUSED',
]

export const PHASE_META: Record<string, { label: string; color: string }> = {
  POD_PHASE_UNKNOWN: { label: '未知', color: 'default' },
  POD_PHASE_PENDING: { label: '等待中', color: 'gold' },
  POD_PHASE_RUNNING: { label: '运行中', color: 'green' },
  POD_PHASE_FAILED: { label: '异常', color: 'red' },
  POD_PHASE_STOPPED: { label: '已停止', color: 'default' },
  POD_PHASE_PAUSED: { label: '已暂停', color: 'orange' },
}

export function phaseName(raw: string | number | undefined): string {
  const value = String(raw ?? '')
  if (value.startsWith('POD_PHASE_')) return value
  const index = Number(value)
  return PHASE_ORDER[index] ?? 'POD_PHASE_UNKNOWN'
}

export function phaseMeta(raw: string | number | undefined) {
  const name = phaseName(raw)
  return { name, ...(PHASE_META[name] ?? PHASE_META.POD_PHASE_UNKNOWN) }
}

export const STATE_OPTIONS = [
  { label: '运行中', value: 'running' },
  { label: '已停止', value: 'exited' },
  { label: '已创建', value: 'created' },
  { label: '已暂停', value: 'paused' },
  { label: '重启中', value: 'restarting' },
  { label: '已失联', value: 'dead' },
]

export function canStart(state: string) {
  return state === 'created' || state === 'exited' || state === 'dead'
}

export function canStop(state: string) {
  return state === 'running' || state === 'paused'
}

export function canRestart(state: string) {
  return state !== 'removing' && state !== ''
}

export function nodeLabel(node: PodNode): string {
  const suffix = node.isLocal ? '（本机）' : ''
  if (!node.available) return `${node.name}${suffix} · 不可用`
  return `${node.name}${suffix} · 运行 ${node.runningCount}/${node.containerCount}`
}

export function formatPortText(port: PortBinding): string {
  const protocol = port.protocol || 'tcp'
  if (port.hostPort > 0) {
    return `${port.hostIp || '0.0.0.0'}:${port.hostPort}->${port.containerPort}/${protocol}`
  }
  return `${port.containerPort}/${protocol}`
}

export function formatPorts(ports?: PortBinding[]): string {
  return (ports ?? []).map(formatPortText).join('，')
}

// formatBytes 使用 IEC 二进制单位（KiB/MiB/GiB）展示内存等按 1024 进制的值，
// 与 docker stats 的内存列保持一致；proto 只返回原始字节数。
export function formatBytes(value: number | string | undefined): string {
  return formatBytesWithBase(value, 1024, ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'], 4)
}

// formatIOBytes 使用 SI 十进制单位（kB/MB/GB）展示网络与磁盘 I/O，
// 与 docker stats / docker images 的 NET I/O、BLOCK I/O 列保持一致。
export function formatIOBytes(value: number | string | undefined): string {
  return formatBytesWithBase(value, 1000, ['B', 'kB', 'MB', 'GB', 'TB', 'PB'], 3)
}

function formatBytesWithBase(
  value: number | string | undefined,
  base: number,
  units: string[],
  precision: number,
): string {
  const bytes = Number(value) || 0
  if (bytes <= 0) return '0 B'
  let size = bytes
  let unit = 0
  while (size >= base && unit < units.length - 1) {
    size /= base
    unit++
  }
  const text = unit === 0 ? String(Math.round(size)) : String(Number(size.toPrecision(precision)))
  return `${text} ${units[unit]}`
}

export function formatPercent(value: number | string | undefined): string {
  return `${(Number(value) || 0).toFixed(2)}%`
}

export const RESOURCE_LABELS: Record<string, string> = {
  cpu: 'CPU 限制（核）',
  cpuRequest: 'CPU 预留（核）',
  memory: '内存限制',
  memoryRequest: '内存预留',
}

export function formatResourceValue(key: string, value: string): string {
  if (key === 'cpu' || key === 'cpuRequest') {
    const parsed = Number(value)
    return Number.isFinite(parsed) ? parsed.toFixed(2) : value
  }
  if (key === 'memory' || key === 'memoryRequest') {
    const parsed = Number(value)
    return Number.isFinite(parsed) ? formatBytes(parsed) : value
  }
  return value
}

export function imageReference(record: ImageItem): string {
  return record.references?.[0] || record.id
}

export function imageConfirmText(record: ImageItem): string {
  return record.references?.[0] || record.id.replace(/^sha256:/, '').slice(0, 12)
}
