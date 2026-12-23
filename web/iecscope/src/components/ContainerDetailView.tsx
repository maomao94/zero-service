import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Progress,
  Row,
  Space,
  Statistic,
  Switch,
  Tag,
  Tooltip,
  message,
} from 'antd'
import { ArrowLeftOutlined, DownloadOutlined, FileTextOutlined, ReloadOutlined } from '@ant-design/icons'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import { describeError, invoke } from '../lib/api'
import { useChartTheme } from '../hooks/useTheme'
import type { ChartTheme } from '../hooks/useTheme'
import type { Settings } from '../lib/api'
import {
  formatBytes,
  formatIOBytes,
  formatPercent,
  phaseMeta,
} from '../lib/pod'
import type { ContainerStats, PodDetail } from '../lib/pod'
import { formatDisplayTime } from '../lib/format'
import { PodKeyValues, PodMountList, PodPortList, PodResources, PodStringList } from './PodInfoBlocks'

// 详情页整体刷新间隔：容器元信息变化不频繁，避免频繁 inspect。
const DETAIL_REFRESH_MS = 15_000
// 实时统计采样间隔，与图表采样点共用。
const STATS_INTERVAL_MS = 5_000
// 单个图表最多保留的采样点数：5 秒/点 × 720 ≈ 1 小时。
// 必须在客户端截断，否则长时间停留会让数组与图表数据无限增长。
const MAX_HISTORY_POINTS = 720
// 图表高度固定，避免随容器数量或窗口尺寸变化无限拉伸。
const CHART_HEIGHT = 220

interface Props {
  settings: Settings
  node: string
  podId: string
  podName: string
  onBack: () => void
  onOpenLogs: (target: { id: string; name: string; state: string }) => void
  onError: (message: string) => void
}

interface HistoryPoint {
  ts: string
  time: number
  cpu: number
  memory: number
  memoryUsage: number
  memoryLimit: number
  networkRx: number
  networkTx: number
  storageRead: number
  storageWrite: number
}

function parseTime(ts: string): number {
  if (!ts) return NaN
  const normalized = ts.replace(' ', 'T').replace(/(\.\d{3})\d+$/, '$1')
  return new Date(normalized).getTime()
}

// 页面标签通过 hidden 属性切换，隐藏时 offsetParent 为 null；
// 同时兼容浏览器切到后台，避免不可见时仍持续请求与绘图。
function isVisible(element: HTMLElement | null): boolean {
  if (document.hidden || !element) return false
  return element.offsetParent !== null
}

function appendHistory(previous: HistoryPoint[], stats: ContainerStats): HistoryPoint[] {
  // 后端时间戳精度到秒，同一秒内重复采样直接丢弃，避免出现水平重复点。
  const ts = stats.timestamp || String(Date.now())
  if (previous.length > 0 && previous[previous.length - 1].ts === ts) return previous
  const parsed = parseTime(ts)
  const point: HistoryPoint = {
    ts,
    time: Number.isNaN(parsed) ? Date.now() : parsed,
    cpu: Number(stats.cpuUsagePercent) || 0,
    memory: Number(stats.memoryUsagePercent) || 0,
    memoryUsage: Number(stats.memoryUsage) || 0,
    memoryLimit: Number(stats.memoryLimit) || 0,
    networkRx: Number(stats.networkRxBytes) || 0,
    networkTx: Number(stats.networkTxBytes) || 0,
    storageRead: Number(stats.storageReadBytes) || 0,
    storageWrite: Number(stats.storageWriteBytes) || 0,
  }
  const merged = [...previous, point]
  return merged.length > MAX_HISTORY_POINTS ? merged.slice(merged.length - MAX_HISTORY_POINTS) : merged
}

// 导出时间与文件名统一使用浏览器本地系统时间（本机为 Asia/Shanghai）。
function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

