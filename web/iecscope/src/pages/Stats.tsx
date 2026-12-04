import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber, hoursAgoGateway, nowGatewayTime, toGatewayTime } from '../lib/format'
import { POINT_TYPES, pointTypeLabel, PointType } from '../types'
import type { AnalogSample, ConsumptionSample, CountSample, PointStat, TypeStat } from '../types'
import { Card, DataTable, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'
import { ActiveWindowSelect } from '../components/ActiveWindowSelect'
import { IntervalSelect } from '../components/IntervalSelect'
import { GroupBySelect } from '../components/GroupBySelect'
import { BusinessTypeSelect } from '../components/BusinessTypeSelect'
import { LinkSelect, StationSelect, DeviceSelect } from '../components/selects'
import { useBusinessTypes } from '../hooks/useBusinessTypes'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

type Tab = 'type' | 'point' | 'consumption' | 'analog' | 'count'

const TABS: Array<{ key: Tab; label: string }> = [
  { key: 'type', label: '类型统计' },
  { key: 'point', label: '点位统计' },
  { key: 'consumption', label: '累计量' },
  { key: 'analog', label: '模拟量' },
  { key: 'count', label: '计数统计' },
]

const ANALOG_TYPES = [2, 3, 6]

export function StatsPage(props: Props) {
  const [tab, setTab] = useState<Tab>('type')
  const [pointType, setPointType] = useState(0)
  const [order, setOrder] = useState(0)
  const [groupBy, setGroupBy] = useState(1)  // NONE
  const [interval, setInterval] = useState('1h')
  const [granularity, setGranularity] = useState(2)
  const [activeWindow, setActiveWindow] = useState('5m')
  const [businessType, setBusinessType] = useState('')
  const [deviceId, setDeviceId] = useState('')
  const [startTime, setStartTime] = useState(hoursAgoGateway(24))
  const [endTime, setEndTime] = useState(nowGatewayTime())
  const [typeStats, setTypeStats] = useState<TypeStat[]>([])
  const [pointStats, setPointStats] = useState<PointStat[]>([])
  const [consumption, setConsumption] = useState<ConsumptionSample[]>([])
  const [analog, setAnalog] = useState<AnalogSample[]>([])
  const [countStats, setCountStats] = useState<CountSample[]>([])
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  async function query() {
    setLoading(true)
    try {
      const scope = {
        stationId: props.stationId || undefined,
        linkId: props.linkId || undefined,
        deviceIds: deviceId ? [deviceId] : undefined,
        businessTypes: businessType ? [businessType] : undefined,
      }
      const window = { startTime: toGatewayTime(startTime), endTime: toGatewayTime(endTime) }

      if (tab === 'type') {
        const res = await invoke<{ items: TypeStat[] }>(props.settings, 'iecscope.queryTypeStats', {
          scope,
          startTime: window.startTime,
          endTime: window.endTime,
          activeWindow,
        })
        setTypeStats(res.items ?? [])
      } else if (tab === 'point') {
        const res = await invoke<{ items: PointStat[] }>(props.settings, 'iecscope.queryPointStats', {
          scope,
          pointType,
          ...window,
          order,
          pageSize: 200,
        })
        setPointStats(res.items ?? [])
      } else if (tab === 'consumption') {
        const res = await invoke<{ samples: ConsumptionSample[] }>(props.settings, 'iecscope.queryConsumption', {
          scope,
          ...window,
          interval,
          groupBy,
          pageSize: 500,
        })
        setConsumption(res.samples ?? [])
      } else if (tab === 'analog') {
        const res = await invoke<{ samples: AnalogSample[] }>(props.settings, 'iecscope.queryAnalogStats', {
          scope,
          pointType: ANALOG_TYPES.includes(pointType) ? pointType : 6,
          ...window,
          interval,
          groupBy,
          pageSize: 500,
        })
        setAnalog(res.samples ?? [])
      } else if (tab === 'count') {
        const res = await invoke<{ samples: CountSample[] }>(props.settings, 'iecscope.queryCountStats', {
          scope,
          pointType,
          ...window,
          granularity,
          groupBy,
          pageSize: 500,
        })
        setCountStats(res.samples ?? [])
      }
      setLoaded(true)
      props.onError('')
    } catch (error) {
      props.onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const typeColumns: Column<TypeStat>[] = [
    { key: 'type', title: '点位类型', render: (row) => pointTypeLabel(row.pointType) },
    { key: 'points', title: '点位', align: 'right', render: (row) => formatNumber(row.pointCount) },
    { key: 'active', title: '活跃', align: 'right', render: (row) => formatNumber(row.activePointCount) },
    { key: 'data', title: '数据量', align: 'right', render: (row) => formatNumber(row.dataCount) },
    { key: 'first', title: '最早', render: (row) => row.firstTs || '-' },
    { key: 'last', title: '最新', render: (row) => row.lastTs || '-' },
  ]

  const pointColumns: Column<PointStat>[] = [
    { key: 'point', title: 'pointId', render: (row) => <code className="mono">{row.pointId}</code> },
    { key: 'station', title: '场站', render: (row) => row.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.linkId || '-' },
    { key: 'device', title: '设备ID', render: (row) => row.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.deviceName || '-' },
    { key: 'businessType', title: '业务类型', render: (row) => businessTypeLabel(row.businessType) },
    { key: 'data', title: '数据量', align: 'right', render: (row) => formatNumber(row.dataCount) },
    { key: 'invalid', title: '无效', align: 'right', render: (row) => formatNumber(row.invalidCount) },
    { key: 'value', title: '最新值', align: 'right', render: (row) => (row.found ? formatNumber(row.lastValue) : '-') },
    { key: 'last', title: '最新时间', render: (row) => row.lastTs || '-' },
  ]

  const consumptionColumns: Column<ConsumptionSample>[] = [
    { key: 'ts', title: '窗口', render: (row) => row.ts },
    { key: 'station', title: '场站', render: (row) => row.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.linkId || '-' },
    { key: 'device', title: '设备ID', render: (row) => row.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.deviceName || '-' },
    { key: 'businessType', title: '业务类型', render: (row) => businessTypeLabel(row.businessType) },
    { key: 'value', title: '差值', align: 'right', render: (row) => <b className="value">{formatNumber(row.consumption)}</b> },
    { key: 'points', title: '点位数', align: 'right', render: (row) => formatNumber(row.pointCount) },
    { key: 'samples', title: '样本', align: 'right', render: (row) => formatNumber(row.sampleCount) },
    {
      key: 'reset',
      title: '复位',
      render: (row) => <span className={row.counterReset ? 'tag warn' : 'tag ok'}>{row.counterReset ? '复位' : '正常'}</span>,
    },
  ]

  const analogColumns: Column<AnalogSample>[] = [
    { key: 'ts', title: '窗口', render: (row) => row.ts },
    { key: 'station', title: '场站', render: (row) => row.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.linkId || '-' },
    { key: 'device', title: '设备ID', render: (row) => row.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.deviceName || '-' },
    { key: 'businessType', title: '业务类型', render: (row) => businessTypeLabel(row.businessType) },
    { key: 'avg', title: '均值', align: 'right', render: (row) => <b className="value">{formatNumber(row.avg)}</b> },
    { key: 'max', title: '最大', align: 'right', render: (row) => formatNumber(row.max) },
    { key: 'min', title: '最小', align: 'right', render: (row) => formatNumber(row.min) },
    { key: 'points', title: '点位数', align: 'right', render: (row) => formatNumber(row.pointCount) },
    { key: 'samples', title: '样本', align: 'right', render: (row) => formatNumber(row.sampleCount) },
  ]

  const countColumns: Column<CountSample>[] = [
    { key: 'bucket', title: '时间桶', render: (row) => row.bucket },
    { key: 'station', title: '场站', render: (row) => row.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.linkId || '-' },
    { key: 'device', title: '设备ID', render: (row) => row.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.deviceName || '-' },
    { key: 'count', title: '记录数', align: 'right', render: (row) => <b className="value">{formatNumber(row.count)}</b> },
  ]

  return (
    <div className="page">
      <div className="tabs">
        {TABS.map((item) => (
          <button key={item.key} type="button" className={tab === item.key ? 'tab active' : 'tab'} onClick={() => setTab(item.key)}>
            {item.label}
          </button>
        ))}
      </div>
      <Card
        title="统计条件"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '统计中…' : '开始统计'}
          </button>
        }
      >
        <div className="filters">
          {/* 通用筛选 */}
          <Field label="场站 ID" hint="自动加载场站列表">
            <StationSelect settings={props.settings} value={props.stationId} onChange={props.onStationChange} onError={props.onError} />
          </Field>
          <Field label="装置 ID" hint="随场站自动刷新">
            <LinkSelect settings={props.settings} stationId={props.stationId} value={props.linkId} onChange={props.onLinkChange} onError={props.onError} />
          </Field>
          <BusinessTypeSelect value={businessType} onChange={setBusinessType} settings={props.settings} />
          <Field label="设备" hint="支持关键词搜索">
            <DeviceSelect
              settings={props.settings}
              stationId={props.stationId}
              linkId={props.linkId}
              value={deviceId}
              onChange={setDeviceId}
              onError={props.onError}
            />
          </Field>
          <Field label="开始时间">
            <input className="text-input" type="datetime-local" value={startTime} onChange={(event) => setStartTime(event.target.value)} />
          </Field>
          <Field label="结束时间">
            <input className="text-input" type="datetime-local" value={endTime} onChange={(event) => setEndTime(event.target.value)} />
          </Field>

          {/* 类型统计特有参数 */}
          {tab === 'type' && <ActiveWindowSelect value={activeWindow} onChange={setActiveWindow} />}

          {/* 点位统计特有参数 */}
          {tab === 'point' && (
            <>
              <Field label="点位类型">
                <select className="text-input" value={pointType} onChange={(event) => setPointType(Number(event.target.value))}>
                  {POINT_TYPES.map((item: { value: PointType; label: string }) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="排序">
                <select className="text-input" value={order} onChange={(event) => setOrder(Number(event.target.value))}>
                  <option value={0}>按 pointId</option>
                  <option value={1}>数据量倒序</option>
                  <option value={2}>最新时间升序（断流）</option>
                  <option value={3}>最新时间倒序</option>
                </select>
              </Field>
            </>
          )}

          {/* 累计量 & 模拟量统计特有参数 */}
          {(tab === 'consumption' || tab === 'analog') && (
            <>
              {tab === 'analog' && (
                <Field label="模拟量类型">
                  <select className="text-input" value={pointType} onChange={(event) => setPointType(Number(event.target.value))}>
                    <option value={2}>标度化遥测</option>
                    <option value={3}>归一化遥测</option>
                    <option value={6}>短浮点遥测</option>
                  </select>
                </Field>
              )}
              <IntervalSelect value={interval} onChange={setInterval} label="统计粒度" hint="时间窗口大小（1m-24h）" />
              <GroupBySelect value={groupBy} onChange={setGroupBy} />
            </>
          )}

          {/* 计数统计特有参数 */}
          {tab === 'count' && (
            <>
              <Field label="点位类型">
                <select className="text-input" value={pointType} onChange={(event) => setPointType(Number(event.target.value))}>
                  {POINT_TYPES.map((item: { value: PointType; label: string }) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="时间粒度">
                <select className="text-input" value={granularity} onChange={(event) => setGranularity(Number(event.target.value))}>
                  <option value={1}>小时</option>
                  <option value={2}>天</option>
                  <option value={3}>月</option>
                  <option value={4}>年</option>
                </select>
              </Field>
              <GroupBySelect value={groupBy} onChange={setGroupBy} />
            </>
          )}
        </div>
      </Card>

      {loading ? (
        <Loading />
      ) : (
        <Card title={TABS.find((item) => item.key === tab)?.label}>
          {tab === 'type' && (typeStats.length ? <DataTable columns={typeColumns} rows={typeStats} rowKey={(row) => String(row.pointType)} /> : <Empty text={loaded ? '没有统计结果' : '选择条件后开始统计'} />)}
          {tab === 'point' && (pointStats.length ? <DataTable columns={pointColumns} rows={pointStats} rowKey={(row) => row.pointId} /> : <Empty text={loaded ? '没有统计结果' : '选择条件后开始统计'} />)}
          {tab === 'consumption' && (consumption.length ? <DataTable columns={consumptionColumns} rows={consumption} rowKey={(row, index) => `${row.ts}-${row.deviceId}-${index}`} /> : <Empty text={loaded ? '没有统计结果' : '选择条件后开始统计'} />)}
          {tab === 'analog' && (analog.length ? <DataTable columns={analogColumns} rows={analog} rowKey={(row, index) => `${row.ts}-${row.deviceId}-${index}`} /> : <Empty text={loaded ? '没有统计结果' : '选择条件后开始统计'} />)}
          {tab === 'count' && (countStats.length ? <DataTable columns={countColumns} rows={countStats} rowKey={(row, index) => `${row.bucket}-${row.stationId}-${row.linkId}-${index}`} /> : <Empty text={loaded ? '没有统计结果' : '选择条件后开始统计'} />)}
        </Card>
      )}
    </div>
  )
}
