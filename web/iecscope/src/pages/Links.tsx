import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber, hoursAgoGateway, nowGatewayTime, toGatewayTime } from '../lib/format'
import type { LinkItem } from '../types'
import { Card, DataTable, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'
import { ActiveWindowSelect } from '../components/ActiveWindowSelect'
import { StationSelect } from '../components/selects'

interface Props {
  settings: Settings
  stationId: string
  onStationChange: (value: string) => void
  onError: (message: string) => void
  onOpenPoints: (stationId: string, linkId: string) => void
}

export function LinksPage(props: Props) {
  const [startTime, setStartTime] = useState(hoursAgoGateway(24))
  const [endTime, setEndTime] = useState(nowGatewayTime())
  const [activeWindow, setActiveWindow] = useState('5m')
  const [items, setItems] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
        stationId: props.stationId,
        startTime: toGatewayTime(startTime),
        endTime: toGatewayTime(endTime),
        activeWindow,
      })
      setItems(res.items ?? [])
      props.onError('')
    } catch (error) {
      props.onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const columns: Column<LinkItem>[] = [
    { key: 'link', title: '装置链路', render: (row) => <code className="mono">{row.linkId}</code> },
    { key: 'station', title: '站点', render: (row) => row.stationId || '-' },
    { key: 'points', title: '点位', align: 'right', render: (row) => formatNumber(row.pointCount) },
    {
      key: 'active',
      title: '活跃',
      align: 'right',
      render: (row) => <span className={row.activePointCount > 0 ? 'tag ok' : 'tag muted'}>{formatNumber(row.activePointCount)}</span>,
    },
    { key: 'data', title: '数据量', align: 'right', render: (row) => formatNumber(row.dataCount) },
    { key: 'last', title: '最新上报', render: (row) => row.lastTs || '-' },
    {
      key: 'op',
      title: '',
      align: 'right',
      render: (row) => (
        <button type="button" className="button ghost small" onClick={() => props.onOpenPoints(row.stationId, row.linkId)}>
          点位
        </button>
      ),
    },
  ]

  return (
    <div className="page">
      <Card
        title="装置筛选"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询装置'}
          </button>
        }
      >
        <div className="filters">
          <Field label="站点" hint="自动加载场站列表">
            <StationSelect settings={props.settings} value={props.stationId} onChange={props.onStationChange} onError={props.onError} />
          </Field>
          <Field label="开始时间">
            <input className="text-input" type="datetime-local" value={startTime} onChange={(event) => setStartTime(event.target.value)} />
          </Field>
          <Field label="结束时间">
            <input className="text-input" type="datetime-local" value={endTime} onChange={(event) => setEndTime(event.target.value)} />
          </Field>
          <ActiveWindowSelect value={activeWindow} onChange={setActiveWindow} />
        </div>
      </Card>
      <Card title="装置目录">
        {loading ? <Loading /> : items.length === 0 ? <Empty text="点击「查询装置」加载目录" /> : <DataTable columns={columns} rows={items} rowKey={(row) => row.linkId} />}
      </Card>
    </div>
  )
}
