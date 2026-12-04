import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber } from '../lib/format'
import type { DeviceItem } from '../types'
import { Card, DataTable, Empty, Field, Loading, Stat } from '../components/ui'
import type { Column } from '../components/ui'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function DevicesPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [keyword, setKeyword] = useState('')
  const [items, setItems] = useState<DeviceItem[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)

  async function query(token = '') {
    setLoading(true)
    try {
      const res = await invoke<{ items: DeviceItem[]; nextPageToken: string }>(
        props.settings,
        'iecscope.listDevices',
        {
          stationId: stationId.trim() || undefined,
          linkId: linkId.trim() || undefined,
          keyword: keyword.trim() || undefined,
          pageSize: 200,
          pageToken: token,
        }
      )
      setItems((prev) => (token ? [...prev, ...(res.items ?? [])] : res.items ?? []))
      setNextToken(res.nextPageToken ?? '')
      setLoaded(true)
      props.onError('')
    } catch (error) {
      props.onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const totalPoints = items.reduce((sum, item) => sum + Number(item.pointCount), 0)

  const columns: Column<DeviceItem>[] = [
    {
      key: 'deviceId',
      title: '设备 ID',
      render: (row) => <code className="mono">{row.deviceId}</code>,
    },
    {
      key: 'deviceName',
      title: '设备名称',
      render: (row) => row.deviceName || <span className="tag muted">无名称</span>,
    },
    {
      key: 'pointCount',
      title: '关联点位',
      align: 'right',
      render: (row) => <b className="value">{formatNumber(row.pointCount)}</b>,
    },
  ]

  return (
    <div className="page">
      <Card
        title="设备筛选"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询设备'}
          </button>
        }
      >
        <div className="filters">
          <Field label="站点 ID" hint="可选，留空查全部">
            <input
              className="text-input"
              placeholder="stationId"
              value={stationId}
              onChange={(event) => setStationId(event.target.value)}
            />
          </Field>
          <Field label="装置 ID" hint="可选，留空查全部">
            <input
              className="text-input"
              placeholder="linkId"
              value={linkId}
              onChange={(event) => setLinkId(event.target.value)}
            />
          </Field>
          <Field label="关键词" hint="匹配设备 ID 或名称">
            <input
              className="text-input"
              placeholder="搜索设备"
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
            />
          </Field>
        </div>
      </Card>

      {!loading && items.length > 0 && (
        <div className="stat-row">
          <Stat label="设备数量" value={formatNumber(items.length)} />
          <Stat label="关联点位总数" value={formatNumber(totalPoints)} tone="ok" />
        </div>
      )}

      <Card
        title={`设备列表（${items.length}）`}
        actions={
          nextToken ? (
            <button type="button" className="button ghost" onClick={() => void query(nextToken)} disabled={loading}>
              加载更多
            </button>
          ) : null
        }
      >
        {loading && items.length === 0 ? (
          <Loading text="正在查询设备…" />
        ) : items.length === 0 ? (
          <Empty text={loaded ? '没有匹配的设备' : '点击「查询设备」开始检索'} />
        ) : (
          <DataTable columns={columns} rows={items} rowKey={(row) => row.deviceId} />
        )}
      </Card>
    </div>
  )
}
