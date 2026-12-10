import { useEffect, useMemo, useRef, useState } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import {
  Alert,
  Button,
  Card,
  Col,
  DatePicker,
  Empty,
  Row,
  Select,
  Space,
  Spin,
  Statistic,
  Table,
  Tabs,
  Tag,
  message,
} from 'antd'
import { DownloadOutlined, LineChartOutlined, ProfileOutlined, TableOutlined } from '@ant-design/icons'
import type { TableProps } from 'antd'
import dayjs from 'dayjs'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { SeriesPoint, LinkItem } from '../types'
import { StationSelect, LinkSelect, PointSelect, RangePresets } from '../components'
import {
  SERIES_INTERVALS,
  formatSpan,
  intervalByGo,
  parseTsMs,
  planSeriesDownsample,
  windowCount,
} from '../lib/timeWindow'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

type DownsampleMode = 'auto' | 'manual' | 'raw'

interface SeriesResult {
  pointId: string
  points: SeriesPoint[]
  nextToken: string
  capped: boolean
  error: string
}

interface QuerySnapshot {
  mode: DownsampleMode
  startTime: string
  endTime: string
  downsample?: { interval: string; func: number }
  planText: string
  intervalLabel: string
}

interface SeriesSummary {
  pointId: string
  count: number
  firstTs: string
  lastTs: string
  last: number
  avg: number
  max: number
  min: number
  valueType: number
  capped: boolean
  error: string
}

interface SeriesTableRow {
  key: string
  pointId: string
  ts: string
  value: number
  valueType: number
}

// 后端 querySeries 单页上限 10000，这里取 5000 控制单次响应体大小。
const SERIES_PAGE_SIZE = 5000
// 前端单点位累计加载上限，避免浏览器内存与图表渲染被超大时间范围拖垮。
const SERIES_MAX_POINTS = 20000
// 后端降采样窗口上限。
const SERIES_MAX_WINDOWS = 10000
// 自动降采样的目标渲染点数。
const SERIES_TARGET_POINTS = 2000
const MAX_COMPARE_POINTS = 5

const AGG_FUNCS = [
  { label: '平均值', value: 1 },
  { label: '最大值', value: 2 },
  { label: '最小值', value: 3 },
  { label: '首值', value: 4 },
  { label: '末值', value: 5 },
  { label: '求和', value: 6 },
  { label: '记录数', value: 7 },
]

const CHART_COLORS = ['#1677ff', '#52c41a', '#faad14', '#eb2f96', '#722ed1']

function valueTypeLabel(type: number): string {
  switch (type) {
    case 1:
      return '布尔'
    case 2:
      return '整型'
    case 3:
      return '浮点'
    default:
      return '未知'
  }
}

function formatValue(value: number, type: number): string {
  if (type === 1) return value ? '是' : '否'
  if (type === 2) return Math.round(value).toLocaleString()
  return Number(value).toFixed(4)
}

function formatChartValue(value: number, boolSeries: boolean): string {
  if (boolSeries) return value ? '是' : '否'
  return Number(value).toFixed(3)
}

// mergeSeriesPoints 合并分页数据并按时间升序去重。
// 游标按微秒推进，正常不会重叠；这里仍以 ts 去重，防止窗口边界抖动造成重复点。
function mergeSeriesPoints(base: SeriesPoint[], extra: SeriesPoint[]): SeriesPoint[] {
  const byTs = new Map<string, SeriesPoint>()
  for (const point of base) byTs.set(point.ts, point)
  for (const point of extra) byTs.set(point.ts, point)
  return [...byTs.values()].sort((a, b) => parseTsMs(a.ts) - parseTsMs(b.ts))
}

