import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { pointTypeLabel, PointType } from '../types'
import { POINT_TYPES } from '../types'
import type { PointItem } from '../types'
import { Card, DataTable, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'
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

export function PointsPage(props: Props) {
  const [pointType, setPointType] = useState(0)
  const [businessType, setBusinessType] = useState('')
  const [deviceId, setDeviceId] = useState('')
  const [points, setPoints] = useState<PointItem[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  async function query(token = '') {
    setLoading(true)
    try {
      const res = await invoke<{ points: PointItem[]; nextPageToken: string }>(props.settings, 'iecscope.listPoints', {
        scope: {
          stationId: props.stationId || undefined,
          linkId: props.linkId || undefined,
          deviceIds: deviceId ? [deviceId] : undefined,
          businessTypes: businessType ? [businessType] : undefined,
        },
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
    { key: 'station', title: '场站', render: (row) => row.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.linkId || '-' },
    { key: 'device', title: '设备ID', render: (row) => row.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.deviceName || '-' },
    { key: 'businessType', title: '业务类型', render: (row) => businessTypeLabel(row.businessType) },
    { key: 'type', title: '点位类型', render: (row) => <span className="tag">{pointTypeLabel(row.pointType)}</span> },
    { key: 'coa', title: 'COA', align: 'right', render: (row) => row.coa },
    { key: 'ioa', title: 'IOA', align: 'right', render: (row) => row.ioa },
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
        title={`时序点位目录（${points.length}）`}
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
