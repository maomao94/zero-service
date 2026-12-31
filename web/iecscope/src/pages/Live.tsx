import { useState } from 'react'
import { Card, Col, Row, Tabs, Table, Button, Space, Modal, message, Tag, Badge, Tooltip, Checkbox } from 'antd'
import { ThunderboltOutlined, CloseOutlined, CopyOutlined, EyeOutlined, PlusOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LatestItem } from '../types'
import type { BodyFieldDef } from '../types'
import { PointType, BODY_FIELDS, getBodyKey, getBodyFieldValue, pointTypeLabel, pointTypeColor } from '../types'
import {
  StationSelect,
  LinkSelect,
  DeviceSelect,
  PointSelect,
  BusinessTypeSelect,
  PointTypeSelect,
  EllipsisText,
  PointIdentity,
  ColumnTitle,
  ResizableTitle,
  CursorPagination,
  FilterField,
  BindingHashSelect,
  MAX_BINDING_HASHES,
  bindingHashError,
  FILTER_COL,
  FILTER_COL_WIDE,
} from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { useCotDict } from '../hooks/useCotDict'
import { displayUnassigned, formatDetailForDisplay, UNASSIGNED_CODE } from '../lib/format'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { useAsduDict } from '../hooks/useAsduDict'
import { copyText } from '../lib/clipboard'
import { checkPointAddress } from '../lib/pointAddress'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

interface TabData {
  pageSize: number
  // 查询条件（每个 Tab 独立）
  // 点位类型必选：后端按类型直接定位超表与主值列。
  pointType?: PointType
  stationId: string
  linkIds: string[]
  // 过滤条件草稿
  pointIds: string[]
  deviceIds: string[]
  businessTypes: string[]
  bindingHashes: string[]
  // 勾选后仅查询未绑定设备的点位，与设备多选互斥。
  onlyUnboundDevice: boolean
}

interface LatestQuerySnapshot {
  scope: {
    stationId?: string
    linkIds?: string[]
    pointIds?: string[]
    deviceIds?: string[]
    businessTypes?: string[]
    bindingHashes?: string[]
  }
  pointType: PointType
  pageSize: number
}

interface TabInfo {
  id: string
  createTime: number
}

const DEFAULT_PAGE_SIZE = 50
const MAX_POINT_IDS = 200
const TABLE_COMPONENTS = { header: { cell: ResizableTitle } }

interface LatestTagMismatch {
  label: string
  relation: string
  tsdb: string
}

const normalizeTagValue = (value: unknown, unassigned = false): string => {
  const text = value === undefined || value === null ? '' : String(value)
  if (!unassigned) return text
  return !text || text === UNASSIGNED_CODE ? UNASSIGNED_CODE : text
}

// 比较关系库点位映射与最新记录携带的时序库标签，定位已漂移的 tag。
function getLatestTagMismatches(item: LatestItem): LatestTagMismatch[] {
  if (!item.record) return []
  const record = item.record
  const point = item.point
  const pairs: Array<{ label: string; relation: unknown; tsdb: unknown; unassigned?: boolean }> = [
    { label: '场站', relation: point.stationId, tsdb: record.stationId },
    { label: '链路', relation: point.linkId, tsdb: record.linkId },
    { label: '设备ID', relation: point.deviceId, tsdb: record.deviceId, unassigned: true },
    { label: '业务类型', relation: point.businessType, tsdb: record.businessType, unassigned: true },
  ]
  const mismatches: LatestTagMismatch[] = []
  // coa/ioa 已改由关系库映射回填，改校验关系库地址与 point_id（时序库 tag_point_id）编码是否一致。
  const addressCheck = checkPointAddress(point.pointId, point.coa, point.ioa)
  if (addressCheck.invalidFormat) {
    mismatches.push({
      label: '点位地址',
      relation: `COA ${point.coa ?? '-'} / IOA ${point.ioa ?? '-'}`,
      tsdb: `点位ID 格式异常：${point.pointId}`,
    })
  } else if (addressCheck.mismatch) {
    mismatches.push({
      label: '点位地址',
      relation: `COA ${addressCheck.relationCoa} / IOA ${addressCheck.relationIoa}`,
      tsdb: `点位ID 中 COA ${addressCheck.parsed?.coa} / IOA ${addressCheck.parsed?.ioa}`,
    })
  }
  for (const pair of pairs) {
    const relation = normalizeTagValue(pair.relation, pair.unassigned)
    const tsdb = normalizeTagValue(pair.tsdb, pair.unassigned)
    if (relation !== tsdb) {
      mismatches.push({
        label: pair.label,
        relation: pair.unassigned ? displayUnassigned(relation) : (relation || '-'),
        tsdb: pair.unassigned ? displayUnassigned(tsdb) : (tsdb || '-'),
      })
    }
  }
  return mismatches
}

