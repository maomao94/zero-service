import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber } from '../lib/format'
import { POINT_TYPES, pointTypeLabel, PointType } from '../types'
import type { LatestItem } from '../types'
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

function flags(row: LatestItem): string {
  const record = row.record
  if (!record) return '-'
  const active = [
    record.ov ? 'OV' : '',
    record.bl ? 'BL' : '',
    record.sb ? 'SB' : '',
    record.nt ? 'NT' : '',
    record.iv ? 'IV' : '',
  ].filter(Boolean)
  return active.length > 0 ? active.join(' ') : '正常'
}

export function LivePage(props: Props) {
  const [pointType, setPointType] = useState(6)
  const [businessType, setBusinessType] = useState('')
  const [deviceId, setDeviceId] = useState('')
  const [pageSize, setPageSize] = useState(200)
  const [items, setItems] = useState<LatestItem[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  async function query(token = '') {
    setLoading(true)
    try {
      const res = await invoke<{ items: LatestItem[]; nextPageToken: string }>(props.settings, 'iecscope.queryLatest', {
        scope: {
          stationId: props.stationId || undefined,
          linkId: props.linkId || undefined,
          deviceIds: deviceId ? [deviceId] : undefined,
          businessTypes: businessType ? [businessType] : undefined,
        },
        pointType,
        pageSize,
        pageToken: token,
      })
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

  const columns: Column<LatestItem>[] = [
    { key: 'point', title: 'pointId', render: (row) => <code className="mono">{row.point.pointId}</code> },
    { key: 'station', title: '场站', render: (row) => row.point.stationId || '-' },
    { key: 'link', title: '装置', render: (row) => row.point.linkId || '-' },
    { key: 'device', title: '设备ID', render: (row) => row.point.deviceId || '-' },
    { key: 'deviceName', title: '设备名称', render: (row) => row.point.deviceName || '-' },
    { key: 'businessType', title: '业务类型', render: (row) => businessTypeLabel(row.point.businessType) },
    {
      key: 'value',
      title: '最新值',
      align: 'right',
      render: (row) =>
        row.found && row.record ? <b className="value">{formatNumber(row.record.value)}</b> : <span className="tag muted">无数据</span>,
    },
    {
      key: 'flags',
      title: '品质',
      render: (row) => {
        const text = flags(row)
        return <span className={text === '正常' ? 'tag ok' : text === '-' ? 'tag muted' : 'tag warn'}>{text}</span>
      },
    },
    { key: 'ts', title: '时间', render: (row) => row.record?.ts ?? '-' },
    { key: 'type', title: '类型', render: (row) => <span className="tag">{pointTypeLabel(row.point.pointType)}</span> },
  ]

  return (
    <div className="page">
      <Card
        title="实时快照"
        actions={
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '刷新快照'}
          </button>
        }
      >
        <div className="filters">
          <Field label="场站" hint="自动加载场站列表">
            <StationSelect settings={props.settings} value={props.stationId} onChange={props.onStationChange} onError={props.onError} />
          </Field>
          <Field label="装置" hint="随场站自动刷新">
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
          <Field label="点位类型">
            <select className="text-input" value={pointType} onChange={(event) => setPointType(Number(event.target.value))}>
              {POINT_TYPES.map((item: { value: PointType; label: string }) => (
                <option key={item.value} value={item.value}>
                  {item.label}
                </option>
              ))}
            </select>
          </Field>
          <Field label="每页条数" hint="默认 200，最大 1000">
            <input className="text-input" type="number" value={pageSize} onChange={(event) => setPageSize(Number(event.target.value))} />
          </Field>
        </div>
      </Card>
      <Card
        title={`快照结果（${items.length}）`}
        actions={
          nextToken ? (
            <button type="button" className="button ghost" onClick={() => void query(nextToken)} disabled={loading}>
              加载更多
            </button>
          ) : null
        }
      >
        {loading && items.length === 0 ? (
          <Loading />
        ) : items.length === 0 ? (
          <Empty text={loaded ? '没有匹配的快照' : '点击「刷新快照」加载数据'} />
        ) : (
          <DataTable columns={columns} rows={items} rowKey={(row) => row.point.pointId} />
        )}
      </Card>
    </div>
  )
}
