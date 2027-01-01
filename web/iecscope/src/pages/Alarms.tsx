import { useState } from 'react'
import { Button, Card, Col, Descriptions, Modal, Row, Select, Space, Table, Tag, Tooltip, message } from 'antd'
import { AlertOutlined, CopyOutlined, EyeOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { AlarmEvent } from '../types'
import { alarmTypeOptions, pointTypeLabel } from '../types'
import { AlarmFilters, alarmPointTypes, type AlarmCriteria } from '../components/AlarmFilters'
import {
  StationSelect,
  LinkSelect,
  BusinessTypeSelect,
  DeviceSelect,
  PointSelect,
  EllipsisText,
  PointIdentity,
  ColumnTitle,
  ResizableTitle,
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
import { useCotDict } from '../hooks/useCotDict'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { copyText } from '../lib/clipboard'
import { displayUnassigned, formatDetailForDisplay } from '../lib/format'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

interface AlarmQuerySnapshot extends AlarmCriteria {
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
  msgIds?: string[]
}

const DEFAULT_PAGE_SIZE = 100
const MAX_POINT_IDS = 200
const MAX_MSG_IDS = 200
const TABLE_COMPONENTS = { header: { cell: ResizableTitle } }

const boolLabel = (value?: boolean) => (value ? '是' : '否')
const normalizeMsgIdList = (values: string[]) => Array.from(new Set(values.map((value) => value.trim()).filter(Boolean)))

export function AlarmsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [pointIds, setPointIds] = useState<string[]>([])
  const [bindingHashes, setBindingHashes] = useState<string[]>([])
  const [msgIds, setMsgIds] = useState<string[]>([])
  const [startTime, setStartTime] = useState(() => dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(() => dayjs().endOf('day'))
  const [desc, setDesc] = useState(true)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [criteria, setCriteria] = useState<AlarmCriteria>({})
  const [selected, setSelected] = useState<AlarmEvent | null>(null)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)
  const { cotLabel } = useCotDict(props.settings, props.onError)
  const { withResizableColumns } = useResizableColumns()

  const pagers = useCursorQueries<AlarmEvent, AlarmQuerySnapshot>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'queryAlarmEvents',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<{ events?: AlarmEvent[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.queryAlarmEvents',
        { ...params, pageToken: pageToken || undefined },
        { signal },
      )
      return { items: res.events ?? [], nextPageToken: res.nextPageToken ?? '' }
    },
    onFirstPageSuccess: (_id, page) => {
      message.success(`加载了 ${page.items.length} 条告警事件`)
      props.onError('')
    },
    onError: (_id, error) => {
      const msg = describeError(error)
      props.onError(msg)
      message.error(msg)
    },
  })
  const pager = pagers.getPager('alarms')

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
    const normalizedMsgIds = normalizeMsgIdList(msgIds)
    if (normalizedMsgIds.length > MAX_MSG_IDS) {
      message.error(`消息ID最多 ${MAX_MSG_IDS} 个`)
      return
    }
    pagers.run('alarms', {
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
      ...criteria,
      msgIds: normalizedMsgIds.length > 0 ? normalizedMsgIds : undefined,
    })
  }

  const columns: ColumnsType<AlarmEvent> = [
    {
      title: '事件时间',
      dataIndex: 'ts',
      key: 'ts',
      width: 240,
      fixed: 'left',
      render: (value?: string) => value ? <span style={{ whiteSpace: 'nowrap' }}>{value}</span> : '-',
    },
    {
      title: '告警值',
      dataIndex: 'ioaValue',
      key: 'ioaValue',
      width: 130,
      fixed: 'left',
      render: (value: number) => <Tag color="red">{value ?? 0}</Tag>,
    },
    {
      title: '点位名称',
      dataIndex: 'pointName',
      key: 'pointName',
      width: 220,
      fixed: 'left',
      render: (value?: string) => (value ? <EllipsisText text={value} label="点位名称" /> : '-'),
    },
    { title: '点位类型', dataIndex: 'pointType', width: 155, render: pointTypeLabel },
    { title: '告警类型', dataIndex: 'alarmType', width: 115, render: (value: string) => alarmTypeOptions.find((item) => item.value === value)?.label ?? value },
    { title: '阈值', dataIndex: 'threshold', width: 100, render: (value?: number) => value ?? '-' },
    { title: '规则编码', dataIndex: 'ruleCode', width: 260 },
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 380,
      render: (value?: string, record?: AlarmEvent) => (value || record?.relationBindingHash || record?.tsdbBindingHash ? <PointIdentity pointId={value} relationBindingHash={record?.relationBindingHash} tsdbBindingHash={record?.tsdbBindingHash} /> : '-'),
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
      title: <ColumnTitle label="品质字" field="qds" />,
      dataIndex: 'qds',
      key: 'qds',
      width: 100,
      align: 'right',
      render: (value?: number) => (value === undefined || value === null ? '-' : value),
    },
    {
      title: <ColumnTitle label="品质描述" field="qdsDesc" />,
      dataIndex: 'qdsDesc',
      key: 'qdsDesc',
      width: 200,
      render: (value?: string) => (value ? <EllipsisText text={value} label="品质描述" /> : '-'),
    },
    {
      title: <ColumnTitle label="溢出" field="ov" />,
      dataIndex: 'ov',
      key: 'ov',
      width: 90,
      render: (value?: boolean) => boolLabel(value),
    },
    {
      title: <ColumnTitle label="闭锁" field="bl" />,
      dataIndex: 'bl',
      key: 'bl',
      width: 90,
      render: (value?: boolean) => boolLabel(value),
    },
    {
      title: <ColumnTitle label="取代" field="sb" />,
      dataIndex: 'sb',
      key: 'sb',
      width: 90,
      render: (value?: boolean) => boolLabel(value),
    },
    {
      title: <ColumnTitle label="非当前值" field="nt" />,
      dataIndex: 'nt',
      key: 'nt',
      width: 100,
      render: (value?: boolean) => boolLabel(value),
    },
    {
      title: <ColumnTitle label="无效" field="iv" />,
      dataIndex: 'iv',
      key: 'iv',
      width: 90,
      render: (value?: boolean) => boolLabel(value),
    },
    {
      title: <ColumnTitle label="传送原因" field="cot" />,
      dataIndex: 'cot',
      key: 'cot',
      width: 160,
      render: (value?: number) => {
        if (value === undefined || value === null) return '-'
        return `${value} ${cotLabel(value)}`
      },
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
      title: '操作',
      key: 'action',
      width: 96,
      fixed: 'right',
      render: (_, record) => (
        <Space size={4}>
          <Tooltip title="查看详情">
            <Button
              type="text"
              aria-label="详情"
              size="small"
              icon={<EyeOutlined />}
              onClick={() => setSelected(record)}
            />
          </Tooltip>
          <Tooltip title="复制 bodyRaw">
            <Button
              type="text"
              aria-label="复制 bodyRaw"
              size="small"
              icon={<CopyOutlined />}
              disabled={!record.bodyRaw}
              onClick={() => void copyText(record.bodyRaw, 'bodyRaw')}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  const { columns: resizableColumns, totalWidth } = withResizableColumns(columns)

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 20 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>告警管理</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          单点信号、双点异常及短浮点越限事件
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
                <BusinessTypeSelect
                  settings={props.settings}
                  allowClear
                  value={businessType}
                  onChange={(value) => {
                    setBusinessType(typeof value === 'string' ? value : '')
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
              <FilterField label="点位" hint="最多 200 个">
                <PointSelect
                  settings={props.settings}
                  stationId={stationId}
                  linkIds={linkIds}
                  deviceIds={deviceIds}
                  businessType={businessType || undefined}
                  pointTypes={alarmPointTypes(criteria)}
                  mode="multiple"
                  maxCount={MAX_POINT_IDS}
                  value={pointIds}
                  onChange={(value) => setPointIds((Array.isArray(value) ? value : value ? [value] : []).slice(0, MAX_POINT_IDS))}
                  placeholder="不选则查询全部告警点位"
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <AlarmFilters value={criteria} onChange={setCriteria} onPointTypeChange={() => setPointIds([])} />
            <Col {...FILTER_COL_WIDE}>
              <FilterField label="绑定指纹" hint={`最多 ${MAX_BINDING_HASHES} 个；按 tag_binding_hash 精确匹配`}>
                <BindingHashSelect
                  value={bindingHashes}
                  onChange={setBindingHashes}
                  style={{ width: '100%' }}
                />
              </FilterField>
            </Col>
            <Col {...FILTER_COL_WIDE}>
              <FilterField label="消息ID" hint={`最多 ${MAX_MSG_IDS} 个；按 msg_id 精确匹配`}>
                <Select
                  mode="tags"
                  allowClear
                  showArrow={false}
                  value={msgIds}
                  tokenSeparators={[',', '，', ' ', '\n', '\t']}
                  onChange={(values: string[]) => {
                    const normalized = normalizeMsgIdList(values)
                    if (normalized.length > MAX_MSG_IDS) {
                      message.warning(`消息ID最多 ${MAX_MSG_IDS} 个，已保留前 ${MAX_MSG_IDS} 个`)
                    }
                    setMsgIds(normalized.slice(0, MAX_MSG_IDS))
                  }}
                  placeholder="输入或粘贴消息ID，回车添加，可多选"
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
            onChangePage={(targetPage) => pagers.goTo('alarms', targetPage)}
            onPageSizeChange={(size) => setPageSize(size)}
          />
        </Space>
      </Card>

      <Card>
        <Table
          className="fixed-left-table"
          components={TABLE_COMPONENTS}
          columns={resizableColumns}
          dataSource={pager.items}
          rowKey={(record) => `${record.tsdbBindingHash}-${record.ts}-${record.ruleCode}`}
          loading={pager.loading}
          pagination={false}
          locale={{ emptyText: '选择时间范围后点击「查询」' }}
          scroll={{ x: totalWidth }}
          size="small"
        />
      </Card>

      {/* 详情弹窗 */}
      <Modal
        title="告警详情"
        open={!!selected}
        onCancel={() => setSelected(null)}
        footer={null}
        width={900}
      >
        {selected && (
          <div>
            <Descriptions size="small" column={{ xs: 1, sm: 2, md: 2 }} style={{ marginBottom: 20 }} items={[
              { key: 'point', label: '点位', children: selected.pointName || selected.pointId },
              { key: 'ts', label: '事件时间', children: selected.ts },
              { key: 'value', label: '告警值', children: <strong>{selected.ioaValue ?? 0}</strong> },
              { key: 'threshold', label: '阈值', children: selected.threshold ?? '无' },
              { key: 'rule', label: '规则编码', children: selected.ruleCode },
              { key: 'cot', label: '传送原因', children: cotLabel(selected.cot) },
            ]} />
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8 }}>
              <h4 style={{ margin: 0 }}>记录内容</h4>
              <Space size={8}>
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  disabled={!selected.bodyRaw}
                  onClick={() => void copyText(selected.bodyRaw, 'bodyRaw')}
                >
                  复制 bodyRaw
                </Button>
                <Button
                  size="small"
                  type="primary"
                  icon={<CopyOutlined />}
                  onClick={() => void copyText(JSON.stringify(formatDetailForDisplay(selected), null, 2), '记录详情 JSON')}
                >
                  复制 JSON
                </Button>
              </Space>
            </div>
            <pre style={{ background: 'var(--bg-hover)', padding: '16px', borderRadius: '4px', overflow: 'auto', maxHeight: '600px', margin: 0 }}>
              {JSON.stringify(formatDetailForDisplay(selected), null, 2)}
            </pre>
          </div>
        )}
      </Modal>
    </div>
  )
}
