import { useMemo, useState } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import {
  Alert,
  Button,
  Card,
  Col,
  Empty,
  Row,
  Select,
  Space,
  Spin,
  Statistic,
  Tabs,
  Tag,
  message,
} from 'antd'
import { DownloadOutlined, LineChartOutlined, TableOutlined } from '@ant-design/icons'
import type { TableProps } from 'antd'
import dayjs from 'dayjs'
import { invoke, describeError } from '../lib/api'
import { useChartTheme } from '../hooks/useTheme'
import type { Settings } from '../lib/api'
import { AggregateFunc, PointType, PointValueType, resolvePointValueType } from '../types'
import type { SeriesPoint } from '../types'
import { StationSelect, LinkSelect, PointSelect, PointTypeSelect, TimeRangePicker, TimeWindowSelect, ResizableTable, CursorPagination, FilterField, BindingHashSelect, MAX_BINDING_HASHES, bindingHashError, FILTER_COL, FILTER_COL_WIDE, FILTER_COL_FULL } from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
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
  error: string
  loading?: boolean
}

interface QuerySnapshot {
  pointType: number
  mode: DownsampleMode
  pointIds: string[]
  bindingHashes: string[]
  startTime: string
  endTime: string
  downsample?: { interval: string; func: number }
  planText: string
  intervalLabel: string
}

interface SeriesTableRow {
  key: string
  pointId: string
  ts: string
  value: number
  valueType: number
}

// 降采样单页上限与后端 maxSeriesPageSize 一致；总窗口数由游标分页循环拉取完整。
const SERIES_DOWNSAMPLE_PAGE_SIZE = 10000
// 原始数据模式按页查看明细，单页控制在 2000 点，避免多点位时表格与图表过重。
const SERIES_RAW_PAGE_SIZE = 2000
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

// 数据值按后端返回原值展示，避免四舍五入后与按原始值过滤的结果不一致。
function formatValue(value: number, type: number): string {
  if (type === 1) return value ? '是' : '否'
  return String(value)
}

function formatChartValue(value: number, boolSeries: boolean): string {
  if (boolSeries) return value ? '是' : '否'
  return String(value)
}

function flattenSeriesRows(results: SeriesResult[], order: 'asc' | 'desc'): SeriesTableRow[] {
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
    return order === 'asc' ? diff : -diff
  })
  return rows
}

type RawCursorMap = Record<string, string>

