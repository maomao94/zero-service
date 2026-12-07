import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber } from '../lib/format'
import type { StationItem } from '../types'
import { Card, DataTable, Empty, ErrorBox, Field, Loading, Stat } from '../components/ui'
import type { Column } from '../components/ui'

interface Props {
  settings: Settings
  onError: (message: string) => void
  onOpenLinks: (stationId: string) => void
}

export function StationsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [items, setItems] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {
        stationId: stationId.trim() || undefined,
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
        title="站点目录"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询站点'}
          </button>
        }
      >
        <div className="filters">
          <Field label="站点标识（可选）">
            <input
              className="text-input"
              type="text"
              value={stationId}
              placeholder="精确过滤某个站点"
              onChange={(event) => setStationId(event.target.value)}
            />
          </Field>
        </div>
      </Card>

      {loading && <Loading />}
      {!loading && items.length > 0 && (
        <div className="stat-row">
          <Stat label="站点数" value={formatNumber(items.length)} />
          <Stat label="装置总数" value={formatNumber(items.reduce((sum, row) => sum + Number(row.linkCount), 0))} />
          <Stat label="点位总数" value={formatNumber(items.reduce((sum, row) => sum + Number(row.pointCount), 0))} />
        </div>
      )}
      <Card title="站点目录">
        {loading ? <Loading /> : items.length === 0 ? <Empty text="点击「查询站点」加载目录" /> : <DataTable columns={columns} rows={items} rowKey={(row) => row.stationId} />}
      </Card>
      <ErrorBox message={null} />
    </div>
  )
}
