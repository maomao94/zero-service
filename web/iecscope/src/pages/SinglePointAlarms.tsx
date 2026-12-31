import { useState } from 'react'
import { Button, Card, Col, Row, Select, Space, Table, Tag, message } from 'antd'
import { AlertOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { SinglePointAlarmEvent } from '../types'
import { PointType, qualityLabel } from '../types'
import {
  StationSelect,
  LinkSelect,
  AlarmBusinessTypeSelect,
  DeviceSelect,
  PointSelect,
  EllipsisText,
  PointIdentity,
  TimeRangePicker,
  CursorPagination,
  FilterField,
  BindingHashSelect,
  MAX_BINDING_HASHES,
  bindingHashError,
  FILTER_COL,
  FILTER_COL_WIDE,
  FILTER_COL_FULL,
} from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { displayUnassigned } from '../lib/format'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

interface SinglePointAlarmQuerySnapshot {
  scope: {
    stationId?: string
    linkIds?: string[]
    pointIds?: string[]
    deviceIds?: string[]
    businessTypes?: string[]
    bindingHashes?: string[]
  }
  startTime: string
  endTime: string
  pageSize: number
  desc: boolean
  ioaValue?: boolean
}

const DEFAULT_PAGE_SIZE = 100
const MAX_POINT_IDS = 200

const COT_LABELS: Record<number, string> = {
  1: '周期/循环',
  2: '背景扫描',
  3: '突发/自发',
  4: '初始化',
  5: '请求/被请求',
  6: '激活',
  7: '激活确认',
  8: '停止激活',
  9: '停止激活确认',
  10: '激活终止',
  20: '响应站召唤',
}

export function SinglePointAlarmsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('alarm')
  const [pointIds, setPointIds] = useState<string[]>([])
  const [bindingHashes, setBindingHashes] = useState<string[]>([])
  const [startTime, setStartTime] = useState(() => dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(() => dayjs().endOf('day'))
  const [desc, setDesc] = useState(true)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [valueFilter, setValueFilter] = useState<'all' | 'action' | 'recover'>('all')
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  const pagers = useCursorQueries<SinglePointAlarmEvent, SinglePointAlarmQuerySnapshot>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'querySinglePointAlarmEvents',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<{ events?: SinglePointAlarmEvent[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.querySinglePointAlarmEvents',
        { ...params, pageToken: pageToken || undefined },
        { signal },
      )
      return { items: res.events ?? [], nextPageToken: res.nextPageToken ?? '' }
    },
    onFirstPageSuccess: (_id, page) => {
      message.success(`加载了 ${page.items.length} 条单点告警事件`)
      props.onError('')
    },
    onError: (_id, error) => {
      const msg = describeError(error)
      props.onError(msg)
      message.error(msg)
    },
  })
  const pager = pagers.getPager('singlePointAlarms')

  function runQuery() {
    if (!startTime.isBefore(endTime)) {
      message.error('开始时间必须早于结束时间')
      return
    }
    const hashErr = bindingHashError(bindingHashes)
    if (hashErr) {
      message.error(hashErr)
      return
    }
    let ioaValue: boolean | undefined
    if (valueFilter === 'action') ioaValue = true
    if (valueFilter === 'recover') ioaValue = false
    pagers.run('singlePointAlarms', {
      scope: {
        stationId: stationId || undefined,
        linkIds: linkIds.length > 0 ? linkIds : undefined,
        deviceIds: deviceIds.length > 0 ? deviceIds : undefined,
        businessTypes: businessType ? [businessType] : undefined,
        pointIds: pointIds.length > 0 ? pointIds : undefined,
        bindingHashes: bindingHashes.length > 0 ? bindingHashes : undefined,
      },
      startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
      endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
      pageSize,
      desc,
      ioaValue,
    })
  }

  const columns: ColumnsType<SinglePointAlarmEvent> = [
    {
      title: '事件时间',
      dataIndex: 'ts',
      key: 'ts',
      width: 240,
      fixed: 'left',
      render: (value?: string) => value ? <span style={{ whiteSpace: 'nowrap' }}>{value}</span> : '-',
    },
    {
      title: '消息ID',
      dataIndex: 'msgId',
      key: 'msgId',
      width: 220,
      render: (value?: string) => (value ? <EllipsisText text={value} label="消息ID" /> : '-'),
    },
    {
      title: '追踪ID',
      dataIndex: 'traceId',
      key: 'traceId',
      width: 220,
      render: (value?: string) => (value ? <EllipsisText text={value} label="追踪ID" /> : '-'),
    },
    {
      title: '告警值',
      dataIndex: 'ioaValue',
      key: 'ioaValue',
      width: 130,
      fixed: 'left',
      render: (value?: boolean) => (
        <Tag color={value ? 'red' : 'green'} style={{ marginInlineEnd: 0 }}>
          {value ? '1（动作/合）' : '0（复归/分）'}
        </Tag>
      ),
    },
    {
      title: '点位名称',
      dataIndex: 'pointName',
      key: 'pointName',
      width: 220,
      fixed: 'left',
      render: (value?: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '-'),
    },
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 380,
      render: (value?: string, record?: SinglePointAlarmEvent) => (value || record?.relationBindingHash || record?.tsdbBindingHash ? <PointIdentity pointId={value} relationBindingHash={record?.relationBindingHash} tsdbBindingHash={record?.tsdbBindingHash} /> : '-'),
    },
    {
      title: '场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 110,
      render: (value?: string) => value || '-',
    },
    {
      title: '链路',
      dataIndex: 'linkId',
      key: 'linkId',
      width: 180,
      render: (value?: string) => (value ? <EllipsisText text={value} label="链路" /> : '-'),
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 180,
      render: (value?: string) => (value ? <EllipsisText text={value} label="设备名称" /> : '-'),
    },
    {
      title: '设备类型',
      dataIndex: 'deviceType',
      key: 'deviceType',
      width: 140,
      render: (value?: string) => value || '-',
    },
    {
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 170,
      render: (value?: string) => displayUnassigned(value),
    },
    {
      title: '业务类型',
      dataIndex: 'businessType',
      key: 'businessType',
      width: 120,
      render: (value?: string) => businessTypeLabel(value),
    },
    {
      title: '公共地址',
      dataIndex: 'coa',
      key: 'coa',
      width: 90,
      align: 'right',
    },
    {
      title: '信息对象地址',
      dataIndex: 'ioa',
      key: 'ioa',
      width: 120,
      align: 'right',
    },
    {
      title: '品质描述字',
      dataIndex: 'qds',
      key: 'qds',
      width: 140,
      render: (value: number | undefined, record?: SinglePointAlarmEvent) => {
        if (value === undefined || value === null) return '-'
        const label = qualityLabel(
          value,
          Boolean(record?.ov),
          Boolean(record?.bl),
          Boolean(record?.sb),
          Boolean(record?.nt),
          Boolean(record?.iv),
        )
        return <span title={record?.qdsDesc || `QDS=${value}`}>{label}</span>
      },
    },
    {
      title: '传送原因',
      dataIndex: 'cot',
      key: 'cot',
      width: 160,
      render: (value?: number) => {
        const code = Number(value) || 0
        const label = COT_LABELS[code]
        return label ? `${code}（${label}）` : String(code)
      },
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 20 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>单点告警管理</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          查询告警事件超表中业务类型为 alarm 且传送原因为突发（cot=3）的单点告警事件，展示动作（1/合）与复归（0/分）事件；按 (ts, binding_hash) 游标分页翻页。
        </p>
      </div>

      <Card size="small" style={{ marginBottom: 16 }}>
        <div className="filter-stack">
          <Row gutter={[16, 16]} align="bottom">
            <Col {...FILTER_COL}>
              <FilterField label="场站">
                <StationSelect
                  settings={props.settings}
                  value={stationId}
                  onChange={(value) => {
                    setStationId(value || '')
                    setLinkIds([])
                    setDeviceIds([])
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="链路">
                <LinkSelect
                  settings={props.settings}
                  stationId={stationId}
                  mode="multiple"
                  value={linkIds}
                  onChange={(value) => {
                    setLinkIds(Array.isArray(value) ? value : value ? [value] : [])
                    setDeviceIds([])
                    setPointIds([])
                  }}
                  placeholder="选择链路（可多选）"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="告警业务类型">
                <AlarmBusinessTypeSelect
                  value={businessType}
                  onChange={(value) => {
                    setBusinessType(value)
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="设备">
                <DeviceSelect
                  settings={props.settings}
                  stationId={stationId}
                  linkIds={linkIds}
                  value={deviceIds}
                  onChange={(value) => {
                    setDeviceIds(Array.isArray(value) ? value : value ? [value] : [])
                    setPointIds([])
                  }}
                  mode="multiple"
                  placeholder="选择设备（可多选）"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_WIDE}>
              <FilterField label="点位" hint="最多 200 个；仅单点告警点位">
                <PointSelect
                  settings={props.settings}
                  stationId={stationId}
                  linkIds={linkIds}
                  deviceIds={deviceIds}
                  businessType={businessType || undefined}
                  pointTypes={[PointType.SINGLE_POINT]}
                  mode="multiple"
                  maxCount={MAX_POINT_IDS}
                  value={pointIds}
                  onChange={(value) => setPointIds((Array.isArray(value) ? value : value ? [value] : []).slice(0, MAX_POINT_IDS))}
                  placeholder="不选则查询全部单点告警点位"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL}>
              <FilterField label="告警值">
                <Select
                  value={valueFilter}
                  onChange={setValueFilter}
                  style={{ width: '100%' }}
                  options={[
                    { label: '全部', value: 'all' },
                    { label: '是（动作/合）', value: 'action' },
                    { label: '否（复归/分）', value: 'recover' },
                  ]}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_WIDE}>
              <FilterField label="绑定指纹" hint={`最多 ${MAX_BINDING_HASHES} 个；按 tag_binding_hash 精确匹配`}>
                <BindingHashSelect
                  value={bindingHashes}
                  onChange={setBindingHashes}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_FULL}>
              <TimeRangePicker start={startTime} end={endTime} onChange={(start, end) => { setStartTime(start); setEndTime(end) }} />
            </Col>
          </Row>
        </div>
      </Card>

      <Card size="small" style={{ marginBottom: 16 }}>
        <Space wrap>
          <Button type="primary" icon={<AlertOutlined />} onClick={runQuery} loading={pager.loading}>
            查询
          </Button>
          <Select
            value={desc ? 'desc' : 'asc'}
            onChange={(value) => setDesc(value === 'desc')}
            style={{ width: 100 }}
            options={[
              { label: '降序', value: 'desc' },
              { label: '升序', value: 'asc' },
            ]}
          />
          <CursorPagination
            page={pager.page}
            pageSize={pageSize}
            hasNext={pager.hasNext}
            currentCount={pager.items.length}
            loading={pager.loading}
            onChangePage={(targetPage) => pagers.goTo('singlePointAlarms', targetPage)}
            onPageSizeChange={(size) => setPageSize(size)}
          />
        </Space>
      </Card>

      <Card>
        <Table
          columns={columns}
          dataSource={pager.items}
          rowKey={(record, index) => `${record.pointId}-${record.ts}-${index}`}
          loading={pager.loading}
          pagination={false}
          locale={{ emptyText: '选择时间范围后点击「查询」' }}
          scroll={{ x: 2300 }}
          size="small"
        />
      </Card>
    </div>
  )
}
