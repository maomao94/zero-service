import { useRef, useState } from 'react'
import { Card, Tabs, Table, Button, Space, Select, Modal, message, Tag, Badge, Tooltip } from 'antd'
import { ThunderboltOutlined, CloseOutlined, CopyOutlined, EyeOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LatestItem, PointType } from '../types'
import type { BodyFieldDef } from '../types'
import { BODY_FIELDS, getBodyKey, getBodyFieldValue, pointTypeLabel, pointTypeColor } from '../types'
import { StationSelect, LinkSelect, DeviceSelect, PointSelect, BusinessTypeSelect, PointTypeSelect, CopyableText, EllipsisText, ColumnTitle, ResizableTitle } from '../components'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { useCotDict } from '../hooks/useCotDict'
import { displayUnassigned, formatDetailForDisplay } from '../lib/format'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { useAsduDict } from '../hooks/useAsduDict'
import { copyText } from '../lib/clipboard'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

interface TabData {
  items: LatestItem[]
  // pageTokens[i] 为获取第 i 页（0 基）所用的游标，第 0 页为空。
  pageTokens: string[]
  page: number
  nextToken: string
  loading: boolean
  pageSize: number
  // 过滤条件
  pointIds: string[]
  deviceIds: string[]
  businessTypes: string[]
  // 当前页对应的查询快照：翻页沿用该快照与游标栈。
  lastQuery?: LatestQuerySnapshot
}

interface LatestQuerySnapshot {
  scope: {
    stationId?: string
    linkIds?: string[]
    pointIds?: string[]
    deviceIds?: string[]
    businessTypes?: string[]
  }
  pointType: PointType
  pageSize: number
}

interface TabInfo {
  id: string
  pointType: PointType
  createTime: number
}

const DEFAULT_PAGE_SIZE = 50
const TABLE_COMPONENTS = { header: { cell: ResizableTitle } }