function downloadCsv(filename: string, headers: string[], rows: Array<Array<string | number>>) {
  const lines = [headers.join(','), ...rows.map((row) => row.map((cell) => `"${String(cell).replace(/"/g, '""')}"`).join(','))]
  const blob = new Blob([`\uFEFF${lines.join('\n')}`], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  URL.revokeObjectURL(url)
}

export function SeriesPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [pointIds, setPointIds] = useState<string[]>([])
  const [startTime, setStartTime] = useState(dayjs().subtract(24, 'hour'))
  const [endTime, setEndTime] = useState(dayjs())
  const [mode, setMode] = useState<DownsampleMode>('auto')
  const [intervalGo, setIntervalGo] = useState('5m')
  const [aggFunc, setAggFunc] = useState(1)
  const [results, setResults] = useState<SeriesResult[]>([])
  const [snapshot, setSnapshot] = useState<QuerySnapshot | null>(null)
  const [loading, setLoading] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [activeTab, setActiveTab] = useState('chart')
  const [tableOrder, setTableOrder] = useState<'asc' | 'desc'>('desc')
  const [links, setLinks] = useState<LinkItem[]>([])

  const resultsRef = useRef<SeriesResult[]>([])
  const requestSeq = useRef(0)

  useEffect(() => {
    async function loadLinks() {
      if (!stationId) {
        setLinks([])
        return
      }
      try {
        const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
          stationId,
        })
        setLinks(res.items ?? [])
      } catch (error) {
        message.error(`加载装置失败：${describeError(error)}`)
      }
    }
    void loadLinks()
  }, [stationId, props.settings])

  const spanMs = Math.max(0, endTime.diff(startTime))
  const autoPlan = useMemo(() => planSeriesDownsample(spanMs, SERIES_TARGET_POINTS), [spanMs])
  const manualChoice = intervalByGo(intervalGo) ?? SERIES_INTERVALS[4]
  const manualWindows = windowCount(spanMs, manualChoice.ms)
  const manualValid = manualWindows > 0 && manualWindows <= SERIES_MAX_WINDOWS

  const planValid = mode === 'raw' || (mode === 'auto' ? !!autoPlan : manualValid)

  const planText = useMemo(() => {
    if (spanMs <= 0) return '开始时间必须早于结束时间'
    if (mode === 'raw') {
      return `原始数据：按时间正序分页加载，每页 ${SERIES_PAGE_SIZE.toLocaleString()} 点，单点位最多 ${SERIES_MAX_POINTS.toLocaleString()} 点；超出后请改用降采样`
    }
    if (mode === 'auto') {
      if (!autoPlan) return '无法计算自动降采样窗口，请缩小时间范围'
      return `自动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${autoPlan.interval.label}，每点位约 ${autoPlan.windows.toLocaleString()} 点（窗口上限 ${SERIES_MAX_WINDOWS.toLocaleString()}）`
    }
    if (manualWindows > SERIES_MAX_WINDOWS) {
      return `窗口数 ${manualWindows.toLocaleString()} 超过后端上限 ${SERIES_MAX_WINDOWS.toLocaleString()}，请调大窗口或缩小时间范围`
    }
    return `手动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${manualChoice.label}，每点位约 ${manualWindows.toLocaleString()} 点`
  }, [spanMs, mode, autoPlan, manualWindows, manualChoice])

  async function fetchSeriesPage(
    snap: QuerySnapshot,
    pointId: string,
    pageToken: string,
  ): Promise<{ points: SeriesPoint[]; nextPageToken: string }> {
    return invoke<{ points: SeriesPoint[]; nextPageToken: string }>(props.settings, 'iecscope.querySeries', {
      pointId,
      startTime: snap.startTime,
      endTime: snap.endTime,
      pageSize: SERIES_PAGE_SIZE,
      pageToken: pageToken || undefined,
      desc: false,
      downsample: snap.downsample,
    })
  }

  function buildSnapshot(runMode: DownsampleMode): QuerySnapshot | null {
    if (spanMs <= 0) {
      message.error('开始时间必须早于结束时间')
      return null
    }
    let downsample: { interval: string; func: number } | undefined
    let intervalLabel = '原始数据'
    if (runMode === 'auto') {
      if (!autoPlan) {
        message.error('无法计算自动降采样窗口，请缩小时间范围')
        return null
      }
      downsample = { interval: autoPlan.interval.go, func: aggFunc }
      intervalLabel = autoPlan.interval.label
    } else if (runMode === 'manual') {
      if (!manualValid) {
        message.error(`窗口数 ${manualWindows} 超过上限 ${SERIES_MAX_WINDOWS}，请调大窗口或缩小时间范围`)
        return null
      }
      downsample = { interval: manualChoice.go, func: aggFunc }
      intervalLabel = manualChoice.label
    }
    return {
      mode: runMode,
      startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
      endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
      downsample,
      planText: runMode === mode ? planText : buildPlanText(runMode),
      intervalLabel,
    }
  }

  function buildPlanText(runMode: DownsampleMode): string {
    if (runMode === 'raw') {
      return `原始数据：按时间正序分页加载，每页 ${SERIES_PAGE_SIZE.toLocaleString()} 点，单点位最多 ${SERIES_MAX_POINTS.toLocaleString()} 点`
    }
    if (runMode === 'auto' && autoPlan) {
      return `自动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${autoPlan.interval.label}，每点位约 ${autoPlan.windows.toLocaleString()} 点`
    }
    if (runMode === 'manual') {
      return `手动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${manualChoice.label}，每点位约 ${manualWindows.toLocaleString()} 点`
    }
    return planText
  }

  async function runQuery(runMode: DownsampleMode = mode) {
    if (pointIds.length === 0) {
      message.warning('请至少选择一个点位')
      return
    }
    const snap = buildSnapshot(runMode)
    if (!snap) return

    const runId = ++requestSeq.current
    setMode(runMode)
    setLoading(true)
    setSnapshot(snap)
    setTableOrder('desc')
    resultsRef.current = []
    setResults([])

    try {
      const settled = await Promise.allSettled(
        pointIds.map(async (pointId) => {
          const res = await fetchSeriesPage(snap, pointId, '')
          return { pointId, points: res.points ?? [], nextPageToken: res.nextPageToken ?? '' }
        }),
      )
      if (runId !== requestSeq.current) return

      const loaded: SeriesResult[] = settled.map((item, index) => {
        const pointId = pointIds[index]
        if (item.status === 'rejected') {
          return { pointId, points: [], nextToken: '', capped: false, error: describeError(item.reason) }
        }
        return {
          pointId,
          points: item.value.points,
          nextToken: item.value.nextPageToken,
          capped: false,
          error: '',
        }
      })
      resultsRef.current = loaded
      setResults(loaded)

      const failed = loaded.filter((item) => item.error)
      const total = loaded.reduce((sum, item) => sum + item.points.length, 0)
      if (failed.length === loaded.length) {
        const errorText = failed[0]?.error ?? '查询失败'
        props.onError(errorText)
        message.error(`查询失败：${errorText}`)
      } else {
        props.onError('')
        message.success(`已加载 ${loaded.length} 个点位，共 ${total.toLocaleString()} 个数据点`)
        if (failed.length > 0) {
          message.warning(`${failed.length} 个点位查询失败：${failed[0]?.error}`)
        }
      }
    } catch (error) {
      if (runId !== requestSeq.current) return
      const errorText = describeError(error)
      props.onError(errorText)
      message.error(errorText)
    } finally {
      if (runId === requestSeq.current) setLoading(false)
    }
  }

  // loadMore 继续加载当前快照的下一页；all=true 时循环加载到无游标或触达前端上限。
  async function loadMore(all: boolean) {
    if (!snapshot || loadingMore) return
    const runId = requestSeq.current
    setLoadingMore(true)
    let current = resultsRef.current
    const maxRounds = all ? Math.ceil(SERIES_MAX_POINTS / SERIES_PAGE_SIZE) + 1 : 1
    try {
      for (let round = 0; round < maxRounds; round += 1) {
        const pending = current.filter((item) => item.nextToken && !item.error && !item.capped)
        if (pending.length === 0) break
        const settled = await Promise.allSettled(
          pending.map(async (item) => {
            const res = await fetchSeriesPage(snapshot, item.pointId, item.nextToken)
            const merged = mergeSeriesPoints(item.points, res.points ?? [])
            const capped = merged.length >= SERIES_MAX_POINTS
            return {
              ...item,
              points: capped ? merged.slice(0, SERIES_MAX_POINTS) : merged,
              nextToken: capped ? '' : (res.nextPageToken ?? ''),
              capped: item.capped || capped,
            }
          }),
        )
        if (runId !== requestSeq.current) return

        const updatedById = new Map<string, SeriesResult>()
        settled.forEach((item, index) => {
          const pointId = pending[index].pointId
          if (item.status === 'fulfilled') {
            updatedById.set(pointId, item.value)
          } else {
            updatedById.set(pointId, { ...pending[index], nextToken: '', error: describeError(item.reason) })
          }
        })
        current = current.map((item) => updatedById.get(item.pointId) ?? item)
        resultsRef.current = current
        setResults(current)
        if (!all) break
      }
    } finally {
      if (runId === requestSeq.current) setLoadingMore(false)
    }
  }

  const summaries = useMemo<SeriesSummary[]>(() => {
    return results.map((result) => {
      const values = result.points.map((point) => Number(point.value)).filter((value) => !Number.isNaN(value))
      const firstPoint = result.points[0]
      const lastPoint = result.points[result.points.length - 1]
      return {
        pointId: result.pointId,
        count: result.points.length,
        firstTs: firstPoint?.ts ?? '',
        lastTs: lastPoint?.ts ?? '',
        last: lastPoint ? Number(lastPoint.value) : 0,
        avg: values.length > 0 ? values.reduce((sum, value) => sum + value, 0) / values.length : 0,
        max: values.length > 0 ? Math.max(...values) : 0,
        min: values.length > 0 ? Math.min(...values) : 0,
        valueType: lastPoint?.valueType ?? firstPoint?.valueType ?? 0,
        capped: result.capped,
        error: result.error,
      }
    })
  }, [results])

  const tableRows = useMemo<SeriesTableRow[]>(() => {
    const rows: SeriesTableRow[] = []
    for (const result of results) {
      result.points.forEach((point, index) => {
        rows.push({
          key: `${result.pointId}-${point.ts}-${index}`,
          pointId: result.pointId,
          ts: point.ts,
          value: Number(point.value),
          valueType: point.valueType,
        })
      })
    }
    rows.sort((a, b) => {
      const diff = parseTsMs(a.ts) - parseTsMs(b.ts)
      return tableOrder === 'asc' ? diff : -diff
    })
    return rows
  }, [results, tableOrder])

  const chartOption = useMemo<EChartsOption>(() => {
    const allBool =
      results.length > 0 &&
      results.every((result) => result.points.length > 0 && result.points.every((point) => point.valueType === 1))
    const boolByName = new Map(
      results.map((result) => [result.pointId, result.points.length > 0 && result.points.every((point) => point.valueType === 1)]),
    )
    const series: any[] = results
      .filter((result) => result.points.length > 0)
      .map((result) => {
        const isBool = boolByName.get(result.pointId) ?? false
        const data = result.points
          .map((point) => [parseTsMs(point.ts), Number(point.value)] as [number, number])
          .filter((item) => !Number.isNaN(item[0]))
          .sort((a, b) => a[0] - b[0])
        return {
          name: result.pointId,
          type: 'line',
          showSymbol: data.length <= 60,
          symbolSize: 4,
          smooth: isBool ? false : 0.12,
          step: isBool ? 'end' : undefined,
          sampling: isBool ? undefined : 'lttb',
          large: data.length > 2000,
          largeThreshold: 2000,
          data,
        }
      })
    return {
      color: CHART_COLORS,
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'cross' },
        formatter: (params: unknown) => {
          const items = Array.isArray(params) ? params : [params]
          const first = items[0] as { axisValueLabel?: string; axisValue?: string | number } | undefined
          const header = first?.axisValueLabel ?? (typeof first?.axisValue === 'number' ? dayjs(first.axisValue).format('YYYY-MM-DD HH:mm:ss') : '')
          const lines = items.map((raw) => {
            const item = raw as { marker?: string; seriesName?: string; value?: [number, number] | number }
            const rawValue = Array.isArray(item.value) ? item.value[1] : item.value
            const isBool = boolByName.get(item.seriesName ?? '') ?? false
            return `${item.marker ?? ''}${item.seriesName ?? ''}：${formatChartValue(Number(rawValue), isBool)}`
          })
          return [header, ...lines].join('<br/>')
        },
      },
      legend: { type: 'scroll', top: 0, data: results.map((result) => result.pointId) },
      grid: { left: 64, right: 32, top: 48, bottom: 76 },
      xAxis: { type: 'time', axisLabel: { rotate: 30, fontSize: 11 } },
      yAxis: allBool
        ? { type: 'value', name: '状态', min: 0, max: 1, interval: 1, axisLabel: { formatter: (value: number) => (value ? '是' : '否') } }
        : { type: 'value', name: '值', scale: true },
      dataZoom: [
        { type: 'inside', start: 0, end: 100 },
        { type: 'slider', start: 0, end: 100, height: 20, bottom: 16 },
      ],
      series,
    }
  }, [results])

  const tableColumns: TableProps<SeriesTableRow>['columns'] = [
    { title: '点位 ID', dataIndex: 'pointId', width: 250, render: (value: string) => <code style={{ fontSize: 12 }}>{value}</code> },
    { title: '时间', dataIndex: 'ts', width: 220 },
    {
      title: '值',
      dataIndex: 'value',
      width: 140,
      align: 'right',
      render: (value: number, row) => formatValue(Number(value), row.valueType),
    },
    {
      title: '类型',
      dataIndex: 'valueType',
      width: 90,
      render: (value: number) => <Tag>{valueTypeLabel(value)}</Tag>,
    },
  ]

  const summaryColumns: TableProps<SeriesSummary>['columns'] = [
    { title: '点位 ID', dataIndex: 'pointId', render: (value: string) => <code style={{ fontSize: 12 }}>{value}</code> },
    { title: '类型', dataIndex: 'valueType', width: 80, render: (value: number) => valueTypeLabel(value) },
    { title: '点数', dataIndex: 'count', width: 100, align: 'right', render: (value: number) => value.toLocaleString() },
    { title: '首点时间', dataIndex: 'firstTs', width: 200, render: (value: string) => value || '-' },
    { title: '末点时间', dataIndex: 'lastTs', width: 200, render: (value: string) => value || '-' },
    { title: '末值', dataIndex: 'last', width: 120, align: 'right', render: (value: number, row) => formatValue(value, row.valueType) },
    { title: '平均值', dataIndex: 'avg', width: 120, align: 'right', render: (value: number, row) => formatValue(value, row.valueType) },
    { title: '最大值', dataIndex: 'max', width: 120, align: 'right', render: (value: number, row) => formatValue(value, row.valueType) },
    { title: '最小值', dataIndex: 'min', width: 120, align: 'right', render: (value: number, row) => formatValue(value, row.valueType) },
    {
      title: '状态',
      key: 'status',
      width: 110,
      render: (_, row) =>
        row.error ? (
          <Tag color="red">失败</Tag>
        ) : row.capped ? (
          <Tag color="orange">已截断</Tag>
        ) : (
          <Tag color="green">完整</Tag>
        ),
    },
  ]

  const totalPoints = summaries.reduce((sum, item) => sum + item.count, 0)
  const hasMore = results.some((item) => item.nextToken)
  const cappedPoints = results.filter((item) => item.capped)
  const failedPoints = results.filter((item) => item.error)
  const resultSpanMs = snapshot ? Math.max(0, dayjs(snapshot.endTime).diff(dayjs(snapshot.startTime))) : 0
  const modeLabel = snapshot ? (snapshot.mode === 'raw' ? '原始数据' : `${snapshot.mode === 'auto' ? '自动' : '手动'}降采样 · ${snapshot.intervalLabel}`) : '-'

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 16 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>曲线分析</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          多点位曲线对比；长区间自动降采样，原始数据按游标分页加载，不会因超过单页上限而丢数据
        </p>
      </div>

      <Card title="查询条件" style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Row gutter={[16, 16]}>
            <Col xs={24} sm={12} md={6}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>场站</div>
              <StationSelect
                settings={props.settings}
                value={stationId}
                onChange={(val) => {
                  setStationId(val || '')
                  setLinkId('')
                  setPointIds([])
                }}
                style={{ width: '100%' }}
              />
            </Col>
            <Col xs={24} sm={12} md={6}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>装置</div>
              <LinkSelect
                settings={props.settings}
                stationId={stationId}
                value={linkId}
                onChange={(val) => {
                  setLinkId(Array.isArray(val) ? val[0] || '' : val || '')
                  setPointIds([])
                }}
                style={{ width: '100%' }}
              />
            </Col>
            <Col xs={24} md={12}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>
                点位（最多 {MAX_COMPARE_POINTS} 个，用于同图对比）
              </div>
              <PointSelect
                settings={props.settings}
                stationId={stationId}
                linkId={linkId}
                links={links}
                value={pointIds}
                onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                mode="multiple"
                maxCount={MAX_COMPARE_POINTS}
                placeholder={`选择点位（最多 ${MAX_COMPARE_POINTS} 个）`}
                style={{ width: '100%' }}
              />
            </Col>
          </Row>

          <Row gutter={[16, 16]}>
            <Col xs={24} sm={12} md={6}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>开始时间</div>
              <DatePicker
                showTime
                value={startTime}
                onChange={(val) => val && setStartTime(val)}
                format="YYYY-MM-DD HH:mm:ss"
                style={{ width: '100%' }}
              />
            </Col>
            <Col xs={24} sm={12} md={6}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>结束时间</div>
              <DatePicker
                showTime
                value={endTime}
                onChange={(val) => val && setEndTime(val)}
                format="YYYY-MM-DD HH:mm:ss"
                style={{ width: '100%' }}
              />
            </Col>
            <Col xs={24} md={12}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>快捷范围</div>
              <RangePresets
                onChange={(start, end) => {
                  setStartTime(start)
                  setEndTime(end)
                }}
              />
            </Col>
          </Row>

          <Row gutter={[16, 16]}>
            <Col xs={24} sm={12} md={6}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>数据模式</div>
              <Select
                value={mode}
                onChange={(value: DownsampleMode) => setMode(value)}
                style={{ width: '100%' }}
                options={[
                  { label: '自动降采样', value: 'auto' },
                  { label: '手动降采样', value: 'manual' },
                  { label: '原始数据（分页）', value: 'raw' },
                ]}
              />
            </Col>
            {mode === 'manual' && (
              <Col xs={24} sm={12} md={6}>
                <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>降采样窗口</div>
                <Select
                  value={intervalGo}
                  onChange={setIntervalGo}
                  style={{ width: '100%' }}
                  options={SERIES_INTERVALS.map((item) => ({ label: item.label, value: item.go }))}
                />
              </Col>
            )}
            {mode !== 'raw' && (
              <Col xs={24} sm={12} md={6}>
                <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>聚合方式</div>
                <Select value={aggFunc} onChange={setAggFunc} style={{ width: '100%' }} options={AGG_FUNCS} />
              </Col>
            )}
            <Col xs={24} sm={12} md={6}>
              <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>&nbsp;</div>
              <Button
                type="primary"
                size="large"
                icon={<LineChartOutlined />}
                onClick={() => void runQuery()}
                loading={loading}
                disabled={!planValid || pointIds.length === 0}
                block
              >
                查询曲线
              </Button>
            </Col>
          </Row>

          <Alert type={planValid ? 'info' : 'error'} showIcon message={planText} />

          {mode === 'raw' && (
            <Alert
              type="warning"
              showIcon
              message="原始数据超过单页上限时按游标自动分页；单点位累计达到上限后会停止，并在结果区提供「改用自动降采样」入口。"
            />
          )}
        </Space>
      </Card>

      {loading && results.length === 0 ? (
        <Card>
          <div style={{ textAlign: 'center', padding: '80px 0' }}>
            <Spin tip="正在加载第一页时序数据..." />
          </div>
        </Card>
      ) : results.length === 0 ? (
        <Card>
          <Empty description="选择站点、点位与时间范围后查询曲线" />
        </Card>
      ) : (
        <Spin spinning={loadingMore} tip="正在加载下一页...">
          <Row gutter={16} style={{ marginBottom: 16 }}>
            <Col xs={12} md={6}>
              <Card>
                <Statistic title="点位数量" value={results.length} suffix="个" />
              </Card>
            </Col>
            <Col xs={12} md={6}>
              <Card>
                <Statistic title="已加载数据点" value={totalPoints} />
              </Card>
            </Col>
            <Col xs={12} md={6}>
              <Card>
                <Statistic title="查询跨度" value={formatSpan(resultSpanMs)} />
              </Card>
            </Col>
            <Col xs={12} md={6}>
              <Card>
                <Statistic title="查询方式" value={modeLabel} valueStyle={{ fontSize: 18 }} />
              </Card>
            </Col>
          </Row>

          {hasMore && (
            <Alert
              style={{ marginBottom: 16 }}
              type="info"
              showIcon
              message="分页数据尚未加载完整"
              description={`当前已加载 ${totalPoints.toLocaleString()} 个点，图表、表格与汇总只反映已加载数据。继续加载会按时间游标追加后续分页。`}
              action={
                <Space direction="vertical">
                  <Button size="small" onClick={() => void loadMore(false)}>
                    继续加载 1 页
                  </Button>
                  <Button size="small" type="primary" onClick={() => void loadMore(true)}>
                    加载全部
                  </Button>
                </Space>
              }
            />
          )}

          {cappedPoints.length > 0 && (
            <Alert
              style={{ marginBottom: 16 }}
              type="warning"
              showIcon
              message={`${cappedPoints.map((item) => item.pointId).join('、')} 已达到单点位 ${SERIES_MAX_POINTS.toLocaleString()} 点上限`}
              description="继续分页会截断后续时间的数据。长区间建议改用自动降采样，用聚合窗口覆盖完整跨度。"
              action={
                <Button size="small" type="primary" onClick={() => void runQuery('auto')}>
                  改用自动降采样
                </Button>
              }
            />
          )}

          {failedPoints.length > 0 && (
            <Alert
              style={{ marginBottom: 16 }}
              type="error"
              showIcon
              message={`${failedPoints.length} 个点位加载失败：${failedPoints[0]?.error}`}
              description={failedPoints.map((item) => item.pointId).join('、')}
            />
          )}

          <Card>
            <Tabs
              activeKey={activeTab}
              onChange={setActiveTab}
              tabBarExtraContent={
                <Button
                  size="small"
                  icon={<DownloadOutlined />}
                  onClick={() =>
                    downloadCsv(
                      `series-${dayjs().format('YYYYMMDD-HHmmss')}.csv`,
                      ['点位ID', '时间', '值', '类型'],
                      tableRows.map((row) => [row.pointId, row.ts, formatValue(row.value, row.valueType), valueTypeLabel(row.valueType)]),
                    )
                  }
                >
                  导出 CSV
                </Button>
              }
              items={[
                {
                  key: 'chart',
                  label: (
                    <span>
                      <LineChartOutlined /> 曲线视图
                    </span>
                  ),
                  children: (
                    <>
                      <ReactECharts option={chartOption} style={{ height: 520 }} notMerge />
                      <div style={{ marginTop: 8, color: '#888', fontSize: 12 }}>
                        {snapshot?.planText}
                        {hasMore ? ' · 当前仅展示已加载分页' : ''}
                      </div>
                    </>
                  ),
                },
                {
                  key: 'table',
                  label: (
                    <span>
                      <TableOutlined /> 数据表格（{tableRows.length.toLocaleString()}）
                    </span>
                  ),
                  children: (
                    <>
                      <Space style={{ marginBottom: 12 }}>
                        <Select
                          value={tableOrder}
                          onChange={setTableOrder}
                          style={{ width: 140 }}
                          options={[
                            { label: '时间倒序', value: 'desc' },
                            { label: '时间正序', value: 'asc' },
                          ]}
                        />
                        <span style={{ color: '#888', fontSize: 12 }}>表格仅包含已加载数据</span>
                      </Space>
                      <Table
                        columns={tableColumns}
                        dataSource={tableRows}
                        size="small"
                        rowKey="key"
                        pagination={{ defaultPageSize: 50, showSizeChanger: true, showTotal: (total) => `共 ${total} 行` }}
                        scroll={{ x: 760 }}
                      />
                    </>
                  ),
                },
                {
                  key: 'summary',
                  label: (
                    <span>
                      <ProfileOutlined /> 点位汇总
                    </span>
                  ),
                  children: (
                    <>
                      <div style={{ marginBottom: 8, color: '#888', fontSize: 12 }}>
                        汇总基于已加载数据计算；降采样模式下为聚合点统计，不代表原始采样级极值。
                      </div>
                      <Table
                        columns={summaryColumns}
                        dataSource={summaries}
                        size="small"
                        rowKey="pointId"
                        pagination={false}
                        scroll={{ x: 1250 }}
                      />
                    </>
                  ),
                },
              ]}
            />
          </Card>
        </Spin>
      )}
    </div>
  )
}
