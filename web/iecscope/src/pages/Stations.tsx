import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { hoursAgoGateway, nowGatewayTime, toGatewayTime, formatNumber } from '../lib/format'
import type { StationItem } from '../types'
import { Card, DataTable, Empty, ErrorBox, Field, Loading, Stat } from '../components/ui'
import type { Column } from '../components/ui'

interface Props {
  settings: Settings
  onError: (message: string) => void
  onOpenLinks: (stationId: string) => void
}

export function StationsPage(props: Props) {
  const [startTime, setStartTime] = useState(hoursAgoGateway(24))
  const [endTime, setEndTime] = useState(nowGatewayTime())
  const [activeWindow, setActiveWindow] = useState('5m')
  const [items, setItems] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {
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

  const columns: Column<StationItem>[] = [
    {
      key: 'station',
      title: '站点',
      render: (row) => <code className="mono">{row.stationId || '-'}</code>,
    },
    { key: 'links', title: '装置', align: 'right', render: (row) => formatNumber(row.linkCount) },
    { key: 'points', title: '点位', align: 'right', render: (row) => formatNumber(row.pointCount) },
    {
      key: 'active',
      title: '活跃点位',
      align: 'right',
      render: (row) => (
        <span className={row.activePointCount > 0 ? 'tag ok' : 'tag muted'}>{formatNumber(row.activePointCount)}</span>
      ),
    },
    { key: 'data', title: '数据量', align: 'right', render: (row) => formatNumber(row.dataCount) },
    { key: 'first', title: '最早', render: (row) => row.firstTs || '-' },
    { key: 'last', title: '最新', render: (row) => row.lastTs || '-' },
    {
      key: 'op',
      title: '',
      align: 'right',
      render: (row) => (
        <button type="button" className="button ghost small" onClick={() => props.onOpenLinks(row.stationId)}>
          装置
        </button>
      ),
    },
  ]

  return (
    <div className="page">
      <Card
        title="统计窗口"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询站点'}
          </button>
        }
      >
        <div className="filters">
          <Field label="开始时间">
            <input
              className="text-input"
              type="datetime-local"
              value={startTime}
              onChange={(event) => setStartTime(event.target.value)}
            />
          </Field>
          <Field label="结束时间">
            <input
              className="text-input"
              type="datetime-local"
              value={endTime}
              onChange={(event) => setEndTime(event.target.value)}
            />
          </Field>
          <Field label="活跃窗口" hint="Go duration，如 5m、1h">
            <input className="text-input" value={activeWindow} onChange={(event) => setActiveWindow(event.target.value)} />
          </Field>
        </div>
      </Card>

      {loading && <Loading />}
      {!loading && items.length > 0 && (
        <div className="stat-row">
          <Stat label="站点数" value={formatNumber(items.length)} />
          <Stat label="点位总数" value={formatNumber(items.reduce((sum, row) => sum + Number(row.pointCount), 0))} />
          <Stat
            label="活跃点位"
            value={formatNumber(items.reduce((sum, row) => sum + Number(row.activePointCount), 0))}
            tone="ok"
          />
          <Stat label="窗口数据量" value={formatNumber(items.reduce((sum, row) => sum + Number(row.dataCount), 0))} />
        </div>
      )}
      <Card title="站点目录">
        {loading ? <Loading /> : items.length === 0 ? <Empty text="点击「查询站点」加载目录" /> : <DataTable columns={columns} rows={items} rowKey={(row) => row.stationId} />}
      </Card>
      <ErrorBox message={null} />
    </div>
  )
}
