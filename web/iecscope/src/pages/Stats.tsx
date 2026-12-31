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
import { BarChartOutlined, DownloadOutlined, StopOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import type { Dayjs } from 'dayjs'
import { invoke, describeError } from '../lib/api'
import { useChartTheme } from '../hooks/useTheme'
import type { ChartTheme } from '../hooks/useTheme'
import type { Settings } from '../lib/api'
import { PointType, pointTypeLabel, resolvePointValueType } from '../types'
import type { TypeStat, PointStat, ConsumptionSample, AnalogSample, CountSample } from '../types'
import { StationSelect, LinkSelect, DeviceSelect, BusinessTypeSelect, PointSelect, PointTypeSelect, TimeRangePicker, TimeWindowSelect, StatWindowControl, GranularityControl, EllipsisText, PointIdentity, ResizableTable, CursorPagination, FilterField, BindingHashSelect, MAX_BINDING_HASHES, bindingHashError, FILTER_COL, FILTER_COL_WIDE, FILTER_COL_FULL } from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { UNASSIGNED_CODE } from '../lib/format'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import {
  ACTIVITY_WINDOWS,
  STATS_INTERVALS,
  formatSpan,
  granularityLabel,
  intervalByGo,
  parseTsMs,
  planCountGranularity,
  planStatsInterval,
  validateCountGranularity,
  validateStatsIntervalChoice,
} from '../lib/timeWindow'
import { aggregateCountSamplesToQuarter, backendGranularityFor, isQuarterGranularity } from '../lib/quarter'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

type TabKey = 'type' | 'point' | 'consumption' | 'pointConsumption' | 'analog' | 'pointAnalog' | 'count' | 'alarm'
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
  { label: '告警统计', value: 'alarm' },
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
  { label: '按设备', value: 5 },
  { label: '按点位', value: 4 },
]

const POINT_ORDERS = [
  { label: '按数据量倒序', value: 1 },
  { label: '按最近上报升序（断流优先）', value: 2 },
  { label: '按最近上报倒序', value: 3 },
  { label: '按点位 ID 升序', value: 0 },
]

// 点位统计默认每页条数，用户可在 20/50/100/200 间调整。
const DEFAULT_POINT_PAGE_SIZE = 50
// 累计量/模拟量单页最大 2000。
const ENERGY_PAGE_SIZE = 2000
// 单个图表最多展示的分组数。
const MAX_CHART_GROUPS = 12

interface SampleRowBase {
  ts: string
  stationId: string
  linkId: string
  deviceId: string
  deviceName: string
  pointId: string
  relationBindingHash?: string
  tsdbBindingHash?: string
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

function chartBase(
  series: any[],
  legend: string[],
  xAxis: EChartsOption['xAxis'],
  theme: ChartTheme,
  options?: { zoom?: boolean },
): EChartsOption {
  const showZoom = options?.zoom === true
  return {
    color: theme.palette,
    textStyle: { color: theme.text2 },
    tooltip: {
      trigger: 'axis',
      valueFormatter: (value) => String(value ?? '-'),
      ...chartTooltip(theme),
    },
    legend: {
      type: 'scroll',
      top: 0,
      data: legend,
      icon: 'roundRect',
      itemWidth: 14,
      itemHeight: 8,
      textStyle: { color: theme.legend },
    },
    grid: { left: 72, right: 40, top: 48, bottom: showZoom ? 66 : 36 },
    xAxis: chartAxis(xAxis, theme),
    yAxis: chartValueAxis({ type: 'value', scale: true }, theme),
    dataZoom: showZoom
      ? [
          { type: 'inside', start: 0, end: 100 },
          {
            type: 'slider',
            start: 0,
            end: 100,
            height: 16,
            bottom: 10,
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
        ]
      : undefined,
    series,
  }
}

// buildTypeChart 类型统计是各点位类型的构成占比，使用环形饼图展示；
// 点位总数、活跃点位与数据量放在 tooltip 与图例中，避免多指标挤在一张坐标轴上。
function buildTypeChart(rows: TypeStat[], theme: ChartTheme): EChartsOption {
  const total = rows.reduce((sum, row) => sum + num(row.pointCount), 0)
  const data = rows.map((row) => ({
    name: pointTypeLabel(row.pointType),
    value: num(row.pointCount),
    active: num(row.activePointCount),
    dataCount: num(row.dataCount),
  }))
  const byName = new Map(data.map((item) => [item.name, item]))
  return {
    color: theme.palette,
    textStyle: { color: theme.text2 },
    tooltip: {
      trigger: 'item',
      backgroundColor: theme.tooltipBg,
      borderColor: theme.tooltipBorder,
      textStyle: { color: theme.tooltipText },
      formatter: (params: unknown) => {
        const item = params as { name?: string; value?: number; marker?: string; data?: { active?: number; dataCount?: number } }
        const name = item.name ?? ''
        const value = Number(item.value ?? 0)
        const marker = item.marker ?? ''
        const percent = total > 0 ? ((value / total) * 100).toFixed(1) : '0.0'
        const active = num(item.data?.active)
        const dataCount = num(item.data?.dataCount)
        return [
          `<div style="min-width:160px"><div style="margin-bottom:6px;font-weight:600">${marker}${escapeTooltipHtml(name)}</div>`,
          `<div style="display:flex;justify-content:space-between;gap:24px"><span>点位总数</span><span>${fmtInt(value)}（${percent}%）</span></div>`,
          `<div style="display:flex;justify-content:space-between;gap:24px"><span>活跃点位</span><span>${fmtInt(active)}</span></div>`,
          `<div style="display:flex;justify-content:space-between;gap:24px"><span>数据量</span><span>${fmtInt(dataCount)}</span></div></div>`,
        ].join('')
      },
    },
    legend: {
      type: 'scroll',
      orient: 'vertical',
      right: 16,
      top: 'middle',
      icon: 'roundRect',
      itemWidth: 12,
      itemHeight: 12,
      textStyle: { color: theme.legend },
      formatter: (name: string) => {
        const item = byName.get(name)
        return item ? `${name}  ${fmtInt(item.value)}` : name
      },
    },
    series: [
      {
        name: '点位类型分布',
        type: 'pie',
        radius: ['42%', '68%'],
        center: ['38%', '50%'],
        avoidLabelOverlap: true,
        padAngle: 2,
        itemStyle: { borderRadius: 6, borderColor: theme.tooltipBg, borderWidth: 2 },
        label: { show: false },
        labelLine: { show: false },
        emphasis: {
          scale: true,
          scaleSize: 5,
          label: {
            show: true,
            formatter: '{b}\n{d}%',
            color: theme.text,
            fontSize: 13,
            fontWeight: 600,
            lineHeight: 20,
          },
        },
        data,
      },
    ],
  }
}

// buildPointBarChart 点位统计 Top 20 横向柱状图。
// 按当前已加载行计算，默认排序为数据量倒序时即为全局 Top 20。
function buildPointBarChart(rows: PointStat[], theme: ChartTheme): EChartsOption {
  const top = [...rows]
    .sort((a, b) => num(b.dataCount) - num(a.dataCount))
    .slice(0, 20)
    .reverse()
  return {
    color: [theme.blue],
    textStyle: { color: theme.text2 },
    tooltip: { trigger: 'axis', valueFormatter: (value) => Number(value).toLocaleString(), ...chartTooltip(theme, 'shadow') },
    grid: { left: 280, right: 56, top: 24, bottom: 32 },
    xAxis: chartValueAxis({ type: 'value', name: '数据量', splitLine: { lineStyle: { color: theme.splitLine } } }, theme),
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
        name: '数据量',
        type: 'bar',
        data: top.map((row) => num(row.dataCount)),
        barMaxWidth: 18,
      },
    ],
  }
}