export function LivePage(props: Props) {
  const [activeTabs, setActiveTabs] = useState<TabInfo[]>([])
  const [activeKey, setActiveKey] = useState<string>('')
  const [tabData, setTabData] = useState<Map<string, TabData>>(new Map())
  const [selected, setSelected] = useState<LatestItem | null>(null)
  const { cotLabel } = useCotDict(props.settings, props.onError)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)
  const { asduLabel } = useAsduDict(props.settings, props.onError)
  const { withResizableColumns } = useResizableColumns()

  // 每个 Tab 独立游标分页：缓存、加载态、错误与竞态由 TanStack Query 统一管理。
  const pagers = useCursorQueries<LatestItem, LatestQuerySnapshot>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'queryLatest',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<{ items?: LatestItem[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.queryLatest',
        { ...params, pageToken: pageToken || undefined },
        { signal },
      )
      return { items: res.items ?? [], nextPageToken: res.nextPageToken ?? '' }
    },
    onFirstPageSuccess: (_id, page) => {
      message.success(`加载了 ${page.items.length} 条记录`)
      props.onError('')
    },
    onError: (_id, error) => {
      const msg = describeError(error)
      props.onError(msg)
      message.error(msg)
    },
  })

  // 初始化 tab 数据
  const initTabData = (): TabData => {
    return {
      pageSize: DEFAULT_PAGE_SIZE,
      pointType: undefined,
      stationId: '',
      linkIds: [],
      pointIds: [],
      deviceIds: [],
      businessTypes: [],
      bindingHashes: [],
      onlyUnboundDevice: false,
    }
  }

  // 生成唯一 Tab ID
  const generateTabId = () => `tab_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`

  // 添加新 tab：点位类型由用户在 Tab 内选择，必选后才能查询。
  const addTab = () => {
    const tabId = generateTabId()
    const newTab: TabInfo = {
      id: tabId,
      createTime: Date.now(),
    }

    setActiveTabs([...activeTabs, newTab])
    setActiveKey(tabId)

    const newData = new Map(tabData)
    newData.set(tabId, initTabData())
    setTabData(newData)
  }

  // 移除 tab
  const removeTab = (tabId: string) => {
    const idx = activeTabs.findIndex(t => t.id === tabId)
    if (idx === -1) return

    const newTabs = activeTabs.filter(t => t.id !== tabId)
    setActiveTabs(newTabs)

    const newData = new Map(tabData)
    newData.delete(tabId)
    setTabData(newData)
    pagers.reset(tabId)

    // 如果关闭的是当前 Tab，切换到前一个
    if (activeKey === tabId && newTabs.length > 0) {
      const nextIdx = idx > 0 ? idx - 1 : 0
      setActiveKey(newTabs[nextIdx].id)
    }
  }

  // 游标分页：第 0 页按当前条件生成新查询快照；翻页沿用上次快照与游标栈，
  // 表格只保留当前页数据，请求状态由 TanStack Query 管理。
  function runLatestQuery(tabId: string) {
    const data = tabData.get(tabId)
    if (!data) return
    if (data.pointType === undefined) {
      message.error('请先选择点位类型')
      return
    }
    const hashErr = bindingHashError(data.bindingHashes)
    if (hashErr) {
      message.error(hashErr)
      return
    }
    const snapshot: LatestQuerySnapshot = {
      scope: {
        stationId: data.stationId || undefined,
        linkIds: data.linkIds.length > 0 ? data.linkIds : undefined,
        pointIds: data.pointIds.length > 0 ? data.pointIds : undefined,
        deviceIds: data.onlyUnboundDevice
          ? [UNASSIGNED_CODE]
          : data.deviceIds.length > 0
            ? data.deviceIds
            : undefined,
        businessTypes: data.businessTypes.length > 0 ? data.businessTypes : undefined,
        bindingHashes: data.bindingHashes.length > 0 ? data.bindingHashes : undefined,
      },
      pointType: data.pointType,
      pageSize: data.pageSize,
    }
    pagers.run(tabId, snapshot)
  }

  // 条件变更：只更新草稿筛选并清空当前游标/结果，必须由用户点击「刷新快照」查询。
  const patchFilter = (tabId: string, patch: Partial<TabData>) => {
    const cur = tabData.get(tabId)
    if (!cur) return
    pagers.reset(tabId)
    setTabData((prev) => {
      const next = new Map(prev)
      const current = next.get(tabId)
      if (!current) return prev
      next.set(tabId, { ...current, ...patch })
      return next
    })
  }

  // 切换分页大小
  const changePageSize = (tabId: string, size: number) => {
    patchFilter(tabId, { pageSize: size })
  }

  // 生成表格列
  const generateColumns = (pointType: PointType): ColumnsType<LatestItem> => {
    const columns: ColumnsType<LatestItem> = []
    const bodyKey = getBodyKey(pointType)
    const bodyFieldDefs = BODY_FIELDS[pointType] || []

    // 渲染 information body 中的单个字段，主值与后续信息体列共用。
    const renderBodyField = (item: LatestItem, fieldDef: BodyFieldDef) => {
      if (!item.record || !bodyKey) return '-'
      const body = (item.record as any)[bodyKey]
      if (!body) return '-'
      const value = getBodyFieldValue(body, fieldDef.key)
      if (value === undefined || value === null) return '-'
      return fieldDef.render ? fieldDef.render(value) : String(value)
    }

    // 记录时间（固定）
    columns.push({
      title: '时间',
      dataIndex: ['record', 'ts'],
      key: 'ts',
      width: 140,
      fixed: 'left',
      render: (value?: string, item?: LatestItem) => {
        if (!value) {
          return item && !item.record
            ? <Tooltip title="时序库暂无最新记录"><span className="snapshot-empty-badge">无数据</span></Tooltip>
            : '-'
        }
        const [date, time] = value.split(' ', 2)
        const mismatches = item ? getLatestTagMismatches(item) : []
        return (
          <span className="cell-datetime">
            <span className="cell-datetime-date">{date}</span>
            {time ? <span className="cell-datetime-time">{time}</span> : null}
            {mismatches.length > 0 && (
              <Tooltip
                title={(
                  <div className="snapshot-mismatch-tooltip">
                    <div className="snapshot-mismatch-tooltip-title">时序库 tag / 点位地址与关系库映射不一致</div>
                    {mismatches.map((mismatch) => (
                      <div key={mismatch.label} className="snapshot-mismatch-tooltip-row">
                        <span>{mismatch.label}</span>
                        <span>关系库：{mismatch.relation}</span>
                        <span>时序库：{mismatch.tsdb}</span>
                      </div>
                    ))}
                  </div>
                )}
              >
                <span className="snapshot-mismatch-badge">标签/地址不一致</span>
              </Tooltip>
            )}
          </span>
        )
      },
    })

    // 点位ID（固定）：关系库映射优先，时序库无记录时仍展示；绑定指纹紧邻点位ID展示。
    columns.push({
      title: '点位ID',
      key: 'pointId',
      width: 380,
      fixed: 'left',
      render: (_, item) => {
        const value = item.point?.pointId || item.record?.pointId
        const relationBindingHash = item.record?.relationBindingHash || item.point?.bindingHash || ''
        const tsdbBindingHash = item.record?.tsdbBindingHash || ''
        return value || relationBindingHash || tsdbBindingHash
          ? <PointIdentity pointId={value} relationBindingHash={relationBindingHash} tsdbBindingHash={tsdbBindingHash} />
          : '-'
      },
    })

    // 点位名称：关系库维护，改名后历史记录按当前名称展示。
    columns.push({
      title: '点位名称',
      key: 'pointName',
      width: 260,
      fixed: 'left',
      render: (_, item) => {
        const value = item.point?.pointName || item.record?.pointName
        return value ? <EllipsisText text={value} label="点位名称" /> : ''
      },
    })

    // 主值前置：不同点位类型的主值字段不同，统一放在基础头之前，
    // 避免查看主值需要横向滚动到信息体列。
    const primaryField = bodyFieldDefs[1]
    if (primaryField) {
      columns.push({
        title: (
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4, whiteSpace: 'nowrap' }}>
            <Tag color="blue" style={{ margin: 0, fontSize: 10, lineHeight: '16px' }}>主值</Tag>
            <ColumnTitle label={primaryField.label} field={primaryField.jsonKey ?? primaryField.key} />
          </span>
        ),
        key: `primary-${primaryField.key}`,
        width: primaryField.width ?? 200,
        className: primaryField.className,
        render: (_, item) => (
          <span className="cell-primary-value">{renderBodyField(item, primaryField)}</span>
        ),
      })
    }

    // 基础头：传送原因、应用数据类型、信息体时标、业务类型，统一前置。
    columns.push({
      title: <ColumnTitle label="传送原因" field="cot" />,
      dataIndex: ['record', 'cot'],
      key: 'cot',
      width: 140,
      render: (val) => (val === undefined || val === null ? '-' : `${val} ${cotLabel(val)}`),
    })
    columns.push({
      title: <ColumnTitle label="应用数据类型" field="asduTypeId" />,
      key: 'asdu',
      width: 240,
      render: (_, item) => {
        if (!item.record) return '-'
        const code = item.record.asdu || ''
        const label = asduLabel(code, item.record.asduTypeId)
        return (
          <span>
            <code style={{ fontSize: 12 }}>{code || item.record.asduTypeId}</code>
            {label && label !== code ? <span style={{ marginLeft: 6, color: 'var(--text-2)' }}>{label}</span> : null}
          </span>
        )
      },
    })
    columns.push({
      title: <ColumnTitle label="信息体时标" field="bodyTime" />,
      dataIndex: ['record', 'bodyTime'],
      key: 'bodyTime',
      width: 190,
      render: (value) => value || '-',
    })
    columns.push({
      title: '业务类型',
      key: 'businessType',
      width: 120,
      render: (_, item) => {
        const value = item.point?.businessType || item.record?.businessType || ''
        const text = businessTypeLabel(value)
        return text ? <EllipsisText text={text} label="业务类型" /> : '-'
      },
    })

    // 公共头字段：关系库映射优先，时序库无记录时仍展示。
    columns.push({
      title: '点位类型',
      key: 'pointType',
      width: 130,
      render: (_, item) => {
        const pointType = item.point?.pointType || item.record?.pointType
        return pointType ? pointTypeLabel(pointType) : '-'
      },
    })
    columns.push({
      title: '场站',
      key: 'stationId',
      width: 100,
      render: (_, item) => {
        const value = item.point?.stationId || item.record?.stationId
        return value ? <EllipsisText text={value} label="场站" /> : '-'
      },
    })
    columns.push({
      title: '链路',
      key: 'linkId',
      width: 200,
      render: (_, item) => {
        const value = item.point?.linkId || item.record?.linkId
        return value ? <EllipsisText text={value} label="链路" /> : '-'
      },
    })
    columns.push({
      title: '设备名称',
      key: 'deviceName',
      width: 200,
      render: (_, item) => {
        const value = item.point?.deviceName || item.record?.deviceName
        return value ? <EllipsisText text={value} label="设备名称" /> : '-'
      },
    })
    columns.push({
      title: '设备ID',
      key: 'deviceId',
      width: 170,
      render: (_, item) => {
        const value = item.point?.deviceId || item.record?.deviceId || ''
        const text = displayUnassigned(value)
        return text === '-' ? '-' : <EllipsisText text={text} label="设备ID" />
      },
    })
    columns.push({
      title: <ColumnTitle label="公共地址" field="coa" />,
      key: 'coa',
      width: 80,
      align: 'right',
      render: (_, item) => {
        const value = item.point?.coa ?? item.record?.coa
        return value === undefined || value === null ? '-' : value
      },
    })

    // 信息体字段（根据用户选择）；主值已前置，这里跳过避免重复。
    for (const [index, fieldDef] of bodyFieldDefs.entries()) {
      if (index === 1) continue
      columns.push({
        title: <ColumnTitle label={fieldDef.label} field={fieldDef.jsonKey ?? fieldDef.key} />,
        key: fieldDef.key,
        className: fieldDef.className,
        width: fieldDef.width ?? 120,
        render: (_, item) => renderBodyField(item, fieldDef),
      })
    }

    // 操作列
    columns.push({
      title: '操作',
      key: 'action',
      width: 96,
      fixed: 'right',
      render: (_, item) => (
        <Space size={4}>
          <Tooltip title="查看详情">
            <Button
              type="text"
              aria-label="详情"
              size="small"
              icon={<EyeOutlined />}
              onClick={() => setSelected(item)}
            />
          </Tooltip>
          <Tooltip title="复制 bodyRaw">
            <Button
              type="text"
              aria-label="复制 bodyRaw"
              size="small"
              icon={<CopyOutlined />}
              disabled={!item.record?.bodyRaw}
              onClick={() => void copyText(item.record?.bodyRaw ?? '', 'bodyRaw')}
            />
          </Tooltip>
        </Space>
      ),
    })

    return columns
  }

  // 渲染单个 tab 内容
  const renderTabContent = (tabId: string) => {
    const data = tabData.get(tabId)
    if (!data) return null
    const pager = pagers.getPager(tabId)

    // 未选类型时按未知类型渲染空列集合，避免列定义访问空类型。
    const columnType = data.pointType ?? PointType.UNKNOWN
    const { columns, totalWidth } = withResizableColumns(generateColumns(columnType))

    return (
      <div>
        {/* 查询条件：每个 Tab 独立维护自己的筛选草稿 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <div className="filter-stack">
            <Row gutter={[16, 16]} align="bottom">
              <Col {...FILTER_COL}>
                <FilterField label="点位类型" required>
                  <PointTypeSelect
                    value={data.pointType}
                    onChange={(value) => patchFilter(tabId, { pointType: value as PointType | undefined, pointIds: [] })}
                    placeholder="先选择点位类型"
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL}>
                <FilterField label="场站">
                  <StationSelect
                    settings={props.settings}
                    value={data.stationId}
                    onChange={(val) => patchFilter(tabId, {
                      stationId: Array.isArray(val) ? val[0] || '' : val || '',
                    })}
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL}>
                <FilterField label="链路">
                  <LinkSelect
                    settings={props.settings}
                    allowAll
                    value={data.linkIds}
                    mode="multiple"
                    placeholder="选择链路（可多选）"
                    onChange={(val) => patchFilter(tabId, {
                      linkIds: Array.isArray(val) ? val : val ? [val] : [],
                    })}
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL}>
                <FilterField label="业务类型">
                  <BusinessTypeSelect
                    settings={props.settings}
                    value={data.businessTypes}
                    onChange={(val) => patchFilter(tabId, {
                      businessTypes: Array.isArray(val) ? val : val ? [val] : [],
                    })}
                    mode="multiple"
                    placeholder="按业务类型筛选点位"
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL_WIDE}>
                <FilterField label="点位" hint={`最多 ${MAX_POINT_IDS} 个；不选则查该类型全部`}>
                  <PointSelect
                    settings={props.settings}
                    allowAll
                    pointTypes={data.pointType === undefined ? undefined : [data.pointType]}
                    mode="multiple"
                    maxCount={MAX_POINT_IDS}
                    value={data.pointIds}
                    onChange={(val) => {
                      const list = Array.isArray(val) ? val : val ? [val] : []
                      patchFilter(tabId, { pointIds: list.slice(0, MAX_POINT_IDS) })
                    }}
                    placeholder={data.pointType === undefined ? '先选择点位类型' : '不选则查询该类型全部点位'}
                    disabled={data.pointType === undefined}
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL_WIDE}>
                <FilterField label="绑定指纹" hint={`最多 ${MAX_BINDING_HASHES} 个；按 tag_binding_hash 精确匹配`}>
                  <BindingHashSelect
                    value={data.bindingHashes}
                    onChange={(list) => patchFilter(tabId, { bindingHashes: list })}
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL_WIDE}>
                <FilterField
                  label="设备"
                  hint={
                    <Tooltip title="勾选后仅查询未绑定设备的点位；取消勾选可按设备筛选">
                      <Checkbox
                        checked={data.onlyUnboundDevice}
                        onChange={(e) => {
                          const checked = e.target.checked
                          patchFilter(tabId, {
                            onlyUnboundDevice: checked,
                            deviceIds: checked ? [] : data.deviceIds,
                          })
                        }}
                      >
                        仅显示未绑定设备
                      </Checkbox>
                    </Tooltip>
                  }
                >
                  <DeviceSelect
                    settings={props.settings}
                    allowAll
                    value={data.onlyUnboundDevice ? [] : data.deviceIds}
                    onChange={(val) => patchFilter(tabId, {
                      deviceIds: Array.isArray(val) ? val : val ? [val] : [],
                    })}
                    mode="multiple"
                    placeholder="选择设备（可多选）"
                    style={{ width: '100%' }}
                    allowClear
                    disabled={data.onlyUnboundDevice}
                  />
                </FilterField>
              </Col>
            </Row>
            {data.pointType !== undefined && data.pointIds.length === 0 && (
              <span style={{ color: 'var(--text-3)', fontSize: 13 }}>
                未选择点位：将按当前场站/链路/业务类型过滤后查询该类型的全部点位。
              </span>
            )}
          </div>
        </Card>

        {/* 操作栏 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space wrap>
            <Button
              type="primary"
              icon={<ThunderboltOutlined />}
              onClick={() => runLatestQuery(tabId)}
              loading={pager.loading}
              disabled={data.pointType === undefined}
            >
              刷新快照
            </Button>
            <CursorPagination
              page={pager.page}
              pageSize={data.pageSize}
              hasNext={pager.hasNext}
              currentCount={pager.items.length}
              loading={pager.loading}
              onChangePage={(targetPage) => pagers.goTo(tabId, targetPage)}
              onPageSizeChange={(size) => changePageSize(tabId, size)}
            />
          </Space>
        </Card>

        {/* 数据表格 */}
        <Card>
          <Table
            className="fixed-left-table"
            components={TABLE_COMPONENTS}
            columns={columns}
            dataSource={pager.items}
            rowKey={(item, index) => `${item.point.pointId}-${index}`}
            rowClassName={(item) => {
              if (!item.record) return 'snapshot-row-empty'
              return getLatestTagMismatches(item).length > 0 ? 'snapshot-row-mismatch' : ''
            }}
            loading={pager.loading}
            pagination={false}
            locale={{ emptyText: '选择点位类型并设置筛选条件后点击刷新快照' }}
            scroll={{ x: totalWidth }}
            size="small"
          />
        </Card>
      </div>
    )
  }

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24, display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 16 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>实时快照</h1>
          <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
            每个 Tab 是一组独立查询条件：先选点位类型，再选场站/链路/业务类型，可指定多个点位或查询该类型下全部点位；支持多 Tab 对比查看与游标分页。
          </p>
        </div>
        <Button type="primary" ghost icon={<PlusOutlined />} onClick={addTab} style={{ flexShrink: 0 }}>
          新增 Tab
        </Button>
      </div>

      {/* 多 Tab 展示 */}
      {activeTabs.length === 0 ? (
        <Card>
          <div style={{ textAlign: 'center', padding: '60px 0', color: 'var(--text-3)' }}>
            <p style={{ fontSize: 16, marginBottom: 8 }}>新增 Tab 开始查询</p>
            <p style={{ fontSize: 14 }}>每个 Tab 是一组独立查询条件：点位类型 + 场站 + 链路 + 业务类型 + 点位集合 + 设备过滤</p>
          </div>
        </Card>
      ) : (
        <Tabs
          type="card"
          activeKey={activeKey}
          onChange={setActiveKey}
          destroyOnHidden
          items={activeTabs.map(tabInfo => {
            const data = tabData.get(tabInfo.id)
            const pager = pagers.getPager(tabInfo.id)
            const pointType = data?.pointType
            const known = pointType !== undefined
            const baseLabel = known ? pointTypeLabel(pointType) : '待选类型'
            const color = known ? pointTypeColor(pointType) : 'var(--text-3)'

            // 计算同类型 Tab 序号
            const sameTypeTabs = activeTabs.filter(t => tabData.get(t.id)?.pointType === pointType)
            const index = sameTypeTabs.findIndex(t => t.id === tabInfo.id)
            const label = sameTypeTabs.length > 1 ? `${baseLabel} #${index + 1}` : baseLabel

            return {
              key: tabInfo.id,
              label: (
                <span>
                  <Badge color={color} />
                  {label}
                  {data && pager.items.length > 0 && (
                    <Tag color={color} style={{ marginLeft: 8 }}>
                      {pager.items.length}
                    </Tag>
                  )}
                  <CloseOutlined
                    style={{ marginLeft: 8, fontSize: 12, color: 'var(--text-3)' }}
                    onClick={(e) => {
                      e.stopPropagation()
                      removeTab(tabInfo.id)
                    }}
                  />
                </span>
              ),
              children: renderTabContent(tabInfo.id),
            }
          })}
        />
      )}

      {/* 详情弹窗 */}
      <Modal
        title="记录详情"
        open={!!selected}
        onCancel={() => setSelected(null)}
        footer={null}
        width={900}
      >
        {selected && (
          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <h4 style={{ margin: 0 }}>点位信息</h4>
              <Button size="small" icon={<CopyOutlined />} onClick={() => void copyText(JSON.stringify(formatDetailForDisplay(selected.point), null, 2), '点位信息 JSON')}>
                复制 JSON
              </Button>
            </div>
            <pre style={{ background: 'var(--bg-hover)', padding: '12px', borderRadius: '4px', overflow: 'auto', maxHeight: '200px', marginTop: 8 }}>
              {JSON.stringify(formatDetailForDisplay(selected.point), null, 2)}
            </pre>

            {getLatestTagMismatches(selected).length > 0 && (
              <div className="snapshot-mismatch-panel">
                <div className="snapshot-mismatch-panel-title">时序库 tag / 点位地址与关系库映射不一致</div>
                {getLatestTagMismatches(selected).map((mismatch) => (
                  <div key={mismatch.label} className="snapshot-mismatch-tooltip-row">
                    <span>{mismatch.label}</span>
                    <span>关系库：{mismatch.relation}</span>
                    <span>时序库：{mismatch.tsdb}</span>
                  </div>
                ))}
                <div className="snapshot-mismatch-panel-hint">
                  时序库标签在子表创建时写入并保持不变；如不一致请检查点位映射历史与数据写入归属。
                </div>
              </div>
            )}

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 16 }}>
              <h4 style={{ margin: 0 }}>记录内容</h4>
              <Space size={8}>
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  disabled={!selected.record?.bodyRaw}
                  onClick={() => void copyText(selected.record?.bodyRaw ?? '', 'bodyRaw')}
                >
                  复制 bodyRaw
                </Button>
                <Button
                  size="small"
                  type="primary"
                  icon={<CopyOutlined />}
                  disabled={!selected.record}
                  onClick={() => void copyText(JSON.stringify(formatDetailForDisplay(selected.record), null, 2), '记录内容 JSON')}
                >
                  复制 JSON
                </Button>
              </Space>
            </div>
            {selected.record ? (
              <pre style={{ background: 'var(--bg-hover)', padding: '12px', borderRadius: '4px', overflow: 'auto', maxHeight: '400px', marginTop: 8 }}>
                {JSON.stringify(formatDetailForDisplay(selected.record), null, 2)}
              </pre>
            ) : (
              <div className="snapshot-detail-empty">
                <span className="snapshot-empty-badge">无数据</span>
                <span>关系库存在该点位，但时序库暂无最新记录</span>
              </div>
            )}
          </div>
        )}
      </Modal>
    </div>
  )
}
