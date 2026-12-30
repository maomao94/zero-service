import { useEffect, useRef, useState } from 'react'
import type { MouseEvent as ReactMouseEvent, ReactNode } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Modal,
  Row,
  Segmented,
  Space,
  Statistic,
  Switch,
  Tag,
  Tooltip,
  message,
} from 'antd'
import {
  ApartmentOutlined,
  BarChartOutlined,
  ClockCircleOutlined,
  CloudDownloadOutlined,
  CloudUploadOutlined,
  DatabaseOutlined,
  DeleteOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { describeError, invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatCount } from '../types'
import { formatDisplayTime, formatDurationMs } from '../lib/format'
import { DangerConfirmModal, ResizableTable, CursorPagination } from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { parseTsMs } from '../lib/timeWindow'
import { useChartTheme } from '../hooks/useTheme'
import type { ChartTheme } from '../hooks/useTheme'

// DataMetricsStatus 与 proto 枚举对应。
// openapi 的 protojson 默认把枚举序列化为名称字符串，直接 gRPC 调试时可能是数字，
// 两种形态都要兼容。
const METRICS_SKIPPED = 1
const METRICS_OK = 2
const METRICS_TIMEOUT = 3
const METRICS_ERROR = 4

type MetricsState = 'ok' | 'timeout' | 'error' | 'skipped' | 'unknown'

function metricsState(status: number | string | undefined): MetricsState {
  const value = String(status ?? '')
  if (value === 'DATA_METRICS_STATUS_OK' || value === String(METRICS_OK)) return 'ok'
  if (value === 'DATA_METRICS_STATUS_TIMEOUT' || value === String(METRICS_TIMEOUT)) return 'timeout'
  if (value === 'DATA_METRICS_STATUS_ERROR' || value === String(METRICS_ERROR)) return 'error'
  if (value === 'DATA_METRICS_STATUS_SKIPPED' || value === String(METRICS_SKIPPED)) return 'skipped'
  return 'unknown'
}

interface StorageDatabase {
  name: string
  status: string
  version: string
  createTime: string
  stableCount: number
  tableCount: number
  vgroupCount: number
  replica: number
  precision: string
  keep: string
  duration: string
  comp: number
  walLevel: number
  singleStable: boolean
  rawDataBytes: number
  dataBytes: number
  walBytes: number
  tableMetaBytes: number
  cacheBytes: number
  ssBytes: number
  totalBytes: number
}

interface StableStats {
  stable: string
  comment: string
  columnCount: number
  tagCount: number
  tableCount: number
  lastUpdate: string
  dataSizeBytes?: number
  rawDataSizeBytes?: number
  compressionRatio?: number
  totalBlocks?: number
  averageBlockSizeBytes?: number
  blockRows?: number
  avgRowsPerBlock?: number
  inMemRows?: number
  sttRows?: number
  totalFilesets?: number
  totalVgroups?: number
}

interface ListStableStatsRes {
  items?: StableStats[]
  stableCount?: number
}

interface StableDataMetrics {
  stable: string
  rowCount: number
  firstTs: string
  lastTs: string
  metricsStatus: number | string
  metricsError: string
}

interface GetStableDataMetricsRes {
  items?: StableDataMetrics[]
  partial?: boolean
}

interface StorageStatsRes {
  database?: StorageDatabase
}

interface StorageDnode {
  id: number
  endpoint: string
  status: string
  vnodes: number
  supportVnodes: number
  createTime: string
  rebootTime: string
  note: string
}

interface StorageMnode {
  id: number
  endpoint: string
  role: string
  status: string
  createTime: string
  roleTime: string
}

interface StorageVGroup {
  vgroupId: number
  tableCount: number
  ready: boolean
  vnodeCount: number
  leaderDnode: number
}

interface StorageCluster {
  clusterId: string
  clusterName: string
  clusterVersion: string
  uptimeSeconds: number
  createTime: string
  expireTime: string
  dnodes?: StorageDnode[]
  mnodes?: StorageMnode[]
  masterMnodeEndpoint: string
  masterRoleTime: string
}

interface GetClusterStatsRes {
  cluster?: StorageCluster
  vgroups?: StorageVGroup[]
  sampledAt?: string
}

interface StorageIngest {
  appCount: number
  insertRequestCount: number
  insertRowCount: number
  insertBytes: number
  insertTimeMs: number
}

interface GetWriteStatsRes {
  ingest?: StorageIngest
  sampledAt?: string
}

interface StorageQuery {
  connectionCount: number
  totalRequestCount: number
  // 带符号的非 INSERT 请求累计估算（total_req - insert_req，可能为负）；窗口差分后固定基数差抵消。
  queryRequestCount: number
  fetchBytes: number
  queryTimeMs: number
  slowQueryCount: number
  currentRequestCount: number
  runningQueryCount: number
  maxRunningQueryMs: number
}

interface GetQueryStatsRes {
  query?: StorageQuery
  sampledAt?: string
}

interface StorageRunningQuery {
  queryId: string
  killId: string
  connId: number
  app: string
  pid: number
  user: string
  endPoint: string
  createTime: string
  execMs: number
  stableQuery: boolean
  subQuery: boolean
  sql: string
  userApp: string
  userIp: string
  phaseState: string
}

interface ListRunningQueriesRes {
  items?: StorageRunningQuery[]
  total?: number
  sampledAt?: string
  nextPageToken?: string
}

interface StorageApp {
  appId: string
  ip: string
  pid: number
  name: string
  startTime: string
  lastAccess: string
  insertRequestCount: number
  insertRowCount: number
  insertBytes: number
  insertTimeMs: number
  totalRequestCount: number
  queryRequestCount: number
  queryTimeMs: number
  fetchBytes: number
  slowQueryCount: number
  currentRequestCount: number
}

interface ListStorageAppsRes {
  items?: StorageApp[]
  sampledAt?: string
  total?: number
}

// StorageTsma 物化聚合（TSMA）定义元数据，对应 information_schema.ins_tsmas。
interface StorageTsma {
  tsmaName: string
  dbName: string
  tableName: string
  targetDb: string
  targetStable: string
  streamName: string
  createTime: string
  interval: string
  createSql: string
  funcList: string
  streamStatus: string
  realtimeLagMs: number
}

interface ListTsmasRes {
  items?: StorageTsma[]
  total?: number
  sampledAt?: string
}

// StorageStream 流式计算定义与运行状态，对应 information_schema.ins_streams。
interface StorageStream {
  streamName: string
  dbName: string
  createTime: string
  streamId: string
  sql: string
  status: string
  snodeLeader: number
  snodeReplica: number
  message: string
  externalSources: number
  realtimeLagMs: number
  inputRowsPerSec1m: number
  outputRowsPerSec1m: number
  runnerResultLatencyAvg1mMs: number
  historyProgressPct: number
  timezone: string
  firstDayOfWeek: number
}

interface ListStreamsRes {
  items?: StorageStream[]
  total?: number
  sampledAt?: string
}

interface RuntimeWindowRate {
  insertRequestsPerSecond: number
  insertRowsPerSecond: number
  insertBytesPerSecond: number
  insertTimeMsPerSecond: number
  queryRequestsPerSecond: number
  fetchBytesPerSecond: number
  queryTimeMsPerSecond: number
  slowQueriesPerSecond: number
  windowSeconds: number
}

// RuntimeSnapshot 保存同一轮写入/查询采样各自的完成时间与累计值：
// 写入与查询分别来自 getWriteStats / getQueryStats，两个接口完成时间独立，滑动窗口速率按各自 sampledAt 取基线做差。
interface RuntimeSnapshot {
  writeAtMs: number
  queryAtMs: number
  ingest: StorageIngest
  query: StorageQuery
}

interface RatePoint extends RuntimeWindowRate {
  atMs: number
  sampledAt: string
}

type RateMetricKey =
  | 'insertRowsPerSecond'
  | 'insertBytesPerSecond'
  | 'insertRequestsPerSecond'
  | 'queryRequestsPerSecond'
  | 'fetchBytesPerSecond'
  | 'queryTimeMsPerSecond'

interface RateMetricOption {
  key: RateMetricKey
  label: string
  unit: string
  // bytes=true 的指标使用字节单位格式化坐标轴与 tooltip。
  bytes?: boolean
  // 写入与查询指标用不同色系区分来源。
  category: 'write' | 'query'
  color: string
  chartColor: 'blue' | 'cyan' | 'purple' | 'orange' | 'red' | 'green'
  icon: ReactNode
  // 吞吐量/耗时类指标使用面积曲线强调趋势，请求速率使用折线避免视觉过重。
  area: boolean
  smooth: number
}

const RATE_REFRESH_MS = 1000
// 速率按 1 分钟滑动窗口计算，与 go-zero stat.Metrics 默认的 1 分钟 QPS 统计周期保持一致；
// perf_apps 的累计计数是批量刷新的，直接用 1 秒间隔做差会出现 0 与尖峰交替。
const RATE_WINDOW_MS = 60 * 1000
// 启动阶段及计数重启后至少累计 5 秒采样才输出速率，避免窗口短于 perf_apps 刷新周期时出现抖动。
const RATE_MIN_WINDOW_MS = 5 * 1000
// 保留最近一段累计值快照，供滑动窗口选取 1 分钟前的基线；多留 2 秒覆盖采样间隔。
const RATE_SNAPSHOT_KEEP_MS = RATE_WINDOW_MS + 2 * RATE_REFRESH_MS
// 持续 1s 采样，保留最近 30 分钟数据（最多约 1800 点）：每次追加时丢弃过期采样，
// 兼顾长期大屏的趋势观察与浏览器内存/图表渲染开销。
const RATE_HISTORY_WINDOW_MS = 30 * 60 * 1000
const DEFAULT_RUNNING_PAGE_SIZE = 10
const DEFAULT_APPS_PAGE_SIZE = 20
const DEFAULT_TSMA_PAGE_SIZE = 10
const DEFAULT_STREAM_PAGE_SIZE = 10
const STORAGE_PAGE_SIZE_OPTIONS = [10, 20, 50, 100, 200, 500]
const DEFAULT_RATE_ZOOM = { start: 0, end: 100 }
interface RateZoom {
  start: number
  end: number
}

const RATE_METRICS: RateMetricOption[] = [
  {
    key: 'insertRowsPerSecond',
    label: '写入行',
    unit: '行/s',
    category: 'write',
    color: 'var(--chart-1)',
    chartColor: 'blue',
    icon: <BarChartOutlined />,
    area: true,
    smooth: 0.3,
  },
  {
    key: 'insertBytesPerSecond',
    label: '写入字节',
    unit: 'B/s',
    bytes: true,
    category: 'write',
    color: 'var(--chart-6)',
    chartColor: 'cyan',
    icon: <CloudUploadOutlined />,
    area: true,
    smooth: 0.3,
  },
  {
    key: 'insertRequestsPerSecond',
    label: '写入 TPS',
    unit: '次/s',
    category: 'write',
    color: 'var(--chart-8)',
    chartColor: 'blue',
    icon: <ThunderboltOutlined />,
    area: false,
    smooth: 0.2,
  },
  {
    key: 'queryRequestsPerSecond',
    label: '查询 QPS',
    unit: '次/s',
    category: 'query',
    color: 'var(--chart-4)',
    chartColor: 'purple',
    icon: <SearchOutlined />,
    area: false,
    smooth: 0.2,
  },
  {
    key: 'fetchBytesPerSecond',
    label: '返回字节',
    unit: 'B/s',
    bytes: true,
    category: 'query',
    color: 'var(--chart-5)',
    chartColor: 'purple',
    icon: <CloudDownloadOutlined />,
    area: true,
    smooth: 0.3,
  },
  {
    key: 'queryTimeMsPerSecond',
    label: '查询耗时',
    unit: 'ms/s',
    category: 'query',
    color: 'var(--chart-7)',
    chartColor: 'orange',
    icon: <ClockCircleOutlined />,
    area: true,
    smooth: 0.25,
  },
]

interface Props {
  settings: Settings
  onError: (message: string) => void
  active?: boolean
}

function formatBytes(value: number | string | undefined): string {
  const bytes = Number(value) || 0
  if (bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let size = bytes
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  // 字节级不保留长小数（速率差分结果会产生多位小数），KB 及以上保留 1 位小数。
  return `${unit === 0 ? Math.round(size) : size.toFixed(1)} ${units[unit]}`
}

function formatInt(value: number | string | undefined): string {
  const num = Number(value) || 0
  return num.toLocaleString('zh-CN')
}

function formatRate(value: number | string | undefined, unit: string): string {
  const num = Number(value) || 0
  if (num >= 1000) return `${formatInt(Math.round(num))} ${unit}`
  return `${num.toFixed(2)} ${unit}`
}

function formatDuration(seconds: number | string | undefined): string {
  let rest = Math.max(0, Math.floor(Number(seconds) || 0))
  if (rest === 0) return '-'
  const days = Math.floor(rest / 86400)
  rest %= 86400
  const hours = Math.floor(rest / 3600)
  rest %= 3600
  const minutes = Math.floor(rest / 60)
  const secs = rest % 60
  const parts: string[] = []
  if (days > 0) parts.push(`${days}天`)
  if (hours > 0) parts.push(`${hours}小时`)
  if (minutes > 0) parts.push(`${minutes}分`)
  if (secs > 0 || parts.length === 0) parts.push(`${secs}秒`)
  return parts.join(' ')
}

// parseServerTime 解析服务端输出的 yyyy-MM-dd HH:mm:ss.SSSSSS，按本地时区转时间戳；
// 复用 parseTsMs 以兼容微秒精度截断与 Safari 时间解析。
function parseServerTime(value: string | undefined): number {
  if (!value) return 0
  const parsed = parseTsMs(value)
  return Number.isFinite(parsed) ? parsed : 0
}

function formatByteRate(value: number | string | undefined): string {
  return `${formatBytes(value)}/s`
}

function formatRateMetric(value: number | string | undefined, metric: RateMetricOption): string {
  const num = Number(value) || 0
  if (metric.bytes) return formatByteRate(num)
  return formatRate(num, metric.unit)
}

function streamStatusColor(status: string | undefined): string {
  const value = String(status ?? '').toLowerCase()
  if (value === 'running' || value === 'ready') return 'green'
  if (value === 'stopped' || value === 'stop') return 'default'
  if (value.includes('fail') || value.includes('error')) return 'red'
  if (value.includes('stop') || value.includes('pend')) return 'orange'
  return 'blue'
}

// isTsmaInternalStream 判断流是否由 TSMA 后台计算创建：
// 系统表中这类流 SQL 以 CREATE TSMA / CREATE RECURSIVE TSMA 开头，或与 TSMA.stream_name 对应。
function isTsmaInternalStream(stream: StorageStream, tsmaStreamNames: Set<string>): boolean {
  if (tsmaStreamNames.has(stream.streamName)) return true
  return /^\s*CREATE\s+(?:RECURSIVE\s+)?TSMA\b/i.test(stream.sql || '')
}

// hasCounterRollback 判断两次相邻采样间累计值是否回退（客户端应用重启会清零累计计数）。
function hasCounterRollback(prev: RuntimeSnapshot, current: RuntimeSnapshot): boolean {
  return (
    Number(current.ingest.insertRowCount) < Number(prev.ingest.insertRowCount) ||
    Number(current.ingest.insertRequestCount) < Number(prev.ingest.insertRequestCount) ||
    Number(current.ingest.insertBytes) < Number(prev.ingest.insertBytes) ||
    Number(current.ingest.insertTimeMs) < Number(prev.ingest.insertTimeMs) ||
    Number(current.query.totalRequestCount) < Number(prev.query.totalRequestCount) ||
    Number(current.query.fetchBytes) < Number(prev.query.fetchBytes) ||
    Number(current.query.queryTimeMs) < Number(prev.query.queryTimeMs) ||
    Number(current.query.slowQueryCount) < Number(prev.query.slowQueryCount)
  )
}

// pickWindowBase 从累计值快照中选择滑动窗口基线：优先取 1 分钟前最近的一次采样；
// 采样历史不足 1 分钟时退回最早一次快照，按实际可用窗口做差。
function pickWindowBase(
  snapshots: RuntimeSnapshot[],
  currentAtMs: number,
  getAtMs: (snapshot: RuntimeSnapshot) => number
): RuntimeSnapshot {
  const targetAtMs = currentAtMs - RATE_WINDOW_MS
  let base = snapshots[0]
  for (const snapshot of snapshots) {
    if (getAtMs(snapshot) <= targetAtMs) {
      base = snapshot
    }
  }
  return base
}

// computeWindowRate 用 1 分钟滑动窗口的累计值差分计算写入/查询速率；所有累计值来自 TDengine 集群全局的
// performance_schema.perf_apps，服务端不保存采样基线，因此多实例负载均衡下口径仍然一致。
function computeWindowRate(snapshots: RuntimeSnapshot[], current: RuntimeSnapshot): RuntimeWindowRate | null {
  if (snapshots.length === 0) return null
  const writeBase = pickWindowBase(snapshots, current.writeAtMs, (snapshot) => snapshot.writeAtMs)
  const queryBase = pickWindowBase(snapshots, current.queryAtMs, (snapshot) => snapshot.queryAtMs)
  const writeSeconds = (current.writeAtMs - writeBase.writeAtMs) / 1000
  const querySeconds = (current.queryAtMs - queryBase.queryAtMs) / 1000
  if (writeSeconds * 1000 < RATE_MIN_WINDOW_MS || querySeconds * 1000 < RATE_MIN_WINDOW_MS) return null
  const ingest = current.ingest
  const query = current.query
  const baseIn = writeBase.ingest
  const baseQ = queryBase.query
  const insertRowDelta = Number(ingest.insertRowCount) - Number(baseIn.insertRowCount)
  const insertRequestDelta = Number(ingest.insertRequestCount) - Number(baseIn.insertRequestCount)
  const insertBytesDelta = Number(ingest.insertBytes) - Number(baseIn.insertBytes)
  const insertTimeDelta = Number(ingest.insertTimeMs) - Number(baseIn.insertTimeMs)
  const fetchBytesDelta = Number(query.fetchBytes) - Number(baseQ.fetchBytes)
  const queryTimeDelta = Number(query.queryTimeMs) - Number(baseQ.queryTimeMs)
  const slowQueryDelta = Number(query.slowQueryCount) - Number(baseQ.slowQueryCount)
  if (
    insertRowDelta < 0 ||
    insertRequestDelta < 0 ||
    insertBytesDelta < 0 ||
    insertTimeDelta < 0 ||
    fetchBytesDelta < 0 ||
    queryTimeDelta < 0 ||
    slowQueryDelta < 0
  ) {
    return null
  }
  // 查询 QPS：对 query_request_count（total_req - insert_req，带符号）做窗口差分，
  // perf_apps 两个累计字段固定起点差值在差分中抵消，得到窗口内真实非 INSERT 请求增量。
  const queryRequestDelta = Number(query.queryRequestCount) - Number(baseQ.queryRequestCount)
  return {
    insertRequestsPerSecond: insertRequestDelta / writeSeconds,
    insertRowsPerSecond: insertRowDelta / writeSeconds,
    insertBytesPerSecond: insertBytesDelta / writeSeconds,
    insertTimeMsPerSecond: insertTimeDelta / writeSeconds,
    queryRequestsPerSecond: Math.max(0, queryRequestDelta) / querySeconds,
    fetchBytesPerSecond: fetchBytesDelta / querySeconds,
    queryTimeMsPerSecond: queryTimeDelta / querySeconds,
    slowQueriesPerSecond: slowQueryDelta / querySeconds,
    windowSeconds: writeSeconds,
  }
}

// buildRateOption 生成最近 30 分钟所选速率指标的折线图，支持滚轮/拖拽缩放与时间轴滑块。
function buildRateOption(points: RatePoint[], metric: RateMetricOption, zoom: RateZoom, theme: ChartTheme): EChartsOption {
  const color = theme[metric.chartColor] as string
  return {
    textStyle: { color: theme.text2 },
    tooltip: {
      trigger: 'axis',
      backgroundColor: theme.tooltipBg,
      borderColor: theme.tooltipBorder,
      textStyle: { color: theme.tooltipText },
      axisPointer: { lineStyle: { color: theme.axisPointer }, crossStyle: { color: theme.axisPointer } },
      formatter: (params: any) => {
        const list = Array.isArray(params) ? params : [params]
        const point = points[list[0]?.dataIndex ?? 0]
        if (!point) return ''
        const time = point.sampledAt || new Date(point.atMs).toLocaleTimeString('zh-CN', { hour12: false })
        return [
          `<b>${time}</b>`,
          `<span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${color};margin-right:6px"></span>` +
            `${metric.label}：${formatRateMetric(point[metric.key], metric)}`,
          `采样窗口：${point.windowSeconds.toFixed(1)} 秒`,
        ].join('<br/>')
      },
    },
    // 每秒追加数据时使用短动画增量更新，保持曲线连续过渡而非整图重绘闪烁。
    animationDurationUpdate: 300,
    animationEasingUpdate: 'linear',
    grid: { left: 76, right: 24, top: 32, bottom: 64 },
    xAxis: {
      type: 'time',
      axisLine: { lineStyle: { color: theme.axisLine } },
      axisLabel: {
        color: theme.text3,
        formatter: (value: number) => new Date(value).toLocaleTimeString('zh-CN', { hour12: false }),
      },
      splitLine: { lineStyle: { color: theme.splitLine } },
    },
    dataZoom: [
      {
        type: 'inside',
        xAxisIndex: 0,
        start: zoom.start,
        end: zoom.end,
        filterMode: 'none',
        zoomOnMouseWheel: true,
        moveOnMouseMove: true,
        moveOnMouseWheel: false,
      },
      {
        type: 'slider',
        xAxisIndex: 0,
        start: zoom.start,
        end: zoom.end,
        filterMode: 'none',
        height: 18,
        bottom: 10,
        brushSelect: false,
        showDetail: true,
        borderColor: theme.axisLine,
        backgroundColor: 'rgba(127, 127, 127, 0.08)',
        textStyle: { color: theme.text3 },
        fillerColor: 'rgba(127, 127, 127, 0.12)',
        dataBackground: {
          lineStyle: { color: theme.axisLine },
          areaStyle: { color: 'rgba(127, 127, 127, 0.12)' },
        },
        handleStyle: { color: theme.accent, borderColor: theme.accent },
        moveHandleStyle: { color: theme.axisLine },
        labelFormatter: (value: number) => new Date(value).toLocaleTimeString('zh-CN', { hour12: false }),
      },
    ],
    yAxis: {
      type: 'value',
      min: 0,
      name: metric.unit,
      nameTextStyle: { color: theme.text3, fontSize: 11 },
      splitLine: { lineStyle: { color: theme.splitLine } },
      axisLabel: { color: theme.text3, formatter: (value: number) => (metric.bytes ? formatBytes(value) : formatCount(value)) },
    },
    series: [
      {
        name: metric.label,
        type: 'line',
        smooth: metric.smooth,
        smoothMonotone: 'x',
        showSymbol: false,
        sampling: 'lttb',
        data: points.map((point) => [point.atMs, point[metric.key]]),
        lineStyle: { width: 2, color },
        itemStyle: { color },
        areaStyle: metric.area ? { color, opacity: 0.16 } : undefined,
      },
    ],
  }
}

// metricCell 按数据指标状态渲染行数与首末时间。
function metricCell(metrics: StableDataMetrics | undefined, field: 'rowCount' | 'firstTs' | 'lastTs') {
  const state = metricsState(metrics?.metricsStatus)
  if (state === 'ok') {
    if (field === 'rowCount') return formatInt(metrics?.rowCount)
    return metrics?.[field] || '-'
  }
  if (state === 'timeout') {
    return <Tag color="orange">超时</Tag>
  }
  if (state === 'error') {
    return (
      <Tooltip title={metrics?.metricsError || '统计失败'}>
        <Tag color="red">失败</Tag>
      </Tooltip>
    )
  }
  if (state === 'skipped') {
    return <span style={{ color: 'var(--text-3)' }}>未统计</span>
  }
  return <span style={{ color: 'var(--text-3)' }}>未统计</span>
}

interface VolumeRow {
  stable: string
  comment: string
  tableCount: number
  rowCount: number
  firstTs: string
  lastTs: string
}

// volumeRows 取出已完成数据量统计的超表，按行数倒序，供图表与结论使用。
function volumeRows(stables: StableStats[], metricsMap: Record<string, StableDataMetrics>): VolumeRow[] {
  const rows: VolumeRow[] = []
  for (const item of stables) {
    const metrics = metricsMap[item.stable]
    if (metricsState(metrics?.metricsStatus) !== 'ok') continue
    rows.push({
      stable: item.stable,
      comment: item.comment,
      tableCount: Number(item.tableCount) || 0,
      rowCount: Number(metrics?.rowCount) || 0,
      firstTs: metrics?.firstTs || '',
      lastTs: metrics?.lastTs || '',
    })
  }
  return rows.sort((a, b) => b.rowCount - a.rowCount)
}

// 超表数据行数对比图的 grid 边距；自定义悬浮详情按同一坐标换算悬停行。
const VOLUME_GRID = { left: 180, right: 96, top: 16, bottom: 28 }

// buildVolumeOption 超表数据行数对比：横向柱状图，最大的一张单独高亮并标注数值。
function buildVolumeOption(rows: VolumeRow[], theme: ChartTheme): EChartsOption {
  // 横向柱状图自下而上绘制，反转后行数最多的超表落在顶部。
  const ordered = [...rows].reverse()
  return {
    textStyle: { color: theme.text2 },
    // 使用页面内独立悬浮卡片展示详情，避免 ECharts 原生 tooltip 跟随鼠标移动后难以移入。
    tooltip: { show: false },
    grid: { ...VOLUME_GRID },
    xAxis: {
      type: 'value',
      axisLine: { lineStyle: { color: theme.axisLine } },
      axisLabel: { color: theme.text3, formatter: (value: number) => `${formatCount(value)} 行` },
      splitLine: { lineStyle: { color: theme.splitLine } },
    },
    yAxis: {
      type: 'category',
      data: ordered.map((item) => item.stable),
      axisLine: { lineStyle: { color: theme.axisLine } },
      axisLabel: { fontSize: 11, color: theme.text3 },
    },
    series: [
      {
        type: 'bar',
        barMaxWidth: 16,
        data: ordered.map((item, index) => ({
          value: Number(item.rowCount) || 0,
          // 最后一条即行数最多的超表，红色高亮；其余统一蓝色。
          itemStyle: {
            color: index === ordered.length - 1 ? theme.red : theme.blue,
            borderRadius: [0, 3, 3, 0],
          },
        })),
        label: {
          show: true,
          position: 'right',
          fontSize: 11,
          color: theme.text2,
          formatter: (params: any) => `${formatCount(params.value)} 行`,
        },
      },
    ],
  }
}

export function StoragePage(props: Props) {
  const chartTheme = useChartTheme()
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<StorageStatsRes>({})
  const [stables, setStables] = useState<StableStats[]>([])
  const [stableCount, setStableCount] = useState(0)
  const [stablePage, setStablePage] = useState(1)
  const [stablePageSize, setStablePageSize] = useState(10)
  const [metricsMap, setMetricsMap] = useState<Record<string, StableDataMetrics>>({})
  const [pageMetricsLoading, setPageMetricsLoading] = useState(false)
  const [loadedAt, setLoadedAt] = useState('')
  const [rowLoading, setRowLoading] = useState<Record<string, boolean>>({})
  const [clearTarget, setClearTarget] = useState<StableStats | null>(null)
  const [clearing, setClearing] = useState(false)
  const [volumeTip, setVolumeTip] = useState<{ item: VolumeRow; left: number; top: number } | null>(null)

  const [clusterData, setClusterData] = useState<GetClusterStatsRes>({})
  const [clusterLoading, setClusterLoading] = useState(false)
  const [clusterError, setClusterError] = useState('')

  const [writeData, setWriteData] = useState<GetWriteStatsRes>({})
  const [queryData, setQueryData] = useState<GetQueryStatsRes>({})
  const [runtimeLoading, setRuntimeLoading] = useState(false)
  const [runtimeError, setRuntimeError] = useState('')
  const [windowRate, setWindowRate] = useState<RuntimeWindowRate | null>(null)
  const [rateHistory, setRateHistory] = useState<RatePoint[]>([])
  const [rateMetric, setRateMetric] = useState<RateMetricKey>('insertRowsPerSecond')
  const [autoRefresh, setAutoRefresh] = useState(false)
  const runtimeSnapshotsRef = useRef<RuntimeSnapshot[]>([])
  const storageSeqRef = useRef(0)
  const clusterSeqRef = useRef(0)
  const runtimeSeqRef = useRef(0)
  const appsSeqRef = useRef(0)
  const tsmaSeqRef = useRef(0)
  const streamSeqRef = useRef(0)
  const runtimeInFlightRef = useRef(false)
  const rateZoomRef = useRef<RateZoom>({ ...DEFAULT_RATE_ZOOM })
  const [rateZoomTick, setRateZoomTick] = useState(0)
  const volumeChartRef = useRef<HTMLDivElement | null>(null)
  const volumeTipTimerRef = useRef<number | null>(null)

  const [runningPageSize, setRunningPageSize] = useState(DEFAULT_RUNNING_PAGE_SIZE)

  // 正在执行的 SQL：游标分页由 TanStack Query 统一管理缓存、加载态与错误。
  const runningPagers = useCursorQueries<StorageRunningQuery, { pageSize: number }, { total: number; sampledAt: string }>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'listRunningQueries',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<ListRunningQueriesRes>(
        props.settings,
        'iecscope.listRunningQueries',
        { pageSize: params.pageSize, pageToken: pageToken || '' },
        { signal },
      )
      return {
        items: res.items ?? [],
        nextPageToken: res.nextPageToken ?? '',
        meta: { total: Number(res.total) || 0, sampledAt: res.sampledAt ?? '' },
      }
    },
  })
  const runningPager = runningPagers.getPager('running')
  const runningItems = runningPager.items
  const runningPage = runningPager.page
  const runningLoading = runningPager.loading
  const runningLoaded = runningPager.loaded
  const runningError = runningPager.error ? describeError(runningPager.error) : ''
  const runningTotal = runningPager.meta?.total ?? 0
  const runningSampledAt = runningPager.meta?.sampledAt ?? ''

  const [appsData, setAppsData] = useState<ListStorageAppsRes>({})
  const [appsItems, setAppsItems] = useState<StorageApp[]>([])
  const [appsTotal, setAppsTotal] = useState(0)
  const [appsPage, setAppsPage] = useState(1)
  const [appsPageSize, setAppsPageSize] = useState(DEFAULT_APPS_PAGE_SIZE)
  const [appsLoading, setAppsLoading] = useState(false)
  const [appsError, setAppsError] = useState('')
  const [appsLoaded, setAppsLoaded] = useState(false)

  const [tsmas, setTsmas] = useState<StorageTsma[]>([])
  const [tsmaTotal, setTsmaTotal] = useState(0)
  const [tsmaPage, setTsmaPage] = useState(1)
  const [tsmaPageSize, setTsmaPageSize] = useState(DEFAULT_TSMA_PAGE_SIZE)
  const [tsmaLoading, setTsmaLoading] = useState(false)
  const [tsmaError, setTsmaError] = useState('')
  const [tsmaSampledAt, setTsmaSampledAt] = useState('')
  const [dropTsmaTarget, setDropTsmaTarget] = useState<StorageTsma | null>(null)
  const [dropTsmaLoading, setDropTsmaLoading] = useState(false)

  const [streams, setStreams] = useState<StorageStream[]>([])
  const [streamTotal, setStreamTotal] = useState(0)
  const [streamPage, setStreamPage] = useState(1)
  const [streamPageSize, setStreamPageSize] = useState(DEFAULT_STREAM_PAGE_SIZE)
  const [streamLoading, setStreamLoading] = useState(false)
  const [streamError, setStreamError] = useState('')
  const [streamSampledAt, setStreamSampledAt] = useState('')
  const [dropStreamTarget, setDropStreamTarget] = useState<StorageStream | null>(null)
  const [dropStreamLoading, setDropStreamLoading] = useState(false)
  const [streamActionKey, setStreamActionKey] = useState('')

  // 存储场景：容量概览与超表明细分别独立接口并行加载；数据指标由超表统计表格按当前页按钮触发。
  async function load() {
    const seq = ++storageSeqRef.current
    setLoading(true)
    try {
      const [overviewRes, stableRes] = await Promise.all([
        invoke<StorageStatsRes>(props.settings, 'iecscope.getStorageStats', {}),
        invoke<ListStableStatsRes>(props.settings, 'iecscope.listStableStats', {}),
      ])
      if (seq !== storageSeqRef.current) return
      setData(overviewRes)
      setStables(stableRes.items ?? [])
      setStableCount(Number(stableRes.stableCount) || 0)
      setMetricsMap({})
      setLoadedAt(new Date().toLocaleTimeString('zh-CN', { hour12: false }))
      props.onError('')
    } catch (error) {
      if (seq !== storageSeqRef.current) return
      props.onError(describeError(error))
    } finally {
      if (seq === storageSeqRef.current) setLoading(false)
    }
  }

  // 场景一：集群/节点拓扑，变化频率低，页面首次进入或手动刷新时调用。
  async function loadCluster() {
    const seq = ++clusterSeqRef.current
    setClusterLoading(true)
    try {
      const res = await invoke<GetClusterStatsRes>(props.settings, 'iecscope.getClusterStats', {})
      if (seq !== clusterSeqRef.current) return
      setClusterData(res)
      setClusterError('')
    } catch (error) {
      if (seq !== clusterSeqRef.current) return
      setClusterError(describeError(error))
    } finally {
      if (seq === clusterSeqRef.current) setClusterLoading(false)
    }
  }

  // 场景二：运行态写入/查询汇总，轻量接口，支持 1s 自动刷新；最近速率由前端按 1 分钟滑动窗口累计值差分计算。
  async function loadRuntime(background = false) {
    // 自动刷新与手动刷新可能并发，只接受最新一次请求的响应，避免旧采样覆盖基线。
    const seq = ++runtimeSeqRef.current
    runtimeInFlightRef.current = true
    // 后台每秒刷新不显示按钮 loading，避免刷新按钮持续闪烁。
    if (!background) setRuntimeLoading(true)
    try {
      const [writeRes, queryRes] = await Promise.all([
        invoke<GetWriteStatsRes>(props.settings, 'iecscope.getWriteStats', {}),
        invoke<GetQueryStatsRes>(props.settings, 'iecscope.getQueryStats', {}),
      ])
      if (seq !== runtimeSeqRef.current) return
      const writeAtMs = parseServerTime(writeRes.sampledAt)
      const queryAtMs = parseServerTime(queryRes.sampledAt)
      let rate: RuntimeWindowRate | null = null
      if (writeAtMs > 0 && queryAtMs > 0 && writeRes.ingest && queryRes.query) {
        const current: RuntimeSnapshot = {
          writeAtMs,
          queryAtMs,
          ingest: writeRes.ingest,
          query: queryRes.query,
        }
        const history = runtimeSnapshotsRef.current
        const last = history[history.length - 1]
        if (last && hasCounterRollback(last, current)) {
          // 应用重启导致累计值回退时只保留当前采样作为新基线，等窗口重新累计。
          runtimeSnapshotsRef.current = [current]
        } else {
          const nextSnapshots = [...history, current].filter(
            (item) => item.writeAtMs >= writeAtMs - RATE_SNAPSHOT_KEEP_MS
          )
          runtimeSnapshotsRef.current = nextSnapshots
          rate = computeWindowRate(nextSnapshots, current)
          if (rate) {
            const point: RatePoint = {
              ...rate,
              atMs: writeAtMs,
              sampledAt: writeRes.sampledAt || queryRes.sampledAt || '',
            }
            setRateHistory((prev) => {
              const minAt = writeAtMs - RATE_HISTORY_WINDOW_MS
              return [...prev.filter((item) => item.atMs >= minAt), point]
            })
          }
        }
      }
      setWindowRate(rate)
      setWriteData(writeRes)
      setQueryData(queryRes)
      setRuntimeError('')
    } catch (error) {
      if (seq !== runtimeSeqRef.current) return
      setRuntimeError(describeError(error))
    } finally {
      if (seq === runtimeSeqRef.current) {
        runtimeInFlightRef.current = false
        setRuntimeLoading(false)
      }
    }
  }

  // 场景三：当前正在执行的 SQL/操作（perf_queries，含写入/查询/删除等），进入页面时初始化加载，也可手动刷新排查慢 SQL。
  // 游标分页：run 生成新列表并回到第 0 页；翻页使用统一游标分页 hook，只保留当前页数据。
  function loadRunningQueries(size = runningPageSize) {
    setRunningPageSize(size)
    runningPagers.run('running', { pageSize: size })
  }

  // 场景四：接入应用明细，进入页面时初始化加载，也可手动刷新查看各客户端进程的累计写入/查询统计。
  // 常规分页：pageNum 从 1 开始，响应回显页码/每页条数与总数。
  async function loadApps(pageNum = appsPage, size = appsPageSize) {
    const seq = ++appsSeqRef.current
    setAppsLoading(true)
    try {
      const res = await invoke<ListStorageAppsRes>(props.settings, 'iecscope.listStorageApps', {
        pageSize: size,
        pageNum,
      })
      if (seq !== appsSeqRef.current) return
      setAppsData(res)
      setAppsItems(res.items ?? [])
      setAppsTotal(Number(res.total) || 0)
      setAppsPage(pageNum)
      setAppsPageSize(size)
      setAppsLoaded(true)
      setAppsError('')
    } catch (error) {
      if (seq !== appsSeqRef.current) return
      setAppsError(describeError(error))
    } finally {
      if (seq === appsSeqRef.current) setAppsLoading(false)
    }
  }

  // 场景五：物化聚合（TSMA）元数据列表，常规分页读取 information_schema.ins_tsmas 并关联后台流状态。
  async function loadTsmas(pageNum = tsmaPage, size = tsmaPageSize) {
    const seq = ++tsmaSeqRef.current
    setTsmaLoading(true)
    try {
      const res = await invoke<ListTsmasRes>(props.settings, 'iecscope.listTsmas', {
        pageSize: size,
        pageNum,
      })
      if (seq !== tsmaSeqRef.current) return
      setTsmas(res.items ?? [])
      setTsmaTotal(Number(res.total) || 0)
      setTsmaPage(pageNum)
      setTsmaPageSize(size)
      setTsmaSampledAt(res.sampledAt ?? '')
      setTsmaError('')
    } catch (error) {
      if (seq !== tsmaSeqRef.current) return
      setTsmaError(describeError(error))
    } finally {
      if (seq === tsmaSeqRef.current) setTsmaLoading(false)
    }
  }

  // 场景六：流式计算元数据列表，常规分页读取 information_schema.ins_streams。
  async function loadStreams(pageNum = streamPage, size = streamPageSize) {
    const seq = ++streamSeqRef.current
    setStreamLoading(true)
    try {
      const res = await invoke<ListStreamsRes>(props.settings, 'iecscope.listStreams', {
        pageSize: size,
        pageNum,
      })
      if (seq !== streamSeqRef.current) return
      setStreams(res.items ?? [])
      setStreamTotal(Number(res.total) || 0)
      setStreamPage(pageNum)
      setStreamPageSize(size)
      setStreamSampledAt(res.sampledAt ?? '')
      setStreamError('')
    } catch (error) {
      if (seq !== streamSeqRef.current) return
      setStreamError(describeError(error))
    } finally {
      if (seq === streamSeqRef.current) setStreamLoading(false)
    }
  }

  // 删除 TSMA：会同时删除隐藏结果超表与预聚合结果，按用户输入名称二次确认。
  async function dropTsma() {
    const target = dropTsmaTarget
    if (!target) return
    setDropTsmaLoading(true)
    try {
      await invoke(props.settings, 'iecscope.dropTsma', { tsmaName: target.tsmaName })
      message.success(`已删除 TSMA ${target.tsmaName}`)
      setDropTsmaTarget(null)
      void loadTsmas(1, tsmaPageSize)
      void loadStreams()
    } catch (error) {
      message.error(`删除 TSMA 失败：${describeError(error)}`)
    } finally {
      setDropTsmaLoading(false)
    }
  }

  // 停止/启动流计算：STOP 保留定义与进度，START 从保存进度继续消费。
  function confirmStreamLifecycle(stream: StorageStream, action: 'stop' | 'start') {
    const isStop = action === 'stop'
    Modal.confirm({
      title: isStop ? '停止流式计算' : '启动流式计算',
      content: isStop
        ? `将执行 STOP STREAM ${stream.streamName}，暂停流处理但保留流定义、已处理进度与已写入结果，后续可重新启动。`
        : `将执行 START STREAM ${stream.streamName}，从保存的进度继续消费；暂停期间写入的数据会作为历史数据处理。`,
      okText: isStop ? '停止' : '启动',
      okButtonProps: isStop ? { danger: true } : undefined,
      cancelText: '取消',
      onOk: async () => {
        const key = `${action}:${stream.streamName}`
        setStreamActionKey(key)
        try {
          await invoke(props.settings, isStop ? 'iecscope.stopStream' : 'iecscope.startStream', {
            streamName: stream.streamName,
          })
          message.success(`${isStop ? '已停止' : '已启动'}流 ${stream.streamName}`)
          void loadStreams()
        } catch (error) {
          message.error(`${isStop ? '停止' : '启动'}流失败：${describeError(error)}`)
        } finally {
          setStreamActionKey('')
        }
      },
    })
  }

  // 删除流：仅删除流定义与处理任务，输出表和已写入历史保留；删除后不能 START 恢复。
  async function dropStream() {
    const target = dropStreamTarget
    if (!target) return
    setDropStreamLoading(true)
    try {
      await invoke(props.settings, 'iecscope.dropStream', { streamName: target.streamName })
      message.success(`已删除流 ${target.streamName}（输出表与历史数据保留）`)
      setDropStreamTarget(null)
      void loadStreams(1, streamPageSize)
      void loadTsmas()
    } catch (error) {
      message.error(`删除流失败：${describeError(error)}`)
    } finally {
      setDropStreamLoading(false)
    }
  }

  // 当前超表统计分页对应的超表名集合，用于按页触发数据指标统计。
  function getCurrentPageStableNames() {
    const totalPages = Math.max(1, Math.ceil(stables.length / stablePageSize))
    const page = Math.min(stablePage, totalPages)
    return stables.slice((page - 1) * stablePageSize, page * stablePageSize).map((item) => item.stable)
  }

  // 按当前页查询数据量：只统计当前表格页的超表，避免一次扫描全部超表数据块。
  async function refreshPageMetrics() {
    const names = getCurrentPageStableNames()
    if (names.length === 0) return
    setPageMetricsLoading(true)
    try {
      const res = await invoke<GetStableDataMetricsRes>(props.settings, 'iecscope.getStableDataMetrics', {
        stables: names,
      })
      setMetricsMap((prev) => {
        const next = { ...prev }
        for (const item of res.items ?? []) {
          next[item.stable] = item
        }
        return next
      })
      if (res.partial) {
        message.warning('部分超表数据量统计超时或失败，可点击对应行「统计」重试')
      }
    } catch (error) {
      message.error(describeError(error))
    } finally {
      setPageMetricsLoading(false)
    }
  }

  // 单表刷新数据量：只统计一行，避免为了看一张表触发全页扫描。
  async function refreshMetrics(stable: string) {
    setRowLoading((prev) => ({ ...prev, [stable]: true }))
    try {
      const res = await invoke<GetStableDataMetricsRes>(props.settings, 'iecscope.getStableDataMetrics', {
        stables: [stable],
      })
      const updated = res.items?.[0]
      if (updated) {
        setMetricsMap((prev) => ({ ...prev, [updated.stable]: updated }))
        const state = metricsState(updated.metricsStatus)
        if (state === 'timeout' || state === 'error') {
          message.warning(`${stable} 数据量统计未完成：${updated.metricsError || '超时'}`)
        }
      }
    } catch (error) {
      message.error(describeError(error))
    } finally {
      setRowLoading((prev) => ({ ...prev, [stable]: false }))
    }
  }

  // 清空超表数据：单条 DELETE 清空全部子表数据，保留超表、子表结构与标签。
  async function clearStableData() {
    const target = clearTarget
    if (!target) return
    setClearing(true)
    try {
      const res = await invoke<{ stable: string; deletedRows: number }>(
        props.settings,
        'iecscope.clearStableData',
        { stable: target.stable }
      )
      const deleted = Number(res.deletedRows) || 0
      message.success(
        deleted > 0
          ? `已清空 ${res.stable}，删除 ${formatInt(deleted)} 行数据`
          : `已清空 ${res.stable}（无可统计数据行）`
      )
      setClearTarget(null)
      // 只刷新该行数据量，避免为了看结果触发整页全量扫描。
      void refreshMetrics(target.stable)
    } catch (error) {
      message.error(`清空超表失败：${describeError(error)}`)
    } finally {
      setClearing(false)
    }
  }

  useEffect(() => {
    // 切换连接设置时清空上一环境的全部面板数据，避免残留数据被误认为当前环境结果。
    runtimeSnapshotsRef.current = []
    setWindowRate(null)
    setRateHistory([])
    setData({})
    setStables([])
    setStableCount(0)
    setStablePage(1)
    setStablePageSize(10)
    setMetricsMap({})
    setPageMetricsLoading(false)
    setClusterData({})
    setClusterError('')
    setWriteData({})
    setQueryData({})
    setRuntimeError('')
    runningPagers.reset('running')
    setRunningPageSize(DEFAULT_RUNNING_PAGE_SIZE)
    setAppsData({})
    setAppsItems([])
    setAppsTotal(0)
    setAppsPage(1)
    setAppsPageSize(DEFAULT_APPS_PAGE_SIZE)
    setAppsError('')
    setAppsLoaded(false)
    setTsmas([])
    setTsmaTotal(0)
    setTsmaPage(1)
    setTsmaPageSize(DEFAULT_TSMA_PAGE_SIZE)
    setTsmaError('')
    setTsmaSampledAt('')
    setDropTsmaTarget(null)
    setStreams([])
    setStreamTotal(0)
    setStreamPage(1)
    setStreamPageSize(DEFAULT_STREAM_PAGE_SIZE)
    setStreamError('')
    setStreamSampledAt('')
    setDropStreamTarget(null)
    setStreamActionKey('')
    // 进入页面及切换连接设置时初始化加载除数据指标外的全部接口，
    // 数据指标（getStableDataMetrics）由超表统计表格的「查询数据量」按当前页或行内「统计」按需触发。
    void load()
    void loadCluster()
    void loadRuntime()
    loadRunningQueries(DEFAULT_RUNNING_PAGE_SIZE)
    void loadApps(1, DEFAULT_APPS_PAGE_SIZE)
    void loadTsmas(1, DEFAULT_TSMA_PAGE_SIZE)
    void loadStreams(1, DEFAULT_STREAM_PAGE_SIZE)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.settings])

  useEffect(() => {
    // 页面切走时丢弃累计值快照并让在途请求失效，恢复后重新采样，避免把暂停区间计入滑动窗口速率。
    if (props.active === false) {
      runtimeSeqRef.current += 1
      runtimeInFlightRef.current = false
      runtimeSnapshotsRef.current = []
      setRuntimeLoading(false)
      setVolumeTip(null)
    }
  }, [props.active])

  useEffect(() => {
    return () => {
      if (volumeTipTimerRef.current) window.clearTimeout(volumeTipTimerRef.current)
    }
  }, [])

  useEffect(() => {
    setVolumeTip(null)
  }, [metricsMap])

  useEffect(() => {
    if (!autoRefresh || props.active === false) return
    const handleVisibilityChange = () => {
      if (document.hidden) runtimeSnapshotsRef.current = []
    }
    document.addEventListener('visibilitychange', handleVisibilityChange)
    const timer = window.setInterval(() => {
      // 上一次采样尚未返回时跳过本次 tick，避免慢响应下请求按秒堆积且全部被 seq 丢弃。
      if (!document.hidden && !runtimeInFlightRef.current) {
        void loadRuntime(true)
      }
    }, RATE_REFRESH_MS)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', handleVisibilityChange)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoRefresh, props.settings, props.active])

  const database = data.database
  const currentPageStableNames = getCurrentPageStableNames()
  const volume = volumeRows(stables, metricsMap)
  const volumeMax = volume[0]
  const metricsPartial = Object.values(metricsMap).some((item) => {
    const state = metricsState(item.metricsStatus)
    return state === 'timeout' || state === 'error'
  })

  function clearVolumeTipTimer() {
    if (volumeTipTimerRef.current) {
      window.clearTimeout(volumeTipTimerRef.current)
      volumeTipTimerRef.current = null
    }
  }

  function scheduleVolumeTipHide() {
    clearVolumeTipTimer()
    volumeTipTimerRef.current = window.setTimeout(() => setVolumeTip(null), 250)
  }

  // 图表行按数据量倒序展示，按鼠标所在行号换算到 yAxis 的从下到上索引。
  function handleVolumeMouseMove(event: ReactMouseEvent<HTMLDivElement>) {
    const el = volumeChartRef.current
    if (!el || volume.length === 0) return
    const rect = el.getBoundingClientRect()
    const x = event.clientX - rect.left
    const y = event.clientY - rect.top
    const plotWidth = rect.width - VOLUME_GRID.left - VOLUME_GRID.right
    const plotHeight = rect.height - VOLUME_GRID.top - VOLUME_GRID.bottom
    if (
      plotWidth <= 0 ||
      plotHeight <= 0 ||
      x < VOLUME_GRID.left ||
      x > rect.width - VOLUME_GRID.right ||
      y < VOLUME_GRID.top ||
      y > VOLUME_GRID.top + plotHeight
    ) {
      scheduleVolumeTipHide()
      return
    }
    const ordered = [...volume].reverse()
    const slot = Math.floor(((y - VOLUME_GRID.top) / plotHeight) * ordered.length)
    const index = Math.min(ordered.length - 1, Math.max(0, ordered.length - 1 - slot))
    const item = ordered[index]
    if (!item) return
    clearVolumeTipTimer()
    setVolumeTip((prev) => {
      // 同一行内移动保持卡片位置稳定，方便鼠标直接移入并选中复制。
      if (prev && prev.item.stable === item.stable) return prev
      const cardWidth = Math.min(360, Math.max(240, rect.width - 16))
      const cardHeight = 168
      const placeRight = x + 16 + cardWidth <= rect.width - 8
      const rawLeft = placeRight ? x + 16 : x - cardWidth - 16
      const left = Math.min(Math.max(8, rawLeft), Math.max(8, rect.width - cardWidth - 8))
      const rawTop = y - cardHeight / 2
      const top = Math.min(Math.max(8, rawTop), Math.max(8, rect.height - cardHeight - 8))
      return { item, left, top }
    })
  }

  const cluster = clusterData.cluster
  const ingest = writeData.ingest
  const query = queryData.query
  const dnodes = cluster?.dnodes ?? []
  const mnodes = cluster?.mnodes ?? []
  const vgroups = clusterData.vgroups ?? []
  const tsmaStreamNames = new Set(tsmas.map((item) => item.streamName).filter(Boolean))
  const runningStreamCount = streams.filter((item) => String(item.status).toLowerCase() === 'running').length
  const stoppedStreamCount = streams.filter((item) => String(item.status).toLowerCase() === 'stopped').length
  const clusterDnodeReady = dnodes.filter((node) => String(node.status).toLowerCase() === 'ready').length
  const clusterMnodeReady = mnodes.filter((node) => String(node.status).toLowerCase() === 'ready').length
  const dnodeReady = clusterDnodeReady
  const dnodeTotal = dnodes.length

  const insertRowsPerSecond = windowRate ? windowRate.insertRowsPerSecond : 0
  const rateMetricOption = RATE_METRICS.find((item) => item.key === rateMetric) ?? RATE_METRICS[0]

  const stableColumns: ColumnsType<StableStats> = [
    {
      title: '超表',
      dataIndex: 'stable',
      key: 'stable',
      width: 220,
      // 描述过长会挤压其余列，改为悬停超表名展示。
      render: (value: string, item) => (
        <Tooltip title={item.comment || '无描述'}>
          <code style={{ cursor: 'help' }}>{value}</code>
        </Tooltip>
      ),
    },
    {
      title: '列/标签',
      key: 'schema',
      width: 110,
      render: (_, item) => `${formatInt(item.columnCount)} / ${formatInt(item.tagCount)}`,
    },
    {
      title: '子表数',
      dataIndex: 'tableCount',
      key: 'tableCount',
      width: 110,
      sorter: (a, b) => Number(a.tableCount) - Number(b.tableCount),
      render: (value: number) => formatInt(value),
    },
    {
      title: '数据行数',
      key: 'rowCount',
      width: 140,
      sorter: (a, b) => (Number(metricsMap[a.stable]?.rowCount) || 0) - (Number(metricsMap[b.stable]?.rowCount) || 0),
      render: (_, item) => metricCell(metricsMap[item.stable], 'rowCount'),
    },
    {
      title: '数据量',
      key: 'dataSizeBytes',
      width: 110,
      sorter: (a, b) => (Number(a.dataSizeBytes) || 0) - (Number(b.dataSizeBytes) || 0),
      render: (_, item) => formatBytes(item.dataSizeBytes),
    },
    {
      title: (
        <Tooltip title="按压缩后数据块大小 × 100 ÷ 压缩率反推的未压缩估算大小">
          <span>原始大小</span>
        </Tooltip>
      ),
      key: 'rawDataSizeBytes',
      width: 120,
      sorter: (a, b) => (Number(a.rawDataSizeBytes) || 0) - (Number(b.rawDataSizeBytes) || 0),
      render: (_, item) => (Number(item.rawDataSizeBytes) > 0 ? formatBytes(item.rawDataSizeBytes) : '-'),
    },
    {
      title: '压缩率',
      key: 'compressionRatio',
      width: 95,
      sorter: (a, b) => (Number(a.compressionRatio) || 0) - (Number(b.compressionRatio) || 0),
      render: (_, item) => {
        const ratio = Number(item.compressionRatio) || 0
        return ratio > 0 ? `${ratio.toFixed(2)}%` : '-'
      },
    },
    {
      title: '数据块数',
      dataIndex: 'totalBlocks',
      key: 'totalBlocks',
      width: 110,
      sorter: (a, b) => (Number(a.totalBlocks) || 0) - (Number(b.totalBlocks) || 0),
      render: (value: number) => formatInt(value),
    },
    {
      title: '平均块大小',
      dataIndex: 'averageBlockSizeBytes',
      key: 'averageBlockSizeBytes',
      width: 120,
      sorter: (a, b) => (Number(a.averageBlockSizeBytes) || 0) - (Number(b.averageBlockSizeBytes) || 0),
      render: (value: number) => formatBytes(value),
    },
    {
      title: '平均块行数',
      dataIndex: 'avgRowsPerBlock',
      key: 'avgRowsPerBlock',
      width: 110,
      sorter: (a, b) => (Number(a.avgRowsPerBlock) || 0) - (Number(b.avgRowsPerBlock) || 0),
      render: (value: number) => (Number(value) > 0 ? Number(value).toFixed(1) : '-'),
    },
    {
      title: '磁盘行数估算',
      dataIndex: 'blockRows',
      key: 'blockRows',
      width: 130,
      sorter: (a, b) => (Number(a.blockRows) || 0) - (Number(b.blockRows) || 0),
      render: (value: number) => formatInt(value),
    },
    {
      title: '内存行数',
      dataIndex: 'inMemRows',
      key: 'inMemRows',
      width: 110,
      sorter: (a, b) => (Number(a.inMemRows) || 0) - (Number(b.inMemRows) || 0),
      render: (value: number) => formatInt(value),
    },
    {
      title: 'STT 行数',
      dataIndex: 'sttRows',
      key: 'sttRows',
      width: 110,
      sorter: (a, b) => (Number(a.sttRows) || 0) - (Number(b.sttRows) || 0),
      render: (value: number) => formatInt(value),
    },
    {
      title: '文件集数',
      dataIndex: 'totalFilesets',
      key: 'totalFilesets',
      width: 100,
      sorter: (a, b) => (Number(a.totalFilesets) || 0) - (Number(b.totalFilesets) || 0),
      render: (value: number) => formatInt(value),
    },
    {
      title: 'VGroup 数',
      dataIndex: 'totalVgroups',
      key: 'totalVgroups',
      width: 100,
      sorter: (a, b) => (Number(a.totalVgroups) || 0) - (Number(b.totalVgroups) || 0),
      render: (value: number) => formatInt(value),
    },
    {
      title: '最早数据',
      key: 'firstTs',
      width: 180,
      render: (_, item) => metricCell(metricsMap[item.stable], 'firstTs'),
    },
    {
      title: '最新数据',
      key: 'lastTs',
      width: 180,
      render: (_, item) => metricCell(metricsMap[item.stable], 'lastTs'),
    },
    {
      title: '结构更新时间',
      dataIndex: 'lastUpdate',
      key: 'lastUpdate',
      width: 180,
      render: (value: string) => formatDisplayTime(value),
    },
    {
      title: '操作',
      key: 'action',
      width: 96,
      render: (_, item) => (
        <Space size={4}>
          <Tooltip title="重新统计该超表数据量">
            <Button
              type="text"
              aria-label="统计"
              size="small"
              icon={<BarChartOutlined />}
              loading={rowLoading[item.stable]}
              onClick={() => void refreshMetrics(item.stable)}
            />
          </Tooltip>
          <Tooltip title="清空该超表下全部子表数据，保留表结构与标签">
            <Button
              type="text"
              aria-label="清空数据"
              size="small"
              danger
              icon={<DeleteOutlined />}
              onClick={() => setClearTarget(item)}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  const dnodeColumns: ColumnsType<StorageDnode> = [
    { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
    { title: '端点', dataIndex: 'endpoint', key: 'endpoint', width: 180 },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 96,
      render: (value: string) => (
        <Tag color={String(value).toLowerCase() === 'ready' ? 'green' : 'red'}>{value || '-'}</Tag>
      ),
    },
    {
      title: 'VNodes',
      key: 'vnodes',
      width: 120,
      render: (_, item) => `${formatInt(item.vnodes)} / ${formatInt(item.supportVnodes)}`,
    },
    { title: '创建时间', dataIndex: 'createTime', key: 'createTime', width: 170, render: (value: string) => formatDisplayTime(value) },
    { title: '重启时间', dataIndex: 'rebootTime', key: 'rebootTime', width: 170, render: (value: string) => formatDisplayTime(value) },
  ]

  const mnodeColumns: ColumnsType<StorageMnode> = [
    { title: 'ID', dataIndex: 'id', key: 'id', width: 64 },
    { title: '端点', dataIndex: 'endpoint', key: 'endpoint', width: 180 },
    { title: '角色', dataIndex: 'role', key: 'role', width: 100 },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 96,
      render: (value: string) => (
        <Tag color={String(value).toLowerCase() === 'ready' ? 'green' : 'red'}>{value || '-'}</Tag>
      ),
    },
    { title: '创建时间', dataIndex: 'createTime', key: 'createTime', width: 170, render: (value: string) => formatDisplayTime(value) },
    { title: '角色时间', dataIndex: 'roleTime', key: 'roleTime', width: 170, render: (value: string) => formatDisplayTime(value) },
  ]

  const vgroupColumns: ColumnsType<StorageVGroup> = [
    { title: 'VGroup ID', dataIndex: 'vgroupId', key: 'vgroupId', width: 100 },
    { title: '表数量', dataIndex: 'tableCount', key: 'tableCount', width: 100, render: (value: number) => formatInt(value) },
    {
      title: '就绪',
      dataIndex: 'ready',
      key: 'ready',
      width: 90,
      render: (value: boolean) => <Tag color={value ? 'green' : 'red'}>{value ? '是' : '否'}</Tag>,
    },
    { title: 'VNode 数', dataIndex: 'vnodeCount', key: 'vnodeCount', width: 100 },
    { title: 'Leader DNode', dataIndex: 'leaderDnode', key: 'leaderDnode', width: 120, render: (value: number) => value || '-' },
  ]

  const runningColumns: ColumnsType<StorageRunningQuery> = [
    {
      title: '已执行',
      dataIndex: 'execMs',
      key: 'execMs',
      width: 130,
      sorter: (a, b) => Number(a.execMs) - Number(b.execMs),
      render: (value: number) => formatDurationMs(value),
    },
    { title: '执行 ID', dataIndex: 'queryId', key: 'queryId', width: 140 },
    { title: '应用', dataIndex: 'app', key: 'app', width: 120 },
    { title: '用户', dataIndex: 'user', key: 'user', width: 90 },
    { title: '发起端', dataIndex: 'endPoint', key: 'endPoint', width: 160 },
    { title: '创建时间', dataIndex: 'createTime', key: 'createTime', width: 170, render: (value: string) => formatDisplayTime(value) },
    { title: '阶段', dataIndex: 'phaseState', key: 'phaseState', width: 180 },
    {
      title: 'SQL',
      dataIndex: 'sql',
      key: 'sql',
      width: 360,
      render: (value: string) => (
        <Tooltip title={value}>
          <span style={{ fontFamily: 'monospace', fontSize: 12 }}>{value || '-'}</span>
        </Tooltip>
      ),
    },
  ]

  const appColumns: ColumnsType<StorageApp> = [
    {
      title: '应用',
      key: 'app',
      width: 180,
      render: (_, item) => (
        <Space direction="vertical" size={0}>
          <span>{item.name || '-'}</span>
          <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
            {item.ip || '-'}:{item.pid} · {item.appId}
          </span>
        </Space>
      ),
    },
    { title: '启动时间', dataIndex: 'startTime', key: 'startTime', width: 170, render: (value: string) => formatDisplayTime(value) },
    {
      title: '累计写入行数',
      dataIndex: 'insertRowCount',
      key: 'insertRowCount',
      width: 130,
      sorter: (a, b) => Number(a.insertRowCount) - Number(b.insertRowCount),
      render: (value: number) => formatInt(value),
    },
    {
      title: '累计写入字节',
      dataIndex: 'insertBytes',
      key: 'insertBytes',
      width: 130,
      render: (value: number) => formatBytes(value),
    },
    {
      title: '累计写入耗时',
      dataIndex: 'insertTimeMs',
      key: 'insertTimeMs',
      width: 140,
      render: (value: number) => `${formatInt(value)} ms`,
    },
    {
      title: '累计 INSERT 请求',
      dataIndex: 'insertRequestCount',
      key: 'insertRequestCount',
      width: 140,
      render: (value: number) => formatInt(value),
    },
    {
      title: '累计查询耗时',
      dataIndex: 'queryTimeMs',
      key: 'queryTimeMs',
      width: 140,
      render: (value: number) => `${formatInt(value)} ms`,
    },
    {
      title: '累计返回字节',
      dataIndex: 'fetchBytes',
      key: 'fetchBytes',
      width: 130,
      render: (value: number) => formatBytes(value),
    },
    {
      title: '慢查询',
      dataIndex: 'slowQueryCount',
      key: 'slowQueryCount',
      width: 90,
      render: (value: number) => formatInt(value),
    },
    {
      title: '当前处理中',
      dataIndex: 'currentRequestCount',
      key: 'currentRequestCount',
      width: 110,
    },
  ]

  const tsmaColumns: ColumnsType<StorageTsma> = [
    {
      title: 'TSMA 名称',
      dataIndex: 'tsmaName',
      key: 'tsmaName',
      width: 190,
      render: (value: string) => <code>{value || '-'}</code>,
    },
    {
      title: '源表',
      dataIndex: 'tableName',
      key: 'tableName',
      width: 220,
      render: (value: string) => <code>{value || '-'}</code>,
    },
    {
      title: '目标超表',
      key: 'targetStable',
      width: 220,
      render: (_, item) => (
        <Tooltip title={item.targetDb ? `${item.targetDb}.${item.targetStable}` : item.targetStable}>
          <code>{item.targetStable || '-'}</code>
        </Tooltip>
      ),
    },
    {
      title: '聚合窗口',
      dataIndex: 'interval',
      key: 'interval',
      width: 100,
      render: (value: string) => value || '-',
    },
    {
      title: '函数列表',
      dataIndex: 'funcList',
      key: 'funcList',
      width: 200,
      render: (value: string) => (
        <Tooltip title={value}>
          <span style={{ fontFamily: 'monospace', fontSize: 12 }}>{value || '-'}</span>
        </Tooltip>
      ),
    },
    {
      title: '关联流',
      key: 'stream',
      width: 190,
      render: (_, item) => (
        <Space direction="vertical" size={0}>
          <code>{item.streamName || '-'}</code>
          {item.streamStatus ? (
            <Space size={6}>
              <Tag color={streamStatusColor(item.streamStatus)}>{item.streamStatus}</Tag>
              {Number(item.realtimeLagMs) > 0 && (
                <span style={{ color: 'var(--text-3)', fontSize: 12 }}>延迟 {formatDurationMs(item.realtimeLagMs)}</span>
              )}
            </Space>
          ) : (
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>未匹配到流</span>
          )}
        </Space>
      ),
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 170,
      render: (value: string) => formatDisplayTime(value),
    },
    {
      title: '操作',
      key: 'action',
      width: 90,
      render: (_, item) => (
        <Tooltip title="删除 TSMA（同时删除隐藏结果超表与预聚合结果）">
          <Button
            type="text"
            aria-label="删除 TSMA"
            size="small"
            danger
            icon={<DeleteOutlined />}
            onClick={() => setDropTsmaTarget(item)}
          />
        </Tooltip>
      ),
    },
  ]

  const streamColumns: ColumnsType<StorageStream> = [
    {
      title: '流名称',
      dataIndex: 'streamName',
      key: 'streamName',
      width: 210,
      render: (value: string, item) => {
        const internal = isTsmaInternalStream(item, tsmaStreamNames)
        return (
          <Space size={6}>
            <code>{value || '-'}</code>
            {internal && (
              <Tooltip title="由 TSMA 后台计算创建，请通过删除对应 TSMA 管理">
                <Tag color="purple">TSMA 内部流</Tag>
              </Tooltip>
            )}
          </Space>
        )
      },
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 110,
      render: (value: string) => <Tag color={streamStatusColor(value)}>{value || '-'}</Tag>,
    },
    {
      title: '实时延迟',
      dataIndex: 'realtimeLagMs',
      key: 'realtimeLagMs',
      width: 110,
      sorter: (a, b) => Number(a.realtimeLagMs) - Number(b.realtimeLagMs),
      render: (value: number) => (Number(value) > 0 ? formatDurationMs(value) : '-'),
    },
    {
      title: '输入行速率',
      dataIndex: 'inputRowsPerSec1m',
      key: 'inputRowsPerSec1m',
      width: 120,
      sorter: (a, b) => Number(a.inputRowsPerSec1m) - Number(b.inputRowsPerSec1m),
      render: (value: number) => formatRate(value, '行/s'),
    },
    {
      title: '输出行速率',
      dataIndex: 'outputRowsPerSec1m',
      key: 'outputRowsPerSec1m',
      width: 120,
      sorter: (a, b) => Number(a.outputRowsPerSec1m) - Number(b.outputRowsPerSec1m),
      render: (value: number) => formatRate(value, '行/s'),
    },
    {
      title: '历史进度',
      dataIndex: 'historyProgressPct',
      key: 'historyProgressPct',
      width: 100,
      render: (value: number) => `${Math.min(100, Math.max(0, Number(value) || 0))}%`,
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 170,
      render: (value: string) => formatDisplayTime(value),
    },
    {
      title: 'SQL',
      dataIndex: 'sql',
      key: 'sql',
      width: 340,
      render: (value: string) => (
        <Tooltip title={value}>
          <span style={{ fontFamily: 'monospace', fontSize: 12 }}>{value || '-'}</span>
        </Tooltip>
      ),
    },
    {
      title: '消息',
      dataIndex: 'message',
      key: 'message',
      width: 180,
      render: (value: string) => (
        <Tooltip title={value}>
          <span style={{ fontSize: 12 }}>{value || '-'}</span>
        </Tooltip>
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 140,
      render: (_, item) => {
        const internal = isTsmaInternalStream(item, tsmaStreamNames)
        const running = String(item.status).toLowerCase() === 'running'
        return (
          <Space size={4}>
            <Tooltip title={internal ? 'TSMA 内部流请通过删除对应 TSMA 管理' : running ? '停止流（保留定义、进度与结果）' : '启动流（从保存进度继续消费）'}>
              <Button
                type="text"
                aria-label={running ? '停止流' : '启动流'}
                size="small"
                disabled={internal}
                loading={streamActionKey === `${running ? 'stop' : 'start'}:${item.streamName}`}
                icon={running ? <PauseCircleOutlined /> : <PlayCircleOutlined />}
                onClick={() => confirmStreamLifecycle(item, running ? 'stop' : 'start')}
              />
            </Tooltip>
            <Tooltip title={internal ? 'TSMA 内部流请通过删除对应 TSMA 管理' : '删除流定义（输出表与历史数据保留）'}>
              <Button
                type="text"
                aria-label="删除流"
                size="small"
                danger
                disabled={internal}
                icon={<DeleteOutlined />}
                onClick={() => setDropStreamTarget(item)}
              />
            </Tooltip>
          </Space>
        )
      },
    },
  ]

  return (
    <div style={{ padding: 24, backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>时序库存储运维</h1>
          <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
            TDengine {database?.version || '-'} · 存储容量、运行态吞吐、节点状态与当前查询
            {loadedAt ? ` · 存储更新于 ${loadedAt}` : ''}
          </p>
        </div>
        <Button
          type="primary"
          icon={<ReloadOutlined />}
          onClick={() => {
            void load()
            void loadTsmas()
            void loadStreams()
          }}
          loading={loading || tsmaLoading || streamLoading}
        >
          刷新存储
        </Button>
      </div>

      {metricsPartial && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="部分超表数据量统计未完成"
          description="超时或失败的超表已标记，可点击对应行「统计」单独重试；其余元数据与磁盘信息不受影响。"
        />
      )}

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic
              title="超表数量"
              value={Number(database?.stableCount) || 0}
              suffix="张"
              prefix={<DatabaseOutlined />}
              valueStyle={{ color: 'var(--chart-1)' }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="子表总数" value={Number(database?.tableCount) || 0} suffix="张" valueStyle={{ color: 'var(--ok)' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="磁盘占用" value={formatBytes(database?.totalBytes)} valueStyle={{ color: 'var(--warn)' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic
              title="数据节点"
              value={dnodeTotal > 0 ? `${dnodeReady}/${dnodeTotal}` : '-'}
              suffix={dnodeTotal > 0 ? '就绪' : ''}
              valueStyle={{ color: dnodeTotal === 0 ? 'var(--text-3)' : dnodeReady === dnodeTotal ? 'var(--ok)' : 'var(--danger)' }}
            />
          </Card>
        </Col>
      </Row>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic
              title="写入行速率（最近 1 分钟）"
              value={windowRate ? insertRowsPerSecond : '-'}
              precision={windowRate ? 2 : undefined}
              suffix={windowRate ? '行/s' : undefined}
              prefix={<ThunderboltOutlined />}
              valueStyle={{ color: 'var(--chart-6)' }}
            />
            <div style={{ marginTop: 6, color: 'var(--text-3)', fontSize: 12 }}>
              {windowRate
                ? `采样窗口 ${windowRate.windowSeconds.toFixed(1)} 秒 · 写入 TPS ${formatRate(windowRate.insertRequestsPerSecond, '次/s')}`
                : '采样窗口累计满 5 秒后按最近 1 分钟滑动窗口计算'}
            </div>
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="累计写入行数" value={Number(ingest?.insertRowCount) || 0} valueStyle={{ color: 'var(--chart-1)' }} />
            <div style={{ marginTop: 6, color: 'var(--text-3)', fontSize: 12 }}>
              累计 INSERT 请求 {formatInt(ingest?.insertRequestCount)}
            </div>
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="当前连接数" value={Number(query?.connectionCount) || 0} suffix="个" valueStyle={{ color: 'var(--chart-4)' }} />
            <div style={{ marginTop: 6, color: 'var(--text-3)', fontSize: 12 }}>
              当前处理中请求 {formatInt(query?.currentRequestCount)}
            </div>
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic
              title="正在执行的 SQL"
              value={Number(query?.runningQueryCount) || 0}
              suffix="条"
              valueStyle={{ color: Number(query?.runningQueryCount) > 0 ? 'var(--warn)' : 'var(--ok)' }}
            />
            <div style={{ marginTop: 6, color: 'var(--text-3)', fontSize: 12 }}>
              最长已执行 {formatDurationMs(query?.maxRunningQueryMs)}
            </div>
          </Card>
        </Col>
      </Row>

      <Card
        title="运行态指标"
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {writeData.sampledAt ? `采样于 ${writeData.sampledAt}` : '尚未采样'}
            </span>
            <Tooltip title="每秒持续采样一次，速率按最近 1 分钟滑动窗口计算；速率曲线仅保留最近 30 分钟，超过 30 分钟的过期采样自动丢弃">
              <Space size={6}>
                <span style={{ color: 'var(--text-2)', fontSize: 12 }}>自动刷新 1s</span>
                <Switch size="small" checked={autoRefresh} onChange={setAutoRefresh} />
              </Space>
            </Tooltip>
            <Button size="small" icon={<ReloadOutlined />} loading={runtimeLoading} onClick={() => void loadRuntime()}>
              刷新
            </Button>
          </Space>
        }
      >
        {runtimeError && <Alert type="error" showIcon style={{ marginBottom: 12 }} message={`运行态指标加载失败：${runtimeError}`} />}
        <Row gutter={16}>
          <Col xs={24} lg={12}>
            <Descriptions
              title="写入统计"
              column={{ xs: 1, sm: 2 }}
              size="small"
              bordered
              items={[
                { key: 'apps', label: '接入应用数', children: formatInt(ingest?.appCount) },
                { key: 'rows', label: '累计写入行数', children: formatInt(ingest?.insertRowCount) },
                { key: 'reqs', label: '累计 INSERT 请求', children: formatInt(ingest?.insertRequestCount) },
                { key: 'bytes', label: '累计写入字节', children: formatBytes(ingest?.insertBytes) },
                { key: 'time', label: '累计写入耗时', children: `${formatInt(ingest?.insertTimeMs)} ms` },
                {
                  key: 'windowRate',
                  label: '最近 1 分钟写入吞吐',
                  children: windowRate ? formatRate(windowRate.insertRowsPerSecond, '行/s') : '采样窗口中',
                },
                {
                  key: 'windowTps',
                  label: '最近 1 分钟写入 TPS',
                  children: windowRate ? formatRate(windowRate.insertRequestsPerSecond, '次/s') : '-',
                },
                {
                  key: 'windowBytes',
                  label: '最近 1 分钟写入字节',
                  children: windowRate ? formatByteRate(windowRate.insertBytesPerSecond) : '-',
                },
                {
                  key: 'windowWriteTime',
                  label: '最近 1 分钟写入耗时',
                  children: windowRate ? formatRate(windowRate.insertTimeMsPerSecond, 'ms/s') : '-',
                },
              ]}
            />
          </Col>
          <Col xs={24} lg={12}>
            <Descriptions
              title="查询统计"
              column={{ xs: 1, sm: 2 }}
              size="small"
              bordered
              items={[
                { key: 'conn', label: '当前连接数', children: formatInt(query?.connectionCount) },
                { key: 'fetch', label: '累计返回字节', children: formatBytes(query?.fetchBytes) },
                { key: 'qtime', label: '累计查询耗时', children: `${formatInt(query?.queryTimeMs)} ms` },
                { key: 'slow', label: '累计慢查询(≥3s)', children: formatInt(query?.slowQueryCount) },
                { key: 'current', label: '当前处理中请求', children: formatInt(query?.currentRequestCount) },
                { key: 'running', label: '正在执行 SQL', children: formatInt(query?.runningQueryCount) },
                {
                  key: 'maxRunning',
                  label: '最长执行中 SQL',
                  children: formatDurationMs(query?.maxRunningQueryMs),
                },
                {
                  key: 'windowQuery',
                  label: '最近 1 分钟查询 QPS',
                  children: windowRate ? formatRate(windowRate.queryRequestsPerSecond, '次/s') : '采样窗口中',
                },
                {
                  key: 'windowFetchBytes',
                  label: '最近 1 分钟返回字节',
                  children: windowRate ? formatByteRate(windowRate.fetchBytesPerSecond) : '-',
                },
                {
                  key: 'windowQueryTime',
                  label: '最近 1 分钟查询耗时',
                  children: windowRate
                    ? `${formatRate(windowRate.queryTimeMsPerSecond, 'ms/s')} / 慢查询 ${formatRate(windowRate.slowQueriesPerSecond, '次/s')}`
                    : '-',
                },
              ]}
            />
          </Col>
        </Row>
        <div style={{ marginTop: 12, color: 'var(--text-3)', fontSize: 12 }}>
          写入 / 查询累计值来自 performance_schema.perf_apps 原始计数（随客户端应用重启清零）；接口不返回累计平均速率，服务端无状态，最近速率由前端按 1 分钟滑动窗口对累计值做差计算（每秒采样，对应 go-zero stat.Metrics 的 1 分钟 QPS 统计周期），避免 perf_apps 批量刷新导致按秒差分出现 0 与尖峰；写入 TPS 为 Δinsert_req/Δt，查询 QPS 为 Δ(total_req - insert_req)/Δt（带符号累计值差分后固定基数差抵消），当前连接与执行中查询来自 performance_schema.perf_connections / perf_queries。
        </div>
      </Card>

      <Card
        title="速率曲线（最近 30 分钟）"
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>滚轮/拖拽可缩放时间轴，双击重置</span>
            <Button
              size="small"
              type="link"
              style={{ padding: 0 }}
              onClick={() => {
                rateZoomRef.current = { ...DEFAULT_RATE_ZOOM }
                setRateZoomTick((value) => value + 1)
              }}
            >
              重置缩放
            </Button>
            <Segmented
              size="small"
              value={rateMetric}
              onChange={(value) => setRateMetric(value as RateMetricKey)}
              options={RATE_METRICS.map((item) => ({
                value: item.key,
                label: (
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                    <span style={{ color: item.color }}>{item.icon}</span>
                    {item.label}
                  </span>
                ),
              }))}
            />
          </Space>
        }
      >
        {rateHistory.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '32px 0', color: 'var(--text-3)' }}>
            开启「自动刷新 1s」并累计至少 5 秒采样后生成速率曲线（按最近 1 分钟滑动窗口计算，仅保留当前页面最近 30 分钟采样）
          </div>
        ) : (
          <ReactECharts
            key={`rate-${rateZoomTick}`}
            option={buildRateOption(rateHistory, rateMetricOption, rateZoomRef.current, chartTheme)}
            style={{ height: 280 }}
            notMerge={false}
            onEvents={{
              dataZoom: (event: any) => {
                const payload = Array.isArray(event?.batch) ? event.batch[0] : event
                if (typeof payload?.start === 'number' && typeof payload?.end === 'number') {
                  rateZoomRef.current = { start: payload.start, end: payload.end }
                }
              },
              dblclick: () => {
                rateZoomRef.current = { ...DEFAULT_RATE_ZOOM }
                setRateZoomTick((value) => value + 1)
              },
            }}
          />
        )}
      </Card>

      <Card
        title="集群与节点"
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {clusterData.sampledAt ? `采样于 ${clusterData.sampledAt}` : ''}
            </span>
            <Button size="small" icon={<ReloadOutlined />} loading={clusterLoading} onClick={() => void loadCluster()}>
              刷新
            </Button>
          </Space>
        }
      >
        {clusterError && <Alert type="error" showIcon style={{ marginBottom: 12 }} message={`集群状态加载失败：${clusterError}`} />}
        <Descriptions
          column={{ xs: 1, sm: 2, md: 4 }}
          size="small"
          items={[
            { key: 'clusterName', label: '集群名称', children: cluster?.clusterName || '-' },
            { key: 'clusterId', label: '集群 ID', children: cluster?.clusterId || '-' },
            { key: 'edition', label: '版本类型', children: cluster?.clusterVersion || '-' },
            { key: 'uptime', label: '集群运行时长', children: formatDuration(cluster?.uptimeSeconds) },
            { key: 'createTime', label: '创建时间', children: formatDisplayTime(cluster?.createTime) },
            { key: 'expireTime', label: '授权到期', children: formatDisplayTime(cluster?.expireTime) },
            { key: 'master', label: 'Master MNode', children: cluster?.masterMnodeEndpoint || '-' },
            { key: 'masterRoleTime', label: 'Master 就任时间', children: formatDisplayTime(cluster?.masterRoleTime) },
            {
              key: 'dnodes',
              label: 'DNode 就绪',
              children: dnodes.length > 0 ? `${clusterDnodeReady} / ${dnodes.length}` : '-',
            },
            {
              key: 'mnodes',
              label: 'MNode 就绪',
              children: mnodes.length > 0 ? `${clusterMnodeReady} / ${mnodes.length}` : '-',
            },
            { key: 'vgroups', label: 'VGroup 数量', children: formatInt(vgroups.length) },
          ]}
        />
        <Row gutter={16} style={{ marginTop: 16 }}>
          <Col xs={24} lg={12}>
            <div style={{ fontWeight: 600, marginBottom: 8 }}>数据节点（DNode）</div>
            <ResizableTable<StorageDnode>
              rowKey="id"
              size="small"
              loading={clusterLoading}
              columns={dnodeColumns}
              dataSource={dnodes}
              pagination={false}
              scroll={{ x: 760 }}
            />
          </Col>
          <Col xs={24} lg={12}>
            <div style={{ fontWeight: 600, marginBottom: 8 }}>管理节点（MNode）</div>
            <ResizableTable<StorageMnode>
              rowKey="id"
              size="small"
              loading={clusterLoading}
              columns={mnodeColumns}
              dataSource={mnodes}
              pagination={false}
              scroll={{ x: 760 }}
            />
          </Col>
        </Row>
        <div style={{ fontWeight: 600, margin: '16px 0 8px' }}>VGroup 状态</div>
        <ResizableTable<StorageVGroup>
          rowKey="vgroupId"
          size="small"
          loading={clusterLoading}
          columns={vgroupColumns}
          dataSource={vgroups}
          pagination={false}
          scroll={{ x: 560 }}
        />
      </Card>

      <Card
        title={`正在执行的 SQL（${formatInt(runningTotal)}）`}
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {runningError && !runningLoaded
                ? '加载失败'
                : runningLoaded && runningSampledAt
                  ? `采样于 ${runningSampledAt}`
                  : runningLoading
                    ? '加载中'
                    : '尚未加载'}
            </span>
            <Button
              size="small"
              icon={<ApartmentOutlined />}
              loading={runningLoading}
              onClick={() => loadRunningQueries()}
            >
              刷新 SQL
            </Button>
          </Space>
        }
      >
        {runningError && <Alert type="error" showIcon style={{ marginBottom: 12 }} message={`SQL 加载失败：${runningError}`} />}
        {runningLoading && !runningLoaded ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>
            正在加载正在执行的 SQL…
          </div>
        ) : !runningLoaded ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>
            {runningError ? '加载失败，请点击右上角「刷新 SQL」重试' : '点击右上角「刷新 SQL」查看正在执行的 SQL（含写入、查询、删除等操作）'}
          </div>
        ) : runningItems.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--ok)' }}>当前没有正在执行的 SQL</div>
        ) : (
          <>
            <ResizableTable<StorageRunningQuery>
              rowKey="queryId"
              size="small"
              loading={runningLoading}
              columns={runningColumns}
              dataSource={runningItems}
              pagination={false}
              scroll={{ x: 1300 }}
            />
            <div style={{ marginTop: 12 }}>
              <CursorPagination
                page={runningPage}
                pageSize={runningPageSize}
                hasNext={runningPager.hasNext}
                currentCount={runningItems.length}
                total={runningTotal}
                loading={runningLoading}
                pageSizeOptions={STORAGE_PAGE_SIZE_OPTIONS}
                onChangePage={(targetPage) => runningPagers.goTo('running', targetPage)}
                onPageSizeChange={(size) => {
                  setRunningPageSize(size)
                  loadRunningQueries(size)
                }}
              />
            </div>
          </>
        )}
      </Card>

      <Card
        title={`物化聚合 TSMA（${formatInt(tsmaTotal || tsmas.length)}）`}
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {tsmaError && !tsmaLoading
                ? '加载失败'
                : tsmaSampledAt
                  ? `采样于 ${formatDisplayTime(tsmaSampledAt)}`
                  : tsmaLoading
                    ? '加载中'
                    : '尚未加载'}
            </span>
            <Button size="small" icon={<ReloadOutlined />} loading={tsmaLoading} onClick={() => void loadTsmas()}>
              刷新 TSMA
            </Button>
          </Space>
        }
      >
        {tsmaError && <Alert type="error" showIcon style={{ marginBottom: 12 }} message={`TSMA 加载失败：${tsmaError}`} />}
        {tsmaLoading && tsmas.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>正在加载 TSMA 列表…</div>
        ) : tsmas.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>当前数据库尚未创建 TSMA 物化聚合</div>
        ) : (
          <ResizableTable<StorageTsma>
            rowKey="tsmaName"
            size="small"
            loading={tsmaLoading}
            columns={tsmaColumns}
            dataSource={tsmas}
            pagination={{
              current: tsmaPage,
              pageSize: tsmaPageSize,
              total: tsmaTotal,
              showSizeChanger: true,
              showQuickJumper: true,
              showTotal: (total) => `共 ${formatInt(total)} 条`,
              pageSizeOptions: STORAGE_PAGE_SIZE_OPTIONS.map(String),
              onChange: (page, size) => {
                const nextSize = size || tsmaPageSize
                const nextPage = nextSize !== tsmaPageSize ? 1 : page
                setTsmaPage(nextPage)
                setTsmaPageSize(nextSize)
                void loadTsmas(nextPage, nextSize)
              },
            }}
            scroll={{ x: 1520 }}
          />
        )}
      </Card>

      <Card
        title={`流式计算（${formatInt(streamTotal || streams.length)}）`}
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              运行中 {formatInt(runningStreamCount)} · 已停止 {formatInt(stoppedStreamCount)}
            </span>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {streamError && !streamLoading
                ? '加载失败'
                : streamSampledAt
                  ? `采样于 ${formatDisplayTime(streamSampledAt)}`
                  : streamLoading
                    ? '加载中'
                    : '尚未加载'}
            </span>
            <Button size="small" icon={<ReloadOutlined />} loading={streamLoading} onClick={() => void loadStreams()}>
              刷新流
            </Button>
          </Space>
        }
      >
        {streamError && <Alert type="error" showIcon style={{ marginBottom: 12 }} message={`流式计算加载失败：${streamError}`} />}
        {streamLoading && streams.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>正在加载流式计算列表…</div>
        ) : streams.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>当前数据库尚未创建流式计算</div>
        ) : (
          <>
            <ResizableTable<StorageStream>
              rowKey="streamName"
              size="small"
              loading={streamLoading}
              columns={streamColumns}
              dataSource={streams}
              pagination={{
                current: streamPage,
                pageSize: streamPageSize,
                total: streamTotal,
                showSizeChanger: true,
                showQuickJumper: true,
                showTotal: (total) => `共 ${formatInt(total)} 条`,
                pageSizeOptions: STORAGE_PAGE_SIZE_OPTIONS.map(String),
                onChange: (page, size) => {
                  const nextSize = size || streamPageSize
                  const nextPage = nextSize !== streamPageSize ? 1 : page
                  setStreamPage(nextPage)
                  setStreamPageSize(nextSize)
                  void loadStreams(nextPage, nextSize)
                },
              }}
              scroll={{ x: 1700 }}
            />
            <div style={{ marginTop: 12, color: 'var(--text-3)', fontSize: 12 }}>
              流定义不支持 ALTER，修改窗口或聚合 SQL 需删除后重建；DROP 仅删除流定义与处理任务，输出表及已写入历史保留；STOP 保留定义与进度，可再 START 继续消费。
            </div>
          </>
        )}
      </Card>

      <Card
        title={`接入应用明细（${formatInt(appsTotal)}）`}
        style={{ marginBottom: 16 }}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {appsError && !appsLoaded
                ? '加载失败'
                : appsLoaded && appsData.sampledAt
                  ? `采样于 ${appsData.sampledAt}`
                  : appsLoading
                    ? '加载中'
                    : '尚未加载'}
            </span>
            <Button
              size="small"
              icon={<ReloadOutlined />}
              loading={appsLoading}
              onClick={() => void loadApps(appsPage, appsPageSize)}
            >
              刷新应用
            </Button>
          </Space>
        }
      >
        {appsError && <Alert type="error" showIcon style={{ marginBottom: 12 }} message={`应用明细加载失败：${appsError}`} />}
        {appsLoading && !appsLoaded ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>
            正在加载接入应用明细…
          </div>
        ) : !appsLoaded ? (
          <div style={{ textAlign: 'center', padding: '24px 0', color: 'var(--text-3)' }}>
            {appsError ? '加载失败，请点击右上角「刷新应用」重试' : '点击右上角「刷新应用」查看各客户端进程的累计写入 / 查询统计'}
          </div>
        ) : (
          <>
            <ResizableTable<StorageApp>
              rowKey="appId"
              size="small"
              loading={appsLoading}
              columns={appColumns}
              dataSource={appsItems}
              pagination={{
                current: appsPage,
                pageSize: appsPageSize,
                total: appsTotal,
                showSizeChanger: true,
                showQuickJumper: true,
                showTotal: (total) => `共 ${formatInt(total)} 条`,
                pageSizeOptions: STORAGE_PAGE_SIZE_OPTIONS.map(String),
                onChange: (page, size) => {
                  const nextSize = size || appsPageSize
                  setAppsPage(page)
                  setAppsPageSize(nextSize)
                  void loadApps(page, nextSize)
                },
              }}
              scroll={{ x: 1350 }}
            />
          </>
        )}
      </Card>

      <Card title="数据库信息" style={{ marginBottom: 16 }}>
        <Descriptions
          column={{ xs: 1, sm: 2, md: 3 }}
          size="small"
          items={[
            { key: 'name', label: '数据库', children: database?.name || '-' },
            { key: 'version', label: 'TDengine 版本', children: database?.version || '-' },
            { key: 'status', label: '状态', children: database?.status || '-' },
            { key: 'createTime', label: '创建时间', children: formatDisplayTime(database?.createTime) },
            { key: 'vgroups', label: 'VGroups', children: formatInt(database?.vgroupCount) },
            { key: 'replica', label: '副本数', children: formatInt(database?.replica) },
            { key: 'precision', label: '时间精度', children: database?.precision || '-' },
            { key: 'keep', label: '保留周期', children: database?.keep || '-' },
            { key: 'duration', label: '切分跨度', children: database?.duration || '-' },
            { key: 'comp', label: '压缩级别', children: formatInt(database?.comp) },
            { key: 'walLevel', label: 'WAL 级别', children: formatInt(database?.walLevel) },
            { key: 'singleStable', label: '单列模式', children: database?.singleStable ? '是' : '否' },
          ]}
        />
      </Card>

      <Card title="磁盘占用明细" style={{ marginBottom: 16 }}>
        <Descriptions
          column={{ xs: 1, sm: 2, md: 4 }}
          size="small"
          items={[
            { key: 'total', label: '合计', children: <b>{formatBytes(database?.totalBytes)}</b> },
            { key: 'raw', label: '原始数据（压缩前估算）', children: formatBytes(database?.rawDataBytes) },
            { key: 'data', label: '数据文件', children: formatBytes(database?.dataBytes) },
            { key: 'wal', label: 'WAL', children: formatBytes(database?.walBytes) },
            { key: 'meta', label: '表元数据', children: formatBytes(database?.tableMetaBytes) },
            { key: 'cache', label: '缓存（last/last_row）', children: formatBytes(database?.cacheBytes) },
            { key: 'ss', label: '共享存储', children: formatBytes(database?.ssBytes) },
          ]}
        />
      </Card>

      <Card
        title="超表数据行数对比"
        style={{ marginBottom: 16 }}
        extra={
          volumeMax ? (
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              按数据行数倒序 · 最大为 <code>{volumeMax.stable}</code>（{formatInt(volumeMax.rowCount)} 行）
            </span>
          ) : (
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>按数据行数倒序</span>
          )
        }
      >
        {volume.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '40px 0', color: 'var(--text-3)' }}>
            尚未统计数据行数，点击超表统计右上角「查询数据量」或逐行点击「统计」后生成行数对比图
          </div>
        ) : (
          <div
            ref={volumeChartRef}
            style={{ position: 'relative' }}
            onMouseMove={handleVolumeMouseMove}
            onMouseLeave={scheduleVolumeTipHide}
          >
            <ReactECharts
              option={buildVolumeOption(volume, chartTheme)}
              style={{ height: Math.max(220, volume.length * 30 + 48) }}
              notMerge
            />
            {volumeTip && (
              <div
                onMouseEnter={clearVolumeTipTimer}
                onMouseLeave={scheduleVolumeTipHide}
                onMouseMove={(event) => event.stopPropagation()}
                style={{
                  position: 'absolute',
                  left: volumeTip.left,
                  top: volumeTip.top,
                  zIndex: 10,
                  width: 'min(360px, calc(100% - 16px))',
                  padding: '8px 12px',
                  background: chartTheme.tooltipBg,
                  border: `1px solid ${chartTheme.tooltipBorder}`,
                  borderRadius: 6,
                  boxShadow: '0 4px 12px rgba(0, 0, 0, 0.16)',
                  color: chartTheme.tooltipText,
                  fontSize: 12,
                  lineHeight: 1.7,
                  whiteSpace: 'normal',
                  wordBreak: 'break-all',
                  userSelect: 'text',
                  cursor: 'text',
                }}
              >
                <div style={{ fontWeight: 600 }}>{volumeTip.item.stable}</div>
                <div>{volumeTip.item.comment || '无描述'}</div>
                <div>数据行数：{formatInt(volumeTip.item.rowCount)}</div>
                <div>子表数：{formatInt(volumeTip.item.tableCount)}</div>
                <div>
                  时间范围：{volumeTip.item.firstTs || '-'} ~ {volumeTip.item.lastTs || '-'}
                </div>
              </div>
            )}
          </div>
        )}
      </Card>

      <Card
        title={`超表统计（${formatInt(stableCount || stables.length)}）`}
        extra={
          <Space size={12}>
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              数据行数按需统计，点击「查询数据量」统计当前页超表，或行内「统计」单表触发
            </span>
            <Tooltip title="统计当前页超表的数据行数与首末时间，需要扫描数据块，子表多时单表可达数秒">
              <Button
                size="small"
                icon={<BarChartOutlined />}
                loading={pageMetricsLoading}
                disabled={currentPageStableNames.length === 0}
                onClick={() => void refreshPageMetrics()}
              >
                查询数据量
              </Button>
            </Tooltip>
          </Space>
        }
      >
        <ResizableTable<StableStats>
          rowKey="stable"
          size="middle"
          loading={loading}
          columns={stableColumns}
          dataSource={stables}
          pagination={{
            current: stablePage,
            pageSize: stablePageSize,
            showSizeChanger: true,
            pageSizeOptions: [10, 20, 50],
            showQuickJumper: true,
            showTotal: (total) => `共 ${total} 张超表`,
            onChange: (page, size) => {
              setStablePage(page)
              setStablePageSize(size)
            },
          }}
          scroll={{ x: 2300 }}
        />
      </Card>

      {/* 清空超表数据确认对话框 */}
      <DangerConfirmModal
        open={!!clearTarget}
        title="清空超表数据"
        warning={
          <>
            将执行 <code>DELETE FROM {clearTarget?.stable}</code>，删除该超表下全部子表的数据，
            并保留超表、子表结构与标签。删除后不可恢复。
          </>
        }
        target={clearTarget?.stable ?? ''}
        targetLabel="超表名"
        okText="清空数据"
        loading={clearing}
        onOk={clearStableData}
        onCancel={() => setClearTarget(null)}
      >
        {clearTarget && (
          <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
            <div><strong>超表:</strong> {clearTarget.stable}</div>
            <div><strong>说明:</strong> {clearTarget.comment || '-'}</div>
            <div><strong>子表数:</strong> {formatInt(clearTarget.tableCount)}</div>
            <div>
              <strong>数据行数:</strong>{' '}
              {metricsState(metricsMap[clearTarget.stable]?.metricsStatus) === 'ok'
                ? formatInt(metricsMap[clearTarget.stable]?.rowCount)
                : '未统计'}
            </div>
          </div>
        )}
      </DangerConfirmModal>

      {/* 删除 TSMA 确认对话框 */}
      <DangerConfirmModal
        open={!!dropTsmaTarget}
        title="删除物化聚合 TSMA"
        warning={
          <>
            将执行 <code>DROP TSMA {dropTsmaTarget?.tsmaName}</code>，同时删除对应隐藏结果超表及预聚合结果；
            若存在基于该 TSMA 的递归子 TSMA，需先删除子 TSMA，否则 TDengine 会返回错误。源表数据不受影响，删除后不可恢复。
          </>
        }
        target={dropTsmaTarget?.tsmaName ?? ''}
        targetLabel="TSMA 名称"
        okText="删除 TSMA"
        loading={dropTsmaLoading}
        onOk={dropTsma}
        onCancel={() => setDropTsmaTarget(null)}
      >
        {dropTsmaTarget && (
          <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
            <div><strong>源表:</strong> {dropTsmaTarget.tableName || '-'}</div>
            <div><strong>目标超表:</strong> {dropTsmaTarget.targetStable || '-'}</div>
            <div><strong>聚合窗口:</strong> {dropTsmaTarget.interval || '-'}</div>
            <div><strong>函数列表:</strong> {dropTsmaTarget.funcList || '-'}</div>
            <div><strong>关联流:</strong> {dropTsmaTarget.streamName || '-'}</div>
          </div>
        )}
      </DangerConfirmModal>

      {/* 删除流确认对话框 */}
      <DangerConfirmModal
        open={!!dropStreamTarget}
        title="删除流式计算"
        warning={
          <>
            将执行 <code>DROP STREAM {dropStreamTarget?.streamName}</code>，仅删除流定义与处理任务，
            <strong>输出表及已写入历史数据会保留</strong>；删除后不能通过 START STREAM 恢复，需重新 CREATE STREAM。
          </>
        }
        target={dropStreamTarget?.streamName ?? ''}
        targetLabel="流名称"
        okText="删除流"
        loading={dropStreamLoading}
        onOk={dropStream}
        onCancel={() => setDropStreamTarget(null)}
      >
        {dropStreamTarget && (
          <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
            <div><strong>状态:</strong> {dropStreamTarget.status || '-'}</div>
            <div><strong>创建时间:</strong> {formatDisplayTime(dropStreamTarget.createTime)}</div>
            <div><strong>SQL:</strong> <code>{dropStreamTarget.sql || '-'}</code></div>
          </div>
        )}
      </DangerConfirmModal>
    </div>
  )
}
