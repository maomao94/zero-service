import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { pointTypeLabel, PointType } from '../types'
import { POINT_TYPES } from '../types'
import type { PointItem } from '../types'
import { Card, DataTable, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

export function PointsPage(props: Props) {
  const [pointType, setPointType] = useState(0)
  const [points, setPoints] = useState<PointItem[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)

  async function query(token = '') {
    setLoading(true)
    try {
      const res = await invoke<{ points: PointItem[]; nextPageToken: string }>(props.settings, 'iecscope.listPoints', {
        scope: { stationId: props.stationId, linkId: props.linkId },
        pointType,
        pageSize: 200,
        pageToken: token,
      })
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

  const columns: Column<PointItem>[] = [
    { key: 'point', title: 'pointId', render: (row) => <code className="mono">{row.pointId}</code> },
    { key: 'station', title: '站点', render: (row) => row.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.linkId || '-' },
    { key: 'type', title: '类型', render: (row) => <span className="tag">{pointTypeLabel(row.pointType)}</span> },
    { key: 'valueType', title: '值类型', align: 'right', render: (row) => row.valueType },
  ]

  return (
    <div className="page">
      <Card
        title="点位筛选"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询点位'}
          </button>
        }
      >
        <div className="filters">
          <Field label="站点">
            <input className="text-input" value={props.stationId} onChange={(event) => props.onStationChange(event.target.value)} />
          </Field>
          <Field label="装置">
            <input className="text-input" value={props.linkId} onChange={(event) => props.onLinkChange(event.target.value)} />
          </Field>
          <Field label="点位类型" hint="一次只查一种业务模型">
            <select className="text-input" value={pointType} onChange={(event) => setPointType(Number(event.target.value))}>
              {POINT_TYPES.map((item: { value: PointType; label: string }) => (
                <option key={item.value} value={item.value}>
                  {item.label}
                </option>
              ))}
            </select>
          </Field>
        </div>
      </Card>
      <Card
        title={`点位目录（${points.length}）`}
        actions={
          nextToken ? (
            <button type="button" className="button ghost" onClick={() => void query(nextToken)} disabled={loading}>
              加载更多
            </button>
          ) : null
        }
      >
        {loading && points.length === 0 ? (
          <Loading />
        ) : points.length === 0 ? (
          <Empty text={loaded ? '没有匹配的点位' : '点击「查询点位」加载目录'} />
        ) : (
          <DataTable columns={columns} rows={points} rowKey={(row) => row.pointId} />
        )}
      </Card>
    </div>
  )
}
