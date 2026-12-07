import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointMappingItem } from '../types'
import { Card, DataTable, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'
import { BusinessTypeSelect } from '../components/BusinessTypeSelect'
import { StationSelect } from '../components/selects'
import { formatNumber } from '../lib/format'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

const PAGE_SIZE = 50

export function PointsPage(props: Props) {
  const [linkKey, setLinkKey] = useState('')
  const [businessType, setBusinessType] = useState('')
  const [keyword, setKeyword] = useState('')
  const [items, setItems] = useState<PointMappingItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)

  async function query(page = 1) {
    setLoading(true)
    try {
      const res = await invoke<{ items: PointMappingItem[]; total: number; pageNum: number; pageSize: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: props.stationId || undefined,
          linkKey: linkKey.trim() || undefined,
          businessType: businessType || undefined,
          keyword: keyword.trim() || undefined,
          pageSize: PAGE_SIZE,
          pageNum: page,
        },
      )
      setItems(res.items ?? [])
      setTotal(Number(res.total) || 0)
      setPageNum(Number(res.pageNum) || page)
      setLoaded(true)
      props.onError('')
    } catch (error) {
      props.onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const columns: Column<PointMappingItem>[] = [
    { key: 'point', title: 'pointId', render: (row) => <code className="mono">{row.pointId || '-'}</code> },
    { key: 'station', title: '场站', render: (row) => row.stationId || '-' },
    { key: 'linkKey', title: '装置链路', render: (row) => <code className="mono">{row.linkKey || '-'}</code> },
    { key: 'coa', title: 'COA', align: 'right', render: (row) => row.coa },
    { key: 'ioa', title: 'IOA', align: 'right', render: (row) => row.ioa },
    { key: 'deviceId', title: '设备ID', render: (row) => row.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.deviceName || '-' },
    { key: 'businessType', title: '业务类型', render: (row) => row.businessType || '-' },
    {
      key: 'push',
      title: '推送',
      align: 'right',
      render: (row) => <span className={row.enablePush === 1 ? 'tag ok' : 'tag muted'}>{row.enablePush === 1 ? '允许' : '关闭'}</span>,
    },
  ]

  return (
    <div className="page">
      <Card
        title="点位管理"
        actions={
          <button type="button" className="button primary" onClick={() => void query(1)} disabled={loading}>
            {loading ? '查询中…' : '查询点位'}
          </button>
        }
      >
        <div className="filters">
          <Field label="场站" hint="自动加载场站列表">
            <StationSelect settings={props.settings} value={props.stationId} onChange={props.onStationChange} onError={props.onError} />
          </Field>
          <Field label="装置链路 key" hint="如 330kv-link-2">
            <input className="text-input" type="text" value={linkKey} onChange={(event) => setLinkKey(event.target.value)} />
          </Field>
          <BusinessTypeSelect value={businessType} onChange={setBusinessType} settings={props.settings} />
          <Field label="关键字" hint="pointId / 设备 ID / 名称">
            <input className="text-input" type="text" value={keyword} onChange={(event) => setKeyword(event.target.value)} />
          </Field>
        </div>
      </Card>

      {!loading && loaded && (
        <div className="stat-row">
          <span className="stat">
            <span className="stat-label">总条数</span>
            <span className="stat-value">{formatNumber(total)}</span>
          </span>
          <span className="stat">
            <span className="stat-label">页码</span>
            <span className="stat-value">
              {pageNum} / {totalPages}
            </span>
          </span>
        </div>
      )}

      <Card
        title={`点位管理（${items.length}）`}
        actions={
          <div style={{ display: 'flex', gap: '8px' }}>
            <button type="button" className="button ghost" onClick={() => void query(pageNum - 1)} disabled={loading || pageNum <= 1}>
              上一页
            </button>
            <button type="button" className="button ghost" onClick={() => void query(pageNum + 1)} disabled={loading || pageNum >= totalPages}>
              下一页
            </button>
          </div>
        }
      >
        {loading && items.length === 0 ? (
          <Loading />
        ) : items.length === 0 ? (
          <Empty text={loaded ? '没有匹配的点位映射' : '点击「查询点位」加载'} />
        ) : (
          <DataTable columns={columns} rows={items} rowKey={(row) => row.pointId || `${row.linkId}_${row.coa}_${row.ioa}`} />
        )}
      </Card>
    </div>
  )
}
