import { useEffect, useMemo, useRef, useState } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import {
  Alert,
  Button,
  Card,
  Col,
  DatePicker,
  Pagination,
  Row,
  Segmented,
  Select,
  Space,
  Statistic,
  Tag,
  message,
} from 'antd'
import { BarChartOutlined, DownloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import type { Dayjs } from 'dayjs'
import { invoke, describeError } from '../lib/api'
import { useChartTheme } from '../hooks/useTheme'
import type { ChartTheme } from '../hooks/useTheme'
import type { Settings } from '../lib/api'
import { PointType, pointTypeLabel, resolvePointValueType } from '../types'
import type { TypeStat, PointStat, ConsumptionSample, AnalogSample, CountSample } from '../types'
import { StationSelect, LinkSelect, PointSelect, PointTypeSelect, DeviceSelect, BusinessTypeSelect, TimeRangePicker, EllipsisText, ResizableTable, CursorPagination, FilterField, FILTER_COL, FILTER_COL_WIDE, FILTER_COL_FULL } from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { UNASSIGNED_CODE } from '../lib/format'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import {
  GRANULARITIES,
  STATS_INTERVALS,
  STATS_MAX_SAMPLES,
  formatSpan,
  granularityLabel,
  intervalByGo,
  parseTsMs,
  planCountGranularity,
  planStatsInterval,
  validateCountGranularity,
  validateStatsIntervalChoice,
} from '../lib/timeWindow'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

type TabKey = 'type' | 'point' | 'consumption' | 'pointConsumption' | 'analog' | 'pointAnalog' | 'count'
type EnergyTabKey = 'consumption' | 'pointConsumption' | 'analog' | 'pointAnalog'

interface TablePagingState {
  page: number
  pageSize: number
}

function isEnergyTabKey(tab: TabKey): tab is EnergyTabKey {
  return tab === 'consumption' || tab === 'pointConsumption' || tab === 'analog' || tab === 'pointAnalog'
}

const TABS: Array<{ label: string; value: TabKey }> = [
  { label: '类型统计', value: 'type' },
  { label: '点位统计', value: 'point' },
  { label: '累计量（聚合）', value: 'consumption' },
  { label: '累计量（点位级）', value: 'pointConsumption' },
  { label: '模拟量（聚合）', value: 'analog' },
  { label: '模拟量（点位级）', value: 'pointAnalog' },
  { label: '计数统计', value: 'count' },
]

// 聚合维度枚举值与 proto EnergyGroup 对齐。
const GROUP_AGG = [
  { label: '汇总', value: 1 },
  { label: '按场站', value: 2 },
  { label: '按链路', value: 3 },
  { label: '按设备', value: 5 },
]

const GROUP_COUNT = [
  { label: '汇总', value: 1 },
  { label: '按场站', value: 2 },
  { label: '按链路', value: 3 },
  { label: '按点位', value: 4 },
  { label: '按设备', value: 5 },
]

const POINT_ORDERS = [
  { label: '按数据量倒序', value: 1 },
  { label: '按最近上报升序（断流优先）', value: 2 },
  { label: '按最近上报倒序', value: 3 },
  { label: '按点位 ID 升序', value: 0 },
]

const ACTIVITY_WINDOWS = [
  { label: '1 分钟', value: '1m' },
  { label: '5 分钟', value: '5m' },
  { label: '15 分钟', value: '15m' },
  { label: '1 小时', value: '1h' },
]

// 点位统计默认每页条数，用户可在 20/50/100/200 间调整。
const DEFAULT_POINT_PAGE_SIZE = 50
// 累计量/模拟量单页最大 2000。
const ENERGY_PAGE_SIZE = 2000
// 后端累计量/模拟量样本总量上限。
const ENERGY_MAX_ROWS = STATS_MAX_SAMPLES
// 单个图表最多展示的分组数。
const MAX_CHART_GROUPS = 12

interface SampleRowBase {
  ts: string
  stationId: string
  linkId: string
  deviceId: string
  deviceName: string
  pointId: string
}

interface LoadedInfo {
  complete: boolean
  pages: number
  rows: number
}

function num(value: unknown): number {
  return Number(value ?? 0)
}

function fmtInt(value: unknown): string {
  return num(value).toLocaleString()
}

// 数据值按后端返回原值展示，避免四舍五入后与原始值口径不一致。
function fmtRaw(value: unknown): string {
  return String(num(value))
}

function formatPointValue(value: unknown, type: number | string): string {
  const resolved = resolvePointValueType(type)
  if (resolved === 1) return num(value) ? '是' : '否'
  if (value === undefined || value === null) return '-'
  return String(value)
}

// 设备名称/ID 的展示口径：优先名称，未分配编码转中文。
function deviceLabel(row: { deviceName: string; deviceId: string }): string {
  if (row.deviceId === UNASSIGNED_CODE) return '未分配'
  if (row.deviceName) return row.deviceName
  return row.deviceId || '-'
}

function groupKeyOf(row: SampleRowBase, group: number): string {
  switch (group) {
    case 2:
      return row.stationId || '未知场站'
    case 3:
      return `${row.stationId || '-'} / ${row.linkId || '-'}`
    case 4:
      return row.pointId || '未知点位'
    case 5:
      return deviceLabel(row) === '-' ? '未绑定设备' : deviceLabel(row)
    default:
      return '合计'
  }
}

function chartTooltip(theme: ChartTheme, pointer: 'line' | 'shadow' | 'cross' = 'line') {
  return {
    backgroundColor: theme.tooltipBg,
    borderColor: theme.tooltipBorder,
    textStyle: { color: theme.tooltipText },
    axisPointer: {
      type: pointer,
      lineStyle: { color: theme.axisPointer },
      crossStyle: { color: theme.axisPointer },
      shadowStyle: { color: 'rgba(127, 127, 127, 0.08)' },
    },
  }
}

function chartAxis(axis: any, theme: ChartTheme) {
  if (!axis || Array.isArray(axis)) return axis
  return {
    ...axis,
    axisLine: { lineStyle: { color: theme.axisLine } },
    axisTick: { lineStyle: { color: theme.axisLine } },
    axisLabel: { ...(axis.axisLabel ?? {}), color: theme.text3 },
    splitLine: { lineStyle: { color: theme.splitLine } },
  }
}

function chartValueAxis(axis: any, theme: ChartTheme) {
  return {
    ...axis,
    nameTextStyle: { ...(axis.nameTextStyle ?? {}), color: theme.text3 },
    axisLabel: { ...(axis.axisLabel ?? {}), color: theme.text3 },
    splitLine: { lineStyle: { color: theme.splitLine } },
  }
}

function chartBase(series: any[], legend: string[], xAxis: EChartsOption['xAxis'], theme: ChartTheme): EChartsOption {
  return {
    color: theme.palette,
    textStyle: { color: theme.text2 },
    tooltip: {
      trigger: 'axis',
      valueFormatter: (value) => String(value ?? '-'),
      ...chartTooltip(theme),
    },
    legend: { type: 'scroll', top: 0, data: legend, textStyle: { color: theme.legend } },
    grid: { left: 72, right: 48, top: 48, bottom: 64 },
    xAxis: chartAxis(xAxis, theme),
    yAxis: chartValueAxis({ type: 'value', scale: true }, theme),
    dataZoom: [
      { type: 'inside', start: 0, end: 100 },
      {
        type: 'slider',
        start: 0,
        end: 100,
        height: 18,
        bottom: 12,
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
    series,
  }
}

function buildTypeChart(rows: TypeStat[], theme: ChartTheme): EChartsOption {
  return {
    color: theme.palette,
    textStyle: { color: theme.text2 },
    tooltip: { trigger: 'axis', ...chartTooltip(theme) },
    legend: { top: 0, textStyle: { color: theme.legend } },
    grid: { left: 64, right: 64, top: 48, bottom: 72 },
    xAxis: chartAxis(
      {
        type: 'category',
        data: rows.map((row) => pointTypeLabel(row.pointType)),
        axisLabel: { rotate: 25, fontSize: 10 },
      },
      theme,
    ),
    yAxis: [
      chartValueAxis({ type: 'value', name: '点位数' }, theme),
      chartValueAxis({ type: 'value', name: '数据量', splitLine: { show: false } }, theme),
    ],
    series: [
      { name: '点位总数', type: 'bar', data: rows.map((row) => num(row.pointCount)) },
      { name: '活跃点位', type: 'bar', data: rows.map((row) => num(row.activePointCount)) },
      { name: '数据量', type: 'line', yAxisIndex: 1, showSymbol: false, data: rows.map((row) => num(row.dataCount)) },
    ],
  }
}

// buildPointBarChart 点位统计 Top 20 横向柱状图。
// 按当前已加载行计算，默认排序为数据量倒序时即为全局 Top 20。
function buildPointBarChart(rows: PointStat[], metric: 'dataCount' | 'invalidCount', theme: ChartTheme): EChartsOption {
  const top = [...rows]
    .sort((a, b) => num(b[metric]) - num(a[metric]))
    .slice(0, 20)
    .reverse()
  return {
    color: [theme.blue],
    textStyle: { color: theme.text2 },
    tooltip: { trigger: 'axis', valueFormatter: (value) => Number(value).toLocaleString(), ...chartTooltip(theme, 'shadow') },
    grid: { left: 280, right: 56, top: 24, bottom: 32 },
    xAxis: chartValueAxis({ type: 'value', name: metric === 'dataCount' ? '数据量' : '无效记录', splitLine: { lineStyle: { color: theme.splitLine } } }, theme),
    yAxis: chartAxis(
      {
        type: 'category',
        data: top.map((row) => row.pointId),
        axisLabel: { fontSize: 10, width: 260, overflow: 'truncate' },
      },
      theme,
    ),
    series: [
      {
        name: metric === 'dataCount' ? '数据量' : '无效记录',
        type: 'bar',
        data: top.map((row) => num(row[metric])),
        barMaxWidth: 18,
      },
    ],
  }
}

// buildGroupedChart 按分组画时间曲线；分组按累计值倒序取前 12 个，避免随机截断。
function buildGroupedChart<T extends SampleRowBase>(
  rows: T[],
  group: number,
  valueOf: (row: T) => number,
  valueName: string,
  theme: ChartTheme,
): EChartsOption {
  const grouped = new Map<string, Array<[number, number]>>()
  for (const row of rows) {
    const key = groupKeyOf(row, group)
    const ts = parseTsMs(row.ts)
    if (Number.isNaN(ts)) continue
    if (!grouped.has(key)) grouped.set(key, [])
    grouped.get(key)!.push([ts, num(valueOf(row))])
  }
  const entries = [...grouped.entries()]
    .map(([name, data]) => ({
      name,
      data: data.sort((a, b) => a[0] - b[0]),
      total: data.reduce((sum, item) => sum + item[1], 0),
    }))
    .sort((a, b) => b.total - a.total)
    .slice(0, MAX_CHART_GROUPS)
  const series = entries.map((entry) => ({
    name: entry.name,
    type: 'line',
    showSymbol: false,
    sampling: 'lttb',
    data: entry.data,
  }))
  const option = chartBase(series, entries.map((entry) => entry.name), { type: 'time', axisLabel: { rotate: 30, fontSize: 11 } }, theme)
  return { ...option, yAxis: chartValueAxis({ type: 'value', name: valueName, scale: true }, theme) }
}

function buildAnalogChart<T extends SampleRowBase & { avg: number; max: number; min: number; firstValue: number; lastValue: number }>(
  rows: T[],
  group: number,
  theme: ChartTheme,
): EChartsOption {
  if (group !== 1) {
    return buildGroupedChart(rows, group, (row) => row.avg, '均值', theme)
  }
  const make = (name: string, pick: (row: T) => number) => ({
    name,
    type: 'line',
    showSymbol: false,
    sampling: 'lttb',
    data: rows
      .map((row) => [parseTsMs(row.ts), num(pick(row))] as [number, number])
      .filter((item) => !Number.isNaN(item[0]))
      .sort((a, b) => a[0] - b[0]),
  })
  const series = [
    make('窗口均值', (row) => row.avg),
    make('窗口最大值', (row) => row.max),
    make('窗口最小值', (row) => row.min),
    make('窗口首值', (row) => row.firstValue),
    make('窗口末值', (row) => row.lastValue),
  ]
  const option = chartBase(series, series.map((item) => item.name), { type: 'time', axisLabel: { rotate: 30, fontSize: 11 } }, theme)
  return { ...option, yAxis: chartValueAxis({ type: 'value', name: '值', scale: true }, theme) }
}

// buildCountChart 计数统计按时间轴绘制，避免 2000+ 类目轴造成图例与刻度拥挤。
function buildCountChart<T extends SampleRowBase & { count: number }>(rows: T[], group: number, theme: ChartTheme): EChartsOption {
  const grouped = new Map<string, Array<[number, number]>>()
  for (const row of rows) {
    const ts = parseTsMs(row.ts)
    if (Number.isNaN(ts)) continue
    const key = groupKeyOf(row, group)
    if (!grouped.has(key)) grouped.set(key, [])
    grouped.get(key)!.push([ts, num(row.count)])
  }
  const entries = [...grouped.entries()]
    .map(([name, data]) => ({
      name,
      data: data.sort((a, b) => a[0] - b[0]),
      total: data.reduce((sum, item) => sum + item[1], 0),
    }))
    .sort((a, b) => b.total - a.total)
    .slice(0, MAX_CHART_GROUPS)
  const series = entries.map((entry) => ({
    name: entry.name,
    type: 'line',
    showSymbol: false,
    sampling: 'lttb',
    data: entry.data,
  }))
  return chartBase(series, entries.map((entry) => entry.name), { type: 'time', axisLabel: { rotate: 30, fontSize: 11 } }, theme)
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

export function StatsPage(props: Props) {
  const chartTheme = useChartTheme()
  const [tab, setTab] = useState<TabKey>('type')
  // 默认查询当天全天，与 Records / Series 页面保持一致。
  const [startTime, setStartTime] = useState(dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(dayjs().endOf('day'))
  const [activeWindow, setActiveWindow] = useState('5m')

  const [pointTypeStats, setPointTypeStats] = useState<number>(PointType.SINGLE_POINT)
  const [pointTypeAnalog, setPointTypeAnalog] = useState<number>(PointType.MEASURED_FLOAT)
  const [pointTypeCount, setPointTypeCount] = useState<number>(PointType.SINGLE_POINT)

  const [intervalMode, setIntervalMode] = useState<'auto' | 'manual'>('auto')
  const [intervalGo, setIntervalGo] = useState('1h')
  const [groupConsumption, setGroupConsumption] = useState(1)
  const [groupAnalog, setGroupAnalog] = useState(1)

  const [granularityMode, setGranularityMode] = useState<'auto' | 'manual'>('auto')
  const [granularity, setGranularity] = useState(2)
  const [groupCount, setGroupCount] = useState(1)

  const [pointIds, setPointIds] = useState<string[]>([])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [pointOrder, setPointOrder] = useState(1)
  const [staleBefore, setStaleBefore] = useState<Dayjs | null>(null)
  const [pointChartMetric, setPointChartMetric] = useState<'dataCount' | 'invalidCount'>('dataCount')

  const [typeStats, setTypeStats] = useState<TypeStat[]>([])
  const [consumption, setConsumption] = useState<ConsumptionSample[]>([])
  const [consumptionPoint, setConsumptionPoint] = useState<ConsumptionSample[]>([])
  const [analog, setAnalog] = useState<AnalogSample[]>([])
  const [analogPoint, setAnalogPoint] = useState<AnalogSample[]>([])
  const [countStats, setCountStats] = useState<CountSample[]>([])

  const [loadingKey, setLoadingKey] = useState('')
  const [loadedInfo, setLoadedInfo] = useState<Partial<Record<TabKey, LoadedInfo>>>({})
  const [pointPageSize, setPointPageSize] = useState(DEFAULT_POINT_PAGE_SIZE)
  // 累计量/模拟量表格仅渲染当前页切片，避免完整分页数据直接进入 AntD Table。
  const [energyTablePaging, setEnergyTablePaging] = useState<Record<EnergyTabKey, TablePagingState>>({
    consumption: { page: 1, pageSize: 50 },
    pointConsumption: { page: 1, pageSize: 50 },
    analog: { page: 1, pageSize: 50 },
    pointAnalog: { page: 1, pageSize: 50 },
  })

  const requestSeq = useRef(0)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  // 点位统计使用 TanStack Query 管理游标分页缓存、加载态与竞态，只保留当前页表格数据。
  const pagers = useCursorQueries<PointStat, Record<string, unknown>>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'queryPointStats',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<{ items?: PointStat[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.queryPointStats',
        { ...params, pageToken: pageToken || undefined },
        { signal },
      )
      return { items: res.items ?? [], nextPageToken: res.nextPageToken ?? '' }
    },
    onPageSuccess: (_id, page, pageIndex) => {
      markLoaded('point', true, pageIndex + 1, page.items.length)
      setLoadingKey((prev) => (prev === 'point' ? '' : prev))
      if (pageIndex === 0) {
        message.success(`加载了 ${page.items.length} 个点位${page.nextPageToken ? '（可翻下一页）' : ''}`)
        props.onError('')
      }
    },
    onError: (_id, error) => {
      setLoadingKey((prev) => (prev === 'point' ? '' : prev))
      showError(error)
    },
  })
  const pointPager = pagers.getPager('point')
  const pointStats = pointPager.items

  // 点位统计条件变更：清空游标与当前页结果，下次查询从第一页开始。
  useEffect(() => {
    requestSeq.current += 1
    pagers.reset('point')
    setLoadingKey((prev) => (prev === 'point' ? '' : prev))
    setLoadedInfo((prev) => {
      if (!('point' in prev)) return prev
      const next = { ...prev }
      delete next.point
      return next
    })
  }, [props.stationId, props.linkId, startTime, endTime, pointTypeStats, pointOrder, staleBefore, pointIds, pointPageSize])

  const spanMs = Math.max(0, endTime.diff(startTime))
  const requirePoint = tab === 'pointConsumption' || tab === 'pointAnalog'
  const requiresInterval = tab === 'consumption' || tab === 'pointConsumption' || tab === 'analog' || tab === 'pointAnalog'
  const requiresGranularity = tab === 'count'
  const countRequirePoint = tab === 'count' && groupCount === 4

  const autoIntervalPlan = useMemo(
    () => planStatsInterval(spanMs, pointIds.length, requirePoint),
    [spanMs, pointIds.length, requirePoint],
  )
  const manualIntervalPlan = useMemo(
    () => validateStatsIntervalChoice(spanMs, intervalByGo(intervalGo)?.ms ?? 3600000, pointIds.length, requirePoint),
    [spanMs, intervalGo, pointIds.length, requirePoint],
  )
  const intervalPlan = intervalMode === 'auto' ? autoIntervalPlan : manualIntervalPlan

  const autoGranularityPlan = useMemo(
    () => planCountGranularity(spanMs, pointIds.length, countRequirePoint),
    [spanMs, pointIds.length, countRequirePoint],
  )
  const manualGranularityPlan = useMemo(
    () => validateCountGranularity(spanMs, granularity, pointIds.length, countRequirePoint),
    [spanMs, granularity, pointIds.length, countRequirePoint],
  )
  const granularityPlan = granularityMode === 'auto' ? autoGranularityPlan : manualGranularityPlan

  const planInvalid = requiresInterval ? !intervalPlan.ok : requiresGranularity ? !granularityPlan.ok : false

  function checkRange(): boolean {
    if (endTime.diff(startTime) <= 0) {
      message.error('开始时间必须早于结束时间')
      return false
    }
    return true
  }

  function checkPointIds(required: boolean): boolean {
    if (!required) return true
    if (pointIds.length === 0) {
      message.warning('该统计需要选择点位（最多 200 个）')
      return false
    }
    if (pointIds.length > 200) {
      message.error('点位数量不能超过 200 个')
      return false
    }
    return true
  }

  function showError(error: unknown) {
    const msg = describeError(error)
    message.error(msg)
    props.onError(msg)
  }

  function scopeBase(): Record<string, unknown> {
    const scope: Record<string, unknown> = {}
    if (props.stationId) scope.stationId = props.stationId
    if (props.linkId) scope.linkIds = [props.linkId]
    return scope
  }

  function scopeWithPoints(): Record<string, unknown> {
    if (pointIds.length > 0) return { pointIds }
    return scopeBase()
  }

  const timeParams = () => ({
    startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
    endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
  })

  function markLoaded(key: TabKey, complete: boolean, pages: number, rows: number) {
    setLoadedInfo((prev) => ({ ...prev, [key]: { complete, pages, rows } }))
  }

  // ---------- 类型统计 ----------
  async function queryTypeStats() {
    if (!checkRange()) return
    setLoadingKey('type')
    try {
      const res = await invoke<{ items: TypeStat[] }>(props.settings, 'iecscope.queryTypeStats', {
        scope: scopeWithPoints(),
        ...timeParams(),
        activeWindow,
      })
      const items = res.items ?? []
      setTypeStats(items)
      markLoaded('type', true, 1, items.length)
      message.success(`加载了 ${items.length} 条类型统计`)
      props.onError('')
    } catch (error) {
      showError(error)
    } finally {
      setLoadingKey('')
    }
  }

  // ---------- 点位统计（keyset 游标：上一页/下一页，仅保留当前页） ----------
  function runPointStats() {
    if (!checkRange()) return
    setLoadingKey('point')
    pagers.run('point', {
      scope: scopeWithPoints(),
      pointType: pointTypeStats,
      ...timeParams(),
      order: pointOrder,
      pageSize: pointPageSize,
      lastTsBefore: staleBefore ? staleBefore.format('YYYY-MM-DD HH:mm:ss') : undefined,
    })
  }

  // ---------- 累计量/模拟量统计（offset 游标，为完整图表拉全部分页，完成后再一次性渲染） ----------
  async function runEnergyQuery<T>(
    key: EnergyTabKey,
    method: string,
    baseParams: Record<string, unknown>,
    setter: (rows: T[]) => void,
  ) {
    const runId = ++requestSeq.current
    setLoadingKey(key)
    setEnergyTablePaging((prev) => ({ ...prev, [key]: { ...prev[key], page: 1 } }))
    const rows: T[] = []
    let token = ''
    let pages = 0
    try {
      while (pages < 12 && rows.length < ENERGY_MAX_ROWS) {
        const res = await invoke<{ samples: T[]; nextPageToken: string }>(props.settings, method, {
          ...baseParams,
          pageToken: token || undefined,
        })
        if (runId !== requestSeq.current) return
        rows.push(...(res.samples ?? []))
        pages += 1
        token = res.nextPageToken ?? ''
        if (!token) break
      }
      if (runId !== requestSeq.current) return
      // 完整数据只更新一次，避免每翻一页触发图表与表格整体重算。
      setter(rows)
      markLoaded(key, !token, pages, rows.length)
      if (token) {
        message.warning(`已加载 ${rows.length.toLocaleString()} 行，达到后端 ${ENERGY_MAX_ROWS.toLocaleString()} 行上限，图表仅展示已加载部分`)
      } else {
        message.success(`已加载 ${rows.length.toLocaleString()} 行（${pages} 页），表格按页查看`)
      }
      props.onError('')
    } catch (error) {
      if (runId !== requestSeq.current) return
      if (rows.length > 0) {
        setter(rows)
        markLoaded(key, false, pages, rows.length)
      }
      showError(error)
    } finally {
      if (runId === requestSeq.current) setLoadingKey('')
    }
  }

  async function queryConsumption() {
    if (!checkRange()) return
    if (!intervalPlan.ok) {
      message.error(intervalPlan.reason ?? '统计窗口不满足接口限制')
      return
    }
    await runEnergyQuery<ConsumptionSample>(
      'consumption',
      'iecscope.queryConsumption',
      {
        scope: scopeBase(),
        ...timeParams(),
        interval: intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo,
        groupBy: groupConsumption,
        pageSize: ENERGY_PAGE_SIZE,
      },
      setConsumption,
    )
  }

  async function queryPointConsumption() {
    if (!checkRange()) return
    if (!checkPointIds(true)) return
    if (!intervalPlan.ok) {
      message.error(intervalPlan.reason ?? '统计窗口不满足接口限制')
      return
    }
    await runEnergyQuery<ConsumptionSample>(
      'pointConsumption',
      'iecscope.queryPointConsumption',
      {
        scope: { pointIds },
        ...timeParams(),
        interval: intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo,
        pageSize: ENERGY_PAGE_SIZE,
      },
      setConsumptionPoint,
    )
  }

  async function queryAnalogStats() {
    if (!checkRange()) return
    if (!intervalPlan.ok) {
      message.error(intervalPlan.reason ?? '统计窗口不满足接口限制')
      return
    }
    await runEnergyQuery<AnalogSample>(
      'analog',
      'iecscope.queryAnalogStats',
      {
        scope: scopeBase(),
        pointType: pointTypeAnalog,
        ...timeParams(),
        interval: intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo,
        groupBy: groupAnalog,
        pageSize: ENERGY_PAGE_SIZE,
      },
      setAnalog,
    )
  }

  async function queryPointAnalogStats() {
    if (!checkRange()) return
    if (pointIds.length > 200) {
      message.error('点位数量不能超过 200 个')
      return
    }
    const hasRange = Boolean(props.stationId || props.linkId || deviceIds.length > 0 || businessType)
    if (pointIds.length === 0 && !hasRange) {
      message.warning('请选择点位，或至少选择场站/链路/设备/业务类型作为范围条件')
      return
    }
    if (!intervalPlan.ok) {
      message.error(intervalPlan.reason ?? '统计窗口不满足接口限制')
      return
    }
    const scope: Record<string, unknown> = {}
    if (pointIds.length > 0) {
      scope.pointIds = pointIds
    } else {
      if (props.stationId) scope.stationId = props.stationId
      if (props.linkId) scope.linkIds = [props.linkId]
      if (deviceIds.length > 0) scope.deviceIds = deviceIds
      if (businessType) scope.businessTypes = [businessType]
    }
    await runEnergyQuery<AnalogSample>(
      'pointAnalog',
      'iecscope.queryPointAnalogStats',
      {
        scope,
        pointType: pointTypeAnalog,
        ...timeParams(),
        interval: intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo,
        pageSize: ENERGY_PAGE_SIZE,
      },
      setAnalogPoint,
    )
  }

  // ---------- 计数统计（不分页，后端已按时间桶铺满） ----------
  async function queryCountStats() {
    if (!checkRange()) return
    if (groupCount === 4 && !checkPointIds(true)) return
    if (!granularityPlan.ok) {
      message.error(granularityPlan.reason ?? '时间粒度不满足接口限制')
      return
    }
    const effectiveGranularity = granularityMode === 'auto' ? autoGranularityPlan.granularity : granularity
    const scope = scopeBase()
    if (groupCount === 4) scope.pointIds = pointIds

    setLoadingKey('count')
    try {
      const res = await invoke<{ samples: CountSample[] }>(props.settings, 'iecscope.queryCountStats', {
        scope,
        pointType: pointTypeCount,
        ...timeParams(),
        granularity: effectiveGranularity,
        groupBy: groupCount,
      })
      const samples = res.samples ?? []
      setCountStats(samples)
      markLoaded('count', true, 1, samples.length)
      message.success(`统计完成，共 ${samples.length} 条记录`)
      props.onError('')
    } catch (error) {
      showError(error)
    } finally {
      setLoadingKey('')
    }
  }

  function runActive() {
    switch (tab) {
      case 'type':
        void queryTypeStats()
        break
      case 'point':
        runPointStats()
        break
      case 'consumption':
        void queryConsumption()
        break
      case 'pointConsumption':
        void queryPointConsumption()
        break
      case 'analog':
        void queryAnalogStats()
        break
      case 'pointAnalog':
        void queryPointAnalogStats()
        break
      case 'count':
        void queryCountStats()
        break
    }
  }

  // ---------- 汇总 ----------
  const typeSummary = useMemo(
    () =>
      typeStats.reduce(
        (acc, row) => ({
          points: acc.points + num(row.pointCount),
          active: acc.active + num(row.activePointCount),
          data: acc.data + num(row.dataCount),
        }),
        { points: 0, active: 0, data: 0 },
      ),
    [typeStats],
  )

  const pointSummary = useMemo(
    () =>
      pointStats.reduce(
        (acc, row) => ({
          data: acc.data + num(row.dataCount),
          invalid: acc.invalid + num(row.invalidCount),
        }),
        { data: 0, invalid: 0 },
      ),
    [pointStats],
  )

  const consumptionSummaryAll = useMemo(
    () =>
      consumption.reduce(
        (acc, row) => ({
          total: acc.total + num(row.consumption),
          reset: acc.reset + (row.counterReset ? 1 : 0),
        }),
        { total: 0, reset: 0 },
      ),
    [consumption],
  )

  const analogSummary = useMemo(
    () =>
      analog.reduce(
        (acc, row) => ({
          max: Math.max(acc.max, num(row.max)),
          min: Math.min(acc.min, num(row.min)),
          samples: acc.samples + num(row.sampleCount),
        }),
        { max: Number.NEGATIVE_INFINITY, min: Number.POSITIVE_INFINITY, samples: 0 },
      ),
    [analog],
  )

  const countSummary = useMemo(() => {
    const buckets = new Set<string>()
    const groups = new Set<string>()
    let total = 0
    for (const row of countStats) {
      buckets.add(row.bucket)
      groups.add(groupKeyOf(row, groupCount))
      total += num(row.count)
    }
    return { buckets: buckets.size, groups: groups.size, total }
  }, [countStats, groupCount])

  // ---------- 图表 ----------
  const chartOption = useMemo<EChartsOption | null>(() => {
    switch (tab) {
      case 'type':
        return typeStats.length > 0 ? buildTypeChart(typeStats, chartTheme) : null
      case 'point':
        return pointStats.length > 0 ? buildPointBarChart(pointStats, pointChartMetric, chartTheme) : null
      case 'consumption':
        return consumption.length > 0 ? buildGroupedChart(consumption, groupConsumption, (row) => row.consumption, '累计量差值', chartTheme) : null
      case 'pointConsumption':
        return consumptionPoint.length > 0
          ? buildGroupedChart(consumptionPoint, 4, (row) => row.consumption, '累计量差值', chartTheme)
          : null
      case 'analog':
        return analog.length > 0 ? buildAnalogChart(analog, groupAnalog, chartTheme) : null
      case 'pointAnalog':
        return analogPoint.length > 0 ? buildAnalogChart(analogPoint, 4, chartTheme) : null
      case 'count':
        return countStats.length > 0 ? buildCountChart(countStats, groupCount, chartTheme) : null
      default:
        return null
    }
  }, [tab, typeStats, consumption, consumptionPoint, analog, analogPoint, countStats, groupConsumption, groupAnalog, groupCount, pointChartMetric, pointStats, chartTheme])

  // 图表分组数（超过 12 时按累计值只展示前 12 个）。
  const chartGroupCount = useMemo(() => {
    switch (tab) {
      case 'point':
        return pointStats.length
      case 'consumption':
        return new Set(consumption.map((row) => groupKeyOf(row, groupConsumption))).size
      case 'pointConsumption':
        return new Set(consumptionPoint.map((row) => groupKeyOf(row, 4))).size
      case 'analog':
        return new Set(analog.map((row) => groupKeyOf(row, groupAnalog))).size
      case 'pointAnalog':
        return new Set(analogPoint.map((row) => groupKeyOf(row, 4))).size
      case 'count':
        return countSummary.groups
      default:
        return 0
    }
  }, [tab, pointStats, consumption, consumptionPoint, analog, analogPoint, groupConsumption, groupAnalog, countSummary.groups])

  // ---------- 表格列 ----------
  const typeColumns: ColumnsType<TypeStat> = [
    { title: '点位类型', dataIndex: 'pointType', render: (value: number) => pointTypeLabel(value) },
    { title: '点位总数', dataIndex: 'pointCount', align: 'right', render: fmtInt },
    { title: '活跃点位', dataIndex: 'activePointCount', align: 'right', render: fmtInt },
    { title: '数据量', dataIndex: 'dataCount', align: 'right', render: fmtInt },
    { title: '首次上报', dataIndex: 'firstTs', width: 190, render: (value: string) => value || '-' },
    { title: '最近上报', dataIndex: 'lastTs', width: 190, render: (value: string) => value || '-' },
  ]

  const pointColumns: ColumnsType<PointStat> = [
    { title: '点位 ID', dataIndex: 'pointId', fixed: 'left', width: 250, render: (value: string) => <code style={{ fontSize: 12 }}>{value}</code> },
    { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') },
    { title: '类型', dataIndex: 'pointType', width: 130, render: (value: number) => pointTypeLabel(value) },
    { title: '场站', dataIndex: 'stationId', width: 110 },
    { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' },
    { title: '设备', key: 'device', width: 200, render: (_, row) => deviceLabel(row) },
    { title: '业务类型', dataIndex: 'businessType', width: 130, render: (value: string) => businessTypeLabel(value) },
    { title: '数据量', dataIndex: 'dataCount', width: 120, align: 'right', render: fmtInt },
    { title: '无效记录', dataIndex: 'invalidCount', width: 100, align: 'right', render: fmtInt },
    { title: '窗口最新值', dataIndex: 'lastValue', width: 130, align: 'right', render: (value: unknown, row) => formatPointValue(value, row.lastValueType) },
    { title: '窗口最近上报', dataIndex: 'lastTs', width: 190, render: (value: string) => value || '-' },
    { title: '窗口首次上报', dataIndex: 'firstTs', width: 190, render: (value: string) => value || '-' },
  ]

  const consumptionColumns: ColumnsType<ConsumptionSample> = [
    { title: '时间窗口', dataIndex: 'ts', width: 180 },
    { title: '场站', dataIndex: 'stationId', width: 110 },
    { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' },
    { title: '设备', key: 'device', width: 200, render: (_, row) => deviceLabel(row) },
    { title: '业务类型', dataIndex: 'businessType', width: 130, render: (value: string) => businessTypeLabel(value) },
    { title: '点位 ID', dataIndex: 'pointId', width: 240, render: (value: string) => (value ? <code style={{ fontSize: 12 }}>{value}</code> : '-') },
    { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') },
    { title: '累计量差值', dataIndex: 'consumption', width: 140, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '样本数', dataIndex: 'sampleCount', width: 100, align: 'right', render: fmtInt },
    { title: '点位数', dataIndex: 'pointCount', width: 100, align: 'right', render: fmtInt },
    {
      title: '复位/调整',
      dataIndex: 'counterReset',
      width: 110,
      render: (value: boolean) => (value ? <Tag color="red">是</Tag> : <Tag>否</Tag>),
    },
  ]

  const analogColumns: ColumnsType<AnalogSample> = [
    { title: '时间窗口', dataIndex: 'ts', width: 180 },
    { title: '场站', dataIndex: 'stationId', width: 110 },
    { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' },
    { title: '设备', key: 'device', width: 200, render: (_, row) => deviceLabel(row) },
    { title: '业务类型', dataIndex: 'businessType', width: 130, render: (value: string) => businessTypeLabel(value) },
    { title: '点位 ID', dataIndex: 'pointId', width: 240, render: (value: string) => (value ? <code style={{ fontSize: 12 }}>{value}</code> : '-') },
    { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') },
    { title: '均值', dataIndex: 'avg', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '最大值', dataIndex: 'max', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '最小值', dataIndex: 'min', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '首值', dataIndex: 'firstValue', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '末值', dataIndex: 'lastValue', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '首尾差', dataIndex: 'delta', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '样本数', dataIndex: 'sampleCount', width: 100, align: 'right', render: fmtInt },
    { title: '点位数', dataIndex: 'pointCount', width: 100, align: 'right', render: fmtInt },
  ]

  const countColumns: ColumnsType<CountSample> = [
    { title: '时间桶', dataIndex: 'bucket', width: 170 },
    { title: '时间戳', dataIndex: 'ts', width: 180 },
    { title: '场站', dataIndex: 'stationId', width: 110 },
    { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' },
    { title: '设备', key: 'device', width: 200, render: (_, row) => deviceLabel(row) },
    { title: '点位 ID', dataIndex: 'pointId', width: 240, render: (value: string) => (value ? <code style={{ fontSize: 12 }}>{value}</code> : '-') },
    { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') },
    { title: '记录条数', dataIndex: 'count', width: 120, align: 'right', render: fmtInt },
  ]

  // ---------- 导出 ----------
  function exportCurrent() {
    const stamp = dayjs().format('YYYYMMDD-HHmmss')
    switch (tab) {
      case 'type':
        downloadCsv(`type-stats-${stamp}.csv`, ['点位类型', '点位总数', '活跃点位', '数据量', '首次上报', '最近上报'], typeStats.map((row) => [pointTypeLabel(row.pointType), num(row.pointCount), num(row.activePointCount), num(row.dataCount), row.firstTs, row.lastTs]))
        break
      case 'point':
        downloadCsv(`point-stats-${stamp}.csv`, ['点位ID', '类型', '场站', '链路', '设备', '业务类型', '数据量', '无效记录', '窗口最新值', '窗口最近上报', '窗口首次上报'], pointStats.map((row) => [row.pointId, pointTypeLabel(row.pointType), row.stationId, row.linkId, deviceLabel(row), businessTypeLabel(row.businessType), num(row.dataCount), num(row.invalidCount), formatPointValue(row.lastValue, row.lastValueType), row.lastTs, row.firstTs]))
        break
      case 'consumption':
      case 'pointConsumption': {
        const rows = tab === 'consumption' ? consumption : consumptionPoint
        downloadCsv(`${tab}-${stamp}.csv`, ['时间窗口', '场站', '链路', '设备', '业务类型', '点位ID', '累计量差值', '样本数', '点位数', '复位'], rows.map((row) => [row.ts, row.stationId, row.linkId, deviceLabel(row), businessTypeLabel(row.businessType), row.pointId, num(row.consumption), num(row.sampleCount), num(row.pointCount), row.counterReset ? '是' : '否']))
        break
      }
      case 'analog':
      case 'pointAnalog': {
        const rows = tab === 'analog' ? analog : analogPoint
        downloadCsv(`${tab}-${stamp}.csv`, ['时间窗口', '场站', '链路', '设备', '业务类型', '点位ID', '均值', '最大值', '最小值', '首值', '末值', '首尾差', '样本数', '点位数'], rows.map((row) => [row.ts, row.stationId, row.linkId, deviceLabel(row), businessTypeLabel(row.businessType), row.pointId, num(row.avg), num(row.max), num(row.min), num(row.firstValue), num(row.lastValue), num(row.delta), num(row.sampleCount), num(row.pointCount)]))
        break
      }
      case 'count':
        downloadCsv(`count-stats-${stamp}.csv`, ['时间桶', '时间戳', '场站', '链路', '设备', '点位ID', '记录条数'], countStats.map((row) => [row.bucket, row.ts, row.stationId, row.linkId, deviceLabel(row), row.pointId, num(row.count)]))
        break
    }
  }

  const currentRowsCount =
    tab === 'type'
      ? typeStats.length
      : tab === 'point'
        ? pointStats.length
        : tab === 'consumption'
          ? consumption.length
          : tab === 'pointConsumption'
            ? consumptionPoint.length
            : tab === 'analog'
              ? analog.length
              : tab === 'pointAnalog'
                ? analogPoint.length
                : countStats.length

  const activeInfo = loadedInfo[tab]
  const activeIncomplete = !!activeInfo && !activeInfo.complete

  const completenessTag =
    currentRowsCount === 0 ? null : activeIncomplete ? (
      <Tag color="orange">已加载 {activeInfo?.rows.toLocaleString()} 行，分页未完整</Tag>
    ) : (
      <Tag color="green">完整</Tag>
    )

  const activeEnergyTab = isEnergyTabKey(tab) ? tab : null
  const activeEnergyPaging = activeEnergyTab ? energyTablePaging[activeEnergyTab] : null
  const activeEnergyPageCount = activeEnergyPaging ? Math.max(1, Math.ceil(currentRowsCount / activeEnergyPaging.pageSize)) : 0
  const activeEnergyPage = activeEnergyPaging ? Math.min(activeEnergyPaging.page, activeEnergyPageCount || 1) : 1
  const activeEnergyPageRowsCount = activeEnergyPaging
    ? Math.max(0, Math.min(activeEnergyPaging.pageSize, currentRowsCount - (activeEnergyPage - 1) * activeEnergyPaging.pageSize))
    : 0

  function sliceEnergyRows<T>(key: EnergyTabKey, rows: T[]): T[] {
    const state = energyTablePaging[key]
    const pageCount = Math.max(1, Math.ceil(rows.length / state.pageSize))
    const page = Math.min(state.page, pageCount)
    return rows.slice((page - 1) * state.pageSize, page * state.pageSize)
  }

  function setEnergyPage(page: number) {
    if (!activeEnergyTab || !activeEnergyPaging) return
    const nextPage = Math.max(1, Math.min(page, activeEnergyPageCount || 1))
    setEnergyTablePaging((prev) => ({ ...prev, [activeEnergyTab]: { ...prev[activeEnergyTab], page: nextPage } }))
  }

  function setEnergyPageSize(pageSize: number) {
    if (!activeEnergyTab) return
    setEnergyTablePaging((prev) => ({ ...prev, [activeEnergyTab]: { page: 1, pageSize } }))
  }

  const activeTable =
    tab === 'type' ? (
      <ResizableTable columns={typeColumns} dataSource={typeStats} rowKey={(row) => row.pointType} loading={loadingKey === 'type'} pagination={{ defaultPageSize: 20, showSizeChanger: true, showTotal: (total) => `共 ${total} 行` }} locale={{ emptyText: '点击「开始统计」后展示类型统计' }} scroll={{ x: 900 }} />
    ) : tab === 'point' ? (
      <ResizableTable columns={pointColumns} dataSource={pointStats} rowKey="pointId" loading={pointPager.loading} pagination={false} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 2200 }} />
    ) : tab === 'consumption' ? (
      <ResizableTable columns={consumptionColumns} dataSource={sliceEnergyRows('consumption', consumption)} rowKey={(row, index) => `${row.ts}-${row.stationId}-${row.linkId}-${row.deviceId}-${index}`} loading={loadingKey === 'consumption'} pagination={false} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 2050 }} />
    ) : tab === 'pointConsumption' ? (
      <ResizableTable columns={consumptionColumns} dataSource={sliceEnergyRows('pointConsumption', consumptionPoint)} rowKey={(row, index) => `${row.ts}-${row.pointId}-${index}`} loading={loadingKey === 'pointConsumption'} pagination={false} locale={{ emptyText: '选择点位后点击「开始统计」' }} scroll={{ x: 2050 }} />
    ) : tab === 'analog' ? (
      <ResizableTable columns={analogColumns} dataSource={sliceEnergyRows('analog', analog)} rowKey={(row, index) => `${row.ts}-${row.stationId}-${row.linkId}-${row.deviceId}-${index}`} loading={loadingKey === 'analog'} pagination={false} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 2050 }} />
    ) : tab === 'pointAnalog' ? (
      <ResizableTable columns={analogColumns} dataSource={sliceEnergyRows('pointAnalog', analogPoint)} rowKey={(row, index) => `${row.ts}-${row.pointId}-${index}`} loading={loadingKey === 'pointAnalog'} pagination={false} locale={{ emptyText: '选择点位后点击「开始统计」' }} scroll={{ x: 2050 }} />
    ) : (
      <ResizableTable columns={countColumns} dataSource={countStats} rowKey={(row, index) => `${row.bucket}-${row.stationId}-${row.linkId}-${row.deviceId}-${row.pointId}-${index}`} loading={loadingKey === 'count'} pagination={{ defaultPageSize: 50, showSizeChanger: true, showTotal: (total) => `共 ${total} 行` }} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 1400 }} />
    )

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 16 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>统计分析</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          按类型、点位、累计量、模拟量与记录数多维统计；窗口自动适配后端上限，图表拉取完整分页后一次渲染，表格按页查看。
        </p>
      </div>

      <Alert
        style={{ marginBottom: 16 }}
        type="info"
        showIcon
        message="统计口径"
        description="所有统计均限定在所选时间区间内。点位统计的「窗口最新值」与「窗口最近上报」取同一时间窗口内的最后一条记录，不等同于实时快照的全局最新值；累计量/模拟量按「窗口 + 分组」分页拉取完整数据用于图表，完成后一次渲染，表格仅展示当前页，避免全量数据直接进入表格。"
      />

      <Segmented
        options={TABS}
        value={tab}
        onChange={(value) => setTab(value as TabKey)}
        style={{ marginBottom: 16 }}
      />

      <Card title="筛选条件" style={{ marginBottom: 16 }}>
        <div className="filter-stack">
          <Row gutter={[16, 16]} align="bottom">
            <Col {...FILTER_COL}>
              <FilterField label="场站">
                <StationSelect
                  settings={props.settings}
                  value={props.stationId}
                  onChange={(value) => {
                    props.onStationChange(value || '')
                    setPointIds([])
                    setDeviceIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="链路">
                <LinkSelect
                  settings={props.settings}
                  stationId={props.stationId}
                  value={props.linkId}
                  onChange={(value) => {
                    props.onLinkChange(Array.isArray(value) ? value[0] || '' : value || '')
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>

            {(tab === 'type' || tab === 'point') && (
              <>
                {tab === 'point' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="点位类型">
                      <PointTypeSelect value={pointTypeStats} onChange={setPointTypeStats} style={{ width: '100%' }} />
                    </FilterField>
                  </Col>
                )}
                {tab === 'point' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="排序方式">
                      <Select value={pointOrder} onChange={setPointOrder} options={POINT_ORDERS} style={{ width: '100%' }} />
                    </FilterField>
                  </Col>
                )}
                {tab === 'point' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="断流过滤" hint="最近上报早于该时间">
                      <DatePicker
                        showTime
                        value={staleBefore}
                        onChange={setStaleBefore}
                        format="YYYY-MM-DD HH:mm:ss"
                        placeholder="不限"
                        allowClear
                        style={{ width: '100%' }}
                      />
                    </FilterField>
                  </Col>
                )}
                {tab === 'type' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="活跃判定窗口" hint="相对当前时间">
                      <Select value={activeWindow} onChange={setActiveWindow} options={ACTIVITY_WINDOWS} style={{ width: '100%' }} />
                    </FilterField>
                  </Col>
                )}
                <Col {...FILTER_COL_WIDE}>
                  <FilterField label="点位范围" hint="可选，最多 200 个；留空按场站/链路统计">
                    <PointSelect
                      settings={props.settings}
                      stationId={props.stationId}
                      linkIds={props.linkId ? [props.linkId] : undefined}
                      pointTypes={tab === 'point' ? [pointTypeStats as PointType] : undefined}
                      value={pointIds}
                      onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                      mode="tags"
                      maxCount={200}
                      placeholder={tab === 'point' ? '选择或输入该类型点位 ID' : '选择或输入点位 ID'}
                      style={{ width: '100%' }}
                    />
                  </FilterField>
                </Col>
              </>
            )}

            {(tab === 'consumption' || tab === 'analog') && (
              <>
                {tab === 'analog' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="模拟量类型">
                      <PointTypeSelect
                        value={pointTypeAnalog}
                        onChange={setPointTypeAnalog}
                        types={[PointType.MEASURED_SCALED, PointType.MEASURED_NORMAL, PointType.MEASURED_FLOAT]}
                        style={{ width: '100%' }}
                      />
                    </FilterField>
                  </Col>
                )}
                <Col {...FILTER_COL}>
                  <FilterField label="聚合维度">
                    <Select
                      value={tab === 'consumption' ? groupConsumption : groupAnalog}
                      onChange={tab === 'consumption' ? setGroupConsumption : setGroupAnalog}
                      options={GROUP_AGG}
                      style={{ width: '100%' }}
                    />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="统计窗口">
                    <Space.Compact style={{ width: '100%' }}>
                      <Select
                        value={intervalMode}
                        onChange={setIntervalMode}
                        style={{ width: 100 }}
                        options={[
                          { label: '自动', value: 'auto' },
                          { label: '手动', value: 'manual' },
                        ]}
                      />
                      <Select
                        value={intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo}
                        onChange={setIntervalGo}
                        disabled={intervalMode === 'auto'}
                        style={{ flex: 1 }}
                        options={STATS_INTERVALS.map((item) => ({ label: item.label, value: item.go }))}
                      />
                    </Space.Compact>
                  </FilterField>
                </Col>
              </>
            )}

            {(tab === 'pointConsumption' || tab === 'pointAnalog') && (
              <>
                {tab === 'pointAnalog' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="模拟量类型">
                      <PointTypeSelect
                        value={pointTypeAnalog}
                        onChange={setPointTypeAnalog}
                        types={[PointType.MEASURED_SCALED, PointType.MEASURED_NORMAL, PointType.MEASURED_FLOAT]}
                        style={{ width: '100%' }}
                      />
                    </FilterField>
                  </Col>
                )}
                <Col {...FILTER_COL}>
                  <FilterField label="统计窗口">
                    <Space.Compact style={{ width: '100%' }}>
                      <Select
                        value={intervalMode}
                        onChange={setIntervalMode}
                        style={{ width: 100 }}
                        options={[
                          { label: '自动', value: 'auto' },
                          { label: '手动', value: 'manual' },
                        ]}
                      />
                      <Select
                        value={intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo}
                        onChange={setIntervalGo}
                        disabled={intervalMode === 'auto'}
                        style={{ flex: 1 }}
                        options={STATS_INTERVALS.map((item) => ({ label: item.label, value: item.go }))}
                      />
                    </Space.Compact>
                  </FilterField>
                </Col>
                {tab === 'pointAnalog' && (
                  <>
                    <Col {...FILTER_COL}>
                      <FilterField label="设备" hint="点位留空时按设备范围查询">
                        <DeviceSelect
                          settings={props.settings}
                          stationId={props.stationId}
                          linkIds={props.linkId ? [props.linkId] : undefined}
                          value={deviceIds}
                          onChange={(value) => {
                            setDeviceIds(Array.isArray(value) ? value : value ? [value] : [])
                            setPointIds([])
                          }}
                          mode="multiple"
                          placeholder="选择设备（可多选）"
                          style={{ width: '100%' }}
                          disabled={!props.stationId}
                        />
                      </FilterField>
                    </Col>
                    <Col {...FILTER_COL}>
                      <FilterField label="业务类型" hint="点位留空时按业务类型范围查询">
                        <BusinessTypeSelect
                          settings={props.settings}
                          value={businessType}
                          onChange={(value) => {
                            setBusinessType(typeof value === 'string' ? value : '')
                            setPointIds([])
                          }}
                          placeholder="按业务类型筛选"
                          style={{ width: '100%' }}
                        />
                      </FilterField>
                    </Col>
                  </>
                )}
                <Col {...FILTER_COL_WIDE}>
                  <FilterField
                    label="点位 ID"
                    required={tab === 'pointConsumption'}
                    hint={
                      tab === 'pointConsumption'
                        ? '最多 200 个，仅累计量类型'
                        : '可选，最多 200 个；留空则按场站/链路/设备/业务类型范围查询当前模拟量类型'
                    }
                  >
                    <PointSelect
                      settings={props.settings}
                      stationId={props.stationId}
                      linkIds={props.linkId ? [props.linkId] : undefined}
                      deviceIds={tab === 'pointAnalog' && deviceIds.length > 0 ? deviceIds : undefined}
                      pointTypes={tab === 'pointConsumption' ? [PointType.COUNTER] : [pointTypeAnalog as PointType]}
                      businessType={tab === 'pointAnalog' ? businessType || undefined : undefined}
                      value={pointIds}
                      onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                      mode="tags"
                      maxCount={200}
                      placeholder={
                        tab === 'pointConsumption'
                          ? '选择或输入累计量点位 ID'
                          : '选择或输入当前类型点位 ID（可留空按范围查询）'
                      }
                      style={{ width: '100%' }}
                    />
                  </FilterField>
                </Col>
              </>
            )}

            {tab === 'count' && (
              <>
                <Col {...FILTER_COL}>
                  <FilterField label="点位类型">
                    <PointTypeSelect value={pointTypeCount} onChange={setPointTypeCount} style={{ width: '100%' }} />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="分组维度">
                    <Select value={groupCount} onChange={setGroupCount} options={GROUP_COUNT} style={{ width: '100%' }} />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="时间粒度">
                    <Space.Compact style={{ width: '100%' }}>
                      <Select
                        value={granularityMode}
                        onChange={setGranularityMode}
                        style={{ width: 100 }}
                        options={[
                          { label: '自动', value: 'auto' },
                          { label: '手动', value: 'manual' },
                        ]}
                      />
                      <Select
                        value={granularityMode === 'auto' ? autoGranularityPlan.granularity : granularity}
                        onChange={setGranularity}
                        disabled={granularityMode === 'auto'}
                        style={{ flex: 1 }}
                        options={GRANULARITIES.map((item) => ({ label: item.label, value: item.value }))}
                      />
                    </Space.Compact>
                  </FilterField>
                </Col>
                {groupCount === 4 && (
                  <Col {...FILTER_COL_WIDE}>
                    <FilterField label="点位 ID" required hint="按点位分组时必填，最多 200 个">
                      <PointSelect
                        settings={props.settings}
                        stationId={props.stationId}
                        linkIds={props.linkId ? [props.linkId] : undefined}
                        pointTypes={[pointTypeCount as PointType]}
                        value={pointIds}
                        onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                        mode="tags"
                        maxCount={200}
                        placeholder="选择或输入该类型点位 ID"
                        style={{ width: '100%' }}
                      />
                    </FilterField>
                  </Col>
                )}
              </>
            )}

            <Col {...FILTER_COL_FULL}>
              <TimeRangePicker
                start={startTime}
                end={endTime}
                onChange={(start, end) => {
                  setStartTime(start)
                  setEndTime(end)
                }}
              />
            </Col>
          </Row>

          {(requiresInterval || requiresGranularity) && (
            <Alert
              type={planInvalid ? 'error' : 'info'}
              showIcon
              message={
                requiresInterval
                  ? intervalPlan.ok
                    ? `${intervalMode === 'auto' ? '自动统计窗口' : '当前统计窗口'}：跨度 ${formatSpan(spanMs)}，窗口 ${intervalPlan.choice?.label ?? '-'}，约 ${intervalPlan.windows.toLocaleString()} 个窗口（上限 ${intervalPlan.limit.toLocaleString()}）`
                    : intervalPlan.reason
                  : granularityPlan.ok
                    ? `${granularityMode === 'auto' ? '自动时间粒度' : '当前时间粒度'}：${granularityLabel(granularityMode === 'auto' ? granularityPlan.granularity : granularity)}，约 ${granularityPlan.windows.toLocaleString()} 个窗口（上限 ${granularityPlan.limit.toLocaleString()}）`
                    : granularityPlan.reason
              }
              description={
                requiresInterval
                  ? '累计量/模拟量接口限制：窗口 1 分钟 ~ 24 小时、窗口数 ≤ 2000；点位级还要求 窗口数 × 点位数 ≤ 20000。修改开始/结束时间后会自动重新规划。'
                  : '计数统计限制：小时/天粒度窗口 ≤ 2000；月/年按天展开 ≤ 3660 天；按点位分组时 窗口数 × 点位数 ≤ 20000。'
              }
            />
          )}

          {tab === 'point' && (
            <Alert
              type="info"
              showIcon
              message="点位统计按 keyset 游标分页，仅保留当前页；可通过上一页/下一页翻页，并按 20/50/100/200 调整每页条数。"
            />
          )}

          <div className="filter-actions">
            <Button
              type="primary"
              icon={<BarChartOutlined />}
              onClick={runActive}
              loading={!!loadingKey}
              disabled={planInvalid}
            >
              开始统计
            </Button>
            {currentRowsCount > 0 && (
              <Button icon={<DownloadOutlined />} onClick={exportCurrent}>
                导出 CSV
              </Button>
            )}
          </div>
        </div>
      </Card>

      <Card title={<Space>统计结果 {completenessTag}</Space>}>
        {activeIncomplete && requiresInterval && (
          <Alert
            style={{ marginBottom: 12 }}
            type="warning"
            showIcon
            message="统计分页尚未加载完整"
            description={`当前已加载 ${activeInfo?.rows.toLocaleString()} 行，图表与合计仅覆盖已加载数据；可重新查询或缩小时间范围。`}
          />
        )}

        {currentRowsCount > 0 && (
          <>
            <Row gutter={16} style={{ marginBottom: 16 }}>
              {tab === 'type' && (
                <>
                  <Col xs={12} md={8}>
                    <Statistic title="点位总数" value={typeSummary.points} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="活跃点位" value={typeSummary.active} valueStyle={{ color: 'var(--ok)' }} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="窗口内数据量" value={typeSummary.data} />
                  </Col>
                </>
              )}
              {tab === 'point' && (
                <>
                  <Col xs={12} md={8}>
                    <Statistic title="本页点位数" value={pointStats.length} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="本页数据量合计" value={pointSummary.data} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="本页无效记录合计" value={pointSummary.invalid} valueStyle={{ color: 'var(--chart-7)' }} />
                  </Col>
                </>
              )}
              {(tab === 'consumption' || tab === 'pointConsumption') && (
                <>
                  <Col xs={12} md={8}>
                    <Statistic title="累计量合计（已加载）" value={fmtRaw((tab === 'consumption' ? consumptionSummaryAll.total : consumptionPoint.reduce((sum, row) => sum + num(row.consumption), 0)))} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="已加载行数" value={tab === 'consumption' ? consumption.length : consumptionPoint.length} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="复位/调整窗口" value={tab === 'consumption' ? consumptionSummaryAll.reset : consumptionPoint.filter((row) => row.counterReset).length} valueStyle={{ color: 'var(--chart-7)' }} />
                  </Col>
                </>
              )}
              {(tab === 'analog' || tab === 'pointAnalog') && (
                <>
                  <Col xs={12} md={8}>
                    <Statistic title="已加载行数" value={tab === 'analog' ? analog.length : analogPoint.length} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="样本数合计（已加载）" value={tab === 'analog' ? analogSummary.samples : analogPoint.reduce((sum, row) => sum + num(row.sampleCount), 0)} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic
                      title="已加载最大值"
                      value={fmtRaw(tab === 'analog' ? (Number.isFinite(analogSummary.max) ? analogSummary.max : 0) : analogPoint.reduce((max, row) => Math.max(max, num(row.max)), 0))}
                    />
                  </Col>
                </>
              )}
              {tab === 'count' && (
                <>
                  <Col xs={12} md={8}>
                    <Statistic title="记录条数合计" value={countSummary.total} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="时间桶数量" value={countSummary.buckets} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="分组数量" value={countSummary.groups} />
                  </Col>
                </>
              )}
            </Row>

            {chartOption && (
              <>
                {tab === 'point' && (
                  <Space style={{ marginBottom: 8 }}>
                    <span style={{ color: 'var(--text-2)', fontSize: 13 }}>图表指标</span>
                    <Segmented
                      size="small"
                      options={[
                        { label: '数据量', value: 'dataCount' },
                        { label: '无效记录', value: 'invalidCount' },
                      ]}
                      value={pointChartMetric}
                      onChange={(value) => setPointChartMetric(value as 'dataCount' | 'invalidCount')}
                    />
                    <span style={{ color: 'var(--text-3)', fontSize: 12 }}>按已加载点位取 Top 20（默认排序下即全局 Top 20）</span>
                  </Space>
                )}
                <ReactECharts option={chartOption} style={{ height: tab === 'point' ? 460 : 360, marginBottom: 8 }} notMerge />
                {tab !== 'type' && tab !== 'point' && chartGroupCount > MAX_CHART_GROUPS && (
                  <div style={{ marginBottom: 12, color: 'var(--text-3)', fontSize: 12 }}>
                    当前共 {chartGroupCount.toLocaleString()} 个分组，图表按累计值仅展示前 {MAX_CHART_GROUPS} 个，完整数据请查看下方表格。
                  </div>
                )}
              </>
            )}
          </>
        )}
        {activeTable}

        {activeEnergyTab && activeEnergyPaging && currentRowsCount > 0 && (
          <div style={{ marginTop: 12 }}>
            <Pagination
              current={activeEnergyPage}
              pageSize={activeEnergyPaging.pageSize}
              total={currentRowsCount}
              showSizeChanger
              pageSizeOptions={[20, 50, 100, 200]}
              disabled={!!loadingKey}
              showTotal={(total) =>
                `第 ${activeEnergyPage} 页 · 本页 ${activeEnergyPageRowsCount.toLocaleString()} 条 · 共 ${total.toLocaleString()} 条（完整数据用于图表）`
              }
              onChange={(page, pageSize) => {
                if (pageSize !== activeEnergyPaging.pageSize) setEnergyPageSize(pageSize)
                else setEnergyPage(page)
              }}
            />
          </div>
        )}

        {tab === 'point' && (
          <div style={{ marginTop: 12 }}>
            <CursorPagination
              page={pointPager.page}
              pageSize={pointPageSize}
              hasNext={pointPager.hasNext}
              currentCount={pointStats.length}
              loading={pointPager.loading}
              onChangePage={(targetPage) => pagers.goTo('point', targetPage)}
              onPageSizeChange={(size) => setPointPageSize(size)}
            />
          </div>
        )}
      </Card>
    </div>
  )
}
