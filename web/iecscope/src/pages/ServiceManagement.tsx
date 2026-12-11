import { useEffect, useState } from 'react'
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Input,
  Modal,
  Progress,
  Row,
  Select,
  Space,
  Statistic,
  Table,
  Tabs,
  Tag,
  Tooltip,
  message,
} from 'antd'
import {
  DashboardOutlined,
  DeleteOutlined,
  FileTextOutlined,
  InfoCircleOutlined,
  PlayCircleOutlined,
  RedoOutlined,
  ReloadOutlined,
  SearchOutlined,
  StopOutlined,
  TagsOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { describeError, invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { DangerConfirmModal } from '../components'
import { ContainerLogsModal } from '../components/ContainerLogsModal'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

interface PodNode {
  name: string
  host: string
  isLocal: boolean
  available: boolean
  error: string
  containerCount: number | string
  runningCount: number | string
}

interface PortBinding {
  hostIp: string
  hostPort: number
  containerPort: number
  protocol: string
}

interface MountItem {
  type: string
  source: string
  target: string
  readOnly: boolean
}

interface PodItem {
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

interface ContainerState {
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

interface ContainerDetail {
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

interface PodDetail {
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

interface ContainerStats {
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

interface ImageItem {
  id: string
  references?: string[]
  digests?: string[]
  size: number | string
  containers?: number | string
  dangling?: boolean
  createdAt: string
  labels?: Record<string, string>
}

type DeleteTarget =
  | { kind: 'pod'; record: PodItem }
  | { kind: 'image'; record: ImageItem }

const PHASE_ORDER = [
  'POD_PHASE_UNKNOWN',
  'POD_PHASE_PENDING',
  'POD_PHASE_RUNNING',
  'POD_PHASE_STOPPED',
  'POD_PHASE_FAILED',
  'POD_PHASE_PAUSED',
]

const PHASE_META: Record<string, { label: string; color: string }> = {
  POD_PHASE_UNKNOWN: { label: '未知', color: 'default' },
  POD_PHASE_PENDING: { label: '等待中', color: 'gold' },
  POD_PHASE_RUNNING: { label: '运行中', color: 'green' },
  POD_PHASE_FAILED: { label: '异常', color: 'red' },
  POD_PHASE_STOPPED: { label: '已停止', color: 'default' },
  POD_PHASE_PAUSED: { label: '已暂停', color: 'orange' },
}

function phaseName(raw: string | number | undefined): string {
  const value = String(raw ?? '')
  if (value.startsWith('POD_PHASE_')) return value
  const index = Number(value)
  return PHASE_ORDER[index] ?? 'POD_PHASE_UNKNOWN'
}

function phaseMeta(raw: string | number | undefined) {
  const name = phaseName(raw)
  return { name, ...(PHASE_META[name] ?? PHASE_META.POD_PHASE_UNKNOWN) }
}

const STATE_OPTIONS = [
  { label: '运行中', value: 'running' },
  { label: '已停止', value: 'exited' },
  { label: '已创建', value: 'created' },
  { label: '已暂停', value: 'paused' },
  { label: '重启中', value: 'restarting' },
  { label: '已失联', value: 'dead' },
]

function canStart(state: string) {
  return state === 'created' || state === 'exited' || state === 'dead'
}

function canStop(state: string) {
  return state === 'running' || state === 'paused'
}

function canRestart(state: string) {
  return state !== 'removing' && state !== ''
}

function nodeLabel(node: PodNode): string {
  const suffix = node.isLocal ? '（本机）' : ''
  if (!node.available) return `${node.name}${suffix} · 不可用`
  return `${node.name}${suffix} · 运行 ${node.runningCount}/${node.containerCount}`
}

function renderKeyValues(values?: Record<string, string>) {
  const entries = Object.entries(values ?? {})
  if (entries.length === 0) return '-'
  return (
    <div style={{ maxHeight: 160, overflow: 'auto', fontFamily: 'var(--mono)', fontSize: 12, lineHeight: 1.7 }}>
      {entries.map(([key, value]) => (
        <div key={key}>
          <span style={{ color: '#8c8c8c' }}>{key}=</span>
          <span>{value}</span>
        </div>
      ))}
    </div>
  )
}

function renderList(values?: string[]) {
  if (!values || values.length === 0) return '-'
  return (
    <div style={{ fontFamily: 'var(--mono)', fontSize: 12, lineHeight: 1.7, wordBreak: 'break-all' }}>
      {values.map((value) => (
        <div key={value}>{value}</div>
      ))}
    </div>
  )
}

function formatPortText(port: PortBinding): string {
  const protocol = port.protocol || 'tcp'
  if (port.hostPort > 0) {
    return `${port.hostIp || '0.0.0.0'}:${port.hostPort}->${port.containerPort}/${protocol}`
  }
  return `${port.containerPort}/${protocol}`
}

function formatPorts(ports?: PortBinding[]): string {
  return (ports ?? []).map(formatPortText).join('，')
}

function formatRenderPorts(ports?: PortBinding[]) {
  if (!ports || ports.length === 0) return '-'
  return (
    <div style={{ fontFamily: 'var(--mono)', fontSize: 12, lineHeight: 1.7, wordBreak: 'break-all' }}>
      {ports.map((port) => (
        <div key={`${port.hostIp}-${port.hostPort}-${port.containerPort}-${port.protocol}`}>{formatPortText(port)}</div>
      ))}
    </div>
  )
}

function formatRenderMounts(mounts?: MountItem[]) {
  if (!mounts || mounts.length === 0) return '-'
  return (
    <div style={{ fontFamily: 'var(--mono)', fontSize: 12, lineHeight: 1.7, wordBreak: 'break-all' }}>
      {mounts.map((mount) => (
        <div key={`${mount.source}-${mount.target}`}>
          {mount.type || 'bind'} {mount.source}:{mount.target}
          {mount.readOnly ? ':ro' : ':rw'}
        </div>
      ))}
    </div>
  )
}

// formatBytes 使用 IEC 二进制单位（KiB/MiB/GiB）展示内存等按 1024 进制的值，
// 与 docker stats 的内存列保持一致；proto 只返回原始字节数。
function formatBytes(value: number | string | undefined): string {
  return formatBytesWithBase(value, 1024, ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'], 4)
}

// formatIOBytes 使用 SI 十进制单位（kB/MB/GB）展示网络与磁盘 I/O，
// 与 docker stats / docker images 的 NET I/O、BLOCK I/O 列保持一致。
function formatIOBytes(value: number | string | undefined): string {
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

function formatPercent(value: number | string | undefined): string {
  return `${(Number(value) || 0).toFixed(2)}%`
}

const RESOURCE_LABELS: Record<string, string> = {
  cpu: 'CPU 限制（核）',
  cpuRequest: 'CPU 预留（核）',
  memory: '内存限制',
  memoryRequest: '内存预留',
}

function formatResourceValue(key: string, value: string): string {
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

function renderResources(values?: Record<string, string>) {
  const entries = Object.entries(values ?? {})
  if (entries.length === 0) return '-'
  return (
    <div style={{ fontFamily: 'var(--mono)', fontSize: 12, lineHeight: 1.7 }}>
      {entries.map(([key, value]) => (
        <div key={key}>
          <span style={{ color: '#8c8c8c' }}>{RESOURCE_LABELS[key] ?? key}：</span>
          <span>{formatResourceValue(key, value)}</span>
        </div>
      ))}
    </div>
  )
}

function imageReference(record: ImageItem): string {
  return record.references?.[0] || record.id
}

function imageConfirmText(record: ImageItem): string {
  return record.references?.[0] || record.id.replace(/^sha256:/, '').slice(0, 12)
}

export function ServiceManagementPage(props: Props) {
  const [nodes, setNodes] = useState<PodNode[]>([])
  const [nodesLoading, setNodesLoading] = useState(false)
  const [node, setNode] = useState('')
  const [activeTab, setActiveTab] = useState('containers')

  // 容器列表
  const [pods, setPods] = useState<PodItem[]>([])
  const [podTotal, setPodTotal] = useState(0)
  const [podPage, setPodPage] = useState(1)
  const [podPageSize, setPodPageSize] = useState(20)
  const [podKeyword, setPodKeyword] = useState('')
  const [podStates, setPodStates] = useState<string[]>([])
  const [podsLoading, setPodsLoading] = useState(false)
  const [actionId, setActionId] = useState('')
  const [confirmAction, setConfirmAction] = useState<{ action: 'start' | 'stop' | 'restart'; record: PodItem } | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget | null>(null)
  const [deleteLoading, setDeleteLoading] = useState(false)

  // 镜像列表
  const [images, setImages] = useState<ImageItem[]>([])
  const [imageTotal, setImageTotal] = useState(0)
  const [imagePage, setImagePage] = useState(1)
  const [imagePageSize, setImagePageSize] = useState(20)
  const [imageKeyword, setImageKeyword] = useState('')
  const [imagesLoading, setImagesLoading] = useState(false)

  // 容器详情与实时统计
  const [detailOpen, setDetailOpen] = useState(false)
  const [detailLoading, setDetailLoading] = useState(false)
  const [detail, setDetail] = useState<PodDetail | null>(null)
  const [detailId, setDetailId] = useState('')
  const [stats, setStats] = useState<ContainerStats | null>(null)
  const [statsLoading, setStatsLoading] = useState(false)
  const [statsError, setStatsError] = useState('')

  // 容器日志：日志轮询与渲染收敛到独立组件，避免整页每 2 秒重渲染。
  const [logsOpen, setLogsOpen] = useState(false)
  const [logsTarget, setLogsTarget] = useState<PodItem | null>(null)

  // 镜像详情
  const [imageOpen, setImageOpen] = useState(false)
  const [imageDetail, setImageDetail] = useState<ImageItem | null>(null)

  const selectedNode = nodes.find((item) => item.name === node)

  useEffect(() => {
    void loadNodes()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (node) {
      setPodPage(1)
      void loadPods(1, podPageSize)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [node])

  useEffect(() => {
    if (node && activeTab === 'images') {
      void loadImages(1, imagePageSize)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [node, activeTab])

  async function loadNodes(silent = false) {
    if (!silent) setNodesLoading(true)
    try {
      const res = await invoke<{ items?: PodNode[] }>(props.settings, 'pod.listNodes', { includeStats: true })
      const items = res.items ?? []
      setNodes(items)
      if (!node) {
        const preferred = items.find((item) => item.available) ?? items[0]
        if (preferred) setNode(preferred.name)
      }
      if (!silent) props.onError('')
    } catch (error) {
      const msg = describeError(error)
      props.onError(msg)
      if (!silent) message.error(`加载运行节点失败：${msg}`)
      // 节点列表接口不可用时回退 local，至少保证本机容器可用。
      setNodes([
        {
          name: 'local',
          host: '-',
          isLocal: true,
          available: true,
          error: '',
          containerCount: 0,
          runningCount: 0,
        },
      ])
      setNode((current) => current || 'local')
    } finally {
      if (!silent) setNodesLoading(false)
    }
  }

  async function loadPods(page: number, size: number) {
    if (!node) return
    setPodsLoading(true)
    try {
      const res = await invoke<{ items?: PodItem[]; total?: number | string }>(props.settings, 'pod.list', {
        node,
        keyword: podKeyword.trim() || undefined,
        states: podStates.length > 0 ? podStates : undefined,
        pageSize: size,
        pageNum: page,
        includeStats: true,
      })
      setPods(res.items ?? [])
      setPodTotal(Number(res.total ?? 0))
      setPodPage(page)
      setPodPageSize(size)
    } catch (error) {
      const msg = describeError(error)
      props.onError(msg)
      message.error(`加载容器列表失败：${msg}`)
    } finally {
      setPodsLoading(false)
    }
  }

  async function loadImages(page: number, size: number) {
    if (!node) return
    setImagesLoading(true)
    try {
      const res = await invoke<{ items?: ImageItem[]; total?: number | string }>(props.settings, 'image.list', {
        node,
        keyword: imageKeyword.trim() || undefined,
        pageSize: size,
        pageNum: page,
      })
      setImages(res.items ?? [])
      setImageTotal(Number(res.total ?? 0))
      setImagePage(page)
      setImagePageSize(size)
    } catch (error) {
      const msg = describeError(error)
      props.onError(msg)
      message.error(`加载镜像列表失败：${msg}`)
    } finally {
      setImagesLoading(false)
    }
  }

  async function loadStats(id: string) {
    if (!node) return
    setStatsLoading(true)
    setStatsError('')
    try {
      const res = await invoke<{ stats?: ContainerStats }>(props.settings, 'pod.stats', { node, id })
      setStats(res.stats ?? null)
    } catch (error) {
      const msg = describeError(error)
      setStats(null)
      setStatsError(msg)
    } finally {
      setStatsLoading(false)
    }
  }

  async function runAction(label: string, method: string, record: PodItem, extra?: Record<string, unknown>): Promise<boolean> {
    setActionId(record.id)
    try {
      await invoke(props.settings, method, { node, id: record.id, ...extra })
      message.success(`${label}成功`)
      props.onError('')
      // 列表带资源统计会拉长加载时间，操作成功后异步刷新，避免确认弹窗停留在 loading。
      void loadPods(podPage, podPageSize)
      void loadNodes(true)
      if (detailOpen && detailId === record.id) {
        void openDetail(record)
      }
      return true
    } catch (error) {
      const msg = describeError(error)
      props.onError(msg)
      message.error(`${label}失败：${msg}`)
      return false
    } finally {
      setActionId('')
    }
  }

  function handleStart(record: PodItem) {
    setConfirmAction({ action: 'start', record })
  }

  function handleStop(record: PodItem) {
    setConfirmAction({ action: 'stop', record })
  }

  function handleRestart(record: PodItem) {
    setConfirmAction({ action: 'restart', record })
  }

  async function confirmSensitiveAction() {
    if (!confirmAction) return
    const { action, record } = confirmAction
    const succeeded =
      action === 'start'
        ? await runAction('启动', 'pod.start', record)
        : action === 'stop'
          ? await runAction('停止', 'pod.stop', record, { force: false, timeoutSeconds: 10 })
          : await runAction('重启', 'pod.restart', record, { timeoutSeconds: 10 })
    if (succeeded) setConfirmAction(null)
  }

  function handleDeletePod(record: PodItem) {
    setDeleteTarget({ kind: 'pod', record })
  }

  function handleDeleteImage(record: ImageItem) {
    setDeleteTarget({ kind: 'image', record })
  }

  async function confirmDelete() {
    if (!deleteTarget) return
    setDeleteLoading(true)
    try {
      if (deleteTarget.kind === 'pod') {
        const record = deleteTarget.record
        const force = record.state === 'running' || record.state === 'paused' || record.state === 'restarting'
        await invoke(props.settings, 'pod.delete', {
          node,
          id: record.id,
          force,
          removeVolumes: false,
        })
        message.success('容器删除成功')
        props.onError('')
        if (detailId === record.id) {
          setDetailOpen(false)
          setDetail(null)
          setDetailId('')
          setStats(null)
        }
        void loadPods(podPage, podPageSize)
        void loadNodes(true)
      } else {
        const record = deleteTarget.record
        const reference = imageReference(record)
        await invoke(props.settings, 'image.remove', {
          node,
          id: reference,
          force: false,
          pruneChildren: false,
        })
        message.success('镜像删除成功')
        props.onError('')
        if (imageDetail?.id === record.id) {
          setImageOpen(false)
          setImageDetail(null)
        }
        await loadImages(imagePage, imagePageSize)
        void loadNodes(true)
      }
      setDeleteTarget(null)
    } catch (error) {
      const msg = describeError(error)
      props.onError(msg)
      message.error(`删除失败：${msg}`)
    } finally {
      setDeleteLoading(false)
    }
  }

  function openLogs(record: PodItem) {
    setLogsTarget(record)
    setLogsOpen(true)
  }

  function closeLogs() {
    setLogsOpen(false)
    setLogsTarget(null)
  }

  async function openDetail(record: PodItem) {
    setDetailOpen(true)
    setDetailId(record.id)
    setDetailLoading(true)
    setDetail(null)
    setStats(null)
    setStatsError('')
    let running = false
    try {
      const res = await invoke<{ pod?: PodDetail }>(props.settings, 'pod.get', { node, id: record.id })
      setDetail(res.pod ?? null)
      running = phaseName(res.pod?.phase) === 'POD_PHASE_RUNNING'
    } catch (error) {
      const msg = describeError(error)
      props.onError(msg)
      message.error(`加载容器详情失败：${msg}`)
    } finally {
      setDetailLoading(false)
    }
    if (running) {
      void loadStats(record.id)
    }
  }

  const podColumns: ColumnsType<PodItem> = [
    {
      title: '状态',
      dataIndex: 'phase',
      key: 'phase',
      width: 120,
      render: (_value, record) => {
        const meta = phaseMeta(record.phase)
        return (
          <Tooltip title={record.status || record.state}>
            <Tag color={meta.color} style={{ margin: 0 }}>
              {meta.label}
            </Tag>
          </Tooltip>
        )
      },
    },
    {
      title: '容器 ID',
      dataIndex: 'id',
      key: 'id',
      width: 140,
      render: (value: string) => (
        <Tooltip title={value}>
          <code style={{ fontSize: 12 }}>{value.slice(0, 12)}</code>
        </Tooltip>
      ),
    },
    {
      title: '容器名称',
      dataIndex: 'name',
      key: 'name',
      width: 220,
      ellipsis: true,
      render: (value: string) => <code style={{ color: '#1677ff' }}>{value}</code>,
    },
    {
      title: 'CPU %',
      key: 'cpuPercent',
      width: 90,
      align: 'right',
      render: (_value, record) => (record.stats ? formatPercent(record.stats.cpuUsagePercent) : '-'),
    },
    {
      title: '内存 / 限制',
      key: 'memory',
      width: 190,
      align: 'right',
      render: (_value, record) =>
        record.stats
          ? `${formatBytes(record.stats.memoryUsage)} / ${formatBytes(record.stats.memoryLimit)}`
          : '-',
    },
    {
      title: '内存 %',
      key: 'memoryPercent',
      width: 90,
      align: 'right',
      render: (_value, record) => (record.stats ? formatPercent(record.stats.memoryUsagePercent) : '-'),
    },
    {
      title: '网络 I/O',
      key: 'networkIO',
      width: 170,
      align: 'right',
      render: (_value, record) =>
        record.stats
          ? `${formatIOBytes(record.stats.networkRxBytes)} / ${formatIOBytes(record.stats.networkTxBytes)}`
          : '-',
    },
    {
      title: '磁盘 I/O',
      key: 'blockIO',
      width: 170,
      align: 'right',
      render: (_value, record) =>
        record.stats
          ? `${formatIOBytes(record.stats.storageReadBytes)} / ${formatIOBytes(record.stats.storageWriteBytes)}`
          : '-',
    },
    {
      title: '镜像',
      dataIndex: 'image',
      key: 'image',
      width: 260,
      ellipsis: true,
      render: (value: string) => value || '-',
    },
    {
      title: '端口',
      dataIndex: 'ports',
      key: 'ports',
      width: 200,
      render: (ports?: PortBinding[]) => {
        const text = formatPorts(ports)
        return text ? <span style={{ fontFamily: 'var(--mono)', fontSize: 12 }}>{text}</span> : '-'
      },
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 170,
      render: (value: string) => value || '-',
    },
    {
      title: '操作',
      key: 'actions',
      width: 220,
      fixed: 'right',
      render: (_value, record) => (
        <Space size={4} wrap>
          <Tooltip title="启动">
            <Button
              type="text" aria-label="启动"
              size="small"
              icon={<PlayCircleOutlined />}
              disabled={!canStart(record.state) || actionId === record.id}
              loading={actionId === record.id}
              onClick={() => handleStart(record)}
            />
          </Tooltip>
          <Tooltip title="停止">
            <Button
              type="text" aria-label="停止"
              size="small"
              danger
              icon={<StopOutlined />}
              disabled={!canStop(record.state) || actionId === record.id}
              onClick={() => handleStop(record)}
            />
          </Tooltip>
          <Tooltip title="重启">
            <Button
              type="text" aria-label="重启"
              size="small"
              icon={<RedoOutlined />}
              disabled={!canRestart(record.state) || actionId === record.id}
              onClick={() => handleRestart(record)}
            />
          </Tooltip>
          <Tooltip title="日志">
            <Button type="text" aria-label="日志" size="small" icon={<FileTextOutlined />} onClick={() => openLogs(record)} />
          </Tooltip>
          <Tooltip title="详情">
            <Button type="text" aria-label="详情" size="small" icon={<InfoCircleOutlined />} onClick={() => void openDetail(record)} />
          </Tooltip>
          <Tooltip title="删除">
            <Button
              type="text" aria-label="删除"
              size="small"
              danger
              icon={<DeleteOutlined />}
              disabled={actionId === record.id || deleteLoading}
              onClick={() => handleDeletePod(record)}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  const imageColumns: ColumnsType<ImageItem> = [
    {
      title: '镜像标签',
      dataIndex: 'references',
      key: 'references',
      width: 360,
      render: (references?: string[]) =>
        references && references.length > 0 ? (
          <Space size={[4, 4]} wrap>
            {references.map((reference) => (
              <Tag key={reference} color="blue" style={{ margin: 0 }}>
                {reference}
              </Tag>
            ))}
          </Space>
        ) : (
          <Tag style={{ margin: 0 }}>无标签（悬空镜像）</Tag>
        ),
    },
    {
      title: '镜像 ID',
      dataIndex: 'id',
      key: 'id',
      width: 220,
      ellipsis: true,
      render: (value: string) => (
        <Tooltip title={value}>
          <code style={{ fontSize: 12 }}>{value.replace('sha256:', '').slice(0, 16)}</code>
        </Tooltip>
      ),
    },
    {
      title: '大小',
      dataIndex: 'size',
      key: 'size',
      width: 110,
      align: 'right',
      render: (value: number | string) => formatIOBytes(value),
    },
    {
      title: '创建时间',
      dataIndex: 'createdAt',
      key: 'createdAt',
      width: 180,
      render: (value: string) => value || '-',
    },
    {
      title: '摘要',
      dataIndex: 'digests',
      key: 'digests',
      width: 100,
      render: (digests?: string[]) => `${digests?.length ?? 0} 条`,
    },
    {
      title: '操作',
      key: 'actions',
      width: 110,
      fixed: 'right',
      render: (_value, record) => (
        <Space size={4}>
          <Tooltip title="查看">
            <Button
              type="text" aria-label="查看"
              size="small"
              icon={<InfoCircleOutlined />}
              onClick={() => {
                setImageDetail(record)
                setImageOpen(true)
              }}
            />
          </Tooltip>
          <Tooltip title="删除">
            <Button
              type="text" aria-label="删除"
              size="small"
              danger
              icon={<DeleteOutlined />}
              disabled={deleteLoading}
              onClick={() => handleDeleteImage(record)}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  const selectedStats = selectedNode
  const containerCount = Number(selectedStats?.containerCount ?? 0)
  const runningCount = Number(selectedStats?.runningCount ?? 0)

  return (
    <div className="page" style={{ padding: 24 }}>
      <div className="page-head">
        <div>
          <div className="eyebrow">Docker Runtime</div>
          <h1>服务管理</h1>
          <p>查看本机与已配置环境的容器、镜像运行状态，支持容器启停、重启、日志查看，以及容器/镜像删除。</p>
        </div>
        <Space size={8} wrap>
          <Tag color="blue" style={{ margin: 0 }}>
            仅运维操作
          </Tag>
          <Tag style={{ margin: 0 }}>删除需文本确认</Tag>
        </Space>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space wrap size={12}>
          <span style={{ color: '#595959' }}>运行节点</span>
          <Select
            style={{ minWidth: 320 }}
            value={node || undefined}
            loading={nodesLoading}
            placeholder="选择 Docker 运行节点"
            onChange={(value) => setNode(value)}
            options={nodes.map((item) => ({
              value: item.name,
              label: nodeLabel(item),
              disabled: !item.available,
            }))}
          />
          <Button icon={<ReloadOutlined />} loading={nodesLoading} onClick={() => void loadNodes()}>
            刷新节点
          </Button>
          {selectedNode && (
            <Tooltip title={selectedNode.error || selectedNode.host}>
              <Tag color={selectedNode.available ? 'green' : 'red'} style={{ margin: 0 }}>
                {selectedNode.available ? '连接正常' : '连接异常'}
              </Tag>
            </Tooltip>
          )}
        </Space>
        <div style={{ marginTop: 8, color: '#8c8c8c', fontSize: 12 }}>
          {selectedNode ? `Docker 地址：${selectedNode.host}` : '节点信息来自 podengine 的 DockerConfig 配置'}
        </div>
      </Card>

      {selectedNode && !selectedNode.available && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          message={`节点 ${selectedNode.name} 不可用`}
          description={selectedNode.error || '请检查 Docker daemon 是否启动、地址与网络是否可达。'}
        />
      )}

      <Row gutter={[16, 16]} className="svc-stat-row">
        <Col xs={24} sm={12} md={6}>
          <Card className="svc-stat-card">
            <div className="svc-stat-icon">
              <DashboardOutlined />
            </div>
            <Statistic
              title="运行节点"
              value={nodes.filter((item) => item.available).length}
              suffix={`/ ${nodes.length}`}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card className="svc-stat-card">
            <div className="svc-stat-icon">
              <TagsOutlined />
            </div>
            <Statistic title="容器总数" value={containerCount} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card className="svc-stat-card">
            <div className="svc-stat-icon ok">
              <PlayCircleOutlined />
            </div>
            <Statistic title="运行中容器" value={runningCount} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card className="svc-stat-card">
            <div className="svc-stat-icon danger">
              <StopOutlined />
            </div>
            <Statistic title="已停止容器" value={Math.max(containerCount - runningCount, 0)} />
          </Card>
        </Col>
      </Row>

      <Card className="svc-card">
        <Tabs
          activeKey={activeTab}
          onChange={setActiveTab}
          items={[
            {
              key: 'containers',
              label: `容器（${podTotal}）`,
              children: (
                <Space direction="vertical" size="middle" style={{ width: '100%' }}>
                  <div className="svc-toolbar">
                    <div className="svc-toolbar-group">
                      <Input
                        style={{ width: 260 }}
                        allowClear
                        placeholder="容器名称 / 镜像 / ID"
                        value={podKeyword}
                        onChange={(event) => setPodKeyword(event.target.value)}
                        onPressEnter={() => void loadPods(1, podPageSize)}
                      />
                      <Select
                        mode="multiple"
                        allowClear
                        style={{ minWidth: 260 }}
                        placeholder="容器状态（可多选）"
                        value={podStates}
                        onChange={setPodStates}
                        options={STATE_OPTIONS}
                        maxTagCount="responsive"
                      />
                    </div>
                    <div className="svc-toolbar-group">
                      <Button
                        type="primary"
                        icon={<SearchOutlined />}
                        loading={podsLoading}
                        onClick={() => void loadPods(1, podPageSize)}
                      >
                        查询
                      </Button>
                      <Tooltip title="刷新本页">
                        <Button
                          icon={<ReloadOutlined />}
                          aria-label="刷新"
                          loading={podsLoading}
                          onClick={() => void loadPods(podPage, podPageSize)}
                        />
                      </Tooltip>
                    </div>
                  </div>

                  <Table
                    columns={podColumns}
                    dataSource={pods}
                    rowKey={(record) => record.id}
                    loading={podsLoading}
                    size="middle"
                    className="svc-table"
                    scroll={{ x: 2040 }}
                    pagination={{
                      current: podPage,
                      pageSize: podPageSize,
                      total: podTotal,
                      showSizeChanger: true,
                      showQuickJumper: true,
                      showTotal: (total) => `共 ${total} 个容器`,
                      pageSizeOptions: ['20', '50', '100', '200'],
                      onChange: (page, size) => void loadPods(page, size || podPageSize),
                    }}
                    locale={{ emptyText: node ? '暂无容器' : '请先选择运行节点' }}
                  />
                </Space>
              ),
            },
            {
              key: 'images',
              label: `镜像（${imageTotal}）`,
              children: (
                <Space direction="vertical" size="middle" style={{ width: '100%' }}>
                  <div className="svc-toolbar">
                    <div className="svc-toolbar-group">
                      <Input
                        style={{ width: 300 }}
                        allowClear
                        placeholder="镜像标签 / ID"
                        value={imageKeyword}
                        onChange={(event) => setImageKeyword(event.target.value)}
                        onPressEnter={() => void loadImages(1, imagePageSize)}
                      />
                    </div>
                    <div className="svc-toolbar-group">
                      <Button
                        type="primary"
                        icon={<SearchOutlined />}
                        loading={imagesLoading}
                        onClick={() => void loadImages(1, imagePageSize)}
                      >
                        查询
                      </Button>
                      <Tooltip title="刷新本页">
                        <Button
                          icon={<ReloadOutlined />}
                          aria-label="刷新"
                          loading={imagesLoading}
                          onClick={() => void loadImages(imagePage, imagePageSize)}
                        />
                      </Tooltip>
                    </div>
                  </div>

                  <Table
                    columns={imageColumns}
                    dataSource={images}
                    rowKey={(record) => record.id}
                    loading={imagesLoading}
                    size="middle"
                    className="svc-table"
                    scroll={{ x: 1080 }}
                    pagination={{
                      current: imagePage,
                      pageSize: imagePageSize,
                      total: imageTotal,
                      showSizeChanger: true,
                      showQuickJumper: true,
                      showTotal: (total) => `共 ${total} 个镜像`,
                      pageSizeOptions: ['20', '50', '100', '200'],
                      onChange: (page, size) => void loadImages(page, size || imagePageSize),
                    }}
                    locale={{ emptyText: node ? '暂无镜像' : '请先选择运行节点' }}
                  />
                </Space>
              ),
            },
          ]}
        />
      </Card>

      <Modal
        title={detail ? `容器详情 · ${detail.name}` : '容器详情'}
        open={detailOpen}
        onCancel={() => {
          setDetailOpen(false)
          setDetail(null)
          setDetailId('')
          setStats(null)
          setStatsError('')
        }}
        footer={null}
        width={1000}
        destroyOnHidden
      >
        {detailLoading ? (
          <div style={{ padding: 24, textAlign: 'center', color: '#8c8c8c' }}>加载中…</div>
        ) : detail ? (
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Descriptions
              bordered
              size="small"
              column={2}
              items={[
                { key: 'id', label: '容器 ID', children: <code style={{ wordBreak: 'break-all' }}>{detail.id}</code>, span: 2 },
                {
                  key: 'phase',
                  label: '状态',
                  children: <Tag color={phaseMeta(detail.phase).color}>{phaseMeta(detail.phase).label}</Tag>,
                },
                { key: 'node', label: '运行节点', children: detail.node || '-' },
                { key: 'state', label: 'Docker 状态', children: detail.state || '-' },
                { key: 'network', label: '网络模式', children: detail.networkName || detail.networkMode || '-' },
                { key: 'restart', label: '重启策略', children: detail.restartPolicy || '-' },
                { key: 'created', label: '创建时间', children: detail.creationTime || '-' },
                { key: 'started', label: '启动时间', children: detail.startTime || '-' },
                { key: 'finished', label: '结束时间', children: detail.finishedTime || '-' },
                { key: 'labels', label: '标签', children: renderKeyValues(detail.labels), span: 2 },
              ]}
            />

            {(detail.containers ?? []).map((container) => (
              <Card key={container.name} size="small" title={`容器实例 · ${container.name}`}>
                <Descriptions
                  bordered
                  size="small"
                  column={2}
                  items={[
                    { key: 'image', label: '镜像', children: container.image || '-', span: 2 },
                    {
                      key: 'state',
                      label: '运行状态',
                      children: container.state
                        ? `${container.state.reason || '-'}${container.state.terminated ? `（退出码 ${container.state.exitCode}）` : ''}${container.state.oomKilled ? '（内存不足）' : ''}`
                        : '-',
                    },
                    { key: 'started', label: '启动时间', children: container.state?.startedTime || '-' },
                    { key: 'finished', label: '结束时间', children: container.state?.finishedTime || '-' },
                    { key: 'message', label: '状态信息', children: container.state?.message || '-' },
                    { key: 'ip', label: '容器 IP', children: container.ipAddress || '-' },
                    { key: 'gateway', label: '网关', children: container.gateway || '-' },
                    { key: 'restartCount', label: '重启次数', children: String(container.restartCount ?? 0) },
                    { key: 'command', label: '启动命令', children: <code style={{ wordBreak: 'break-all' }}>{container.command || '-'}</code>, span: 2 },
                    { key: 'ports', label: '端口', children: formatRenderPorts(container.ports), span: 2 },
                    { key: 'entrypoint', label: '入口命令', children: renderList(container.entrypoint), span: 2 },
                    { key: 'args', label: '启动参数', children: renderList(container.args), span: 2 },
                    { key: 'mounts', label: '卷挂载', children: formatRenderMounts(container.mounts), span: 2 },
                    { key: 'resources', label: '资源限制', children: renderResources(container.resources), span: 2 },
                    { key: 'env', label: '环境变量', children: renderKeyValues(container.env), span: 2 },
                  ]}
                />
              </Card>
            ))}

            <Card
              size="small"
              title="实时资源统计"
              extra={
                <Button
                  size="small"
                  icon={<ReloadOutlined />}
                  loading={statsLoading}
                  onClick={() => void loadStats(detail.id)}
                >
                  刷新
                </Button>
              }
            >
              {statsError ? (
                <Alert type="warning" showIcon message={statsError} />
              ) : stats ? (
                <Row gutter={[16, 16]}>
                  <Col xs={24} md={12}>
                    <div style={{ marginBottom: 4 }}>
                      CPU 使用率 <strong>{formatPercent(stats.cpuUsagePercent)}</strong>
                    </div>
                    <Progress
                      percent={Math.min(Number(stats.cpuUsagePercent) || 0, 100)}
                      format={() => formatPercent(stats.cpuUsagePercent)}
                      status="active"
                    />
                  </Col>
                  <Col xs={24} md={12}>
                    <div style={{ marginBottom: 4 }}>
                      内存使用率 <strong>{formatPercent(stats.memoryUsagePercent)}</strong>
                      <span style={{ color: '#8c8c8c', marginLeft: 8 }}>
                        {formatBytes(stats.memoryUsage)} / {formatBytes(stats.memoryLimit)}
                      </span>
                    </div>
                    <Progress
                      percent={Math.min(Number(stats.memoryUsagePercent) || 0, 100)}
                      format={() => formatPercent(stats.memoryUsagePercent)}
                      status="active"
                    />
                  </Col>
                  <Col xs={12} md={6}>
                    <Statistic title="网络接收" value={formatIOBytes(stats.networkRxBytes)} />
                  </Col>
                  <Col xs={12} md={6}>
                    <Statistic title="网络发送" value={formatIOBytes(stats.networkTxBytes)} />
                  </Col>
                  <Col xs={12} md={6}>
                    <Statistic title="磁盘读取" value={formatIOBytes(stats.storageReadBytes)} />
                  </Col>
                  <Col xs={12} md={6}>
                    <Statistic title="磁盘写入" value={formatIOBytes(stats.storageWriteBytes)} />
                  </Col>
                  <Col span={24} style={{ color: '#8c8c8c', fontSize: 12 }}>
                    统计时间：{stats.timestamp || '-'}
                  </Col>
                </Row>
              ) : (
                <div style={{ color: '#8c8c8c' }}>
                  {statsLoading ? '正在获取资源统计…' : '容器未运行时无法获取资源统计'}
                </div>
              )}
            </Card>
          </Space>
        ) : (
          <div style={{ color: '#8c8c8c' }}>暂无详情</div>
        )}
      </Modal>

      <ContainerLogsModal
        open={logsOpen}
        settings={props.settings}
        node={node}
        target={logsTarget}
        onClose={closeLogs}
      />

      <DangerConfirmModal
        open={confirmAction !== null}
        title={
          confirmAction?.action === 'start'
            ? '启动容器'
            : confirmAction?.action === 'stop'
              ? '停止容器'
              : '重启容器'
        }
        alertType={confirmAction?.action === 'start' ? 'warning' : 'error'}
        alertMessage={confirmAction?.action === 'start' ? '容器状态变更操作' : '不可恢复的高危操作'}
        okType={confirmAction?.action === 'start' ? 'primary' : 'danger'}
        warning={
          confirmAction?.action === 'start'
            ? `启动容器 ${confirmAction.record.name} 后，服务会立即开始对外提供能力。`
            : confirmAction?.action === 'stop'
              ? `确定停止容器 ${confirmAction.record.name} 吗？停止后服务将不可用，可随时重新启动。`
              : `确定重启容器 ${confirmAction?.record.name ?? ''} 吗？重启期间服务会短暂中断。`
        }
        target={confirmAction?.record.name ?? ''}
        targetLabel="容器名称"
        okText={
          confirmAction?.action === 'start'
            ? '启动'
            : confirmAction?.action === 'stop'
              ? '停止'
              : '重启'
        }
        loading={confirmAction !== null && actionId === confirmAction.record.id}
        onOk={confirmSensitiveAction}
        onCancel={() => setConfirmAction(null)}
      />

      <DangerConfirmModal
        open={deleteTarget !== null}
        title={deleteTarget?.kind === 'pod' ? '删除容器' : '删除镜像'}
        warning={
          deleteTarget?.kind === 'pod'
            ? `将删除容器 ${deleteTarget.record.name}，运行中的容器会被强制停止，删除后不可恢复。`
            : deleteTarget
              ? `将删除镜像 ${imageConfirmText(deleteTarget.record)}，被容器使用时可能删除失败，删除后不可恢复。`
              : ''
        }
        target={
          deleteTarget?.kind === 'pod'
            ? deleteTarget.record.name
            : deleteTarget
              ? imageConfirmText(deleteTarget.record)
              : ''
        }
        targetLabel={deleteTarget?.kind === 'pod' ? '容器名称' : '镜像引用'}
        okText="删除"
        loading={deleteLoading}
        onOk={confirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />

      <Modal
        title="镜像详情"
        open={imageOpen}
        onCancel={() => {
          setImageOpen(false)
          setImageDetail(null)
        }}
        footer={null}
        width={800}
      >
        {imageDetail && (
          <Descriptions
            bordered
            size="small"
            column={1}
            items={[
              { key: 'id', label: '镜像 ID', children: <code style={{ wordBreak: 'break-all' }}>{imageDetail.id}</code> },
              {
                key: 'refs',
                label: '标签',
                children:
                  imageDetail.references && imageDetail.references.length > 0
                    ? renderList(imageDetail.references)
                    : '无标签（悬空镜像）',
              },
              { key: 'digests', label: '摘要', children: renderList(imageDetail.digests) },
              { key: 'size', label: '大小', children: formatIOBytes(imageDetail.size) },
              { key: 'containers', label: '使用容器数', children: Number(imageDetail.containers) < 0 ? '未统计' : String(imageDetail.containers ?? '-') },
              { key: 'dangling', label: '悬空镜像', children: imageDetail.dangling ? '是' : '否' },
              { key: 'created', label: '创建时间', children: imageDetail.createdAt || '-' },
              { key: 'labels', label: '镜像标签', children: renderKeyValues(imageDetail.labels) },
            ]}
          />
        )}
      </Modal>
    </div>
  )
}
