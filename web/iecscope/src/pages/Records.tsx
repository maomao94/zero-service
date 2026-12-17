import { useRef, useState } from 'react'
import { Card, Tabs, Table, Button, Space, Select, InputNumber, Modal, message, Tag, Badge, Tooltip } from 'antd'
import { CloseOutlined, CopyOutlined, FileTextOutlined, PlusOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointRecord, ValueFilter } from '../types'
import { PointType, BODY_FIELDS, getBodyKey, getBodyFieldValue, pointTypeLabel, pointTypeColor, resolvePointType } from '../types'
import type { BodyFieldDef } from '../types'
import {
  StationSelect,
  LinkSelect,
  PointSelect,
  PointTypeSelect,
  BusinessTypeSelect,
  CopyableText,
  EllipsisText,
  ColumnTitle,
  TimeRangePicker,
  ResizableTitle,
} from '../components'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { useCotDict } from '../hooks/useCotDict'
import { useAsduDict } from '../hooks/useAsduDict'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { displayUnassigned, formatDetailForDisplay } from '../lib/format'
import { copyText } from '../lib/clipboard'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

// 布尔主值三态：全部 / 是（合、动作）/ 否（分、未动作）。
type BoolMatch = 'all' | 'yes' | 'no'

interface TabData {
  records: PointRecord[]
  // pageTokens[i] 为获取第 i 页（0 基）所用的游标，第 0 页为空。
  pageTokens: string[]
  page: number
  nextToken: string
  loading: boolean
  pageSize: number
  // 查询条件（每个 Tab 独立）
  // 站点/装置/业务类型只影响该 Tab 的点位下拉与整类查询范围。
  stationId: string
  linkIds: string[]
  businessType: string
  // pointType 必选：后端按类型直接定位超表与主值列，不再反查点位所属超表。
  pointType?: PointType
  // pointIds 为空表示查询该类型下的全部点位，此时必须带起止时间。
  pointIds: string[]
  startTime: dayjs.Dayjs
  endTime: dayjs.Dayjs
  desc: boolean
  // 主值过滤：boolMatch 仅单点遥信；rangeMin/rangeMax 仅数值型点位。
  // 下限/上限各自可选（空值=不限制），比较符由下拉选择（≥ / >、≤ / <）。
  boolMatch: BoolMatch
  rangeMin: number | null
  rangeMinExclusive: boolean
  rangeMax: number | null
  rangeMaxExclusive: boolean
  // 传送原因多选过滤，空表示全部。
  cots: number[]
  // 当前页对应的查询快照：翻页沿用该快照与游标栈。
  lastQuery?: QuerySnapshot
}

// QuerySnapshot 一次查询的完整请求参数快照。
interface QuerySnapshot {
  pointType: PointType
  pointIds?: string[]
  stationId?: string
  linkIds?: string[]
  businessTypes?: string[]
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
  // 每个 Tab 独立请求序号，丢弃旧条件/旧游标的迟到响应，避免结果串页。
  const requestSeqRef = useRef<Map<string, number>>(new Map())
  const { cotLabel, items: cotItems } = useCotDict(props.settings, props.onError)
  const { asduLabel } = useAsduDict(props.settings, props.onError)
  const { withResizableColumns } = useResizableColumns()
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  // 条件是否可执行查询（自动重查前校验，不弹错误提示）。
  const canQuery = (data: TabData): boolean => {
    if (data.pointType === undefined) return false
    if (!data.startTime.isBefore(data.endTime)) return false
    if (RANGE_POINT_TYPES.has(data.pointType) && rangeFilterError(data)) return false
    return true
  }

  // 条件变更：清空当前游标与结果，可查询时自动从第一页重新查询。
  const patchFilter = (tabId: string, patch: Partial<TabData>) => {
    const cur = tabData.get(tabId)
    if (!cur) return
    const nextData: TabData = {
      ...cur,
      ...patch,
      loading: false,
      records: [],
      pageTokens: [''],
      page: 0,
      nextToken: '',
      lastQuery: undefined,
    }
    setTabData((prev) => {
      const next = new Map(prev)
      if (!next.get(tabId)) return prev
      next.set(tabId, nextData)
      return next
    })
    if (canQuery(nextData)) {
      void queryRecords(tabId, 0, nextData)
    }
  }

  // 初始化 tab 数据
  const initTabData = (): TabData => {
    return {
      records: [],
      pageTokens: [''],
      page: 0,
      nextToken: '',
      loading: false,
      pageSize: DEFAULT_PAGE_SIZE,
      stationId: '',
      linkIds: [],
      businessType: '',
      pointType: undefined,
      pointIds: [],
      startTime: dayjs().startOf('day'),
      endTime: dayjs().endOf('day'),
      desc: true,
      boolMatch: 'all',
      rangeMin: null,
      rangeMinExclusive: false,
      rangeMax: null,
      rangeMaxExclusive: false,
      cots: [],
    }
  }

