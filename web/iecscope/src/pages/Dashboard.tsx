import { useEffect, useRef, useState } from 'react'
import { Card, Statistic, Button, Row, Col, Spin, Space, Segmented, DatePicker } from 'antd'
import { ReloadOutlined, ThunderboltOutlined, LineChartOutlined, BarChartOutlined } from '@ant-design/icons'
import ReactECharts from 'echarts-for-react'
import dayjs from 'dayjs'
import type { Dayjs } from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { CountSample, StationItem } from '../types'
import { useChartTheme } from '../hooks/useTheme'
import { StationSelect } from '../components'
import { aggregateCountSamplesToQuarter, backendGranularityFor, isQuarterGranularity } from '../lib/quarter'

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

type AlarmTrendGranularity = 'hour' | 'day' | 'month' | 'quarter' | 'year'

// 告警趋势时间粒度：时默认今日，日默认当前整月，月/季度默认今年，年默认近五年，并允许自定义时间范围。
// 季度为前端展示粒度，请求后端复用月粒度（按月返回后在页面汇总为季度）。
const ALARM_TREND_CONFIG: Record<
  AlarmTrendGranularity,
  {
    granularity: number
    rangeLabel: string
    startOf: (now: Dayjs) => Dayjs
    endOf: (now: Dayjs) => Dayjs
  }
> = {
  hour: {
    granularity: 1,
    rangeLabel: '今日',
    startOf: (now) => now.startOf('day'),
    endOf: (now) => now.endOf('day'),
  },
  day: {
    granularity: 2,
    rangeLabel: '本月',
    startOf: (now) => now.startOf('month'),
    endOf: (now) => now.endOf('month'),
  },
  month: {
    granularity: 3,
    rangeLabel: '今年',
    startOf: (now) => now.startOf('year'),
    endOf: (now) => now.endOf('year'),
  },
  quarter: {
    granularity: 5,
    rangeLabel: '今年',
    startOf: (now) => now.startOf('year'),
    endOf: (now) => now.endOf('year'),
  },
  year: {
    granularity: 4,
    rangeLabel: '近五年',
    startOf: (now) => now.startOf('year').subtract(4, 'year'),
    endOf: (now) => now.endOf('year'),
  },
}

function defaultAlarmRange(granularity: AlarmTrendGranularity): [Dayjs, Dayjs] {
  const now = dayjs()
  const config = ALARM_TREND_CONFIG[granularity]
  return [config.startOf(now), config.endOf(now)]
}