function localDateTime(date: Date): string {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

function localFileStamp(date: Date): string {
  return `${date.getFullYear()}${pad2(date.getMonth() + 1)}${pad2(date.getDate())}-${pad2(date.getHours())}${pad2(date.getMinutes())}${pad2(date.getSeconds())}`
}

// buildHistoryCsv 以 UTF-8 BOM + CRLF 输出，兼容 Excel 直接打开中文表头。
function buildHistoryCsv(points: HistoryPoint[]): string {
  const header = [
    '采样时间',
    'CPU使用率(%)',
    '内存使用率(%)',
    '内存使用(bytes)',
    '内存限制(bytes)',
    '网络接收(bytes)',
    '网络发送(bytes)',
    '磁盘读取(bytes)',
    '磁盘写入(bytes)',
  ]
  const rows = points.map((point) =>
    [
      point.ts,
      point.cpu.toFixed(2),
      point.memory.toFixed(2),
      Math.round(point.memoryUsage),
      Math.round(point.memoryLimit),
      Math.round(point.networkRx),
      Math.round(point.networkTx),
      Math.round(point.storageRead),
      Math.round(point.storageWrite),
    ].join(','),
  )
  return `\ufeff${[header.join(','), ...rows].join('\r\n')}`
}

function downloadCsv(filename: string, content: string) {
  const blob = new Blob([content], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.style.display = 'none'
  document.body.appendChild(anchor)
  anchor.click()
  document.body.removeChild(anchor)
  window.setTimeout(() => URL.revokeObjectURL(url), 0)
}

// buildLiveOption 生成单指标实时曲线配置。
// 关闭动画并限制数据点数量，避免长时间轮询时 ECharts 每帧重绘导致页面卡顿。
function buildLiveOption(
  points: HistoryPoint[],
  field: 'cpu' | 'memory',
  name: string,
  color: string,
  theme: ChartTheme,
): EChartsOption {
  const data = points.map((point) => [point.time, field === 'cpu' ? point.cpu : point.memory] as [number, number])
  const peak = data.reduce((max, item) => Math.max(max, item[1]), 0)
  // 内存以 100% 为上限；CPU 在多核场景下可超过 100%，按峰值向上取整到 50% 的倍数。
  const max = field === 'memory' ? 100 : Math.max(100, Math.ceil(peak / 50) * 50)
  return {
    animation: false,
    textStyle: { color: theme.text2 },
    grid: { left: 52, right: 40, top: 28, bottom: 60 },
    // 支持滚轮缩放与拖动回看历史采样；纵向滚动页面时请把指针移出图表区域。
    dataZoom: [
      { type: 'inside', xAxisIndex: 0, filterMode: 'none', zoomOnMouseWheel: true, moveOnMouseMove: true },
      {
        type: 'slider',
        xAxisIndex: 0,
        height: 16,
        bottom: 8,
        filterMode: 'none',
        brushSelect: false,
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
      },
    ],
    tooltip: {
      trigger: 'axis',
      backgroundColor: theme.tooltipBg,
      borderColor: theme.tooltipBorder,
      textStyle: { color: theme.tooltipText },
      axisPointer: { lineStyle: { color: theme.axisPointer }, crossStyle: { color: theme.axisPointer } },
      valueFormatter: (value) => `${Number(value ?? 0).toFixed(2)}%`,
    },
    xAxis: {
      type: 'time',
      axisLine: { lineStyle: { color: theme.axisLine } },
      axisLabel: { fontSize: 11, hideOverlap: true, color: theme.text3 },
      splitLine: { lineStyle: { color: theme.splitLine } },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max,
      axisLabel: { fontSize: 11, color: theme.text3, formatter: (value: number) => `${value}%` },
      splitLine: { lineStyle: { color: theme.splitLine } },
    },
    series: [
      {
        name,
        type: 'line',
        data,
        showSymbol: data.length <= 60,
        symbolSize: 4,
        smooth: 0.12,
        sampling: 'lttb',
        lineStyle: { width: 2, color },
        itemStyle: { color },
        areaStyle: { color, opacity: 0.12 },
      },
    ],
  }
}

interface LiveStatsProps {
  settings: Settings
  node: string
  podId: string
  podName: string
  running: boolean
  autoRefresh: boolean
}

/**
 * 实时资源监控独立组件。
 * 5 秒轮询只更新本组件，避免详情页基础信息每次都跟着重渲染。
 */
function PodLiveStats({ settings, node, podId, podName, running, autoRefresh }: LiveStatsProps) {
  const chartTheme = useChartTheme()
  const [stats, setStats] = useState<ContainerStats | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [history, setHistory] = useState<HistoryPoint[]>([])
  const [lastUpdated, setLastUpdated] = useState('')
  const pendingRef = useRef(false)
  const rootRef = useRef<HTMLDivElement>(null)

  const loadStats = useCallback(async () => {
    if (!node || !podId || pendingRef.current) return
    pendingRef.current = true
    setLoading(true)
    try {
      const res = await invoke<{ stats?: ContainerStats }>(settings, 'pod.stats', { node, id: podId })
      const next = res.stats ?? null
      setStats(next)
      setError('')
      if (next) {
        setLastUpdated(next.timestamp || '')
        setHistory((previous) => appendHistory(previous, next))
      }
    } catch (err) {
      setError(describeError(err))
    } finally {
      pendingRef.current = false
      setLoading(false)
    }
  }, [node, podId, settings])

  useEffect(() => {
    setStats(null)
    setHistory([])
    setError('')
    setLastUpdated('')
  }, [podId, node])

  useEffect(() => {
    if (!running || !autoRefresh) return
    // 进入运行时先立即采样一次，随后按固定间隔轮询；页面隐藏时暂停，避免无效请求。
    void loadStats()
    const timer = window.setInterval(() => {
      if (!isVisible(rootRef.current)) return
      void loadStats()
    }, STATS_INTERVAL_MS)
    return () => window.clearInterval(timer)
  }, [running, autoRefresh, loadStats])

  const cpuOption = useMemo(() => buildLiveOption(history, 'cpu', 'CPU 使用率', chartTheme.blue, chartTheme), [history, chartTheme])
  const memoryOption = useMemo(() => buildLiveOption(history, 'memory', '内存使用率', chartTheme.green, chartTheme), [history, chartTheme])

  const cpuPercent = Number(stats?.cpuUsagePercent) || 0
  const memoryPercent = Number(stats?.memoryUsagePercent) || 0

  function handleExport() {
    if (history.length === 0) return
    const exportedAt = new Date()
    const safeName = podName.replace(/[^a-zA-Z0-9_.-]+/g, '_') || podId.slice(0, 12)
    downloadCsv(`container-resource-${safeName}-${localFileStamp(exportedAt)}.csv`, buildHistoryCsv(history))
    message.success(`已导出 ${history.length} 条采样数据（${localDateTime(exportedAt)}）`)
  }

  return (
    <Card
      size="small"
      title="实时资源监控"
      extra={
        <Space size={8}>
          {lastUpdated && <span className="svc-chart-note">采样时间：{lastUpdated}</span>}
          <Tooltip title="导出本次页面已采集的 CPU / 内存采样（CSV）">
            <Button size="small" icon={<DownloadOutlined />} disabled={history.length === 0} onClick={handleExport}>
              导出 CSV
            </Button>
          </Tooltip>
          <Button size="small" icon={<ReloadOutlined />} loading={loading} onClick={() => void loadStats()}>
            立即采样
          </Button>
        </Space>
      }
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        {error ? (
          <Alert type="warning" showIcon message={error} />
        ) : !running ? (
          <Alert type="info" showIcon message="容器未运行，无法采集实时资源数据" />
        ) : null}

        <Row gutter={[16, 16]}>
          <Col xs={24} md={12}>
            <div style={{ marginBottom: 4 }}>
              CPU 使用率 <strong>{stats ? formatPercent(cpuPercent) : '-'}</strong>
            </div>
            <Progress
              percent={Math.min(cpuPercent, 100)}
              format={() => (stats ? formatPercent(cpuPercent) : '-')}
              status={running ? 'active' : 'normal'}
            />
          </Col>
          <Col xs={24} md={12}>
            <div style={{ marginBottom: 4 }}>
              内存使用率 <strong>{stats ? formatPercent(memoryPercent) : '-'}</strong>
              <span style={{ color: 'var(--text-3)', marginLeft: 8 }}>
                {stats ? `${formatBytes(stats.memoryUsage)} / ${formatBytes(stats.memoryLimit)}` : ''}
              </span>
            </div>
            <Progress
              percent={Math.min(memoryPercent, 100)}
              format={() => (stats ? formatPercent(memoryPercent) : '-')}
              status={running ? 'active' : 'normal'}
            />
          </Col>
          <Col xs={12} md={6}>
            <Statistic title="网络接收" value={stats ? formatIOBytes(stats.networkRxBytes) : '-'} />
          </Col>
          <Col xs={12} md={6}>
            <Statistic title="网络发送" value={stats ? formatIOBytes(stats.networkTxBytes) : '-'} />
          </Col>
          <Col xs={12} md={6}>
            <Statistic title="磁盘读取" value={stats ? formatIOBytes(stats.storageReadBytes) : '-'} />
          </Col>
          <Col xs={12} md={6}>
            <Statistic title="磁盘写入" value={stats ? formatIOBytes(stats.storageWriteBytes) : '-'} />
          </Col>
        </Row>

        <div ref={rootRef}>
          <Row gutter={[16, 16]}>
            <Col xs={24} lg={12}>
              <div className="svc-chart-title">CPU 使用率曲线</div>
              {history.length > 0 ? (
                <ReactECharts
                  option={cpuOption}
                  style={{ height: CHART_HEIGHT }}
                  lazyUpdate
                  notMerge={false}
                />
              ) : (
                <div className="svc-chart-empty" style={{ height: CHART_HEIGHT }}>
                  暂无采样数据
                </div>
              )}
            </Col>
            <Col xs={24} lg={12}>
              <div className="svc-chart-title">内存使用率曲线</div>
              {history.length > 0 ? (
                <ReactECharts
                  option={memoryOption}
                  style={{ height: CHART_HEIGHT }}
                  lazyUpdate
                  notMerge={false}
                />
              ) : (
                <div className="svc-chart-empty" style={{ height: CHART_HEIGHT }}>
                  暂无采样数据
                </div>
              )}
            </Col>
          </Row>
        </div>

        <div className="svc-chart-note">
          图表保留最近约 {(MAX_HISTORY_POINTS * STATS_INTERVAL_MS) / 60_000} 分钟的采样（每 {STATS_INTERVAL_MS / 1000} 秒一次），可滚轮缩放、拖动底部滑块回看；关闭自动刷新或离开页面后停止采样。
        </div>
      </Space>
    </Card>
  )
}

/**
 * 容器详情视图。
 * 以整页视图替代弹窗，提供返回列表导航；详情自动刷新与实时图表控制各自独立，便于限制渲染开销。
 */
export function ContainerDetailView(props: Props) {
  const { settings, node, podId, podName, onBack, onOpenLogs, onError } = props
  const [detail, setDetail] = useState<PodDetail | null>(null)
  const [loading, setLoading] = useState(false)
  const [autoRefresh, setAutoRefresh] = useState(true)
  const sessionRef = useRef(0)
  const pendingRef = useRef(false)
  const rootRef = useRef<HTMLDivElement>(null)

  const loadDetail = useCallback(
    async (silent: boolean) => {
      if (!node || !podId || pendingRef.current) return
      pendingRef.current = true
      if (!silent) setLoading(true)
      const session = sessionRef.current
      try {
        const res = await invoke<{ pod?: PodDetail }>(settings, 'pod.get', { node, id: podId })
        if (session !== sessionRef.current) return
        setDetail(res.pod ?? null)
      } catch (error) {
        if (session !== sessionRef.current) return
        onError(describeError(error))
      } finally {
        if (session === sessionRef.current) setLoading(false)
        pendingRef.current = false
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [node, podId, settings],
  )

  useEffect(() => {
    sessionRef.current += 1
    setDetail(null)
    setAutoRefresh(true)
    void loadDetail(false)
    return () => {
      sessionRef.current += 1
    }
  }, [node, podId, loadDetail])

  const running = detail ? phaseMeta(detail.phase).name === 'POD_PHASE_RUNNING' : false

  useEffect(() => {
    if (!autoRefresh || !running) return
    // 元信息按 15 秒低频刷新，实时资源由 PodLiveStats 独立高频采样。
    const timer = window.setInterval(() => {
      if (!isVisible(rootRef.current)) return
      void loadDetail(true)
    }, DETAIL_REFRESH_MS)
    return () => window.clearInterval(timer)
  }, [autoRefresh, running, loadDetail])

  const activeContainer = detail?.containers?.[0]

  return (
    <div className="svc-detail" ref={rootRef}>
      <Button type="link" className="svc-detail-back" icon={<ArrowLeftOutlined />} onClick={onBack}>
        返回容器列表
      </Button>

      <div className="page-head">
        <div>
          <div className="eyebrow">Docker Container</div>
          <h1>容器详情</h1>
          <p>
            {podName}
            <code style={{ marginLeft: 8, fontSize: 12 }}>{podId.slice(0, 12)}</code>
          </p>
        </div>
        <Space size={12} wrap>
          {detail && <Tag color={phaseMeta(detail.phase).color}>{phaseMeta(detail.phase).label}</Tag>}
          <Tooltip title="打开容器日志">
            <Button
              icon={<FileTextOutlined />}
              onClick={() =>
                onOpenLogs({
                  id: podId,
                  name: podName,
                  state: detail?.state || activeContainer?.state?.reason || '',
                })
              }
            >
              日志
            </Button>
          </Tooltip>
          <Space size={6}>
            <span className="svc-chart-note">自动刷新</span>
            <Switch size="small" checked={autoRefresh} onChange={setAutoRefresh} />
          </Space>
          <Button icon={<ReloadOutlined />} loading={loading} onClick={() => void loadDetail(false)}>
            刷新
          </Button>
        </Space>
      </div>

      {loading && !detail ? (
        <Card loading />
      ) : detail ? (
        <Space direction="vertical" size={16} style={{ width: '100%' }}>
          <Card size="small" title="基本信息">
            <Descriptions
              bordered
              size="small"
              column={2}
              items={[
                { key: 'id', label: '容器 ID', children: <code style={{ wordBreak: 'break-all' }}>{detail.id}</code>, span: 2 },
                { key: 'phase', label: '状态', children: <Tag color={phaseMeta(detail.phase).color}>{phaseMeta(detail.phase).label}</Tag> },
                { key: 'node', label: '运行节点', children: detail.node || '-' },
                { key: 'state', label: 'Docker 状态', children: detail.state || '-' },
                { key: 'network', label: '网络模式', children: detail.networkName || detail.networkMode || '-' },
                { key: 'restart', label: '重启策略', children: detail.restartPolicy || '-' },
                { key: 'created', label: '创建时间', children: formatDisplayTime(detail.creationTime) },
                { key: 'started', label: '启动时间', children: formatDisplayTime(detail.startTime) },
                { key: 'finished', label: '结束时间', children: formatDisplayTime(detail.finishedTime) },
                { key: 'labels', label: '标签', children: <PodKeyValues values={detail.labels} />, span: 2 },
              ]}
            />
          </Card>

          {(detail.containers ?? []).map((container) => (
            <Card key={container.id || container.name} size="small" title={`容器实例 · ${container.name}`}>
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
                  { key: 'started', label: '启动时间', children: formatDisplayTime(container.state?.startedTime) },
                  { key: 'finished', label: '结束时间', children: formatDisplayTime(container.state?.finishedTime) },
                  { key: 'message', label: '状态信息', children: container.state?.message || '-' },
                  { key: 'ip', label: '容器 IP', children: container.ipAddress || '-' },
                  { key: 'gateway', label: '网关', children: container.gateway || '-' },
                  { key: 'restartCount', label: '重启次数', children: String(container.restartCount ?? 0) },
                  { key: 'command', label: '启动命令', children: <code style={{ wordBreak: 'break-all' }}>{container.command || '-'}</code>, span: 2 },
                  { key: 'ports', label: '端口', children: <PodPortList ports={container.ports} />, span: 2 },
                  { key: 'entrypoint', label: '入口命令', children: <PodStringList values={container.entrypoint} />, span: 2 },
                  { key: 'args', label: '启动参数', children: <PodStringList values={container.args} />, span: 2 },
                  { key: 'mounts', label: '卷挂载', children: <PodMountList mounts={container.mounts} />, span: 2 },
                  { key: 'resources', label: '资源限制', children: <PodResources values={container.resources} />, span: 2 },
                  { key: 'env', label: '环境变量', children: <PodKeyValues values={container.env} />, span: 2 },
                ]}
              />
            </Card>
          ))}

          <PodLiveStats
            key={`${node}\u0000${podId}`}
            settings={settings}
            node={node}
            podId={podId}
            podName={podName}
            running={running}
            autoRefresh={autoRefresh}
          />
        </Space>
      ) : (
        <Card>
          <div style={{ color: 'var(--text-3)' }}>暂无详情</div>
        </Card>
      )}
    </div>
  )
}