function escapeTooltipHtml(value: unknown): string {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => {
    switch (ch) {
      case '&': return '&amp;'
      case '<': return '&lt;'
      case '>': return '&gt;'
      case '"': return '&quot;'
      default: return '&#39;'
    }
  })
}

function aggregateTooltipHtml(
  title: string,
  items: Array<{ name: string; color?: string; fields: Array<[string, string]> }>,
): string {
  const lines = items.map((item) => {
    const marker = `<span style="display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:6px;background:${item.color ?? 'transparent'}"></span>`
    const rows = item.fields.map(([label, value]) =>
      `<div style="display:flex;justify-content:space-between;gap:24px;font-size:12px"><span>${escapeTooltipHtml(label)}</span><span>${escapeTooltipHtml(value)}</span></div>`,
    ).join('')
    return `<div style="margin-top:4px"><div style="font-weight:600">${marker}${escapeTooltipHtml(item.name)}</div>${rows}</div>`
  }).join('')
  return `<div style="min-width:220px"><div style="margin-bottom:4px;font-weight:600">${escapeTooltipHtml(title)}</div>${lines}</div>`
}

function analogAggregateFields(row: SampleRowBase & { avg: number; max: number; min: number; firstValue: number; lastValue: number; delta: number; sampleCount: number; pointCount: number }): Array<[string, string]> {
  return [
    ['平均值', fmtRaw(row.avg)],
    ['最大值', fmtRaw(row.max)],
    ['最小值', fmtRaw(row.min)],
    ['首值', fmtRaw(row.firstValue)],
    ['末值', fmtRaw(row.lastValue)],
    ['首尾差', fmtRaw(row.delta)],
    ['样本数', fmtInt(row.sampleCount)],
    ['点位数', fmtInt(row.pointCount)],
  ]
}

function consumptionAggregateFields(row: SampleRowBase & { consumption: number; sampleCount: number; pointCount: number; counterReset: boolean }): Array<[string, string]> {
  return [
    ['累计量差值', fmtRaw(row.consumption)],
    ['样本数', fmtInt(row.sampleCount)],
    ['点位数', fmtInt(row.pointCount)],
    ['复位/调整', row.counterReset ? '是' : '否'],
  ]
}

// buildGroupedChart 按分组画时间曲线；分组按累计值倒序取前 12 个，避免随机截断。
function buildGroupedChart<T extends SampleRowBase>(
  rows: T[],
  group: number,
  valueOf: (row: T) => number,
  valueName: string,
  theme: ChartTheme,
  tooltipFields?: (row: T) => Array<[string, string]>,
): EChartsOption {
  const grouped = new Map<string, Array<[number, number]>>()
  const rowsByKey = new Map<string, T>()
  const timestamps = new Set<number>()
  for (const row of rows) {
    const groupName = groupKeyOf(row, group)
    const ts = parseTsMs(row.ts)
    if (Number.isNaN(ts)) continue
    timestamps.add(ts)
    if (!grouped.has(groupName)) grouped.set(groupName, [])
    grouped.get(groupName)!.push([ts, num(valueOf(row))])
    rowsByKey.set(`${groupName}|${ts}`, row)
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
    type: 'line' as const,
    showSymbol: entry.data.length <= 24 && entries.length <= 4,
    symbol: 'circle' as const,
    symbolSize: 5,
    smooth: false,
    sampling: 'lttb' as const,
    lineStyle: { width: 2 },
    areaStyle: entries.length === 1 ? { opacity: 0.1 } : undefined,
    emphasis: { focus: 'series' as const },
    data: entry.data,
  }))
  const option = chartBase(
    series,
    entries.map((entry) => entry.name),
    { type: 'time', axisLabel: { fontSize: 11, hideOverlap: true } },
    theme,
    { zoom: timestamps.size > 31 },
  )
  if (tooltipFields) {
    option.tooltip = {
      ...option.tooltip,
      formatter: (params: unknown) => {
        const list = (Array.isArray(params) ? params : [params]) as Array<{ seriesName?: string; value?: [number, number]; color?: string }>
        if (list.length === 0) return ''
        const firstTs = list[0]?.value?.[0]
        const title = typeof firstTs === 'number' ? dayjs(firstTs).format('YYYY-MM-DD HH:mm:ss') : ''
        const items = list.map((item) => {
          const ts = item.value?.[0]
          const name = item.seriesName ?? ''
          const row = typeof ts === 'number' ? rowsByKey.get(`${name}|${ts}`) : undefined
          const fields: Array<[string, string]> = row ? tooltipFields(row) : []
          return { name, color: item.color, fields: fields.length > 0 ? fields : [[valueName, String(item.value?.[1] ?? '-')] as [string, string]] }
        })
        return aggregateTooltipHtml(title, items)
      },
    }
  }
  return { ...option, yAxis: chartValueAxis({ type: 'value', name: valueName, scale: true }, theme) }
}

