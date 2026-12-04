import { useEffect, useState } from 'react'
import ReactECharts from 'echarts-for-react'
import { RefreshCw } from 'lucide-react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationItem, TypeStat, CountSample, DeviceItem } from '../types'
import { pointTypeLabel, POINT_TYPES } from '../types'
import { Loading } from '../components/ui'
import { ActiveWindowSelect } from '../components/ActiveWindowSelect'
import { toGatewayTime, todayStartLocal, todayEndLocal } from '../lib/format'

interface Props {
  settings: Settings
  onNavigate: (page: string) => void
  onError: (message: string) => void
}

export function Dashboard({ settings, onNavigate, onError }: Props) {
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [activeWindow, setActiveWindow] = useState('5m')
  const [startTime, setStartTime] = useState(todayStartLocal())
  const [endTime, setEndTime] = useState(todayEndLocal())
  const [trendPointType, setTrendPointType] = useState(6) // MEASURED_FLOAT
  const [typeStats, setTypeStats] = useState<TypeStat[]>([])
  const [stations, setStations] = useState<StationItem[]>([])
  const [countSamples, setCountSamples] = useState<CountSample[]>([])
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [loadedAt, setLoadedAt] = useState('')

  async function load(manual = false) {
    if (manual) setRefreshing(true)
    else setLoading(true)
    try {
      const [types, stns, counts, devs] = await Promise.all([
        invoke<{ items: TypeStat[] }>(settings, 'iecscope.queryTypeStats', {
          startTime: startTime ? toGatewayTime(startTime) : '',
          endTime: endTime ? toGatewayTime(endTime) : '',
          activeWindow,
        }),
        invoke<{ items: StationItem[] }>(settings, 'iecscope.listStations', {
          startTime: startTime ? toGatewayTime(startTime) : '',
          endTime: endTime ? toGatewayTime(endTime) : '',
          activeWindow,
        }),
        invoke<{ samples: CountSample[] }>(settings, 'iecscope.queryCountStats', {
          pointType: trendPointType,
          startTime: startTime ? toGatewayTime(startTime) : '',
          endTime: endTime ? toGatewayTime(endTime) : '',
          interval: '1h',
          granularity: 2,
          groupBy: 1,
          pageSize: 500,
        }),
        invoke<{ items: DeviceItem[] }>(settings, 'iecscope.listDevices', {
          pageSize: 200,
        }),
      ])
      setTypeStats(types.items ?? [])
      setStations(stns.items ?? [])
      setCountSamples(counts.samples ?? [])
      setDevices(devs.items ?? [])
      setLoadedAt(new Date().toLocaleTimeString('zh-CN', { hour12: false }))
      onError('')
    } catch (error) {
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings])

  if (loading) return <Loading />

  const totalStations = stations.length
  const totalLinks = stations.reduce((sum, s) => sum + (Number(s.linkCount) || 0), 0)
  const totalPoints = stations.reduce((sum, s) => sum + (Number(s.pointCount) || 0), 0)
  const totalActive = typeStats.reduce((sum, t) => sum + (Number(t.activePointCount) || 0), 0)
  const totalData = typeStats.reduce((sum, t) => sum + (Number(t.dataCount) || 0), 0)

  const timeRangeLabel = startTime || endTime
    ? `${startTime ? startTime.replace('T', ' ') : '不限'} ~ ${endTime ? endTime.replace('T', ' ') : '当前'}`
    : '不限（累计全部）'

  // 工作台配色：统一青色系
  const accent = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim() || '#0b7c7b'
  const textColor = getComputedStyle(document.documentElement).getPropertyValue('--text-2').trim() || '#3c5663'
  const lineColor = getComputedStyle(document.documentElement).getPropertyValue('--border').trim() || '#dae4e7'
  const surfaceBg = getComputedStyle(document.documentElement).getPropertyValue('--bg-surface').trim() || '#ffffff'

  const chartTheme = {
    backgroundColor: 'transparent',
    textStyle: { color: textColor, fontSize: 12, fontFamily: 'Inter, sans-serif' },
    title: { textStyle: { color: textColor, fontSize: 14, fontWeight: '600' } },
  }

  // 饼图：青色系渐变
  const typeChartOption = {
    ...chartTheme,
    title: { text: '点位类型分布', left: 20, top: 10, ...chartTheme.title },
    tooltip: {
      trigger: 'item',
      formatter: '{b}: {c} ({d}%)',
      backgroundColor: surfaceBg,
      borderColor: lineColor,
      textStyle: { color: textColor },
    },
    legend: {
      orient: 'vertical',
      right: 20,
      top: 'center',
      textStyle: { color: textColor, fontSize: 11 },
      itemWidth: 12,
      itemHeight: 12,
    },
    series: [
      {
        type: 'pie',
        radius: ['45%', '65%'],
        center: ['35%', '55%'],
        avoidLabelOverlap: false,
        label: { show: false },
        emphasis: { label: { show: true, fontSize: 13, fontWeight: 'bold', color: textColor } },
        itemStyle: {
          borderColor: surfaceBg,
          borderWidth: 2,
        },
        data: typeStats
          .filter((t) => Number(t.pointCount) > 0)
          .map((t, i) => ({
            value: Number(t.pointCount) || 0,
            name: pointTypeLabel(t.pointType),
            itemStyle: {
              color: `hsl(${178 + i * 12}, ${60 - i * 5}%, ${45 + i * 6}%)`,
            },
          })),
      },
    ],
  }

  // 柱状图：统一青色
  const stationChartOption = {
    ...chartTheme,
    title: { text: '场站数据规模', left: 20, top: 10, ...chartTheme.title },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: surfaceBg,
      borderColor: lineColor,
      textStyle: { color: textColor },
    },
    grid: { left: 56, right: 20, bottom: 50, top: 56, containLabel: false },
    xAxis: {
      type: 'category',
      data: stations.slice(0, 10).map((s) => s.stationId),
      axisLine: { lineStyle: { color: lineColor } },
      axisLabel: { rotate: 30, fontSize: 11, color: textColor },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      name: '点位数',
      nameTextStyle: { color: textColor, fontSize: 11 },
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: textColor, fontSize: 11 },
      splitLine: { lineStyle: { color: lineColor, type: 'dashed' } },
    },
    series: [
      {
        type: 'bar',
        data: stations.slice(0, 10).map((s) => Number(s.pointCount) || 0),
        itemStyle: {
          color: accent,
          borderRadius: [4, 4, 0, 0],
        },
        barWidth: '50%',
      },
    ],
  }

  const trendChartOption = {
    ...chartTheme,
    title: { text: `${pointTypeLabel(trendPointType)} 数据量趋势`, left: 20, top: 10, ...chartTheme.title },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: '{b}<br/>记录数: {c}',
      backgroundColor: surfaceBg,
      borderColor: lineColor,
      textStyle: { color: textColor },
    },
    grid: { left: 60, right: 20, bottom: 50, top: 50, containLabel: false },
    xAxis: {
      type: 'category',
      data: countSamples.map((s) => s.bucket.slice(5, 16)),
      axisLine: { lineStyle: { color: lineColor } },
      axisLabel: { rotate: 30, fontSize: 11, color: textColor },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      name: '记录数',
      nameTextStyle: { color: textColor, fontSize: 11 },
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: textColor, fontSize: 11 },
      splitLine: { lineStyle: { color: lineColor, type: 'dashed' } },
    },
    series: [
      {
        type: 'bar',
        data: countSamples.map((s) => Number(s.count) || 0),
        itemStyle: {
          color: accent,
          borderRadius: [4, 4, 0, 0],
        },
        barWidth: '50%',
      },
    ],
  }

  const topDevices = [...devices]
    .sort((a, b) => Number(b.pointCount) - Number(a.pointCount))
    .slice(0, 10)

  const deviceChartOption = {
    ...chartTheme,
    title: { text: '设备点位数 TOP 10', left: 20, top: 10, ...chartTheme.title },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: '{b}<br/>点位数: {c}',
      backgroundColor: surfaceBg,
      borderColor: lineColor,
      textStyle: { color: textColor },
    },
    grid: { left: 120, right: 40, bottom: 30, top: 50, containLabel: false },
    xAxis: {
      type: 'value',
      name: '点位数',
      nameTextStyle: { color: textColor, fontSize: 11 },
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: textColor, fontSize: 11 },
      splitLine: { lineStyle: { color: lineColor, type: 'dashed' } },
    },
    yAxis: {
      type: 'category',
      data: topDevices.map((d) => d.deviceName || d.deviceId),
      axisLine: { lineStyle: { color: lineColor } },
      axisLabel: { fontSize: 11, color: textColor },
      axisTick: { show: false },
    },
    series: [
      {
        type: 'bar',
        data: topDevices.map((d) => Number(d.pointCount) || 0),
        itemStyle: {
          color: accent,
          borderRadius: [0, 4, 4, 0],
        },
        barWidth: '50%',
      },
    ],
  }

  return (
    <div className="dashboard">
      <header className="dash-header">
        <div>
          <h1>动环状态概览</h1>
          <p>IEC 104 场站装置实时监控{loadedAt ? ` · 更新于 ${loadedAt}` : ''}</p>
        </div>
        <button
          type="button"
          className="button primary"
          onClick={() => void load(true)}
          disabled={refreshing}
          style={{ display: 'flex', alignItems: 'center', gap: '6px' }}
        >
          <RefreshCw size={15} className={refreshing ? 'spin' : undefined} />
          {refreshing ? '刷新中…' : '刷新'}
        </button>
      </header>

      <section className="dash-filters card">
        <ActiveWindowSelect value={activeWindow} onChange={setActiveWindow} />
        <div className="dash-filter-item">
          <span className="field-label">统计开始</span>
          <input className="text-input" type="datetime-local" value={startTime} onChange={(e) => setStartTime(e.target.value)} />
        </div>
        <div className="dash-filter-item">
          <span className="field-label">统计结束</span>
          <input className="text-input" type="datetime-local" value={endTime} onChange={(e) => setEndTime(e.target.value)} />
        </div>
        <div className="dash-filter-item">
          <span className="field-label">趋势类型</span>
          <select className="text-input" value={trendPointType} onChange={(e) => setTrendPointType(Number(e.target.value))}>
            {POINT_TYPES.map((pt) => (
              <option key={pt.value} value={pt.value}>
                {pt.label}
              </option>
            ))}
          </select>
        </div>
        <div className="dash-filter-hint">
          统计区间：{timeRangeLabel}
        </div>
      </section>

      <section className="dash-metrics">
        <div className="metric-box">
          <div className="metric-num">{totalStations}</div>
          <div className="metric-lbl">场站</div>
          <div className="metric-hint">有数据的场站数</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalLinks}</div>
          <div className="metric-lbl">装置</div>
          <div className="metric-hint">采集链路总数</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalPoints.toLocaleString()}</div>
          <div className="metric-lbl">点位</div>
          <div className="metric-hint">时序点位（时间序列）总数</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalActive.toLocaleString()}</div>
          <div className="metric-lbl">活跃点位</div>
          <div className="metric-hint">最近 {activeWindow} 内有上报的点位</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalData.toLocaleString()}</div>
          <div className="metric-lbl">窗口数据量</div>
          <div className="metric-hint">统计区间内总记录条数</div>
        </div>
      </section>

      <section className="dash-charts">
        <div className="chart-panel">
          <ReactECharts option={typeChartOption} style={{ height: '340px' }} />
        </div>
        <div className="chart-panel">
          <ReactECharts option={stationChartOption} style={{ height: '340px' }} />
        </div>
        <div className="chart-panel">
          <ReactECharts option={trendChartOption} style={{ height: '340px' }} />
        </div>
        <div className="chart-panel">
          <ReactECharts option={deviceChartOption} style={{ height: '340px' }} />
        </div>
      </section>

      <section className="dash-actions">
        <button className="action-btn" onClick={() => onNavigate('live')}>
          <span className="action-label">实时快照</span>
          <span className="action-hint">最新点位值</span>
        </button>
        <button className="action-btn" onClick={() => onNavigate('series')}>
          <span className="action-label">曲线分析</span>
          <span className="action-hint">时序数据可视化</span>
        </button>
        <button className="action-btn" onClick={() => onNavigate('stats')}>
          <span className="action-label">统计分析</span>
          <span className="action-hint">多维度统计</span>
        </button>
      </section>
    </div>
  )
}
