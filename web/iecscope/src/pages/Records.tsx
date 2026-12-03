import { useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber, hoursAgoGateway, nowGatewayTime, toGatewayTime } from '../lib/format'
import type { PointRecord } from '../types'
import { Card, DataTable, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'
import { PointSelect } from '../components/PointSelect'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function RecordsPage(props: Props) {
  const [pointId, setPointId] = useState('')
  const [pointType, setPointType] = useState(6)
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [startTime, setStartTime] = useState(hoursAgoGateway(1))
  const [endTime, setEndTime] = useState(nowGatewayTime())
  const [desc, setDesc] = useState(true)
  const [includeBodyRaw, setIncludeBodyRaw] = useState(false)
  const [records, setRecords] = useState<PointRecord[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [loaded, setLoaded] = useState(false)
  const [selected, setSelected] = useState<PointRecord | null>(null)

  async function query(token = '') {
    if (!pointId) {
      props.onError('请先选择点位')
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ records: PointRecord[]; nextPageToken: string }>(props.settings, 'iecscope.queryRecords', {
        pointId,
        startTime: toGatewayTime(startTime),
        endTime: toGatewayTime(endTime),
        pageSize: 200,
        pageToken: token,
        desc,
        includeBodyRaw,
      })
      setRecords((prev) => (token ? [...prev, ...(res.records ?? [])] : res.records ?? []))
      setNextToken(res.nextPageToken ?? '')
      setLoaded(true)
      props.onError('')
    } catch (error) {
      props.onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const columns: Column<PointRecord>[] = [
    { key: 'ts', title: '时间', render: (row) => row.ts },
    { key: 'value', title: '值', align: 'right', render: (row) => <b className="value">{formatNumber(row.value)}</b> },
    {
      key: 'flags',
      title: '品质',
      render: (row) => {
        const flags = [row.ov ? 'OV' : '', row.bl ? 'BL' : '', row.sb ? 'SB' : '', row.nt ? 'NT' : '', row.iv ? 'IV' : '']
          .filter(Boolean)
          .join(' ')
        return <span className={flags ? 'tag warn' : 'tag ok'}>{flags || '正常'}</span>
      },
    },
    { key: 'qds', title: 'QDS', align: 'right', render: (row) => row.qds },
    { key: 'asdu', title: 'ASDU', render: (row) => row.asdu || '-' },
    { key: 'bodyTime', title: '时标', render: (row) => row.bodyTime || '-' },
    {
      key: 'op',
      title: '',
      align: 'right',
      render: (row) => (
        <button type="button" className="button ghost small" onClick={() => setSelected(row)}>
          详情
        </button>
      ),
    },
  ]

  return (
    <div className="page">
      <Card title="原始记录">
        <PointSelect
          settings={props.settings}
          pointType={pointType}
          onPointTypeChange={setPointType}
          value={pointId}
          onChange={setPointId}
          stationId={stationId}
          linkId={linkId}
          onStationChange={setStationId}
          onLinkChange={setLinkId}
          onError={props.onError}
        />
        <div className="filters">
          <Field label="开始时间">
            <input className="text-input" type="datetime-local" value={startTime} onChange={(event) => setStartTime(event.target.value)} />
          </Field>
          <Field label="结束时间">
            <input className="text-input" type="datetime-local" value={endTime} onChange={(event) => setEndTime(event.target.value)} />
          </Field>
          <Field label="排序">
            <select className="text-input" value={desc ? 'desc' : 'asc'} onChange={(event) => setDesc(event.target.value === 'desc')}>
              <option value="desc">时间倒序</option>
              <option value="asc">时间正序</option>
            </select>
          </Field>
          <Field label="协议 body">
            <select className="text-input" value={includeBodyRaw ? 'on' : 'off'} onChange={(event) => setIncludeBodyRaw(event.target.value === 'on')}>
              <option value="off">不返回</option>
              <option value="on">返回 bodyRaw</option>
            </select>
          </Field>
        </div>
        <div className="form-actions">
          <button type="button" className="button primary" onClick={() => void query()} disabled={loading}>
            {loading ? '查询中…' : '查询记录'}
          </button>
          {nextToken && (
            <button type="button" className="button ghost" onClick={() => void query(nextToken)} disabled={loading}>
              加载更多
            </button>
          )}
        </div>
      </Card>
      <Card title={`记录（${records.length}）`}>
        {loading && records.length === 0 ? (
          <Loading />
        ) : records.length === 0 ? (
          <Empty text={loaded ? '该时间范围内没有记录' : '选择点位后查询原始记录'} />
        ) : (
          <DataTable columns={columns} rows={records} rowKey={(row, index) => `${row.ts}-${index}`} />
        )}
      </Card>
      {selected && (
        <Card title="记录详情" actions={<button type="button" className="button ghost small" onClick={() => setSelected(null)}>关闭</button>}>
          <pre className="json-block">{JSON.stringify(selected, null, 2)}</pre>
        </Card>
      )}
    </div>
  )
}