export function Dashboard({ settings, onNavigate, onError }: Props) {
  const chartTheme = useChartTheme()
  const [loading, setLoading] = useState(true)
  const [overview, setOverview] = useState<DashboardOverview>({})
  const [alarmSamples, setAlarmSamples] = useState<CountSample[]>([])
  const [alarmLoading, setAlarmLoading] = useState(false)
  const [alarmStationId, setAlarmStationId] = useState('')
  const [alarmGranularity, setAlarmGranularity] = useState<AlarmTrendGranularity>('month')
  const [alarmRange, setAlarmRange] = useState<[Dayjs, Dayjs]>(() => defaultAlarmRange('month'))
  const alarmRangeStart = alarmRange[0].valueOf()
  const alarmRangeEnd = alarmRange[1].valueOf()
  const alarmSeq = useRef(0)
  const [loadedAt, setLoadedAt] = useState('')

  async function loadAlarms(
    stationId: string,
    granularity: AlarmTrendGranularity = alarmGranularity,
    range: [Dayjs, Dayjs] = alarmRange,
  ) {
    const seq = ++alarmSeq.current
    const trendConfig = ALARM_TREND_CONFIG[granularity]
    const alarmStart = range[0].format('YYYY-MM-DD HH:mm:ss')
    const alarmEnd = range[1].format('YYYY-MM-DD HH:mm:ss')
    const scope: Record<string, unknown> = {}
    if (stationId) scope.stationId = stationId
    setAlarmLoading(true)
    try {
      const res = await invoke<{ samples?: CountSample[] }>(settings, 'iecscope.querySinglePointAlarmCountStats', {
        scope,
        startTime: alarmStart,
        endTime: alarmEnd,
        granularity: backendGranularityFor(trendConfig.granularity),
        groupBy: 1,
      })
      if (seq !== alarmSeq.current) return
      const rawSamples = res.samples ?? []
      setAlarmSamples(
        isQuarterGranularity(trendConfig.granularity)
          ? aggregateCountSamplesToQuarter(rawSamples)
          : rawSamples,
      )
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
    void loadAlarms(alarmStationId, alarmGranularity, alarmRange)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings, alarmStationId, alarmGranularity, alarmRangeStart, alarmRangeEnd])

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

  const alarmTrendConfig = ALARM_TREND_CONFIG[alarmGranularity]
  const defaultRange = defaultAlarmRange(alarmGranularity)
  const isDefaultAlarmRange =
    alarmRange[0].isSame(defaultRange[0], 'day') && alarmRange[1].isSame(defaultRange[1], 'day')
  const alarmRangeLabel = isDefaultAlarmRange ? alarmTrendConfig.rangeLabel : '自定义区间'
  const alarmRangeDays = alarmRange[1].startOf('day').diff(alarmRange[0].startOf('day'), 'day') + 1
  const alarmQuarterYearCount = new Set(alarmSamples.map((sample) => sample.bucket.slice(0, 4))).size
  const alarmHourMultiDay =
    alarmSamples.length > 0 && alarmSamples.some((sample) => sample.bucket.slice(0, 10) !== alarmSamples[0].bucket.slice(0, 10))
  const alarmBucketLabels = alarmSamples.map((sample) => {
    if (alarmGranularity === 'quarter') {
      return alarmQuarterYearCount <= 1 ? sample.bucket.slice(5) : sample.bucket
    }
    if (alarmGranularity === 'hour') {
      return alarmHourMultiDay ? sample.bucket.slice(5, 16) : sample.bucket.slice(11, 16)
    }
    return sample.bucket
  })
  const alarmChartTitle = `${alarmRangeLabel}告警事件趋势（共 ${alarmRangeDays} 天）`
  const alarmChartOption = {
    color: chartTheme.palette,
    textStyle: { color: chartTheme.text2 },
    title: {
      text: alarmChartTitle,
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
      data: alarmBucketLabels,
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
        <Button type="primary" icon={<ReloadOutlined />} onClick={() => { void load(); void loadAlarms(alarmStationId, alarmGranularity, alarmRange) }} loading={loading}>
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
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 8, flexWrap: 'wrap' }}>
              <span style={{ color: 'var(--text-2)', fontSize: 13 }}>场站</span>
              <StationSelect
                settings={settings}
                value={alarmStationId}
                onChange={(value) => setAlarmStationId(value ?? '')}
                placeholder="全部场站"
                style={{ width: 190 }}
              />
              <span style={{ color: 'var(--text-2)', fontSize: 13, marginLeft: 4 }}>时间</span>
              <DatePicker.RangePicker
                value={alarmRange}
                allowClear={false}
                format="YYYY-MM-DD"
                onChange={(values) => {
                  const start = values?.[0]
                  const end = values?.[1]
                  if (!start || !end) return
                  setAlarmRange([start.startOf('day'), end.endOf('day')])
                }}
                style={{ width: 230 }}
              />
              <Button
                icon={<ReloadOutlined />}
                loading={alarmLoading}
                onClick={() => void loadAlarms(alarmStationId, alarmGranularity, alarmRange)}
              >
                刷新
              </Button>
              <Segmented
                value={alarmGranularity}
                onChange={(value) => {
                  const next = value as AlarmTrendGranularity
                  setAlarmGranularity(next)
                  setAlarmRange(defaultAlarmRange(next))
                }}
                options={[
                  { label: '时', value: 'hour' },
                  { label: '日', value: 'day' },
                  { label: '月', value: 'month' },
                  { label: '季度', value: 'quarter' },
                  { label: '年', value: 'year' },
                ]}
                style={{ marginLeft: 'auto' }}
              />
            </div>
            <Spin spinning={alarmLoading}>
              {alarmSamples.length > 0 ? (
                <ReactECharts option={alarmChartOption} style={{ height: '300px' }} />
              ) : (
                <div style={{ height: '300px', display: 'flex', alignItems: 'center', justifyContent: 'center', color: 'var(--text-3)' }}>
                  暂无{alarmRangeLabel}告警事件数据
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
