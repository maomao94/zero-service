import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber, hoursAgoGateway, nowGatewayTime, toGatewayTime } from '../lib/format'
import type { SeriesPoint } from '../types'
import { Card, Empty, Field, Loading, Stat } from '../components/ui'
import { PointSelect } from '../components/PointSelect'
import { TimeSeriesChart } from '../components/TimeSeriesChart'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function SeriesPage(props: Props) {
  const [pointId, setPointId] = useState('')
  const [pointType, setPointType] = useState(6)
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [startTime, setStartTime] = useState(hoursAgoGateway(24))
  const [endTime, setEndTime] = useState(nowGatewayTime())
  const [desc, setDesc] = useState(false)
  const [useDownsample, setUseDownsample] = useState(true)
  const [interval, setInterval] = useState('1m')
  const [aggFunc, setAggFunc] = useState(1)
  const [points, setPoints] = useState<SeriesPoint[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)

  async function query(token = '') {
    if (!pointId) {
      props.onError('请先选择点位')
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ pointId: string; points: SeriesPoint[]; nextPageToken: string }>(
        props.settings,
        'iecscope.querySeries',
        {
          pointId,
          startTime: toGatewayTime(startTime),
          endTime: toGatewayTime(endTime),
          pageSize: 5000,
          pageToken: token,
          desc,
          downsample: useDownsample ? { interval, func: aggFunc } : undefined,
        },
      )
      setPoints((prev) => (token ? [...prev, ...(res.points ?? [])] : res.points ?? []))
      setNextToken(res.nextPageToken ?? '')
      setLoaded(true)
      props.onError('')
    } catch (error) {
      props.onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const chartPoints = [...points].sort((a, b) => a.ts.localeCompare(b.ts))
  const values = chartPoints.map((point) => Number(point.value ?? 0))
  const stats = values.length
    ? {
        min: Math.min(...values),
        max: Math.max(...values),
        avg: values.reduce((sum, value) => sum + value, 0) / values.length,
        last: values[values.length - 1],
      }
    : null

  return (
    <div className="page">
      <Card title="点位与时间范围">
        <PointSelect
          settings={props.settings}
          pointType={pointType}
          onPointTypeChange={setPointType}
          value={pointId}
          onChange={setPointId}
          stationId={stationId}
          linkId={linkId}
          onStationChange={setStationId}
          onLinkChange={setLinkId}
          onError={props.onError}
        />
        <div className="filters">
          <Field label="开始时间">
            <input className="text-input" type="datetime-local" value={startTime} onChange={(event) => setStartTime(event.target.value)} />
          </Field>
          <Field label="结束时间">
            <input className="text-input" type="datetime-local" value={endTime} onChange={(event) => setEndTime(event.target.value)} />
          </Field>
          <Field label="降采样">
            <select className="text-input" value={useDownsample ? 'on' : 'off'} onChange={(event) => setUseDownsample(event.target.value === 'on')}>
              <option value="on">开启</option>
              <option value="off">原始点</option>
            </select>
          </Field>
          <Field label="窗口">
            <input className="text-input" value={interval} onChange={(event) => setInterval(event.target.value)} />
          </Field>
          <Field label="聚合">
            <select className="text-input" value={aggFunc} onChange={(event) => setAggFunc(Number(event.target.value))}>
              <option value={1}>平均</option>
              <option value={2}>最大</option>
              <option value={3}>最小</option>
              <option value={4}>首个</option>
              <option value={5}>最后</option>
              <option value={6}>求和</option>
              <option value={7}>条数</option>
            </select>
          </Field>
          <Field label="排序">
            <select className="text-input" value={desc ? 'desc' : 'asc'} onChange={(event) => setDesc(event.target.value === 'desc')}>
              <option value="asc">时间正序</option>
              <option value="desc">时间倒序</option>
            </select>
          </Field>
        </div>
        <div className="form-actions">
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询曲线'}
          </button>
          {nextToken && (
            <button type="button" className="button ghost" onClick={() => void query(nextToken)} disabled={loading}>
              加载更多
            </button>
          )}
        </div>
      </Card>
      <Card title={`曲线（${points.length} 点）`}>
        {loading && points.length === 0 ? (
          <Loading />
        ) : points.length === 0 ? (
          <Empty text={loaded ? '该时间范围内没有数据' : '选择点位后查询曲线'} />
        ) : (
          <>
            {stats && (
              <div className="stat-row chart-stats">
                <Stat label="最新值" value={formatNumber(stats.last)} />
                <Stat label="均值" value={formatNumber(stats.avg)} />
                <Stat label="最大值" value={formatNumber(stats.max)} tone="warn" />
                <Stat label="最小值" value={formatNumber(stats.min)} tone="ok" />
              </div>
            )}
            <TimeSeriesChart points={chartPoints} />
          </>
        )}
      </Card>
    </div>
  )
}
