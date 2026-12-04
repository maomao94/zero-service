import { useEffect, useState } from 'react'
import ReactECharts from 'echarts-for-react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationItem, TypeStat } from '../types'
import { pointTypeLabel } from '../types'
import { Loading } from '../components/ui'
import { ActiveWindowSelect } from '../components/ActiveWindowSelect'

interface Props {
  settings: Settings
  onNavigate: (page: string) => void
  onError: (message: string) => void
}

export function Dashboard({ settings, onNavigate, onError }: Props) {
  const [loading, setLoading] = useState(true)
  const [activeWindow, setActiveWindow] = useState('5m')
  const [typeStats, setTypeStats] = useState<TypeStat[]>([])
  const [stations, setStations] = useState<StationItem[]>([])

  useEffect(() => {
    async function load() {
      setLoading(true)
      try {
        const [types, stns] = await Promise.all([
          invoke<{ items: TypeStat[] }>(settings, 'iecscope.queryTypeStats', {
            startTime: '',
            endTime: '',
            activeWindow,
          }),
          invoke<{ items: StationItem[] }>(settings, 'iecscope.listStations', {}),
        ])
        setTypeStats(types.items ?? [])
        setStations(stns.items ?? [])
        onError('')
      } catch (error) {
        onError(error instanceof Error ? error.message : String(error))
      } finally {
        setLoading(false)
      }
    }
    void load()
  }, [settings, activeWindow, onError])

  if (loading) return <Loading />

  const totalStations = stations.length
  const totalLinks = stations.reduce((sum, s) => sum + (Number(s.linkCount) || 0), 0)
  const totalPoints = stations.reduce((sum, s) => sum + (Number(s.pointCount) || 0), 0)
  const totalData = typeStats.reduce((sum, t) => sum + (Number(t.dataCount) || 0), 0)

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
      textStyle: { color: textColor }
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
              // 青色系渐变：从深青色到浅青色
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
      textStyle: { color: textColor }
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

  return (
    <div className="dashboard">
      <header className="dash-header">
        <div>
          <h1>动环状态概览</h1>
          <p>IEC 104 场站装置实时监控</p>
        </div>
        <div style={{ width: '200px' }}>
          <ActiveWindowSelect value={activeWindow} onChange={setActiveWindow} label="" hint="活跃窗口" />
        </div>
      </header>

      <section className="dash-metrics">
        <div className="metric-box">
          <div className="metric-num">{totalStations}</div>
          <div className="metric-lbl">场站</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalLinks}</div>
          <div className="metric-lbl">装置</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalPoints.toLocaleString()}</div>
          <div className="metric-lbl">点位</div>
        </div>
        <div className="metric-box">
          <div className="metric-num">{totalData.toLocaleString()}</div>
          <div className="metric-lbl">数据记录</div>
        </div>
      </section>

      <section className="dash-charts">
        <div className="chart-panel">
          <ReactECharts option={typeChartOption} style={{ height: '340px' }} />
        </div>
        <div className="chart-panel">
          <ReactECharts option={stationChartOption} style={{ height: '340px' }} />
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
