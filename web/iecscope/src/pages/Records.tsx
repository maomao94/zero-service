import { useState } from 'react'
import { Card, Col, Row, Tabs, Table, Button, Space, Select, InputNumber, Modal, message, Tag, Badge, Tooltip, Checkbox } from 'antd'
import { CloseOutlined, CopyOutlined, FileTextOutlined, PlusOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointRecord, ValueFilter } from '../types'
import { PointType, BODY_FIELDS, getBodyKey, getBodyFieldValue, pointTypeLabel, pointTypeColor, resolvePointType } from '../types'
import type { BodyFieldDef } from '../types'
import {
  StationSelect,
  LinkSelect,
  DeviceSelect,
  PointSelect,
  PointTypeSelect,
  BusinessTypeSelect,
  EllipsisText,
  PointIdentity,
  ColumnTitle,
  TimeRangePicker,
  ResizableTitle,
  CursorPagination,
  FilterField,
  FILTER_COL,
  FILTER_COL_WIDE,
  FILTER_COL_FULL,
} from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { useCotDict } from '../hooks/useCotDict'
import { useAsduDict } from '../hooks/useAsduDict'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { displayUnassigned, formatDetailForDisplay, UNASSIGNED_CODE } from '../lib/format'
import { copyText } from '../lib/clipboard'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

// 布尔主值三态：全部 / 是（合、动作）/ 否（分、未动作）。
type BoolMatch = 'all' | 'yes' | 'no'

interface TabData {
  pageSize: number
  // 查询条件（每个 Tab 独立）
  // 站点/链路/业务类型只影响该 Tab 的点位下拉与整类查询范围。
  stationId: string
  linkIds: string[]
  deviceIds: string[]
  businessType: string
  // 勾选后仅查询未绑定设备的点位，与设备多选互斥。
  onlyUnboundDevice: boolean
  // pointType 必选：后端按类型直接定位超表与主值列，不再反查点位所属超表。
  pointType?: PointType
  // pointIds 为空表示查询该类型下的全部点位，此时必须带起止时间。
  pointIds: string[]
  startTime: dayjs.Dayjs
  endTime: dayjs.Dayjs
  desc: boolean
  // 主值过滤：boolMatch 仅单点遥信，doublePointValues 仅双点遥信；
  // rangeMin/rangeMax 仅数值型点位。
  // 下限/上限各自可选（空值=不限制），比较符由下拉选择（≥ / >、≤ / <）。
  boolMatch: BoolMatch
  doublePointValues: number[]
  rangeMin: number | null
  rangeMinExclusive: boolean
  rangeMax: number | null
  rangeMaxExclusive: boolean
  // 绑定指纹过滤：精确匹配时序库 tag_binding_hash，空表示不按指纹限制。
  bindingHashes: string[]
  // 传送原因多选过滤，空表示全部。
  cots: number[]
}

// QuerySnapshot 一次查询的完整请求参数快照。
interface QuerySnapshot {
  pointType: PointType
  pointIds?: string[]
  stationId?: string
  linkIds?: string[]
  businessTypes?: string[]
  deviceIds?: string[]
  bindingHashes?: string[]
  startTime: string
  endTime: string
  pageSize: number
  desc: boolean
  valueFilter?: ValueFilter
  cots?: number[]
}

interface TabInfo {
  id: string
  createTime: number
}

const DEFAULT_PAGE_SIZE = 50
const MAX_POINT_IDS = 200
const MAX_BINDING_HASHES = 100
// 绑定指纹固定 51 位：b + 50 位小写 base36，与后端 util.ValidBindingHash 一致。
const BINDING_HASH_PATTERN = /^b[0-9a-z]{50}$/
const TABLE_COMPONENTS = { header: { cell: ResizableTitle } }

// 主值可做数值区间的类型，与后端 supportsValueRange 保持一致。
const RANGE_POINT_TYPES = new Set<PointType>([
  PointType.MEASURED_SCALED,
  PointType.MEASURED_NORMAL,
  PointType.MEASURED_FLOAT,
  PointType.COUNTER,
  PointType.STEP_POSITION,
])

// rangeFilterError 校验主值上下界：只在两端都填写且下限大于上限时报错。
function rangeFilterError(data: TabData): string | undefined {
  if (data.rangeMin !== null && data.rangeMax !== null && data.rangeMin > data.rangeMax) {
    return '下限不能大于上限'
  }
  return undefined
}

