import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber } from '../lib/format'
import type { LinkItem } from '../types'
import { Card, DataTable, Empty, Field, Loading, Stat } from '../components/ui'
import type { Column } from '../components/ui'
import { StationSelect } from '../components/selects'

interface Props {
  settings: Settings
  stationId: string
  onStationChange: (value: string) => void
  onError: (message: string) => void
  onOpenPoints: (stationId: string, linkId: string) => void
}

export function LinksPage(props: Props) {
  const [items, setItems] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
        stationId: props.stationId || undefined,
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
    { key: 'link', title: '装置链路', render: (row) => <code className="mono">{row.linkKey}</code> },
    { key: 'station', title: '站点', render: (row) => row.stationId || '-' },
    { key: 'points', title: '点位', align: 'right', render: (row) => formatNumber(row.pointCount) },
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
        </div>
      </Card>
      {items.length > 0 && (
        <div className="stat-row">
          <Stat label="装置数" value={formatNumber(items.length)} />
          <Stat label="点位总数" value={formatNumber(items.reduce((sum, row) => sum + Number(row.pointCount), 0))} />
        </div>
      )}
      <Card title="装置目录">
        {loading ? <Loading /> : items.length === 0 ? <Empty text="点击「查询装置」加载目录" /> : <DataTable columns={columns} rows={items} rowKey={(row) => row.linkId} />}
      </Card>
    </div>
  )
}