// 原始数据多点位分页游标：把每个点位各自的 nextPageToken 打包成一个不透明页游标，
// 由通用游标分页 hook 统一维护翻页栈。
function parseRawCursorMap(token: string): RawCursorMap {
  if (!token) return {}
  try {
    const parsed = JSON.parse(token) as unknown
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as RawCursorMap
    }
  } catch {
    // 非法游标按首页处理
  }
  return {}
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
  const chartTheme = useChartTheme()
  const [stationId, setStationId] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  // 点位类型必选：后端按类型直接定位超表与主值列，不再反查点位所属超表。
  const [pointType, setPointType] = useState<number | undefined>(undefined)
  const [pointIds, setPointIds] = useState<string[]>([])
  const [bindingHashes, setBindingHashes] = useState<string[]>([])
  // 默认查询当天全天，与 Records / Stats 页面保持一致的“当天 00:00:00 ~ 23:59:59”。
  const [startTime, setStartTime] = useState(dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(dayjs().endOf('day'))
  const [mode, setMode] = useState<DownsampleMode>('auto')
  const [intervalGo, setIntervalGo] = useState('5m')
  const [aggFunc, setAggFunc] = useState(1)
  const [activeTab, setActiveTab] = useState('chart')
  const [tableOrder, setTableOrder] = useState<'asc' | 'desc'>('desc')

  async function fetchSeriesPage(
    snap: QuerySnapshot,
    pointId: string,
    pageToken: string,
    signal?: AbortSignal,
  ): Promise<{ points: SeriesPoint[]; nextPageToken: string }> {
    const res = await invoke<{ points: SeriesPoint[]; nextPageToken: string }>(
      props.settings,
      'iecscope.querySeries',
      {
        pointType: snap.pointType,
        pointId,
        startTime: snap.startTime,
        endTime: snap.endTime,
        pageSize: snap.mode === 'raw' ? SERIES_RAW_PAGE_SIZE : SERIES_DOWNSAMPLE_PAGE_SIZE,
        pageToken: pageToken || undefined,
        desc: false,
        downsample: snap.downsample,
        bindingHashes: snap.bindingHashes.length > 0 ? snap.bindingHashes : undefined,
      },
      { signal },
    )
    const points = res.points ?? []
    const isCount = snap.downsample?.func === AggregateFunc.COUNT
    return {
      // 兼容 protojson 枚举名（POINT_VALUE_TYPE_*）、数值枚举及旧版后端未回填 valueType 的情况。
      points: points.map((point) => ({
        ...point,
        valueType: isCount
          ? PointValueType.INT
          : (resolvePointValueType(point.valueType) ?? PointValueType.UNSPECIFIED),
      })),
      nextPageToken: res.nextPageToken ?? '',
    }
  }

  // 曲线查询：多点位并行拉取当前页，游标栈/缓存/加载态/竞态统一交给 TanStack Query。
  const pagers = useCursorQueries<SeriesResult, QuerySnapshot, { mode: DownsampleMode }>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'querySeries',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal, reportPartial) => {
      const rawMode = params.mode === 'raw'
      const tokens = parseRawCursorMap(pageToken)
      const hasPageToken = pageToken !== ''
      const items: SeriesResult[] = params.pointIds.map((pointId) => ({
        pointId,
        points: [],
        nextToken: '',
        error: '',
        loading: true,
      }))
      const emitPartial = () => {
        if (signal.aborted) return
        reportPartial({ items: items.map((item) => ({ ...item })), nextPageToken: '', meta: { mode: params.mode } })
      }
      // 各点位独立并发请求，哪个先返回就先上报增量结果，避免等待最慢点位才渲染。
      await Promise.all(
        params.pointIds.map(async (pointId, index) => {
          // 原始数据翻页时，已无下一页的点位不再请求，直接返回空页。
          if (rawMode && hasPageToken && !(pointId in tokens)) {
            items[index] = { pointId, points: [], nextToken: '', error: '', loading: false }
            emitPartial()
            return
          }
          try {
            if (rawMode) {
              const res = await fetchSeriesPage(params, pointId, tokens[pointId] ?? '', signal)
              if (signal.aborted) return
              items[index] = { pointId, points: res.points, nextToken: res.nextPageToken, error: '', loading: false }
            } else {
              // 降采样游标循环：单页最多 10000 个窗口，按 nextPageToken 拉取完整时间区间并逐页渐进渲染。
              const points: SeriesPoint[] = []
              let token = ''
              while (true) {
                const res = await fetchSeriesPage(params, pointId, token, signal)
                if (signal.aborted) return
                points.push(...res.points)
                token = res.nextPageToken
                items[index] = { pointId, points: [...points], nextToken: token, error: '', loading: Boolean(token) }
                emitPartial()
                if (!token) break
              }
            }
          } catch (error) {
            if (signal.aborted) throw error
            items[index] = { pointId, points: items[index]?.points ?? [], nextToken: '', error: describeError(error), loading: false }
          }
          emitPartial()
        }),
      )
      let nextPageToken = ''
      if (rawMode) {
        const nextTokens: RawCursorMap = {}
        for (const item of items) {
          if (item.nextToken) nextTokens[item.pointId] = item.nextToken
        }
        if (Object.keys(nextTokens).length > 0) {
          nextPageToken = JSON.stringify(nextTokens)
        }
      }
      return { items, nextPageToken, meta: { mode: params.mode } }
    },
    onPageSuccess: (_id, page, pageIndex) => {
      const failed = page.items.filter((item) => item.error)
      const total = page.items.reduce((sum, item) => sum + item.points.length, 0)
      const rawMode = page.meta?.mode === 'raw'
      if (failed.length === page.items.length && page.items.length > 0) {
        const errorText = failed[0]?.error ?? '查询失败'
        props.onError(errorText)
        message.error(`查询失败：${errorText}`)
        return
      }
      props.onError('')
      if (pageIndex === 0) {
        message.success(
          rawMode
            ? `已加载 ${page.items.length} 个点位，当前页共 ${total.toLocaleString()} 个数据点`
            : `已加载 ${page.items.length} 个点位，共 ${total.toLocaleString()} 个数据点`,
        )
      }
      if (failed.length > 0) {
        const action = rawMode && pageIndex > 0 ? '翻页' : '查询'
        message.warning(`${failed.length} 个点位${action}失败：${failed[0]?.error}`)
      }
    },
    onError: (_id, error) => {
      const errorText = describeError(error)
      props.onError(errorText)
      message.error(errorText)
    },
  })
  const seriesPager = pagers.getPager('series')
  const results = seriesPager.items
  const snapshot = seriesPager.params
  const loading = seriesPager.loading

  // 条件变更：清空游标与已加载结果，下一次查询从第一页重新开始。
  function resetResults() {
    pagers.reset('series')
  }

  const spanMs = Math.max(0, endTime.diff(startTime))
  const autoPlan = useMemo(() => planSeriesDownsample(spanMs, SERIES_TARGET_POINTS), [spanMs])
  const manualChoice = intervalByGo(intervalGo) ?? SERIES_INTERVALS[4]
  const manualWindows = windowCount(spanMs, manualChoice.ms)
  const manualValid = manualWindows > 0

  const planValid = mode === 'raw' || (mode === 'auto' ? !!autoPlan : manualValid)

  const planText = useMemo(() => {
    if (spanMs <= 0) return '开始时间必须早于结束时间'
    if (mode === 'raw') {
      return `原始数据：按时间正序分页查看，每页 ${SERIES_RAW_PAGE_SIZE.toLocaleString()} 点，仅展示当前页；长区间趋势请使用降采样`
    }
    if (mode === 'auto') {
      if (!autoPlan) return '无法计算自动降采样窗口，请缩小时间范围'
      return `自动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${autoPlan.interval.label}，每点位约 ${autoPlan.windows.toLocaleString()} 点`
    }
    return `手动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${manualChoice.label}，每点位约 ${manualWindows.toLocaleString()} 点`
  }, [spanMs, mode, autoPlan, manualWindows, manualChoice])

  function buildSnapshot(runMode: DownsampleMode): QuerySnapshot | null {
    if (pointType === undefined) {
      message.error('请先选择点位类型')
      return null
    }
    if (spanMs <= 0) {
      message.error('开始时间必须早于结束时间')
      return null
    }
    const hashErr = bindingHashError(bindingHashes)
    if (hashErr) {
      message.error(hashErr)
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
        message.error('开始时间必须早于结束时间')
        return null
      }
      downsample = { interval: manualChoice.go, func: aggFunc }
      intervalLabel = manualChoice.label
    }
    return {
      pointType,
      mode: runMode,
      pointIds: [...pointIds],
      bindingHashes: [...bindingHashes],
      startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
      endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
      downsample,
      planText: runMode === mode ? planText : buildPlanText(runMode),
      intervalLabel,
    }
  }

  function buildPlanText(runMode: DownsampleMode): string {
    if (runMode === 'raw') {
      return `原始数据：按时间正序分页查看，每页 ${SERIES_RAW_PAGE_SIZE.toLocaleString()} 点，仅展示当前页；长区间趋势请使用降采样`
    }
    if (runMode === 'auto' && autoPlan) {
      return `自动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${autoPlan.interval.label}，每点位约 ${autoPlan.windows.toLocaleString()} 点`
    }
    if (runMode === 'manual') {
      return `手动降采样：跨度 ${formatSpan(spanMs)}，窗口 ${manualChoice.label}，每点位约 ${manualWindows.toLocaleString()} 点`
    }
    return planText
  }

  function runQuery(runMode: DownsampleMode = mode) {
    if (pointIds.length === 0) {
      message.warning('请至少选择一个点位')
      return
    }
    const snap = buildSnapshot(runMode)
    if (!snap) return
    setMode(runMode)
    setActiveTab(runMode === 'raw' ? 'table' : 'chart')
    setTableOrder('desc')
    pagers.run('series', snap)
  }

  // 数据表格仅在表格 Tab 激活时拍平排序，避免图表视图承担全量表格开销。
  const tableRows = useMemo<SeriesTableRow[]>(() => {
    if (activeTab !== 'table') return []
    return flattenSeriesRows(results, tableOrder)
  }, [results, tableOrder, activeTab])

  const chartOption = useMemo<EChartsOption>(() => {
    const allBool =
      results.length > 0 &&
      results.every((result) => result.points.length > 0 && result.points.every((point) => point.valueType === 1))
    const boolByName = new Map(
      results.map((result) => [result.pointId, result.points.length > 0 && result.points.every((point) => point.valueType === 1)]),
    )
    const visibleResults = results.filter((result) => result.points.length > 0)
    const maxSeriesPoints = visibleResults.reduce((max, result) => Math.max(max, result.points.length), 0)
    const showZoom = maxSeriesPoints > 31
    const series: any[] = visibleResults
      .map((result) => {
        const isBool = boolByName.get(result.pointId) ?? false
        const data = result.points
          .map((point) => [parseTsMs(point.ts), Number(point.value)] as [number, number])
          .filter((item) => !Number.isNaN(item[0]))
          .sort((a, b) => a[0] - b[0])
        return {
          name: result.pointId,
          type: 'line' as const,
          showSymbol: data.length <= 60,
          symbol: 'circle' as const,
          symbolSize: 5,
          smooth: isBool ? false : 0.12,
          step: isBool ? ('end' as const) : undefined,
          sampling: isBool ? undefined : ('lttb' as const),
          large: data.length > 2000,
          largeThreshold: 2000,
          lineStyle: { width: 2 },
          areaStyle: visibleResults.length === 1 && !isBool ? { opacity: 0.1 } : undefined,
          emphasis: { focus: 'series' as const },
          data,
        }
      })
    return {
      color: chartTheme.palette,
      textStyle: { color: chartTheme.text2 },
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'cross', lineStyle: { color: chartTheme.axisPointer }, crossStyle: { color: chartTheme.axisPointer } },
        backgroundColor: chartTheme.tooltipBg,
        borderColor: chartTheme.tooltipBorder,
        textStyle: { color: chartTheme.tooltipText },
        formatter: (params: unknown) => {
          const items = Array.isArray(params) ? params : [params]
          const first = items[0] as { axisValueLabel?: string; axisValue?: string | number } | undefined
          const header =
            typeof first?.axisValue === 'number'
              ? dayjs(first.axisValue).format('YYYY-MM-DD HH:mm:ss')
              : first?.axisValueLabel ?? first?.axisValue ?? ''
          const lines = items.map((raw) => {
            const item = raw as { marker?: string; seriesName?: string; value?: [number, number] | number }
            const rawValue = Array.isArray(item.value) ? item.value[1] : item.value
            const isBool = boolByName.get(item.seriesName ?? '') ?? false
            return `${item.marker ?? ''}${item.seriesName ?? ''}：${formatChartValue(Number(rawValue), isBool)}`
          })
          return [header, ...lines].join('<br/>')
        },
      },
      legend: {
        type: 'scroll',
        top: 0,
        data: results.map((result) => result.pointId),
        icon: 'roundRect',
        itemWidth: 14,
        itemHeight: 8,
        textStyle: { color: chartTheme.legend },
      },
      grid: { left: 64, right: 32, top: 48, bottom: showZoom ? 76 : 36 },
      xAxis: {
        type: 'time',
        axisLine: { lineStyle: { color: chartTheme.axisLine } },
        axisLabel: { fontSize: 11, color: chartTheme.text3, hideOverlap: true },
        splitLine: { lineStyle: { color: chartTheme.splitLine } },
      },
      yAxis: allBool
        ? {
            type: 'value',
            name: '状态',
            min: 0,
            max: 1,
            interval: 1,
            nameTextStyle: { color: chartTheme.text3 },
            axisLabel: { formatter: (value: number) => (value ? '是' : '否'), color: chartTheme.text3 },
            splitLine: { lineStyle: { color: chartTheme.splitLine } },
          }
        : {
            type: 'value',
            name: '值',
            scale: true,
            nameTextStyle: { color: chartTheme.text3 },
            axisLabel: { color: chartTheme.text3 },
            splitLine: { lineStyle: { color: chartTheme.splitLine } },
          },
      dataZoom: showZoom
        ? [
            { type: 'inside', start: 0, end: 100 },
            {
              type: 'slider',
              start: 0,
              end: 100,
              height: 16,
              bottom: 12,
              borderColor: chartTheme.axisLine,
              backgroundColor: 'rgba(127, 127, 127, 0.08)',
              textStyle: { color: chartTheme.text3 },
              fillerColor: 'rgba(127, 127, 127, 0.12)',
              dataBackground: {
                lineStyle: { color: chartTheme.axisLine },
                areaStyle: { color: 'rgba(127, 127, 127, 0.12)' },
              },
              handleStyle: { color: chartTheme.accent, borderColor: chartTheme.accent },
              moveHandleStyle: { color: chartTheme.axisLine },
            },
          ]
        : undefined,
      series,
    }
  }, [results, chartTheme])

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

  const totalPoints = results.reduce((sum, item) => sum + item.points.length, 0)
  const failedPoints = results.filter((item) => item.error)
  const pendingPoints = results.filter((item) => item.loading)
  const isRawMode = snapshot?.mode === 'raw'
  const hasRawNext = isRawMode && seriesPager.hasNext
  const resultSpanMs = snapshot ? Math.max(0, dayjs(snapshot.endTime).diff(dayjs(snapshot.startTime))) : 0
  const modeLabel = snapshot ? (snapshot.mode === 'raw' ? '原始数据' : `${snapshot.mode === 'auto' ? '自动' : '手动'}降采样 · ${snapshot.intervalLabel}`) : '-'

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 16 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>曲线分析</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          先选择点位类型，再选择场站、链路并勾选该类型下的点位；多点位曲线对比，长区间默认降采样一次取完整曲线，原始数据按页查看明细。
        </p>
      </div>

      <Card title="查询条件" style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="small" style={{ width: '100%' }}>
          <Row gutter={[16, 16]} align="bottom">
            <Col {...FILTER_COL}>
              <FilterField label="点位类型" required>
                <PointTypeSelect
                  value={pointType}
                  onChange={(value) => {
                    resetResults()
                    setPointType(value)
                    // 点位查询按类型定位超表，切换类型后已选点位不再有效。
                    setPointIds([])
                  }}
                  placeholder="选择点位类型"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="场站">
                <StationSelect
                  settings={props.settings}
                  value={stationId}
                  onChange={(val) => {
                    resetResults()
                    setStationId(val || '')
                    setLinkIds([])
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="链路">
                <LinkSelect
                  settings={props.settings}
                  stationId={stationId}
                  value={linkIds}
                  mode="multiple"
                  placeholder="选择链路（可多选）"
                  onChange={(val) => {
                    resetResults()
                    setLinkIds(Array.isArray(val) ? val : val ? [val] : [])
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="点位" hint="最多 5 个，用于同图对比">
                <PointSelect
                  settings={props.settings}
                  stationId={stationId}
                  linkIds={linkIds}
                  pointTypes={pointType === undefined ? undefined : [pointType as PointType]}
                  value={pointIds}
                  onChange={(value) => {
                    resetResults()
                    setPointIds(Array.isArray(value) ? value : value ? [value] : [])
                  }}
                  mode="multiple"
                  maxCount={MAX_COMPARE_POINTS}
                  disabled={pointType === undefined}
                  placeholder={pointType === undefined ? '先选择点位类型' : '选择点位（最多 5 个）'}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_WIDE}>
              <FilterField label="绑定指纹" hint={`最多 ${MAX_BINDING_HASHES} 个；按 tag_binding_hash 精确匹配`}>
                <BindingHashSelect
                  value={bindingHashes}
                  onChange={(list) => {
                    resetResults()
                    setBindingHashes(list)
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_FULL}>
              <TimeRangePicker
                start={startTime}
                end={endTime}
                onChange={(start, end) => {
                  resetResults()
                  setStartTime(start)
                  setEndTime(end)
                }}
              />
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="数据模式">
                <Select
                  value={mode}
                  onChange={(value: DownsampleMode) => {
                    resetResults()
                    setMode(value)
                  }}
                  style={{ width: '100%' }}
                  options={[
                    { label: '自动降采样', value: 'auto' },
                    { label: '手动降采样', value: 'manual' },
                    { label: '原始数据（分页）', value: 'raw' },
                  ]}
                />
              </FilterField>
            </Col>
            {mode === 'manual' && (
              <Col {...FILTER_COL}>
                <FilterField label="降采样窗口" hint="手动模式每个窗口输出一个聚合点">
                  <TimeWindowSelect
                    value={intervalGo}
                    onChange={(value) => {
                      resetResults()
                      setIntervalGo(value)
                    }}
                    style={{ width: '100%' }}
                    options={SERIES_INTERVALS}
                  />
                </FilterField>
              </Col>
            )}
            {mode !== 'raw' && (
              <Col {...FILTER_COL}>
                <FilterField label="聚合方式">
                  <Select
                    value={aggFunc}
                    onChange={(value) => {
                      resetResults()
                      setAggFunc(value)
                    }}
                    style={{ width: '100%' }}
                    options={AGG_FUNCS}
                  />
                </FilterField>
              </Col>
            )}
            <Col {...FILTER_COL}>
              <div className="filter-field-action">
                <Button
                  type="primary"
                  icon={<LineChartOutlined />}
                  onClick={() => runQuery()}
                  loading={loading}
                  disabled={!planValid || pointIds.length === 0 || pointType === undefined}
                  block
                >
                  查询
                </Button>
              </div>
            </Col>
          </Row>

          <Alert type={planValid ? 'info' : 'error'} showIcon message={planText} />

          {mode === 'raw' && (
            <Alert
              type="warning"
              showIcon
              message={`原始数据仅展示单页（每页 ${SERIES_RAW_PAGE_SIZE.toLocaleString()} 点），仅提供数据表格，可通过结果区上一页/下一页查看明细；长区间趋势请使用降采样。`}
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
          <Empty description="选择站点、点位与时间范围后点击「查询」" />
        </Card>
      ) : (
        <>
          {pendingPoints.length > 0 && (
            <Alert
              style={{ marginBottom: 16 }}
              type="info"
              showIcon
              message={`正在加载 ${results.length} 个点位，已完成 ${results.length - pendingPoints.length} 个，结果将逐个渲染`}
            />
          )}
          <Row gutter={16} style={{ marginBottom: 16 }}>
            <Col xs={12} md={6}>
              <Card>
                <Statistic title="点位数量" value={results.length} suffix="个" />
              </Card>
            </Col>
            <Col xs={12} md={6}>
              <Card>
                <Statistic title={isRawMode ? '本页数据点' : '数据点'} value={totalPoints} />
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

          {isRawMode && (
            <Card size="small" style={{ marginBottom: 16 }}>
              <Space wrap>
                <CursorPagination
                  page={seriesPager.page}
                  pageSize={SERIES_RAW_PAGE_SIZE}
                  hasNext={hasRawNext}
                  currentCount={totalPoints}
                  countUnit="点"
                  loading={loading}
                  onChangePage={(targetPage) => pagers.goTo('series', targetPage)}
                />
                {hasRawNext && (
                  <Button size="small" type="primary" onClick={() => runQuery('auto')}>
                    改用自动降采样
                  </Button>
                )}
              </Space>
              {hasRawNext && (
                <div style={{ marginTop: 8, color: 'var(--warn)', fontSize: 13 }}>
                  当前仅展示原始数据当前页，图表不代表完整时间区间；查看完整趋势请改用降采样。
                </div>
              )}
            </Card>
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
                      flattenSeriesRows(results, tableOrder).map((row) => [row.pointId, row.ts, formatValue(row.value, row.valueType), valueTypeLabel(row.valueType)]),
                    )
                  }
                >
                  导出 CSV
                </Button>
              }
              items={[
                ...(snapshot?.mode === 'raw'
                  ? []
                  : [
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
                            <div style={{ marginTop: 8, color: 'var(--text-3)', fontSize: 12 }}>
                              {snapshot?.planText}
                            </div>
                          </>
                        ),
                      },
                    ]),
                {
                  key: 'table',
                  label: (
                    <span>
                      <TableOutlined /> 数据表格（{totalPoints.toLocaleString()}）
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
                        <span style={{ color: 'var(--text-3)', fontSize: 12 }}>表格仅包含当前页数据</span>
                      </Space>
                      <ResizableTable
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
              ]}
            />
          </Card>
        </>
      )}
    </div>
  )
}