  // 生成唯一 Tab ID
  const generateTabId = () => `tab_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`

  // 添加新 tab：数据类型由用户在 Tab 内选择，必选后才能查询。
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

    // 如果关闭的是当前 Tab，切换到前一个
    if (activeKey === tabId && newTabs.length > 0) {
      const nextIdx = idx > 0 ? idx - 1 : 0
      setActiveKey(newTabs[nextIdx].id)
    }
  }

  // 游标分页：第 0 页按当前条件生成新快照；翻页沿用上次查询快照与游标栈，
  // 表格只保留当前页数据。
  const queryRecords = async (tabId: string, targetPage: number, overrideData?: TabData) => {
    const data = overrideData ?? tabData.get(tabId)
    if (!data) return

    let snapshot: QuerySnapshot
    let pageToken = ''
    let pageTokens: string[] = ['']
    if (targetPage === 0) {
      if (data.pointType === undefined) {
        message.error('请先选择数据类型')
        return
      }
      // 时间范围必填且必须递增，否则后端只会返回空结果。
      if (!data.startTime.isBefore(data.endTime)) {
        message.error('开始时间必须早于结束时间')
        return
      }
      if (RANGE_POINT_TYPES.has(data.pointType)) {
        const rangeErr = rangeFilterError(data)
        if (rangeErr) {
          message.error(rangeErr)
          return
        }
      }
      snapshot = buildQuerySnapshot(data)
    } else {
      if (!data.lastQuery) return
      snapshot = data.lastQuery
      if (targetPage === data.page + 1) {
        if (!data.nextToken) return
        pageTokens = [...data.pageTokens]
        pageTokens[targetPage] = data.nextToken
        pageToken = data.nextToken
      } else if (targetPage === data.page - 1 && targetPage >= 0) {
        pageTokens = data.pageTokens
        pageToken = data.pageTokens[targetPage] ?? ''
      } else {
        return
      }
    }

    const runId = (requestSeqRef.current.get(tabId) ?? 0) + 1
    requestSeqRef.current.set(tabId, runId)
    setTabData((prev) => {
      const next = new Map(prev)
      const cur = next.get(tabId)
      if (!cur) return prev
      next.set(tabId, { ...cur, loading: true })
      return next
    })

    try {
      const res = await invoke<{ records: PointRecord[]; nextPageToken: string }>(
        props.settings,
        'iecscope.queryRecords',
        {
          ...snapshot,
          pageToken: targetPage > 0 ? pageToken || undefined : undefined,
        }
      )

      const batch = res.records ?? []
      if (requestSeqRef.current.get(tabId) !== runId) return
      setTabData((prev) => {
        const next = new Map(prev)
        const cur = next.get(tabId)
        if (!cur) return prev
        next.set(tabId, {
          ...cur,
          records: batch,
          pageTokens,
          page: targetPage,
          nextToken: res.nextPageToken ?? '',
          loading: false,
          lastQuery: targetPage === 0 ? snapshot : cur.lastQuery,
        })
        return next
      })

      if (targetPage === 0) {
        message.success(`加载了 ${res.records?.length ?? 0} 条记录`)
      }
      props.onError('')
    } catch (error) {
      if (requestSeqRef.current.get(tabId) !== runId) return
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)

      setTabData((prev) => {
        const next = new Map(prev)
        const cur = next.get(tabId)
        if (!cur) return prev
        next.set(tabId, { ...cur, loading: false })
        return next
      })
    }
  }

  // 同时更新时间范围：起止时间一次性写入，避免两次 setState 基于同一份旧状态互相覆盖。
  const updateTimeRange = (tabId: string, start: dayjs.Dayjs, end: dayjs.Dayjs) => {
    patchFilter(tabId, { startTime: start, endTime: end })
  }

  // 切换分页大小
  const changePageSize = (tabId: string, size: number) => {
    patchFilter(tabId, { pageSize: size })
  }

  // 切换数据类型：已选点位和主值过滤都按旧类型产生，草稿里必须一起清空。
  const changePointType = (tabId: string, pointType: number | undefined) => {
    patchFilter(tabId, {
      pointType: pointType as PointType | undefined,
      pointIds: [],
      boolMatch: 'all',
      rangeMin: null,
      rangeMinExclusive: false,
      rangeMax: null,
      rangeMaxExclusive: false,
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

    // 点位ID（固定）：截断时悬浮看全文，点击复制
    columns.push({
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 260,
      fixed: 'left',
      ellipsis: true,
      render: (value?: string) => (value ? <CopyableText text={value} label="点位ID" /> : '-'),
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
              <span style={{ marginLeft: 6, color: '#666' }}>{label}</span>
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

    // 公共头字段：点位类型、场站、装置、设备、COA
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
      title: '装置',
      dataIndex: 'linkId',
      key: 'linkId',
      width: 200,
      render: (value) => (value ? <EllipsisText text={value} label="装置" /> : '-'),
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

    // 类型由用户选择，列集合按所选类型生成，不再依赖返回记录自动判定。
    const columnType = data.pointType ?? PointType.UNKNOWN
    const { columns, totalWidth } = withResizableColumns(generateColumns(columnType))
    const supportsRange = data.pointType !== undefined && RANGE_POINT_TYPES.has(data.pointType)
    const isSinglePoint = data.pointType === PointType.SINGLE_POINT
    const rangeError = supportsRange ? rangeFilterError(data) : undefined

    return (
      <div>
        {/* 查询条件 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Space wrap>
              <Space direction="vertical" size={2}>
                <span style={{ fontSize: 13, color: '#666' }}>场站</span>
                <StationSelect
                  settings={props.settings}
                  value={data.stationId}
                  onChange={(val) => {
                    // 场站变化后原装置不再有效，清空装置与点位。
                    patchFilter(tabId, {
                      stationId: Array.isArray(val) ? val[0] || '' : val || '',
                      linkIds: [],
                      pointIds: [],
                    })
                  }}
                  style={{ width: 200 }}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span style={{ fontSize: 13, color: '#666' }}>装置</span>
                <LinkSelect
                  settings={props.settings}
                  stationId={data.stationId}
                  value={data.linkIds}
                  mode="multiple"
                  placeholder="选择装置（可多选）"
                  onChange={(val) => {
                    // 装置变化后已选点位可能不属于这些装置，清空点位。
                    patchFilter(tabId, {
                      linkIds: Array.isArray(val) ? val : val ? [val] : [],
                      pointIds: [],
                    })
                  }}
                  style={{ width: 360 }}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span style={{ fontSize: 13, color: '#666' }}>业务类型</span>
                <BusinessTypeSelect
                  settings={props.settings}
                  value={data.businessType}
                  onChange={(val) => {
                    // 业务类型变化后已选点位可能不在新范围内，清空点位。
                    patchFilter(tabId, {
                      businessType: typeof val === 'string' ? val : '',
                      pointIds: [],
                    })
                  }}
                  placeholder="按业务类型筛选点位"
                  style={{ width: 200 }}
                />
              </Space>
            </Space>
            <Space wrap>
              <Space direction="vertical" size={2}>
                <span style={{ fontSize: 13, color: '#666' }}>
                  数据类型 <span style={{ color: '#ff4d4f' }}>*</span>
                </span>
                <PointTypeSelect
                  value={data.pointType}
                  onChange={(value) => changePointType(tabId, value)}
                  placeholder="先选择数据类型"
                  style={{ width: 220 }}
                />
              </Space>
              <Space direction="vertical" size={2}>
                <span style={{ fontSize: 13, color: '#666' }}>点位（可多选，不选则查该类型全部）</span>
                <PointSelect
                  settings={props.settings}
                  stationId={data.stationId}
                  linkIds={data.linkIds}
                  businessType={data.businessType || undefined}
                  mode="multiple"
                  maxCount={MAX_POINT_IDS}
                  value={data.pointIds}
                  onChange={(val) => {
                    const list = Array.isArray(val) ? val : val ? [val] : []
                    patchFilter(tabId, { pointIds: list.slice(0, MAX_POINT_IDS) })
                  }}
                  placeholder={data.pointType === undefined ? '先选择数据类型' : '不选则查询该类型全部点位'}
                  style={{ width: 420 }}
                  disabled={!data.stationId || data.pointType === undefined}
                />
              </Space>
            </Space>
            <Space wrap size={16} align="start">
              <TimeRangePicker
                start={data.startTime}
                end={data.endTime}
                onChange={(start, end) => updateTimeRange(tabId, start, end)}
              />
              <Space direction="vertical" size={2}>
                <span style={{ fontSize: 13, color: '#666' }}>传送原因（可多选）</span>
                <Select
                  mode="multiple"
                  allowClear
                  showSearch
                  optionFilterProp="label"
                  maxTagCount="responsive"
                  value={data.cots}
                  onChange={(vals) => patchFilter(tabId, { cots: vals as number[] })}
                  style={{ width: 360 }}
                  placeholder="全部传送原因"
                  options={cotItems.map((item) => ({
                    value: item.value,
                    label: `${item.value} - ${item.nameZh || item.name}`,
                  }))}
                />
              </Space>
              {isSinglePoint && (
                <Space direction="vertical" size={2}>
                  <span style={{ fontSize: 13, color: '#666' }}>主值</span>
                  <Select
                    value={data.boolMatch}
                    onChange={(value) => patchFilter(tabId, { boolMatch: value as BoolMatch })}
                    style={{ width: 180 }}
                    options={[
                      { label: '全部', value: 'all' },
                      { label: '是（合/动作）', value: 'yes' },
                      { label: '否（分/未动作）', value: 'no' },
                    ]}
                  />
                </Space>
              )}
              {supportsRange && (
                <Space direction="vertical" size={2}>
                  <span style={{ fontSize: 13, color: '#666' }}>主值条件（按落库原始值，空值不限）</span>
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
                  {rangeError && <span style={{ color: '#ff4d4f', fontSize: 12 }}>{rangeError}</span>}
                </Space>
              )}
            </Space>
            {data.pointType !== undefined && data.pointIds.length === 0 && (
              <span style={{ color: '#d48806', fontSize: 13 }}>
                未选择点位：将按当前场站/装置/业务类型过滤后查询该类型的全部点位，建议缩小时间范围。
              </span>
            )}
          </Space>
        </Card>

        {/* 操作栏 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space wrap>
            <Button
              type="primary"
              icon={<FileTextOutlined />}
              onClick={() => queryRecords(tabId, 0)}
              loading={data.loading}
              disabled={data.pointType === undefined || !data.startTime.isBefore(data.endTime)}
            >
              查询记录
            </Button>
            <Button
              onClick={() => queryRecords(tabId, data.page - 1)}
              loading={data.loading}
              disabled={data.page === 0}
            >
              上一页
            </Button>
            <Button
              onClick={() => queryRecords(tabId, data.page + 1)}
              loading={data.loading}
              disabled={!data.nextToken}
            >
              下一页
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
            <Select
              value={data.pageSize}
              onChange={(size) => changePageSize(tabId, size)}
              style={{ width: 120 }}
              options={[
                { label: '20条/页', value: 20 },
                { label: '50条/页', value: 50 },
                { label: '100条/页', value: 100 },
                { label: '200条/页', value: 200 },
              ]}
            />
            <span style={{ color: '#666' }}>
              第 {data.page + 1} 页 · 本页 {data.records.length} 条
            </span>
          </Space>
        </Card>

        {/* 数据表格 */}
        <Card>
          <Table
            className="fixed-left-table"
            components={TABLE_COMPONENTS}
            columns={columns}
            dataSource={data.records}
            rowKey={(record, index) => `${record.pointId}-${record.ts}-${index}`}
            loading={data.loading}
            pagination={false}
            locale={{ emptyText: '选择数据类型并设置时间范围后查询' }}
            scroll={{ x: totalWidth }}
            size="small"
          />
        </Card>
      </div>
    )
  }

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24, display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 16 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>原始记录</h1>
          <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
            每个 Tab 是一组独立查询条件：先选场站/装置/业务类型和数据类型，可指定多个点位或查询该类型下全部点位；支持主值三态/开闭区间筛选与时间游标分页。
          </p>
        </div>
        <Button type="primary" ghost icon={<PlusOutlined />} onClick={addTab} style={{ flexShrink: 0 }}>
          新增 Tab
        </Button>
      </div>

      {/* 多 Tab 展示 */}
      {activeTabs.length === 0 ? (
        <Card>
          <div style={{ textAlign: 'center', padding: '60px 0', color: '#999' }}>
            <p style={{ fontSize: 16, marginBottom: 8 }}>新增 Tab 开始查询</p>
            <p style={{ fontSize: 14 }}>每个 Tab 是一组独立查询条件：场站 + 装置 + 业务类型 + 数据类型 + 点位集合 + 时间范围 + 主值过滤</p>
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
            const pointType = data?.pointType
            const known = pointType !== undefined
            const baseLabel = known ? pointTypeLabel(pointType) : '待选类型'
            const color = known ? pointTypeColor(pointType) : '#bfbfbf'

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
                  {data && data.records.length > 0 && (
                    <Tag color={color} style={{ marginLeft: 8 }}>
                      {data.records.length}
                    </Tag>
                  )}
                  <CloseOutlined
                    style={{ marginLeft: 8, fontSize: 12, color: '#999' }}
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
            <pre style={{ background: '#f5f5f5', padding: '16px', borderRadius: '4px', overflow: 'auto', maxHeight: '600px' }}>
              {JSON.stringify(formatDetailForDisplay(selected), null, 2)}
            </pre>
          </div>
        )}
      </Modal>
    </div>
  )
}