// buildValueFilter 把界面上的过滤条件转成接口字段。
// 不支持的类型直接不传，避免后端因类型与过滤条件不匹配返回参数错误。
function buildValueFilter(data: TabData): ValueFilter | undefined {
  if (data.pointType === PointType.SINGLE_POINT) {
    if (data.boolMatch === 'all') return undefined
    return { boolValue: data.boolMatch === 'yes' }
  }
  if (data.pointType === PointType.DOUBLE_POINT) {
    if (data.doublePointValues.length === 0) return undefined
    return { doublePointValues: data.doublePointValues }
  }
  if (data.pointType === undefined || !RANGE_POINT_TYPES.has(data.pointType)) {
    return undefined
  }
  if (data.rangeMin === null && data.rangeMax === null) return undefined
  return {
    range: {
      minValue: data.rangeMin ?? undefined,
      minExclusive: data.rangeMin === null ? undefined : data.rangeMinExclusive,
      maxValue: data.rangeMax ?? undefined,
      maxExclusive: data.rangeMax === null ? undefined : data.rangeMaxExclusive,
    },
  }
}

// buildQuerySnapshot 冻结当前草稿条件，生成一次查询的请求参数。
function buildQuerySnapshot(data: TabData): QuerySnapshot {
  return {
    pointType: data.pointType as PointType,
    // 空数组不传：后端按"该类型全部点位"处理，且要求同时带起止时间。
    pointIds: data.pointIds.length > 0 ? data.pointIds : undefined,
    stationId: data.stationId || undefined,
    linkIds: data.linkIds.length > 0 ? data.linkIds : undefined,
    businessTypes: data.businessType ? [data.businessType] : undefined,
    deviceIds: data.onlyUnboundDevice
      ? [UNASSIGNED_CODE]
      : data.deviceIds.length > 0
        ? data.deviceIds
        : undefined,
    bindingHashes: data.bindingHashes.length > 0 ? data.bindingHashes : undefined,
    startTime: data.startTime.format('YYYY-MM-DD HH:mm:ss'),
    endTime: data.endTime.format('YYYY-MM-DD HH:mm:ss'),
    pageSize: data.pageSize,
    desc: data.desc,
    valueFilter: buildValueFilter(data),
    cots: data.cots.length > 0 ? data.cots : undefined,
  }
}