function buildAnalogChart<T extends SampleRowBase & { avg: number; max: number; min: number; firstValue: number; lastValue: number; delta: number; sampleCount: number; pointCount: number }>(
  rows: T[],
  group: number,
  theme: ChartTheme,
): EChartsOption {
  if (group !== 1) {
    return buildGroupedChart(rows, group, (row) => row.avg, '平均值', theme, analogAggregateFields)
  }
  const timePoints = rows.filter((row) => !Number.isNaN(parseTsMs(row.ts)))
  const make = (name: string, pick: (row: T) => number) => ({
    name,
    type: 'line' as const,
    showSymbol: timePoints.length <= 24,
    symbol: 'circle' as const,
    symbolSize: 4,
    smooth: false,
    lineStyle: { width: 2 },
    emphasis: { focus: 'series' as const },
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
  const option = chartBase(
    series,
    series.map((item) => item.name),
    { type: 'time', axisLabel: { fontSize: 11, hideOverlap: true } },
    theme,
    { zoom: timePoints.length > 31 },
  )
  const rowsByTime = new Map<number, T>()
  for (const row of rows) {
    const ts = parseTsMs(row.ts)
    if (!Number.isNaN(ts)) rowsByTime.set(ts, row)
  }
  option.tooltip = {
    ...option.tooltip,
    formatter: (params: unknown) => {
      const list = (Array.isArray(params) ? params : [params]) as Array<{ value?: [number, number] }>
      const ts = list[0]?.value?.[0]
      if (typeof ts !== 'number') return ''
      const row = rowsByTime.get(ts)
      return aggregateTooltipHtml(
        dayjs(ts).format('YYYY-MM-DD HH:mm:ss'),
        [{ name: '汇总', fields: row ? analogAggregateFields(row) : [] }],
      )
    },
  }
  return { ...option, yAxis: chartValueAxis({ type: 'value', name: '值', scale: true }, theme) }
}

type CountBucketGranularity = 'hour' | 'day' | 'month' | 'quarter' | 'year'

function inferCountBucketGranularity(rows: Array<{ bucket: string }>): CountBucketGranularity {
  const sample = rows.find((row) => row.bucket)?.bucket ?? ''
  if (/^\d{4}$/.test(sample)) return 'year'
  if (/^\d{4}-Q[1-4]$/.test(sample)) return 'quarter'
  if (/^\d{4}-\d{2}$/.test(sample)) return 'month'
  if (/^\d{4}-\d{2}-\d{2}$/.test(sample)) return 'day'
  return 'hour'
}

function formatCountBucketAxisLabel(bucket: string, granularity: CountBucketGranularity, multiYear: boolean): string {
  switch (granularity) {
    case 'year':
      return bucket
    case 'quarter':
      return multiYear ? bucket : bucket.slice(5)
    case 'month':
      return bucket
    case 'day':
      return multiYear ? bucket : bucket.slice(5)
    case 'hour':
      return bucket.length >= 16 ? bucket.slice(5, 16) : bucket
    default:
      return bucket
  }
}

// buildCountChart 按时间粒度生成计数图表：日/月/季度/年与少量分组优先柱状图，
// 长序列用折线并启用缩放，横轴标签按粒度精简，避免时间轴默认刻度过密。
function buildCountChart<T extends SampleRowBase & { count: number; bucket: string }>(rows: T[], group: number, theme: ChartTheme): EChartsOption {
  const granularity = inferCountBucketGranularity(rows)
  const bucketOrder = new Map<string, number>()
  for (const row of rows) {
    if (row.bucket) bucketOrder.set(row.bucket, parseTsMs(row.ts) || 0)
  }
  const buckets = [...bucketOrder.keys()].sort((a, b) => (bucketOrder.get(a) ?? 0) - (bucketOrder.get(b) ?? 0) || a.localeCompare(b))
  if (buckets.length === 0) return {}
  const bucketIndex = new Map(buckets.map((bucket, index) => [bucket, index]))
  const seriesMap = new Map<string, number[]>()
  const totals = new Map<string, number>()
  for (const row of rows) {
    const name = groupKeyOf(row, group)
    if (!seriesMap.has(name)) seriesMap.set(name, new Array(buckets.length).fill(0))
    const index = bucketIndex.get(row.bucket)
    if (index !== undefined) seriesMap.get(name)![index] = num(row.count)
    totals.set(name, (totals.get(name) ?? 0) + num(row.count))
  }
  const entries = [...seriesMap.entries()]
    .map(([name, data]) => ({ name, data }))
    .sort((a, b) => (totals.get(b.name) ?? 0) - (totals.get(a.name) ?? 0))
    .slice(0, MAX_CHART_GROUPS)

  const useBar = buckets.length <= 31 && (entries.length <= 6 || buckets.length <= 2)
  const showZoom = !useBar && buckets.length > 31
  const rotate = granularity === 'hour' || buckets.length > 16 ? 30 : 0
  const multiYear = (granularity === 'day' || granularity === 'quarter') && new Set(buckets.map((bucket) => bucket.slice(0, 4))).size > 1

  const series = entries.map((entry) =>
    useBar
      ? {
          name: entry.name,
          type: 'bar' as const,
          data: entry.data,
          barMaxWidth: 28,
          itemStyle: { borderRadius: [3, 3, 0, 0] as [number, number, number, number] },
          emphasis: { focus: 'series' as const },
        }
      : {
          name: entry.name,
          type: 'line' as const,
          data: entry.data,
          showSymbol: buckets.length <= 24 && entries.length <= 4,
          symbol: 'circle' as const,
          symbolSize: 5,
          smooth: false,
          sampling: 'lttb' as const,
          lineStyle: { width: 2 },
          areaStyle: entries.length === 1 ? { opacity: 0.1 } : undefined,
          emphasis: { focus: 'series' as const },
        },
  )

  const option: EChartsOption = {
    color: theme.palette,
    textStyle: { color: theme.text2 },
    tooltip: {
      trigger: 'axis',
      ...chartTooltip(theme, useBar ? 'shadow' : 'line'),
      formatter: (params: unknown) => {
        const list = (Array.isArray(params) ? params : [params]) as Array<{ axisValue?: string; seriesName?: string; value?: unknown; color?: string }>
        if (list.length === 0) return ''
        const title = String(list[0]?.axisValue ?? '')
        const lines = list
          .map((item) => {
            const marker = `<span style="display:inline-block;width:8px;height:8px;border-radius:2px;margin-right:6px;background:${item.color ?? 'transparent'}"></span>`
            return `<div style="display:flex;justify-content:space-between;gap:24px;font-size:12px"><span>${marker}${escapeTooltipHtml(item.seriesName ?? '')}</span><span>${escapeTooltipHtml(fmtInt(item.value))}</span></div>`
          })
          .join('')
        return `<div style="min-width:180px"><div style="margin-bottom:4px;font-weight:600">${escapeTooltipHtml(title)}</div>${lines}</div>`
      },
    },
    legend: {
      type: 'scroll',
      top: 0,
      data: entries.map((entry) => entry.name),
      icon: 'roundRect',
      itemWidth: 14,
      itemHeight: 8,
      textStyle: { color: theme.legend },
    },
    grid: { left: 72, right: 32, top: 48, bottom: showZoom ? 62 : rotate ? 54 : 32 },
    xAxis: chartAxis(
      {
        type: 'category',
        data: buckets,
        boundaryGap: useBar,
        axisTick: { alignWithLabel: true },
        axisLabel: {
          rotate,
          hideOverlap: true,
          interval: buckets.length <= 12 ? 0 : 'auto',
          formatter: (value: string) => formatCountBucketAxisLabel(value, granularity, multiYear),
        },
      },
      theme,
    ),
    yAxis: chartValueAxis(
      {
        type: 'value',
        name: '记录条数',
        minInterval: 1,
        axisLabel: { formatter: (value: number) => Number(value).toLocaleString() },
      },
      theme,
    ),
    dataZoom: showZoom
      ? [
          { type: 'inside', start: 0, end: 100 },
          {
            type: 'slider',
            start: 0,
            end: 100,
            height: 14,
            bottom: 10,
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
        ]
      : undefined,
    series,
  }
  return option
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
  // 各统计 Tab 展示实际查询使用的分组维度，修改下拉条件不会前端重聚合旧结果。
  const [appliedGroupConsumption, setAppliedGroupConsumption] = useState(1)
  const [appliedGroupAnalog, setAppliedGroupAnalog] = useState(1)

  const [granularityMode, setGranularityMode] = useState<'auto' | 'manual'>('auto')
  const [granularity, setGranularity] = useState(2)
  const [groupCount, setGroupCount] = useState(1)
  // 结果展示只使用最近一次后端查询实际请求的分组维度，修改下拉条件不会在前端重聚合旧结果。
  const [appliedGroupCount, setAppliedGroupCount] = useState(1)
  const [groupAlarm, setGroupAlarm] = useState(1)
  const [appliedGroupAlarm, setAppliedGroupAlarm] = useState(1)
  const [alarmValueFilter, setAlarmValueFilter] = useState<'all' | 'action' | 'recover'>('all')

  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessTypes, setBusinessTypes] = useState<string[]>([])
  const [bindingHashes, setBindingHashes] = useState<string[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [pointOrder, setPointOrder] = useState(1)
  const [staleBefore, setStaleBefore] = useState<Dayjs | null>(null)

  const [typeStats, setTypeStats] = useState<TypeStat[]>([])
  const [consumption, setConsumption] = useState<ConsumptionSample[]>([])
  const [consumptionPoint, setConsumptionPoint] = useState<ConsumptionSample[]>([])
  const [analog, setAnalog] = useState<AnalogSample[]>([])
  const [analogPoint, setAnalogPoint] = useState<AnalogSample[]>([])
  const [countStats, setCountStats] = useState<CountSample[]>([])
  const [alarmCountStats, setAlarmCountStats] = useState<CountSample[]>([])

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
  const requestAbort = useRef<AbortController | null>(null)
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

  // 切换 Tab 或任一查询条件变化：取消在途请求并清理 loading，避免旧请求继续分页或 loading 串到其它 Tab。
  useEffect(() => {
    requestSeq.current += 1
    requestAbort.current?.abort()
    requestAbort.current = null
    pagers.reset('point')
    setLoadingKey('')
    setLoadedInfo((prev) => {
      if (!('point' in prev)) return prev
      const next = { ...prev }
      delete next.point
      return next
    })
  }, [
    tab,
    props.stationId,
    props.linkId,
    startTime,
    endTime,
    activeWindow,
    pointTypeStats,
    pointTypeAnalog,
    pointTypeCount,
    pointOrder,
    staleBefore,
    pointIds,
    deviceIds,
    businessTypes,
    bindingHashes,
    pointPageSize,
    intervalMode,
    intervalGo,
    groupConsumption,
    groupAnalog,
    granularityMode,
    granularity,
    groupCount,
  ])

  const spanMs = Math.max(0, endTime.diff(startTime))
  const requiresInterval = tab === 'consumption' || tab === 'pointConsumption' || tab === 'analog' || tab === 'pointAnalog'
  const requiresGranularity = tab === 'count' || tab === 'alarm'

  const autoIntervalPlan = useMemo(() => planStatsInterval(spanMs), [spanMs])
  const manualIntervalPlan = useMemo(
    () => validateStatsIntervalChoice(spanMs, intervalByGo(intervalGo)?.ms ?? 3600000),
    [spanMs, intervalGo],
  )
  const intervalPlan = intervalMode === 'auto' ? autoIntervalPlan : manualIntervalPlan

  const autoGranularityPlan = useMemo(() => planCountGranularity(spanMs), [spanMs])
  const manualGranularityPlan = useMemo(
    () => validateCountGranularity(spanMs, granularity),
    [spanMs, granularity],
  )
  const granularityPlan = granularityMode === 'auto' ? autoGranularityPlan : manualGranularityPlan

  // 点位级累计量必须选择点位；未选点位时保留按钮可点击，由查询前校验给出明确提示，
  // 避免被自动窗口规划错误地禁用到无法触发「请选择点位」提示。
  const pointRequiredMissing = tab === 'pointConsumption' && pointIds.length === 0
  const planInvalid = pointRequiredMissing
    ? false
    : requiresInterval
      ? !intervalPlan.ok
      : requiresGranularity
        ? !granularityPlan.ok
        : false

  function checkRange(): boolean {
    if (endTime.diff(startTime) <= 0) {
      message.error('开始时间必须早于结束时间')
      return false
    }
    return true
  }

  function checkBindingHashes(): boolean {
    const hashErr = bindingHashError(bindingHashes)
    if (hashErr) {
      message.error(hashErr)
      return false
    }
    return bindingHashes.length <= MAX_BINDING_HASHES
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
    if (deviceIds.length > 0) scope.deviceIds = deviceIds
    if (businessTypes.length > 0) scope.businessTypes = businessTypes
    if (bindingHashes.length > 0) scope.bindingHashes = bindingHashes
    return scope
  }

  function scopeWithPoints(): Record<string, unknown> {
    if (pointIds.length > 0) return { ...scopeBase(), pointIds }
    return scopeBase()
  }

  const timeParams = () => ({
    startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
    endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
  })

  function markLoaded(key: TabKey, complete: boolean, pages: number, rows: number) {
    setLoadedInfo((prev) => ({ ...prev, [key]: { complete, pages, rows } }))
  }

  // 开始新一轮查询前清空旧结果与已加载统计，避免请求未返回时页面仍展示上一次查询的数据。
  function clearLoaded(key: TabKey) {
    setLoadedInfo((prev) => {
      if (!(key in prev)) return prev
      const next = { ...prev }
      delete next[key]
      return next
    })
  }

  // ---------- 类型统计 ----------
  async function queryTypeStats() {
    if (!checkRange()) return
    const runId = ++requestSeq.current
    requestAbort.current?.abort()
    const controller = new AbortController()
    requestAbort.current = controller
    setLoadingKey('type')
    setTypeStats([])
    clearLoaded('type')
    try {
      const res = await invoke<{ items: TypeStat[] }>(
        props.settings,
        'iecscope.queryTypeStats',
        {
          scope: scopeWithPoints(),
          ...timeParams(),
          activeWindow,
        },
        { signal: controller.signal },
      )
      if (runId !== requestSeq.current) return
      const items = res.items ?? []
      setTypeStats(items)
      markLoaded('type', true, 1, items.length)
      message.success(`加载了 ${items.length} 条类型统计`)
      props.onError('')
    } catch (error) {
      if (runId !== requestSeq.current) return
      showError(error)
    } finally {
      if (runId === requestSeq.current) {
        requestAbort.current = null
        setLoadingKey('')
      }
    }
  }

  // ---------- 点位统计（keyset 游标：上一页/下一页，仅保留当前页） ----------
  function runPointStats() {
    if (!checkRange()) return
    setLoadingKey('point')
    clearLoaded('point')
    pagers.run('point', {
      scope: scopeWithPoints(),
      pointType: pointTypeStats,
      ...timeParams(),
      order: pointOrder,
      pageSize: pointPageSize,
      lastTsBefore: staleBefore ? staleBefore.format('YYYY-MM-DD HH:mm:ss') : undefined,
    })
  }

  // ---------- 累计量/模拟量统计（offset 游标，分页渐进渲染，四个 Tab 共用） ----------
  async function runEnergyQuery<T>(
    key: EnergyTabKey,
    method: string,
    baseParams: Record<string, unknown>,
    setter: (rows: T[]) => void,
  ) {
    const runId = ++requestSeq.current
    requestAbort.current?.abort()
    const controller = new AbortController()
    requestAbort.current = controller
    setLoadingKey(key)
    setter([])
    clearLoaded(key)
    setEnergyTablePaging((prev) => ({ ...prev, [key]: { ...prev[key], page: 1 } }))
    const rows: T[] = []
    let token = ''
    let pages = 0
    try {
      while (true) {
        const res = await invoke<{ samples: T[]; nextPageToken: string }>(
          props.settings,
          method,
          {
            ...baseParams,
            pageToken: token || undefined,
          },
          { signal: controller.signal },
        )
        if (runId !== requestSeq.current) return
        const pageRows = res.samples ?? []
        rows.push(...pageRows)
        pages += 1
        token = res.nextPageToken ?? ''
        // 渐进渲染：第一页到达即更新图表与表格，后续页到达后继续补齐，避免等待全部分页期间页面空白。
        if (pageRows.length > 0) {
          setter([...rows])
          markLoaded(key, !token, pages, rows.length)
        }
        if (!token) break
      }
      if (runId !== requestSeq.current) return
      // 空结果也要更新一次，清掉上一次查询残留的数据。
      if (pages === 0) {
        setter(rows)
      }
      markLoaded(key, !token, pages, rows.length)
      message.success(`已加载 ${rows.length.toLocaleString()} 行（${pages} 页），表格按页查看`)
      props.onError('')
    } catch (error) {
      if (runId !== requestSeq.current) return
      if (rows.length > 0) {
        setter(rows)
        markLoaded(key, false, pages, rows.length)
      }
      showError(error)
    } finally {
      if (runId === requestSeq.current) {
        requestAbort.current = null
        setLoadingKey('')
      }
    }
  }

  async function queryConsumption() {
    if (!checkRange()) return
    if (!intervalPlan.ok) {
      message.error(intervalPlan.reason ?? '统计窗口不满足接口限制')
      return
    }
    // 提交查询后才更新展示分组，下拉切换本身不重聚合已有结果。
    setAppliedGroupConsumption(groupConsumption)
    await runEnergyQuery<ConsumptionSample>(
      'consumption',
      'iecscope.queryConsumption',
      {
        scope: scopeWithPoints(),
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
        scope: { ...scopeBase(), pointIds },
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
    setAppliedGroupAnalog(groupAnalog)
    await runEnergyQuery<AnalogSample>(
      'analog',
      'iecscope.queryAnalogStats',
      {
        scope: scopeWithPoints(),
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
    const hasRange = Boolean(props.stationId || props.linkId || deviceIds.length > 0 || businessTypes.length > 0 || bindingHashes.length > 0)
    if (pointIds.length === 0 && !hasRange) {
      message.warning('请选择点位，或至少选择场站/链路/设备/业务类型/绑定指纹作为范围条件')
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
      if (businessTypes.length > 0) scope.businessTypes = businessTypes
    }
    if (bindingHashes.length > 0) scope.bindingHashes = bindingHashes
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
    const selectedGranularity = granularityMode === 'auto' ? autoGranularityPlan.granularity : granularity
    const effectiveGranularity = backendGranularityFor(selectedGranularity)
    const scope = scopeBase()
    if (pointIds.length > 0) scope.pointIds = pointIds

    const runId = ++requestSeq.current
    requestAbort.current?.abort()
    const controller = new AbortController()
    requestAbort.current = controller
    setLoadingKey('count')
    setCountStats([])
    clearLoaded('count')
    try {
      const res = await invoke<{ samples: CountSample[] }>(
        props.settings,
        'iecscope.queryCountStats',
        {
          scope,
          pointType: pointTypeCount,
          ...timeParams(),
          granularity: effectiveGranularity,
          groupBy: groupCount,
        },
        { signal: controller.signal },
      )
      if (runId !== requestSeq.current) return
      const rawSamples = res.samples ?? []
      const samples = isQuarterGranularity(selectedGranularity) ? aggregateCountSamplesToQuarter(rawSamples) : rawSamples
      setCountStats(samples)
      setAppliedGroupCount(groupCount)
      markLoaded('count', true, 1, samples.length)
      message.success(`统计完成，共 ${samples.length} 条记录`)
      props.onError('')
    } catch (error) {
      if (runId !== requestSeq.current) return
      showError(error)
    } finally {
      if (runId === requestSeq.current) {
        requestAbort.current = null
        setLoadingKey('')
      }
    }
  }

  // ---------- 告警统计（单点告警事件超表计数，不分页） ----------
  async function queryAlarmCountStats() {
    if (!checkRange()) return
    if (groupAlarm === 4 && !checkPointIds(true)) return
    if (!granularityPlan.ok) {
      message.error(granularityPlan.reason ?? '时间粒度不满足接口限制')
      return
    }
    const selectedGranularity = granularityMode === 'auto' ? autoGranularityPlan.granularity : granularity
    const effectiveGranularity = backendGranularityFor(selectedGranularity)
    const scope: Record<string, unknown> = {}
    if (props.stationId) scope.stationId = props.stationId
    if (props.linkId) scope.linkIds = [props.linkId]
    if (deviceIds.length > 0) scope.deviceIds = deviceIds
    if (bindingHashes.length > 0) scope.bindingHashes = bindingHashes
    if (pointIds.length > 0) scope.pointIds = pointIds
    const ioaValue = alarmValueFilter === 'all' ? undefined : alarmValueFilter === 'action'

    const runId = ++requestSeq.current
    requestAbort.current?.abort()
    const controller = new AbortController()
    requestAbort.current = controller
    setLoadingKey('alarm')
    setAlarmCountStats([])
    clearLoaded('alarm')
    try {
      const res = await invoke<{ samples: CountSample[] }>(
        props.settings,
        'iecscope.querySinglePointAlarmCountStats',
        {
          scope,
          ...timeParams(),
          granularity: effectiveGranularity,
          groupBy: groupAlarm,
          ioaValue,
        },
        { signal: controller.signal },
      )
      if (runId !== requestSeq.current) return
      const rawSamples = res.samples ?? []
      const samples = isQuarterGranularity(selectedGranularity) ? aggregateCountSamplesToQuarter(rawSamples) : rawSamples
      setAlarmCountStats(samples)
      setAppliedGroupAlarm(groupAlarm)
      markLoaded('alarm', true, 1, samples.length)
      message.success(`统计完成，共 ${samples.length} 条记录`)
      props.onError('')
    } catch (error) {
      if (runId !== requestSeq.current) return
      showError(error)
    } finally {
      if (runId === requestSeq.current) {
        requestAbort.current = null
        setLoadingKey('')
      }
    }
  }

  function runActive() {
    if (!checkBindingHashes()) return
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
      case 'alarm':
        void queryAlarmCountStats()
        break
    }
  }

  // 主动停止当前 Tab 的统计查询：中止在途请求并阻止后续分页继续调用接口，已加载的渐进结果保留。
  function stopActiveQuery() {
    const key = loadingKey as TabKey
    if (!key) return
    requestSeq.current += 1
    requestAbort.current?.abort()
    requestAbort.current = null
    if (key === 'point') {
      pagers.reset('point')
      clearLoaded('point')
    }
    setLoadingKey('')
    message.info('已停止当前统计查询')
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
        }),
        { data: 0 },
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
      groups.add(groupKeyOf(row, appliedGroupCount))
      total += num(row.count)
    }
    return { buckets: buckets.size, groups: groups.size, total }
  }, [countStats, appliedGroupCount])

  const alarmSummary = useMemo(() => {
    const buckets = new Set<string>()
    const groups = new Set<string>()
    let total = 0
    for (const row of alarmCountStats) {
      buckets.add(row.bucket)
      groups.add(groupKeyOf(row, appliedGroupAlarm))
      total += num(row.count)
    }
    return { buckets: buckets.size, groups: groups.size, total }
  }, [alarmCountStats, appliedGroupAlarm])

  // 计数统计表格默认时间倒序展示，最新时间桶在最上方；图表绘制时内部仍按时间升序。
  const countTableRows = useMemo(
    () => [...countStats].sort((a, b) => b.ts.localeCompare(a.ts)),
    [countStats],
  )
  const alarmTableRows = useMemo(
    () => [...alarmCountStats].sort((a, b) => b.ts.localeCompare(a.ts)),
    [alarmCountStats],
  )

  // ---------- 图表 ----------
  const chartOption = useMemo<EChartsOption | null>(() => {
    switch (tab) {
      case 'type':
        return typeStats.length > 0 ? buildTypeChart(typeStats, chartTheme) : null
      case 'point':
        return pointStats.length > 0 ? buildPointBarChart(pointStats, chartTheme) : null
      case 'consumption':
        return consumption.length > 0 ? buildGroupedChart(consumption, appliedGroupConsumption, (row) => row.consumption, '累计量差值', chartTheme, consumptionAggregateFields) : null
      case 'pointConsumption':
        return consumptionPoint.length > 0
          ? buildGroupedChart(consumptionPoint, 4, (row) => row.consumption, '累计量差值', chartTheme, consumptionAggregateFields)
          : null
      case 'analog':
        return analog.length > 0 ? buildAnalogChart(analog, appliedGroupAnalog, chartTheme) : null
      case 'pointAnalog':
        return analogPoint.length > 0 ? buildAnalogChart(analogPoint, 4, chartTheme) : null
      case 'count':
        return countStats.length > 0 ? buildCountChart(countStats, appliedGroupCount, chartTheme) : null
      case 'alarm':
      default:
        return alarmCountStats.length > 0 ? buildCountChart(alarmCountStats, appliedGroupAlarm, chartTheme) : null
    }
  }, [tab, typeStats, consumption, consumptionPoint, analog, analogPoint, countStats, alarmCountStats, appliedGroupConsumption, appliedGroupAnalog, appliedGroupCount, appliedGroupAlarm, pointStats, chartTheme])

  // 图表分组数（超过 12 时按累计值只展示前 12 个）。
  const chartGroupCount = useMemo(() => {
    switch (tab) {
      case 'point':
        return pointStats.length
      case 'consumption':
        return new Set(consumption.map((row) => groupKeyOf(row, appliedGroupConsumption))).size
      case 'pointConsumption':
        return new Set(consumptionPoint.map((row) => groupKeyOf(row, 4))).size
      case 'analog':
        return new Set(analog.map((row) => groupKeyOf(row, appliedGroupAnalog))).size
      case 'pointAnalog':
        return new Set(analogPoint.map((row) => groupKeyOf(row, 4))).size
      case 'count':
        return countSummary.groups
      case 'alarm':
        return alarmSummary.groups
      default:
        return 0
    }
  }, [tab, pointStats, consumption, consumptionPoint, analog, analogPoint, appliedGroupConsumption, appliedGroupAnalog, countSummary.groups, alarmSummary.groups])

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
    { title: '点位 ID', dataIndex: 'pointId', fixed: 'left', width: 380, render: (value: string, row: PointStat) => (value || row.relationBindingHash || row.tsdbBindingHash ? <PointIdentity pointId={value} relationBindingHash={row.relationBindingHash} tsdbBindingHash={row.tsdbBindingHash} /> : '-') },
    { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') },
    { title: '类型', dataIndex: 'pointType', width: 130, render: (value: number) => pointTypeLabel(value) },
    { title: '场站', dataIndex: 'stationId', width: 110 },
    { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' },
    { title: '设备', key: 'device', width: 200, render: (_, row) => deviceLabel(row) },
    { title: '业务类型', dataIndex: 'businessType', width: 130, render: (value: string) => businessTypeLabel(value) },
    { title: '数据量', dataIndex: 'dataCount', width: 120, align: 'right', render: fmtInt },
    { title: '窗口最新值', dataIndex: 'lastValue', width: 130, align: 'right', render: (value: unknown, row) => (row.dataCount > 0 ? formatPointValue(value, row.lastValueType) : '-') },
    { title: '窗口最近上报', dataIndex: 'lastTs', width: 190, render: (value: string) => value || '-' },
    { title: '窗口首次上报', dataIndex: 'firstTs', width: 190, render: (value: string) => value || '-' },
  ]

  // 表格维度列随 group by 维度变化：汇总只展示时间窗口与指标列，分组展示只展示对应分组维度列；
  // 点位级 Tab 固定展示完整点位维度。
  function energyDimensionColumns<T extends SampleRowBase & { businessType: string; pointName: string }>(
    group: number,
    pointLevel: boolean,
  ): ColumnsType<T> {
    const columns: ColumnsType<T> = [{ title: '时间窗口', dataIndex: 'ts', width: 180 }]
    const stationColumn = { title: '场站', dataIndex: 'stationId', width: 110 }
    const linkColumn = { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' }
    const deviceColumn = { title: '设备', key: 'device', width: 200, render: (_: unknown, row: T) => deviceLabel(row) }
    const businessColumn = { title: '业务类型', dataIndex: 'businessType', width: 130, render: (value: string) => businessTypeLabel(value) }
    const pointIdColumn = {
      title: '点位 ID',
      dataIndex: 'pointId',
      width: 380,
      render: (value: string, row: T) => (value || row.relationBindingHash || row.tsdbBindingHash ? <PointIdentity pointId={value} relationBindingHash={row.relationBindingHash} tsdbBindingHash={row.tsdbBindingHash} /> : '-'),
    }
    const pointNameColumn = { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') }
    if (pointLevel) {
      columns.push(stationColumn, linkColumn, deviceColumn, businessColumn, pointIdColumn, pointNameColumn)
    } else if (group === 2) {
      columns.push(stationColumn)
    } else if (group === 3) {
      columns.push(stationColumn, linkColumn)
    } else if (group === 5) {
      columns.push(stationColumn, deviceColumn, businessColumn)
    }
    return columns
  }

  const consumptionColumns: ColumnsType<ConsumptionSample> = [
    ...energyDimensionColumns<ConsumptionSample>(tab === 'pointConsumption' ? 0 : appliedGroupConsumption, tab === 'pointConsumption'),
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
    ...energyDimensionColumns<AnalogSample>(tab === 'pointAnalog' ? 0 : appliedGroupAnalog, tab === 'pointAnalog'),
    { title: '均值', dataIndex: 'avg', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '最大值', dataIndex: 'max', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '最小值', dataIndex: 'min', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '首值', dataIndex: 'firstValue', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '末值', dataIndex: 'lastValue', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '首尾差', dataIndex: 'delta', width: 120, align: 'right', render: (value: number) => fmtRaw(value) },
    { title: '样本数', dataIndex: 'sampleCount', width: 100, align: 'right', render: fmtInt },
    { title: '点位数', dataIndex: 'pointCount', width: 100, align: 'right', render: fmtInt },
  ]

  const countGroupForColumns = tab === 'alarm' ? appliedGroupAlarm : appliedGroupCount
  const countColumns: ColumnsType<CountSample> = (() => {
    const columns: ColumnsType<CountSample> = [
      { title: '时间桶', dataIndex: 'bucket', width: 170 },
      { title: '时间戳', dataIndex: 'ts', width: 180 },
    ]
    const stationColumn = { title: '场站', dataIndex: 'stationId', width: 110 }
    const linkColumn = { title: '链路', dataIndex: 'linkId', width: 160, render: (value: string) => value || '-' }
    const deviceColumn = { title: '设备', key: 'device', width: 200, render: (_: unknown, row: CountSample) => deviceLabel(row) }
    const deviceIdColumn = {
      title: '设备ID',
      dataIndex: 'deviceId',
      width: 200,
      render: (value: string) => (value === UNASSIGNED_CODE ? '未分配' : value ? <code style={{ fontSize: 12 }}>{value}</code> : '-'),
    }
    const deviceNameColumn = {
      title: '设备名称',
      dataIndex: 'deviceName',
      width: 240,
      render: (value: string) => (value ? <EllipsisText text={value} label="设备名称" /> : '-'),
    }
    const pointIdColumn = { title: '点位 ID', dataIndex: 'pointId', width: 240, render: (value: string) => (value ? <code style={{ fontSize: 12 }}>{value}</code> : '-') }
    const pointNameColumn = { title: '点位名称', dataIndex: 'pointName', width: 260, render: (value: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '') }
    if (countGroupForColumns === 2) columns.push(stationColumn)
    else if (countGroupForColumns === 3) columns.push(stationColumn, linkColumn)
    else if (countGroupForColumns === 4) columns.push(stationColumn, linkColumn, deviceIdColumn, deviceNameColumn, pointIdColumn, pointNameColumn)
    else if (countGroupForColumns === 5) columns.push(stationColumn, deviceColumn)
    columns.push({ title: tab === 'alarm' ? '告警事件数' : '记录条数', dataIndex: 'count', width: 120, align: 'right', render: fmtInt })
    return columns
  })()

  // ---------- 导出 ----------
  function exportCurrent() {
    const stamp = dayjs().format('YYYYMMDD-HHmmss')
    switch (tab) {
      case 'type':
        downloadCsv(`type-stats-${stamp}.csv`, ['点位类型', '点位总数', '活跃点位', '数据量', '首次上报', '最近上报'], typeStats.map((row) => [pointTypeLabel(row.pointType), num(row.pointCount), num(row.activePointCount), num(row.dataCount), row.firstTs, row.lastTs]))
        break
      case 'point':
        downloadCsv(`point-stats-${stamp}.csv`, ['点位ID', '关系库指纹', '时序库指纹', '类型', '场站', '链路', '设备', '业务类型', '数据量', '窗口最新值', '窗口最近上报', '窗口首次上报'], pointStats.map((row) => [row.pointId, row.relationBindingHash ?? '', row.tsdbBindingHash ?? '', pointTypeLabel(row.pointType), row.stationId, row.linkId, deviceLabel(row), businessTypeLabel(row.businessType), num(row.dataCount), row.dataCount > 0 ? formatPointValue(row.lastValue, row.lastValueType) : '-', row.lastTs, row.firstTs]))
        break
      case 'consumption':
      case 'pointConsumption': {
        const rows = tab === 'consumption' ? consumption : consumptionPoint
        downloadCsv(`${tab}-${stamp}.csv`, ['时间窗口', '场站', '链路', '设备', '业务类型', '点位ID', '关系库指纹', '时序库指纹', '累计量差值', '样本数', '点位数', '复位'], rows.map((row) => [row.ts, row.stationId, row.linkId, deviceLabel(row), businessTypeLabel(row.businessType), row.pointId, row.relationBindingHash ?? '', row.tsdbBindingHash ?? '', num(row.consumption), num(row.sampleCount), num(row.pointCount), row.counterReset ? '是' : '否']))
        break
      }
      case 'analog':
      case 'pointAnalog': {
        const rows = tab === 'analog' ? analog : analogPoint
        downloadCsv(`${tab}-${stamp}.csv`, ['时间窗口', '场站', '链路', '设备', '业务类型', '点位ID', '关系库指纹', '时序库指纹', '均值', '最大值', '最小值', '首值', '末值', '首尾差', '样本数', '点位数'], rows.map((row) => [row.ts, row.stationId, row.linkId, deviceLabel(row), businessTypeLabel(row.businessType), row.pointId, row.relationBindingHash ?? '', row.tsdbBindingHash ?? '', num(row.avg), num(row.max), num(row.min), num(row.firstValue), num(row.lastValue), num(row.delta), num(row.sampleCount), num(row.pointCount)]))
        break
      }
      case 'count':
        downloadCsv(`count-stats-${stamp}.csv`, ['时间桶', '时间戳', '场站', '链路', '设备', '点位ID', '记录条数'], countTableRows.map((row) => [row.bucket, row.ts, row.stationId, row.linkId, deviceLabel(row), row.pointId, num(row.count)]))
        break
      case 'alarm':
        downloadCsv(`alarm-count-stats-${stamp}.csv`, ['时间桶', '时间戳', '场站', '链路', '设备', '点位ID', '告警事件数'], alarmTableRows.map((row) => [row.bucket, row.ts, row.stationId, row.linkId, deviceLabel(row), row.pointId, num(row.count)]))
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
                : tab === 'alarm'
                  ? alarmCountStats.length
                  : countStats.length

  const activeInfo = loadedInfo[tab]
  const activeIncomplete = !!activeInfo && !activeInfo.complete
  const activeLoading = loadingKey === tab

  const completenessTag = activeLoading ? (
    <Tag color="processing">
      加载中{currentRowsCount > 0 ? ` · 已加载 ${currentRowsCount.toLocaleString()} 行` : ''}
    </Tag>
  ) : currentRowsCount === 0 ? null : activeIncomplete ? (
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
      <ResizableTable columns={pointColumns} dataSource={pointStats} rowKey={(row, index) => `${row.pointId}-${row.tsdbBindingHash ?? ''}-${index}`} loading={pointPager.loading} pagination={false} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 2200 }} />
    ) : tab === 'consumption' ? (
      <ResizableTable columns={consumptionColumns} dataSource={sliceEnergyRows('consumption', consumption)} rowKey={(row, index) => `${row.ts}-${row.stationId}-${row.linkId}-${row.deviceId}-${index}`} loading={loadingKey === 'consumption'} pagination={false} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 1700 }} />
    ) : tab === 'pointConsumption' ? (
      <ResizableTable columns={consumptionColumns} dataSource={sliceEnergyRows('pointConsumption', consumptionPoint)} rowKey={(row, index) => `${row.ts}-${row.pointId}-${index}`} loading={loadingKey === 'pointConsumption'} pagination={false} locale={{ emptyText: '选择点位后点击「开始统计」' }} scroll={{ x: 1700 }} />
    ) : tab === 'analog' ? (
      <ResizableTable columns={analogColumns} dataSource={sliceEnergyRows('analog', analog)} rowKey={(row, index) => `${row.ts}-${row.stationId}-${row.linkId}-${row.deviceId}-${index}`} loading={loadingKey === 'analog'} pagination={false} locale={{ emptyText: '选择条件后点击「开始统计」' }} scroll={{ x: 1700 }} />
    ) : tab === 'pointAnalog' ? (
      <ResizableTable columns={analogColumns} dataSource={sliceEnergyRows('pointAnalog', analogPoint)} rowKey={(row, index) => `${row.ts}-${row.pointId}-${index}`} loading={loadingKey === 'pointAnalog'} pagination={false} locale={{ emptyText: '选择点位后点击「开始统计」' }} scroll={{ x: 1700 }} />
    ) : tab === 'count' || tab === 'alarm' ? (
      <ResizableTable
        columns={countColumns}
        dataSource={tab === 'alarm' ? alarmTableRows : countTableRows}
        rowKey={(row, index) => `${row.bucket}-${row.stationId}-${row.linkId}-${row.deviceId}-${row.pointId}-${index}`}
        loading={loadingKey === tab}
        pagination={{ defaultPageSize: 50, showSizeChanger: true, showTotal: (total) => `共 ${total} 行` }}
        locale={{ emptyText: '选择条件后点击「开始统计」' }}
        scroll={{ x: 1700 }}
      />
    ) : null

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 16 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>统计分析</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          按类型、点位、累计量、模拟量、记录数与告警事件多维统计；窗口自动适配后端上限，累计量/模拟量分页渐进渲染，表格按页查看。
        </p>
      </div>

      <Alert
        style={{ marginBottom: 16 }}
        type="info"
        showIcon
        message="统计口径"
        description="所有统计均限定在所选时间区间内。点位统计的「窗口最新值」与「窗口最近上报」取同一时间窗口内的最后一条记录，不等同于实时快照的全局最新值；累计量/模拟量按「窗口 + 分组」分页渐进拉取完整数据用于图表，表格仅展示当前页，避免全量数据直接进入表格。"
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
                    props.onLinkChange('')
                    setDeviceIds([])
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
                  stationId={props.stationId}
                  value={props.linkId}
                  onChange={(value) => {
                    props.onLinkChange(Array.isArray(value) ? value[0] || '' : value || '')
                    setDeviceIds([])
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="设备">
                <DeviceSelect
                  settings={props.settings}
                  stationId={props.stationId}
                  linkIds={props.linkId ? [props.linkId] : []}
                  value={deviceIds}
                  onChange={(value) => {
                    setDeviceIds(Array.isArray(value) ? value : value ? [value] : [])
                    setPointIds([])
                  }}
                  mode="multiple"
                  placeholder="选择设备（可多选）"
                  style={{ width: '100%' }}
                  allowClear
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="业务类型">
                <BusinessTypeSelect
                  settings={props.settings}
                  value={businessTypes}
                  onChange={(value) => {
                    setBusinessTypes(Array.isArray(value) ? value : value ? [value] : [])
                  }}
                  mode="multiple"
                  placeholder="按业务类型筛选"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_WIDE}>
              <FilterField label="绑定指纹" hint={`最多 ${MAX_BINDING_HASHES} 个；按 tag_binding_hash 精确匹配`}>
                <BindingHashSelect
                  value={bindingHashes}
                  onChange={setBindingHashes}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>

            {(tab === 'type' || tab === 'point') && (
              <>
                {tab === 'point' && (
                  <Col {...FILTER_COL}>
                    <FilterField label="点位类型">
                      <PointTypeSelect
                        value={pointTypeStats}
                        onChange={(value) => {
                          setPointTypeStats(value)
                          setPointIds([])
                        }}
                        style={{ width: '100%' }}
                      />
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
                      <TimeWindowSelect value={activeWindow} onChange={setActiveWindow} options={ACTIVITY_WINDOWS} style={{ width: '100%' }} />
                    </FilterField>
                  </Col>
                )}
                <Col {...FILTER_COL_WIDE}>
                  <FilterField label="点位 ID" hint="可选，最多 200 个；与其他筛选条件独立组合">
                    <PointSelect
                      settings={props.settings}
                      stationId={props.stationId}
                      linkIds={props.linkId ? [props.linkId] : []}
                      deviceIds={deviceIds}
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
                        onChange={(value) => {
                          setPointTypeAnalog(value)
                          setPointIds([])
                        }}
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
                  <FilterField label="统计窗口" hint="自动规划或手动指定聚合窗口">
                    <StatWindowControl
                      mode={intervalMode}
                      onModeChange={setIntervalMode}
                      value={intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo}
                      onChange={setIntervalGo}
                      options={STATS_INTERVALS}
                    />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL_WIDE}>
                  <FilterField label="点位 ID" hint="可选，最多 200 个；与其他筛选条件独立组合">
                    <PointSelect
                      settings={props.settings}
                      stationId={props.stationId}
                      linkIds={props.linkId ? [props.linkId] : []}
                      deviceIds={deviceIds}
                      pointTypes={tab === 'consumption' ? [PointType.COUNTER] : [pointTypeAnalog as PointType]}
                      value={pointIds}
                      onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                      mode="tags"
                      maxCount={200}
                      placeholder={tab === 'consumption' ? '选择或输入累计量点位 ID' : '选择或输入当前类型点位 ID'}
                      style={{ width: '100%' }}
                    />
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
                        onChange={(value) => {
                          setPointTypeAnalog(value)
                          setPointIds([])
                        }}
                        types={[PointType.MEASURED_SCALED, PointType.MEASURED_NORMAL, PointType.MEASURED_FLOAT]}
                        style={{ width: '100%' }}
                      />
                    </FilterField>
                  </Col>
                )}
                <Col {...FILTER_COL}>
                  <FilterField label="统计窗口" hint="自动规划或手动指定聚合窗口">
                    <StatWindowControl
                      mode={intervalMode}
                      onModeChange={setIntervalMode}
                      value={intervalMode === 'auto' ? autoIntervalPlan.choice?.go : intervalGo}
                      onChange={setIntervalGo}
                      options={STATS_INTERVALS}
                    />
                  </FilterField>
                </Col>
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
                      linkIds={props.linkId ? [props.linkId] : []}
                      deviceIds={deviceIds}
                      pointTypes={tab === 'pointConsumption' ? [PointType.COUNTER] : [pointTypeAnalog as PointType]}
                      value={pointIds}
                      onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                      mode="tags"
                      maxCount={200}
                      placeholder={tab === 'pointConsumption' ? '选择或输入累计量点位 ID' : '选择或输入当前类型点位 ID（可留空按范围查询）'}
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
                    <PointTypeSelect
                      value={pointTypeCount}
                      onChange={(value) => {
                        setPointTypeCount(value)
                        setPointIds([])
                      }}
                      style={{ width: '100%' }}
                    />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="分组维度">
                    <Select value={groupCount} onChange={setGroupCount} options={GROUP_COUNT} style={{ width: '100%' }} />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="时间粒度" hint="按小时/天/月/季度/年汇总记录数（季度由前端汇总月粒度结果）">
                    <GranularityControl
                      mode={granularityMode}
                      onModeChange={setGranularityMode}
                      value={granularityMode === 'auto' ? autoGranularityPlan.granularity : granularity}
                      onChange={setGranularity}
                    />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL_WIDE}>
                  <FilterField
                    label="点位 ID"
                    required={groupCount === 4}
                    hint={groupCount === 4 ? '按点位分组时必填，最多 200 个' : '可选，最多 200 个；与其他筛选条件独立组合'}
                  >
                    <PointSelect
                      settings={props.settings}
                      stationId={props.stationId}
                      linkIds={props.linkId ? [props.linkId] : []}
                      deviceIds={deviceIds}
                      pointTypes={[pointTypeCount as PointType]}
                      value={pointIds}
                      onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                      mode="tags"
                      maxCount={200}
                      placeholder={groupCount === 4 ? '选择或输入该类型点位 ID' : '选择或输入点位 ID（可选）'}
                      style={{ width: '100%' }}
                    />
                  </FilterField>
                </Col>
              </>
            )}

            {tab === 'alarm' && (
              <>
                <Col {...FILTER_COL}>
                  <FilterField label="分组维度">
                    <Select value={groupAlarm} onChange={setGroupAlarm} options={GROUP_COUNT} style={{ width: '100%' }} />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="时间粒度" hint="按小时/天/月/季度/年汇总告警事件数（季度由前端汇总月粒度结果）">
                    <GranularityControl
                      mode={granularityMode}
                      onModeChange={setGranularityMode}
                      value={granularityMode === 'auto' ? autoGranularityPlan.granularity : granularity}
                      onChange={setGranularity}
                    />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL}>
                  <FilterField label="告警值">
                    <Select
                      value={alarmValueFilter}
                      onChange={setAlarmValueFilter}
                      style={{ width: '100%' }}
                      options={[
                        { label: '全部（动作+复归）', value: 'all' },
                        { label: '动作/合（1）', value: 'action' },
                        { label: '复归/分（0）', value: 'recover' },
                      ]}
                    />
                  </FilterField>
                </Col>
                <Col {...FILTER_COL_WIDE}>
                  <FilterField
                    label="点位 ID"
                    required={groupAlarm === 4}
                    hint={groupAlarm === 4 ? '按点位分组时必填，最多 200 个' : '可选，最多 200 个；仅单点遥信点位'}
                  >
                    <PointSelect
                      settings={props.settings}
                      stationId={props.stationId}
                      linkIds={props.linkId ? [props.linkId] : []}
                      deviceIds={deviceIds}
                      pointTypes={[PointType.SINGLE_POINT]}
                      value={pointIds}
                      onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                      mode="tags"
                      maxCount={200}
                      placeholder={groupAlarm === 4 ? '选择或输入单点告警点位 ID' : '选择或输入点位 ID（可选）'}
                      style={{ width: '100%' }}
                    />
                  </FilterField>
                </Col>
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
                pointRequiredMissing
                  ? '点位级累计量统计需要选择点位（最多 200 个）'
                  : requiresInterval
                    ? intervalPlan.ok
                      ? `统计窗口（${intervalMode === 'auto' ? '自动' : '手动'}）：跨度 ${formatSpan(spanMs)}，窗口 ${intervalPlan.choice?.label ?? '-'}，约 ${intervalPlan.windows.toLocaleString()} 个窗口`
                      : intervalPlan.reason
                    : granularityPlan.ok
                      ? `时间粒度（${granularityMode === 'auto' ? '自动' : '手动'}）：${granularityLabel(granularityMode === 'auto' ? granularityPlan.granularity : granularity)}，约 ${granularityPlan.windows.toLocaleString()} 个时间桶`
                      : granularityPlan.reason
              }
              description={
                requiresInterval
                  ? '累计量/模拟量统计接口：窗口最小 1 分钟（档位与曲线降采样一致，支持天级窗口）；前端分页拉取完整结果，图表最多展示 12 个分组，表格按页查看。'
                  : tab === 'alarm'
                    ? '单点告警统计接口：直接查询告警事件超表，按小时/天/月/年粒度返回完整时间桶（无数据桶为 0）；季度由前端按月粒度结果汇总；图表最多展示 12 个分组，表格按页查看。'
                    : '计数统计接口：按小时/天/月/年粒度返回完整时间桶；季度由前端按月粒度结果汇总；图表最多展示 12 个分组，表格按页查看。'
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
              loading={loadingKey === tab}
              disabled={planInvalid}
            >
              开始统计
            </Button>
            {loadingKey === tab && (
              <Button danger icon={<StopOutlined />} onClick={stopActiveQuery}>
                停止统计
              </Button>
            )}
            {currentRowsCount > 0 && (
              <Button icon={<DownloadOutlined />} onClick={exportCurrent} disabled={!!loadingKey}>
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
              {(tab === 'count' || tab === 'alarm') && (
                <>
                  <Col xs={12} md={8}>
                    <Statistic title={tab === 'alarm' ? '告警事件数合计' : '记录条数合计'} value={tab === 'alarm' ? alarmSummary.total : countSummary.total} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="时间桶数量" value={tab === 'alarm' ? alarmSummary.buckets : countSummary.buckets} />
                  </Col>
                  <Col xs={12} md={8}>
                    <Statistic title="分组数量" value={tab === 'alarm' ? alarmSummary.groups : countSummary.groups} />
                  </Col>
                </>
              )}
            </Row>

            {chartOption && (
              <>
                {tab === 'point' && (
                  <span style={{ display: 'inline-block', marginBottom: 8, color: 'var(--text-3)', fontSize: 12 }}>
                    按已加载点位取数据量 Top 20（默认排序下即全局 Top 20）
                  </span>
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