export function LivePage(props: Props) {
  const [activeTabs, setActiveTabs] = useState<TabInfo[]>([])
  const [activeKey, setActiveKey] = useState<string>('')
  const [tabData, setTabData] = useState<Map<string, TabData>>(new Map())
  const [selected, setSelected] = useState<LatestItem | null>(null)
  // 装置支持多选：一个场站通常对接多个从站，联动筛选点位与时序查询范围。
  const [linkIds, setLinkIds] = useState<string[]>(() => (props.linkId ? [props.linkId] : []))
  // 每个 Tab 独立请求序号，丢弃旧条件/旧游标的迟到响应，避免结果串页。
  const requestSeqRef = useRef<Map<string, number>>(new Map())
  const { cotLabel } = useCotDict(props.settings, props.onError)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)
  const { asduLabel } = useAsduDict(props.settings, props.onError)
  const { withResizableColumns } = useResizableColumns()

  // 初始化 tab 数据
  const initTabData = (_pointType: PointType): TabData => {
    return {
      items: [],
      pageTokens: [''],
      page: 0,
      nextToken: '',
      loading: false,
      pageSize: DEFAULT_PAGE_SIZE,
      pointIds: [],
      deviceIds: [],
      businessTypes: [],
    }
  }

  // 生成唯一 Tab ID
  const generateTabId = () => `tab_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`

  // 添加新 tab
  const addTab = (pointType: PointType) => {
    const tabId = generateTabId()
    const newTab: TabInfo = {
      id: tabId,
      pointType,
      createTime: Date.now()
    }

    setActiveTabs([...activeTabs, newTab])
    setActiveKey(tabId)

    const newData = new Map(tabData)
    newData.set(tabId, initTabData(pointType))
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
  // 表格只保留当前页数据，避免累积行数拖垮渲染。
  const queryData = async (
    tabId: string,
    targetPage: number,
    overrideData?: TabData,
    scopeOverride?: { stationId?: string; linkIds?: string[] },
  ) => {
    const tabInfo = activeTabs.find(t => t.id === tabId)
    if (!tabInfo) return

    const data = overrideData ?? tabData.get(tabId)
    if (!data) return

    let snapshot: LatestQuerySnapshot
    let pageToken = ''
    let pageTokens: string[] = ['']
    if (targetPage === 0) {
      const stationId = scopeOverride?.stationId ?? props.stationId
      if (!stationId) {
        message.warning('请先选择站点')
        return
      }
      const scopeLinkIds = scopeOverride?.linkIds ?? linkIds
      snapshot = {
        scope: {
          stationId: stationId || undefined,
          linkIds: scopeLinkIds.length > 0 ? scopeLinkIds : undefined,
          pointIds: data.pointIds.length > 0 ? data.pointIds : undefined,
          deviceIds: data.deviceIds.length > 0 ? data.deviceIds : undefined,
          businessTypes: data.businessTypes.length > 0 ? data.businessTypes : undefined,
        },
        pointType: tabInfo.pointType,
        pageSize: data.pageSize,
      }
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
      const res = await invoke<{ items: LatestItem[]; nextPageToken: string }>(
        props.settings,
        'iecscope.queryLatest',
        {
          ...snapshot,
          pageToken: targetPage > 0 ? pageToken || undefined : undefined,
        }
      )
      if (requestSeqRef.current.get(tabId) !== runId) return

      setTabData((prev) => {
        const next = new Map(prev)
        const cur = next.get(tabId)
        if (!cur) return prev
        next.set(tabId, {
          ...cur,
          items: res.items ?? [],
          pageTokens,
          page: targetPage,
          nextToken: res.nextPageToken ?? '',
          loading: false,
          lastQuery: targetPage === 0 ? snapshot : cur.lastQuery,
        })
        return next
      })

      if (targetPage === 0) {
        message.success(`加载了 ${res.items?.length ?? 0} 条记录`)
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

  // 条件变更：清空当前游标与结果，从第一页重新查询。
  const patchFilter = (tabId: string, patch: Partial<TabData>) => {
    const cur = tabData.get(tabId)
    if (!cur) return
    const nextData: TabData = {
      ...cur,
      ...patch,
      loading: false,
      items: [],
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
    if (props.stationId) {
      void queryData(tabId, 0, nextData)
    }
  }

  // 切换分页大小
  const changePageSize = (tabId: string, size: number) => {
    patchFilter(tabId, { pageSize: size })
  }

  // 场站变化后装置、点位、设备均已失效：清空筛选与游标，按新场站重查第一页。
  const changeStation = (value: string) => {
    props.onStationChange(value)
    setLinkIds([])
    const entries = [...tabData.entries()]
    const nextMap = new Map(tabData)
    for (const [id, tab] of entries) {
      nextMap.set(id, {
        ...tab,
        loading: false,
        pointIds: [],
        deviceIds: [],
        items: [],
        pageTokens: [''],
        page: 0,
        nextToken: '',
        lastQuery: undefined,
      })
    }
    setTabData(nextMap)
    if (!value) return
    for (const [id] of entries) {
      const nextData = nextMap.get(id)
      if (nextData) void queryData(id, 0, nextData, { stationId: value, linkIds: [] })
    }
  }

  // 装置变化后点位失效：清空各 Tab 点位与游标，按新装置重查第一页。
  const changeLinks = (value: string[]) => {
    setLinkIds(value)
    const entries = [...tabData.entries()]
    const nextMap = new Map(tabData)
    for (const [id, tab] of entries) {
      nextMap.set(id, {
        ...tab,
        loading: false,
        pointIds: [],
        items: [],
        pageTokens: [''],
        page: 0,
        nextToken: '',
        lastQuery: undefined,
      })
    }
    setTabData(nextMap)
    if (!props.stationId) return
    for (const [id] of entries) {
      const nextData = nextMap.get(id)
      if (nextData) void queryData(id, 0, nextData, { stationId: props.stationId, linkIds: value })
    }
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
      dataIndex: ['record', 'pointId'],
      key: 'pointId',
      width: 260,
      fixed: 'left',
      ellipsis: true,
      render: (value?: string) => (value ? <CopyableText text={value} label="点位ID" /> : '-'),
    })

    // 点位名称：关系库维护，改名后历史记录按当前名称展示。
    columns.push({
      title: '点位名称',
      dataIndex: ['record', 'pointName'],
      key: 'pointName',
      width: 260,
      fixed: 'left',
      render: (value?: string) => (value ? <EllipsisText text={value} label="点位名称" /> : ''),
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
            {label && label !== code ? <span style={{ marginLeft: 6, color: '#666' }}>{label}</span> : null}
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
      dataIndex: ['record', 'businessType'],
      key: 'businessType',
      width: 120,
      render: (value: string) => {
        const text = businessTypeLabel(value)
        return text ? <EllipsisText text={text} label="业务类型" /> : '-'
      },
    })

    // 公共头字段：点位类型、场站、装置、设备、COA
    columns.push({
      title: '点位类型',
      key: 'pointType',
      width: 130,
      render: (_, item) => (item.record ? pointTypeLabel(item.record.pointType) : '-'),
    })
    columns.push({
      title: '场站',
      dataIndex: ['record', 'stationId'],
      key: 'stationId',
      width: 100,
      render: (value) => (value ? <EllipsisText text={value} label="场站" /> : '-'),
    })
    columns.push({
      title: '装置',
      dataIndex: ['record', 'linkId'],
      key: 'linkId',
      width: 200,
      render: (value) => (value ? <EllipsisText text={value} label="装置" /> : '-'),
    })
    columns.push({
      title: '设备名称',
      dataIndex: ['record', 'deviceName'],
      key: 'deviceName',
      width: 200,
      render: (value) => (value ? <EllipsisText text={value} label="设备名称" /> : '-'),
    })
    columns.push({
      title: '设备ID',
      dataIndex: ['record', 'deviceId'],
      key: 'deviceId',
      width: 170,
      render: (value) => {
        const text = displayUnassigned(value)
        return text === '-' ? '-' : <EllipsisText text={text} label="设备ID" />
      },
    })
    columns.push({
      title: <ColumnTitle label="公共地址" field="coa" />,
      dataIndex: ['record', 'coa'],
      key: 'coa',
      width: 80,
      align: 'right',
      render: (value) => (value === undefined || value === null ? '-' : value),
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
    const tabInfo = activeTabs.find(t => t.id === tabId)
    if (!tabInfo) return null

    const data = tabData.get(tabId)
    if (!data) return null

    const pointType = tabInfo.pointType
    const { columns, totalWidth } = withResizableColumns(generateColumns(pointType))

    return (
      <div>
        {/* 过滤条件 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space wrap>
            <PointSelect
              settings={props.settings}
              stationId={props.stationId}
              linkIds={linkIds}
              value={data.pointIds}
              onChange={(val) => patchFilter(tabId, { pointIds: Array.isArray(val) ? val : (val ? [val] : []) })}
              mode="multiple"
              placeholder="选择点位（可多选）"
              style={{ width: 300 }}
            />
            <DeviceSelect
              settings={props.settings}
              stationId={props.stationId}
              value={data.deviceIds}
              onChange={(val) => patchFilter(tabId, { deviceIds: Array.isArray(val) ? val : (val ? [val] : []) })}
              mode="multiple"
              placeholder="选择设备"
              style={{ width: 250 }}
            />
            <BusinessTypeSelect
              settings={props.settings}
              value={data.businessTypes}
              onChange={(val) => patchFilter(tabId, { businessTypes: Array.isArray(val) ? val : (val ? [val] : []) })}
              mode="multiple"
              style={{ width: 200 }}
            />
          </Space>
        </Card>

        {/* 操作栏 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space wrap>
            <Button
              type="primary"
              icon={<ThunderboltOutlined />}
              onClick={() => queryData(tabId, 0)}
              loading={data.loading}
              disabled={!props.stationId}
            >
              刷新快照
            </Button>
            <Button
              onClick={() => queryData(tabId, data.page - 1)}
              loading={data.loading}
              disabled={data.page === 0}
            >
              上一页
            </Button>
            <Button
              onClick={() => queryData(tabId, data.page + 1)}
              loading={data.loading}
              disabled={!data.nextToken}
            >
              下一页
            </Button>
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
              第 {data.page + 1} 页 · 本页 {data.items.length} 条
            </span>
          </Space>
        </Card>

        {/* 数据表格 */}
        <Card>
          <Table
            className="fixed-left-table"
            components={TABLE_COMPONENTS}
            columns={columns}
            dataSource={data.items}
            rowKey={(item, index) => `${item.point.pointId}-${index}`}
            loading={data.loading}
            pagination={false}
            locale={{ emptyText: '选择站点后点击刷新快照' }}
            scroll={{ x: totalWidth }}
            size="small"
          />
        </Card>
      </div>
    )
  }

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>实时快照</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          按数据类型查询最新记录，支持多 Tab 对比查看
        </p>
      </div>

      {/* 顶部过滤栏 */}
      <Card style={{ marginBottom: 16 }}>
        <Space wrap>
          <StationSelect
            settings={props.settings}
            value={props.stationId}
            onChange={(val) => {
              changeStation(Array.isArray(val) ? val[0] || '' : val || '')
            }}
            style={{ width: 200 }}
          />
          <LinkSelect
            settings={props.settings}
            stationId={props.stationId}
            value={linkIds}
            mode="multiple"
            placeholder="选择装置（可多选）"
            onChange={(val) => {
              changeLinks(Array.isArray(val) ? val : val ? [val] : [])
            }}
            style={{ width: 400 }}
          />
          <PointTypeSelect
            key={activeTabs.length}
            placeholder="选择数据类型添加 Tab"
            style={{ width: 320 }}
            onChange={(value) => addTab(value as PointType)}
          />
        </Space>
      </Card>

      {/* 多 Tab 展示 */}
      {activeTabs.length === 0 ? (
        <Card>
          <div style={{ textAlign: 'center', padding: '60px 0', color: '#999' }}>
            <p style={{ fontSize: 16, marginBottom: 8 }}>选择站点和数据类型开始查询</p>
            <p style={{ fontSize: 14 }}>支持同时打开多个数据类型进行对比</p>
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
            const baseLabel = pointTypeLabel(tabInfo.pointType)
            const color = pointTypeColor(tabInfo.pointType)

            // 计算同类型 Tab 序号
            const sameTypeTabs = activeTabs.filter(t => t.pointType === tabInfo.pointType)
            const index = sameTypeTabs.findIndex(t => t.id === tabInfo.id)
            const label = sameTypeTabs.length > 1 ? `${baseLabel} #${index + 1}` : baseLabel

            return {
              key: tabInfo.id,
              label: (
                <span>
                  <Badge color={color} />
                  {label}
                  {data && data.items.length > 0 && (
                    <Tag color={color} style={{ marginLeft: 8 }}>
                      {data.items.length}
                    </Tag>
                  )}
                  <CloseOutlined
                    style={{ marginLeft: 8, fontSize: 12, color: '#999' }}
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
            <pre style={{ background: '#f5f5f5', padding: '12px', borderRadius: '4px', overflow: 'auto', maxHeight: '200px', marginTop: 8 }}>
              {JSON.stringify(formatDetailForDisplay(selected.point), null, 2)}
            </pre>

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
                  onClick={() => void copyText(JSON.stringify(formatDetailForDisplay(selected.record), null, 2), '记录内容 JSON')}
                >
                  复制 JSON
                </Button>
              </Space>
            </div>
            <pre style={{ background: '#f5f5f5', padding: '12px', borderRadius: '4px', overflow: 'auto', maxHeight: '400px', marginTop: 8 }}>
              {JSON.stringify(formatDetailForDisplay(selected.record), null, 2)}
            </pre>
          </div>
        )}
      </Modal>
    </div>
  )
}