export function RecordsPage(props: Props) {
  const [activeTabs, setActiveTabs] = useState<TabInfo[]>([])
  const [activeKey, setActiveKey] = useState<string>('')
  const [tabData, setTabData] = useState<Map<string, TabData>>(new Map())
  const [selected, setSelected] = useState<PointRecord | null>(null)
  const { cotLabel, items: cotItems } = useCotDict(props.settings, props.onError)
  const { asduLabel } = useAsduDict(props.settings, props.onError)
  const { withResizableColumns } = useResizableColumns()
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  // 每个 Tab 独立游标分页：缓存、加载态、错误与竞态由 TanStack Query 统一管理。
  const pagers = useCursorQueries<PointRecord, QuerySnapshot>({
    queryKey: (params, pageToken, requestId) => [
      'iecscope',
      'queryRecords',
      props.settings.baseUrl,
      props.settings.appId,
      params,
      pageToken,
      requestId,
    ],
    queryFn: async (params, pageToken, signal) => {
      const res = await invoke<{ records?: PointRecord[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.queryRecords',
        { ...params, pageToken: pageToken || undefined },
        { signal },
      )
      return { items: res.records ?? [], nextPageToken: res.nextPageToken ?? '' }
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

  // 条件变更：只清空当前游标与结果，必须由用户点击「查询记录」再查询。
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

  // 初始化 tab 数据
  const initTabData = (): TabData => {
    return {
      pageSize: DEFAULT_PAGE_SIZE,
      stationId: '',
      linkIds: [],
      deviceIds: [],
      businessType: '',
      onlyUnboundDevice: false,
      pointType: undefined,
      pointIds: [],
      startTime: dayjs().startOf('day'),
      endTime: dayjs().endOf('day'),
      desc: true,
      boolMatch: 'all',
      doublePointValues: [],
      rangeMin: null,
      rangeMinExclusive: false,
      rangeMax: null,
      rangeMaxExclusive: false,
      bindingHashes: [],
      cots: [],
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

  // 游标分页：第 0 页按当前条件生成新快照；翻页沿用上次查询快照与游标栈，
  // 表格只保留当前页数据，请求状态由 TanStack Query 管理。
  const queryRecords = (tabId: string) => {
    const data = tabData.get(tabId)
    if (!data) return
    if (data.pointType === undefined) {
      message.error('请先选择点位类型')
      return
    }
    // 时间范围必填且必须递增，否则后端只会返回空结果。
    if (!data.startTime.isBefore(data.endTime)) {
      message.error('开始时间必须早于结束时间')
      return
    }
    if (data.bindingHashes.length > 0) {
      if (data.bindingHashes.length > MAX_BINDING_HASHES) {
        message.error(`绑定指纹最多 ${MAX_BINDING_HASHES} 个`)
        return
      }
      const invalid = data.bindingHashes.find((hash) => !BINDING_HASH_PATTERN.test(hash))
      if (invalid) {
        message.error(`绑定指纹格式不正确：${invalid}（需为 51 位 b 开头的 base36 编码）`)
        return
      }
    }
    if (RANGE_POINT_TYPES.has(data.pointType)) {
      const rangeErr = rangeFilterError(data)
      if (rangeErr) {
        message.error(rangeErr)
        return
      }
    }
    pagers.run(tabId, buildQuerySnapshot(data))
  }

  // 同时更新时间范围：起止时间一次性写入，避免两次 setState 基于同一份旧状态互相覆盖。
  const updateTimeRange = (tabId: string, start: dayjs.Dayjs, end: dayjs.Dayjs) => {
    patchFilter(tabId, { startTime: start, endTime: end })
  }

  // 切换分页大小
  const changePageSize = (tabId: string, size: number) => {
    patchFilter(tabId, { pageSize: size })
  }

  // 切换点位类型：已选点位和主值过滤都按旧类型产生，草稿里必须一起清空。
  const changePointType = (tabId: string, pointType: number | undefined) => {
    patchFilter(tabId, {
      pointType: pointType as PointType | undefined,
      pointIds: [],
      boolMatch: 'all',
      doublePointValues: [],
      rangeMin: null,
      rangeMinExclusive: false,
      rangeMax: null,
      rangeMaxExclusive: false,
      bindingHashes: [],
    })
  }

  // 生成表格列
  const generateColumns = (pointType: PointType): ColumnsType<PointRecord> => {
    const columns: ColumnsType<PointRecord> = []

    // 渲染 information body 中的单个字段，主值与后续信息体列共用。
    const renderBodyField = (record: PointRecord, fieldDef: BodyFieldDef) => {
      const recordPointType = resolvePointType(record.pointType)
      if (!recordPointType) return '-'
      const recordBodyKey = getBodyKey(recordPointType)
      if (!recordBodyKey) return '-'
      const body = (record as any)[recordBodyKey]
      if (!body) return '-'
      const value = getBodyFieldValue(body, fieldDef.key)
      if (value === undefined || value === null) return '-'
      return fieldDef.render ? fieldDef.render(value) : String(value)
    }

    // 记录时间（固定）
    columns.push({
      title: '时间',
      dataIndex: 'ts',
      key: 'ts',
      width: 140,
      fixed: 'left',
      render: (value?: string) => {
        if (!value) return '-'
        const [date, time] = value.split(' ', 2)
        return (
          <span className="cell-datetime">
            <span className="cell-datetime-date">{date}</span>
            {time ? <span className="cell-datetime-time">{time}</span> : null}
          </span>
        )
      },
    })

    // 点位ID（固定）：绑定指纹紧邻展示，悬浮看全文，点击复制
    columns.push({
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 380,
      fixed: 'left',
      render: (value?: string, record?: PointRecord) => (value || record?.relationBindingHash || record?.tsdbBindingHash ? <PointIdentity pointId={value} relationBindingHash={record?.relationBindingHash} tsdbBindingHash={record?.tsdbBindingHash} /> : '-'),
    })

    // 点位名称：关系库维护，改名后历史记录按当前名称展示。
    columns.push({
      title: '点位名称',
      dataIndex: 'pointName',
      key: 'pointName',
      width: 260,
      fixed: 'left',
      render: (value?: string) => (value ? <EllipsisText text={value} label="点位名称" /> : ''),
    })

    // 主值前置：不同点位类型的主值字段不同，统一放在基础头之前，
    // 避免查看主值需要横向滚动到信息体列。
    const bodyFieldDefs = BODY_FIELDS[pointType] || []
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
        render: (_, record) => (
          <span className="cell-primary-value">{renderBodyField(record, primaryField)}</span>
        ),
      })
    }

    // 基础头：传送原因、应用数据类型、信息体时标、业务类型，统一前置。
    columns.push({
      title: <ColumnTitle label="传送原因" field="cot" />,
      dataIndex: 'cot',
      key: 'cot',
      width: 140,
      render: (val) => `${val} ${cotLabel(val)}`,
    })
    columns.push({
      title: <ColumnTitle label="应用数据类型" field="asduTypeId" />,
      dataIndex: 'asdu',
      key: 'asdu',
      width: 240,
      render: (_, record) => {
        const code = record.asdu || ''
        const label = asduLabel(code, record.asduTypeId)
        return (
          <span>
            <code style={{ fontSize: 12 }}>{code || record.asduTypeId}</code>
            {label && label !== code ? (
              <span style={{ marginLeft: 6, color: 'var(--text-2)' }}>{label}</span>
            ) : null}
          </span>
        )
      },
    })
    columns.push({
      title: <ColumnTitle label="信息体时标" field="bodyTime" />,
      dataIndex: 'bodyTime',
      key: 'bodyTime',
      width: 190,
      render: (value) => value || '-',
    })
    columns.push({
      title: '业务类型',
      dataIndex: 'businessType',
      key: 'businessType',
      width: 120,
      render: (value) => businessTypeLabel(value),
    })

    // 公共头字段：点位类型、场站、链路、设备、COA
    columns.push({
      title: '点位类型',
      dataIndex: 'pointType',
      key: 'pointType',
      width: 130,
      render: (value) => pointTypeLabel(value),
    })
    columns.push({
      title: '场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 100,
      render: (value) => (value ? <EllipsisText text={value} label="场站" /> : '-'),
    })
    columns.push({
      title: '链路',
      dataIndex: 'linkId',
      key: 'linkId',
      width: 200,
      render: (value) => (value ? <EllipsisText text={value} label="链路" /> : '-'),
    })
    columns.push({
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 200,
      render: (value) => (value ? <EllipsisText text={value} label="设备名称" /> : '-'),
    })
    columns.push({
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 170,
      render: (value) => {
        const text = displayUnassigned(value)
        return text === '-' ? '-' : <EllipsisText text={text} label="设备ID" />
      },
    })
    columns.push({
      title: <ColumnTitle label="公共地址" field="coa" />,
      dataIndex: 'coa',
      key: 'coa',
      width: 80,
      align: 'right',
    })

    // 信息体字段（显示所有字段）；主值已前置，这里跳过避免重复。
    for (const [index, fieldDef] of bodyFieldDefs.entries()) {
      if (index === 1) continue
      columns.push({
        title: <ColumnTitle label={fieldDef.label} field={fieldDef.jsonKey ?? fieldDef.key} />,
        key: fieldDef.key,
        className: fieldDef.className,
        width: fieldDef.width ?? 120,
        render: (_, record) => renderBodyField(record, fieldDef),
      })
    }

    // 操作列
    columns.push({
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
              icon={<FileTextOutlined />}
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
    })

    return columns
  }

  // 渲染单个 tab 内容
  const renderTabContent = (tabId: string) => {
    const data = tabData.get(tabId)
    if (!data) return null
    const pager = pagers.getPager(tabId)

    // 类型由用户选择，列集合按所选类型生成，不再依赖返回记录自动判定。
    const columnType = data.pointType ?? PointType.UNKNOWN
    const { columns, totalWidth } = withResizableColumns(generateColumns(columnType))
    const supportsRange = data.pointType !== undefined && RANGE_POINT_TYPES.has(data.pointType)
    const isSinglePoint = data.pointType === PointType.SINGLE_POINT
    const isDoublePoint = data.pointType === PointType.DOUBLE_POINT
    const rangeError = supportsRange ? rangeFilterError(data) : undefined

    return (
      <div>
        {/* 查询条件 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <div className="filter-stack">
            <Row gutter={[16, 16]} align="bottom">
              <Col {...FILTER_COL}>
                <FilterField label="点位类型" required>
                  <PointTypeSelect
                    value={data.pointType}
                    onChange={(value) => changePointType(tabId, value)}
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
                    onChange={(val) => {
                      patchFilter(tabId, {
                        stationId: Array.isArray(val) ? val[0] || '' : val || '',
                      })
                    }}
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
                    onChange={(val) => {
                      patchFilter(tabId, {
                        linkIds: Array.isArray(val) ? val : val ? [val] : [],
                      })
                    }}
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL}>
                <FilterField label="业务类型">
                  <BusinessTypeSelect
                    settings={props.settings}
                    value={data.businessType}
                    onChange={(val) => {
                      patchFilter(tabId, {
                        businessType: typeof val === 'string' ? val : '',
                      })
                    }}
                    placeholder="按业务类型筛选点位"
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL_WIDE}>
                <FilterField label="点位" hint="最多 200 个；不选则查该类型全部">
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
                    style={{ width: '100%' }}
                    disabled={data.pointType === undefined}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL_WIDE}>
                <FilterField label="绑定指纹" hint={`最多 ${MAX_BINDING_HASHES} 个；按 tag_binding_hash 精确匹配`}>
                  <Select
                    mode="tags"
                    allowClear
                    value={data.bindingHashes}
                    tokenSeparators={[',', ' ', '\n']}
                    onChange={(vals: string[]) => {
                      const list = Array.from(
                        new Set(vals.map((item) => item.trim()).filter(Boolean)),
                      )
                      patchFilter(tabId, { bindingHashes: list })
                    }}
                    placeholder="粘贴完整指纹（51 位），回车添加，可多选"
                    style={{ width: '100%' }}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL}>
                <FilterField label="传送原因">
                  <Select
                    mode="multiple"
                    allowClear
                    showSearch
                    optionFilterProp="label"
                    value={data.cots}
                    onChange={(vals) => patchFilter(tabId, { cots: vals as number[] })}
                    style={{ width: '100%' }}
                    placeholder="全部传送原因"
                    options={cotItems.map((item) => ({
                      value: item.value,
                      label: `${item.value} - ${item.nameZh || item.name}`,
                    }))}
                  />
                </FilterField>
              </Col>
              <Col {...FILTER_COL}>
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
                    onChange={(val) =>
                      patchFilter(tabId, {
                        deviceIds: Array.isArray(val) ? val : val ? [val] : [],
                      })
                    }
                    mode="multiple"
                    placeholder="选择设备（可多选）"
                    style={{ width: '100%' }}
                    allowClear
                    disabled={data.onlyUnboundDevice}
                  />
                </FilterField>
              </Col>
              {isSinglePoint && (
                <Col {...FILTER_COL}>
                  <FilterField label="主值">
                    <Select
                      value={data.boolMatch}
                      onChange={(value) => patchFilter(tabId, { boolMatch: value as BoolMatch })}
                      style={{ width: '100%' }}
                      options={[
                        { label: '全部', value: 'all' },
                        { label: '是（合/动作）', value: 'yes' },
                        { label: '否（分/未动作）', value: 'no' },
                      ]}
                    />
                  </FilterField>
                </Col>
              )}
              {isDoublePoint && (
                <Col {...FILTER_COL}>
                  <FilterField label="主值">
                    <Select
                      mode="multiple"
                      allowClear
                      value={data.doublePointValues}
                      onChange={(values) => patchFilter(tabId, { doublePointValues: values })}
                      style={{ width: '100%' }}
                      placeholder="全部双点状态"
                      options={[
                        { label: '中间/不确定（0）', value: 0 },
                        { label: '开（1）', value: 1 },
                        { label: '合（2）', value: 2 },
                        { label: '不确定（3）', value: 3 },
                      ]}
                    />
                  </FilterField>
                </Col>
              )}
              <Col {...FILTER_COL_FULL}>
                <TimeRangePicker
                  start={data.startTime}
                  end={data.endTime}
                  onChange={(start, end) => updateTimeRange(tabId, start, end)}
                />
              </Col>
              {supportsRange && (
                <Col {...FILTER_COL_WIDE}>
                  <FilterField label="主值条件" hint="按落库原始值">
                    <Space wrap size={8}>
                      <Space.Compact>
                        <Select
                          value={data.rangeMinExclusive ? 'gt' : 'gte'}
                          onChange={(value) => patchFilter(tabId, { rangeMinExclusive: value === 'gt' })}
                          style={{ width: 68 }}
                          aria-label="下限比较符"
                          options={[
                            { label: '≥', value: 'gte' },
                            { label: '>', value: 'gt' },
                          ]}
                        />
                        <InputNumber
                          value={data.rangeMin}
                          onChange={(value) => patchFilter(tabId, { rangeMin: value ?? null })}
                          placeholder="下限值"
                          style={{ width: 140 }}
                        />
                      </Space.Compact>
                      <Space.Compact>
                        <Select
                          value={data.rangeMaxExclusive ? 'lt' : 'lte'}
                          onChange={(value) => patchFilter(tabId, { rangeMaxExclusive: value === 'lt' })}
                          style={{ width: 68 }}
                          aria-label="上限比较符"
                          options={[
                            { label: '≤', value: 'lte' },
                            { label: '<', value: 'lt' },
                          ]}
                        />
                        <InputNumber
                          value={data.rangeMax}
                          onChange={(value) => patchFilter(tabId, { rangeMax: value ?? null })}
                          placeholder="上限值"
                          style={{ width: 140 }}
                        />
                      </Space.Compact>
                    </Space>
                    {rangeError && <span className="time-range-error">{rangeError}</span>}
                  </FilterField>
                </Col>
              )}
            </Row>
            {data.pointType !== undefined && data.pointIds.length === 0 && (
              <span style={{ color: 'var(--warn)', fontSize: 13 }}>
                未选择点位：将按当前场站/链路/业务类型过滤后查询该类型的全部点位，建议缩小时间范围。
              </span>
            )}
          </div>
        </Card>

        {/* 操作栏 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space wrap>
            <Button
              type="primary"
              icon={<FileTextOutlined />}
              onClick={() => queryRecords(tabId)}
              loading={pager.loading}
              disabled={data.pointType === undefined || !data.startTime.isBefore(data.endTime)}
            >
              查询记录
            </Button>
            <Select
              value={data.desc ? 'desc' : 'asc'}
              onChange={(val) => patchFilter(tabId, { desc: val === 'desc' })}
              style={{ width: 100 }}
              options={[
                { label: '降序', value: 'desc' },
                { label: '升序', value: 'asc' },
              ]}
            />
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
            rowKey={(record, index) => `${record.pointId}-${record.ts}-${index}`}
            loading={pager.loading}
            pagination={false}
            locale={{ emptyText: '选择点位类型并设置时间范围后查询' }}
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
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>原始记录</h1>
          <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
            每个 Tab 是一组独立查询条件：先选点位类型，再选场站/链路/业务类型，可指定多个点位或查询该类型下全部点位；支持绑定指纹、主值三态/双点状态/开闭区间筛选与时间游标分页。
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
            <p style={{ fontSize: 14 }}>每个 Tab 是一组独立查询条件：点位类型 + 场站 + 链路 + 业务类型 + 点位集合 + 时间范围 + 主值过滤</p>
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
                    onClick={(e: React.MouseEvent) => {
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
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginBottom: 8 }}>
              <Button
                size="small"
                icon={<CopyOutlined />}
                disabled={!selected.bodyRaw}
                onClick={() => void copyText(selected.bodyRaw, 'bodyRaw')}
              >
                复制 bodyRaw
              </Button>
              <Button size="small" type="primary" icon={<CopyOutlined />} onClick={() => void copyText(JSON.stringify(formatDetailForDisplay(selected), null, 2), '记录详情 JSON')}>
                复制 JSON
              </Button>
            </div>
            <pre style={{ background: 'var(--bg-hover)', padding: '16px', borderRadius: '4px', overflow: 'auto', maxHeight: '600px' }}>
              {JSON.stringify(formatDetailForDisplay(selected), null, 2)}
            </pre>
          </div>
        )}
      </Modal>
    </div>
  )
}
