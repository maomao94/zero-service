import { useState } from 'react'
import { Button, Card, Col, Row, Select, Space, Table, Tag, message } from 'antd'
import { SwapOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointChange } from '../types'
import { PointType, PointValueType, pointTypeLabel, valueTypeLabel } from '../types'
import {
  StationSelect,
  LinkSelect,
  BusinessTypeSelect,
  DeviceSelect,
  PointSelect,
  PointTypeSelect,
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

interface ChangeQuerySnapshot {
  pointType: PointType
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
}

// 变位查询只支持离散状态类点位类型，与后端 supportsChangePointType 保持一致。
const CHANGE_POINT_TYPES = [
  PointType.SINGLE_POINT,
  PointType.DOUBLE_POINT,
  PointType.STEP_POSITION,
  PointType.BIT_STRING32,
  PointType.PACKED_SINGLE_POINT,
]

const DEFAULT_PAGE_SIZE = 100
const MAX_POINT_IDS = 200

function formatChangeValue(pointType: PointType | undefined, valueType: PointValueType, value: number): string {
  if (pointType === PointType.SINGLE_POINT || valueType === PointValueType.BOOL) {
    return value ? '1（合/动作）' : '0（分/未动作）'
  }
  if (pointType === PointType.DOUBLE_POINT) {
    const labels: Record<number, string> = { 0: '中间/不确定', 1: '开', 2: '合', 3: '不确定' }
    return `${value}（${labels[value] ?? '未知'}）`
  }
  return String(value)
}

export function ChangesPage(props: Props) {
  const [pointType, setPointType] = useState<PointType | undefined>(PointType.SINGLE_POINT)
  const [stationId, setStationId] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [pointIds, setPointIds] = useState<string[]>([])
  const [bindingHashes, setBindingHashes] = useState<string[]>([])
  const [startTime, setStartTime] = useState(() => dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(() => dayjs().endOf('day'))
  const [desc, setDesc] = useState(true)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  const pagers = useCursorQueries<PointChange, ChangeQuerySnapshot>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'queryChanges',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<{ changes?: PointChange[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.queryChanges',
        { ...params, pageToken: pageToken || undefined },
        { signal },
      )
      return { items: res.changes ?? [], nextPageToken: res.nextPageToken ?? '' }
    },
    onFirstPageSuccess: (_id, page) => {
      message.success(`加载了 ${page.items.length} 条变位记录`)
      props.onError('')
    },
    onError: (_id, error) => {
      const msg = describeError(error)
      props.onError(msg)
      message.error(msg)
    },
  })
  const pager = pagers.getPager('changes')

  function runQuery() {
    if (pointType === undefined) {
      message.error('请先选择点位类型')
      return
    }
    if (!startTime.isBefore(endTime)) {
      message.error('开始时间必须早于结束时间')
      return
    }
    const hashErr = bindingHashError(bindingHashes)
    if (hashErr) {
      message.error(hashErr)
      return
    }
    pagers.run('changes', {
      pointType,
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
    })
  }

  const columns: ColumnsType<PointChange> = [
    {
      title: '变位时间',
      dataIndex: 'ts',
      key: 'ts',
      width: 200,
      fixed: 'left',
      render: (value?: string) => value || '-',
    },
    {
      title: '上一次时间',
      dataIndex: 'prevTs',
      key: 'prevTs',
      width: 200,
      render: (value?: string) => value || '-',
    },
    {
      title: '点位名称',
      dataIndex: 'pointName',
      key: 'pointName',
      width: 200,
      fixed: 'left',
      render: (value?: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '-'),
    },
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 380,
      fixed: 'left',
      render: (value?: string, record?: PointChange) => (value || record?.relationBindingHash || record?.tsdbBindingHash ? <PointIdentity pointId={value} relationBindingHash={record?.relationBindingHash} tsdbBindingHash={record?.tsdbBindingHash} /> : '-'),
    },
    {
      title: '前值',
      dataIndex: 'prevValue',
      key: 'prevValue',
      width: 140,
      render: (value: number, record) => formatChangeValue(pointType, record.valueType, Number(value)),
    },
    {
      title: '新值',
      dataIndex: 'value',
      key: 'value',
      width: 140,
      render: (value: number, record) => (
        <Tag color="processing" style={{ marginInlineEnd: 0 }}>
          {formatChangeValue(pointType, record.valueType, Number(value))}
        </Tag>
      ),
    },
    {
      title: '值类型',
      dataIndex: 'valueType',
      key: 'valueType',
      width: 90,
      render: (value?: number) => valueTypeLabel(value),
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
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 160,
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
      width: 110,
      align: 'right',
    },
    {
      title: '点位类型',
      key: 'pointType',
      width: 130,
      render: () => pointTypeLabel(pointType),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 20 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>变位查询</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          按离散状态点位类型查询时间窗内主值发生变化的记录（旧值 → 新值）；窗内每个点位的首条记录只作基线不返回。
        </p>
      </div>

      <Card size="small" style={{ marginBottom: 16 }}>
        <div className="filter-stack">
          <Row gutter={[16, 16]} align="bottom">
            <Col {...FILTER_COL}>
              <FilterField label="点位类型" required>
                <PointTypeSelect
                  value={pointType}
                  onChange={(value) => {
                    setPointType(value as PointType | undefined)
                    setPointIds([])
                  }}
                  types={CHANGE_POINT_TYPES}
                  placeholder="选择离散状态类型"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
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
              <FilterField label="业务类型">
                <BusinessTypeSelect
                  settings={props.settings}
                  value={businessType}
                  onChange={(value) => {
                    setBusinessType(typeof value === 'string' ? value : '')
                    setPointIds([])
                  }}
                  placeholder="按业务类型筛选"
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
              <FilterField label="点位" hint="最多 200 个；不选则查该类型全部">
                <PointSelect
                  settings={props.settings}
                  stationId={stationId}
                  linkIds={linkIds}
                  deviceIds={deviceIds}
                  businessType={businessType || undefined}
                  pointTypes={pointType === undefined ? undefined : [pointType]}
                  mode="multiple"
                  maxCount={MAX_POINT_IDS}
                  value={pointIds}
                  onChange={(value) => setPointIds((Array.isArray(value) ? value : value ? [value] : []).slice(0, MAX_POINT_IDS))}
                  placeholder={pointType === undefined ? '先选择点位类型' : '不选则查询该类型全部点位'}
                  style={{ width: '100%' }}
                  disabled={pointType === undefined}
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
          <Button type="primary" icon={<SwapOutlined />} onClick={runQuery} loading={pager.loading}>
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
            onChangePage={(targetPage) => pagers.goTo('changes', targetPage)}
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
          locale={{ emptyText: '选择离散状态点位类型与时间范围后点击「查询」' }}
          scroll={{ x: 2100 }}
          size="small"
        />
      </Card>
    </div>
  )
}
