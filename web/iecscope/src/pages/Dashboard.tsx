import { useEffect, useRef, useState } from 'react'
import { Card, Statistic, Button, Row, Col, Spin, Space } from 'antd'
import { ReloadOutlined, ThunderboltOutlined, LineChartOutlined, BarChartOutlined } from '@ant-design/icons'
import ReactECharts from 'echarts-for-react'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { CountSample, StationItem } from '../types'
import { useChartTheme } from '../hooks/useTheme'
import { StationSelect } from '../components'

interface Props {
  settings: Settings
  onNavigate: (page: string) => void
  onError: (message: string) => void
}

interface DashboardOverview {
  stationCount?: number | string
  linkCount?: number | string
  pointCount?: number | string
  deviceCount?: number | string
  topStations?: StationItem[]
}

export function Dashboard({ settings, onNavigate, onError }: Props) {
  const chartTheme = useChartTheme()
  const [loading, setLoading] = useState(true)
  const [overview, setOverview] = useState<DashboardOverview>({})
  const [alarmSamples, setAlarmSamples] = useState<CountSample[]>([])
  const [alarmLoading, setAlarmLoading] = useState(false)
  const [alarmStationId, setAlarmStationId] = useState('')
  const alarmSeq = useRef(0)
  const [loadedAt, setLoadedAt] = useState('')

  async function loadAlarms(stationId: string) {
    const seq = ++alarmSeq.current
    const now = dayjs()
    const alarmStart = now.startOf('month').subtract(11, 'month').format('YYYY-MM-DD HH:mm:ss')
    const alarmEnd = now.format('YYYY-MM-DD HH:mm:ss')
    const scope: Record<string, unknown> = {}
    if (stationId) scope.stationId = stationId
    setAlarmLoading(true)
    try {
      const res = await invoke<{ samples?: CountSample[] }>(settings, 'iecscope.querySinglePointAlarmCountStats', {
        scope,
        startTime: alarmStart,
        endTime: alarmEnd,
        granularity: 3,
        groupBy: 1,
      })
      if (seq !== alarmSeq.current) return
      setAlarmSamples(res.samples ?? [])
    } catch (error) {
      if (seq !== alarmSeq.current) return
      setAlarmSamples([])
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      if (seq === alarmSeq.current) setAlarmLoading(false)
    }
  }

  async function load() {
    setLoading(true)
    try {
      const res = await invoke<DashboardOverview>(settings, 'iecscope.getDashboardOverview', { topN: 10 })
      setOverview(res ?? {})
      setLoadedAt(new Date().toLocaleTimeString('zh-CN', { hour12: false }))
      onError('')
    } catch (error) {
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings])

  useEffect(() => {
    void loadAlarms(alarmStationId)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings, alarmStationId])

  if (loading) {
    return (
      <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '400px' }}>
        <Spin size="large" tip="加载中..." />
      </div>
    )
  }

  const totalStations = Number(overview.stationCount ?? 0)
  const totalLinks = Number(overview.linkCount ?? 0)
  const totalPoints = Number(overview.pointCount ?? 0)
  const totalDevices = Number(overview.deviceCount ?? 0)
  const topStations = overview.topStations ?? []
  const topPointSum = topStations.reduce((sum, station) => sum + (Number(station.pointCount) || 0), 0)
  const otherPointCount = Math.max(totalPoints - topPointSum, 0)
  const chartLabels = topStations.map((station) => station.stationId)
  const chartValues = topStations.map((station) => Number(station.pointCount) || 0)
  if (otherPointCount > 0) {
    chartLabels.push('其他')
    chartValues.push(otherPointCount)
  }

  // 点位规模分布：Top N 场站 + 其他（后端按点位数倒序返回）。
  const stationChartOption = {
    color: chartTheme.palette,
    textStyle: { color: chartTheme.text2 },
    title: {
      text: otherPointCount > 0 ? `场站规模分布（点位数 Top ${topStations.length} + 其他）` : `场站规模分布（点位数 Top ${topStations.length}）`,
      left: 'center',
      top: 10,
      textStyle: { fontSize: 14, color: chartTheme.text },
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(127, 127, 127, 0.08)' } },
      formatter: '{b}<br/>点位数: {c}',
      backgroundColor: chartTheme.tooltipBg,
      borderColor: chartTheme.tooltipBorder,
      textStyle: { color: chartTheme.tooltipText },
    },
    grid: { left: 70, right: 20, bottom: 60, top: 50 },
    xAxis: {
      type: 'category',
      data: chartLabels,
      axisLine: { lineStyle: { color: chartTheme.axisLine } },
      axisTick: { lineStyle: { color: chartTheme.axisLine } },
      axisLabel: { rotate: 30, fontSize: 11, color: chartTheme.text3 },
    },
    yAxis: {
      type: 'value',
      name: '点位数',
      nameTextStyle: { fontSize: 11, color: chartTheme.text3 },
      axisLabel: { color: chartTheme.text3 },
      splitLine: { lineStyle: { color: chartTheme.splitLine } },
    },
    series: [
      {
        type: 'bar',
        data: chartValues,
        itemStyle: { color: chartTheme.accent, borderRadius: [4, 4, 0, 0] },
        barMaxWidth: 80,
      },
    ],
  }

  const alarmTotal = alarmSamples.reduce((sum, sample) => sum + (Number(sample.count) || 0), 0)
  const alarmChartOption = {
    color: chartTheme.palette,
    textStyle: { color: chartTheme.text2 },
    title: {
      text: `近一年告警事件趋势（按月，共 ${alarmTotal.toLocaleString()} 条）`,
      left: 'center',
      top: 10,
      textStyle: { fontSize: 14, color: chartTheme.text },
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(127, 127, 127, 0.08)' } },
      formatter: '{b}<br/>告警事件数: {c}',
      backgroundColor: chartTheme.tooltipBg,
      borderColor: chartTheme.tooltipBorder,
      textStyle: { color: chartTheme.tooltipText },
    },
    grid: { left: 70, right: 20, bottom: 50, top: 50 },
    xAxis: {
      type: 'category',
      data: alarmSamples.map((sample) => sample.bucket),
      axisLine: { lineStyle: { color: chartTheme.axisLine } },
      axisTick: { lineStyle: { color: chartTheme.axisLine } },
      axisLabel: { rotate: 30, fontSize: 11, color: chartTheme.text3 },
    },
    yAxis: {
      type: 'value',
      name: '告警事件数',
      minInterval: 1,
      nameTextStyle: { fontSize: 11, color: chartTheme.text3 },
      axisLabel: { color: chartTheme.text3 },
      splitLine: { lineStyle: { color: chartTheme.splitLine } },
    },
    series: [
      {
        type: 'bar',
        data: alarmSamples.map((sample) => Number(sample.count) || 0),
        itemStyle: { color: chartTheme.palette[1] ?? chartTheme.accent, borderRadius: [4, 4, 0, 0] },
        barMaxWidth: 48,
      },
    ],
  }

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      {/* 页面标题 */}
      <div style={{ marginBottom: 24, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>动环状态概览</h1>
          <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
            IEC 104 场站链路实时监控{loadedAt ? ` · 更新于 ${loadedAt}` : ''}
          </p>
        </div>
        <Button type="primary" icon={<ReloadOutlined />} onClick={() => { void load(); void loadAlarms(alarmStationId) }} loading={loading}>
          刷新
        </Button>
      </div>

      {/* 指标卡片 */}
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="场站" value={totalStations} suffix="个" valueStyle={{ color: 'var(--chart-1)' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="链路" value={totalLinks} suffix="个" valueStyle={{ color: 'var(--ok)' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="点位" value={totalPoints} valueStyle={{ color: 'var(--warn)' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="设备" value={totalDevices} suffix="个" valueStyle={{ color: 'var(--chart-4)' }} />
          </Card>
        </Col>
      </Row>

      {/* 图表 */}
      <Row gutter={16} style={{ marginBottom: 24 }}>
        <Col xs={24} xl={12}>
          <Card>
            <ReactECharts option={stationChartOption} style={{ height: '340px' }} />
          </Card>
        </Col>
        <Col xs={24} xl={12}>
          <Card>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 8 }}>
              <span style={{ color: 'var(--text-2)', fontSize: 13 }}>场站</span>
              <StationSelect
                settings={settings}
                value={alarmStationId}
                onChange={(value) => setAlarmStationId(value ?? '')}
                placeholder="全部场站"
                style={{ width: 240 }}
              />
            </div>
            <Spin spinning={alarmLoading}>
              {alarmSamples.length > 0 ? (
                <ReactECharts option={alarmChartOption} style={{ height: '300px' }} />
              ) : (
                <div style={{ height: '300px', display: 'flex', alignItems: 'center', justifyContent: 'center', color: 'var(--text-3)' }}>
                  暂无近一年告警事件数据
                </div>
              )}
            </Spin>
          </Card>
        </Col>
      </Row>

      {/* 快捷操作 */}
      <Card title="快捷操作">
        <Space size="large">
          <Button
            type="primary"
            icon={<ThunderboltOutlined />}
            size="large"
            onClick={() => onNavigate('live')}
          >
            实时快照
          </Button>
          <Button
            type="default"
            icon={<LineChartOutlined />}
            size="large"
            onClick={() => onNavigate('series')}
          >
            曲线分析
          </Button>
          <Button
            type="default"
            icon={<BarChartOutlined />}
            size="large"
            onClick={() => onNavigate('stats')}
          >
            统计分析
          </Button>
        </Space>
      </Card>
    </div>
  )
}

export default Dashboard
