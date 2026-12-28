import { useState } from 'react'
import { Card, Tabs, Table, Button, Space, Modal, message, Tag, Badge, Tooltip, Checkbox } from 'antd'
import { ThunderboltOutlined, CloseOutlined, CopyOutlined, EyeOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke, describeError } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LatestItem, PointType } from '../types'
import type { BodyFieldDef } from '../types'
import { BODY_FIELDS, getBodyKey, getBodyFieldValue, pointTypeLabel, pointTypeColor } from '../types'
import { StationSelect, LinkSelect, DeviceSelect, PointSelect, BusinessTypeSelect, PointTypeSelect, CopyableText, EllipsisText, ColumnTitle, ResizableTitle, CursorPagination } from '../components'
import { useCursorQueries } from '../hooks/useCursorQueries'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { useCotDict } from '../hooks/useCotDict'
import { displayUnassigned, formatDetailForDisplay, UNASSIGNED_CODE } from '../lib/format'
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
  pageSize: number
  // 过滤条件草稿
  pointIds: string[]
  deviceIds: string[]
  businessTypes: string[]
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
    { label: '公共地址', relation: point.coa, tsdb: record.coa },
    { label: '信息对象地址', relation: point.ioa, tsdb: record.ioa },
    { label: '设备ID', relation: point.deviceId, tsdb: record.deviceId, unassigned: true },
    { label: '业务类型', relation: point.businessType, tsdb: record.businessType, unassigned: true },
  ]
  const mismatches: LatestTagMismatch[] = []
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
  // 链路支持多选：一个场站通常对接多个从站，联动筛选点位与时序查询范围。
  const [linkIds, setLinkIds] = useState<string[]>(() => (props.linkId ? [props.linkId] : []))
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
  const initTabData = (_pointType: PointType): TabData => {
    return {
      pageSize: DEFAULT_PAGE_SIZE,
      pointIds: [],
      deviceIds: [],
      businessTypes: [],
      onlyUnboundDevice: false,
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
    const tabInfo = activeTabs.find(t => t.id === tabId)
    const data = tabData.get(tabId)
    if (!tabInfo || !data) return
    if (!props.stationId) {
      message.warning('请先选择站点')
      return
    }
    const snapshot: LatestQuerySnapshot = {
      scope: {
        stationId: props.stationId || undefined,
        linkIds: linkIds.length > 0 ? linkIds : undefined,
        pointIds: data.pointIds.length > 0 ? data.pointIds : undefined,
        deviceIds: data.onlyUnboundDevice
          ? [UNASSIGNED_CODE]
          : data.deviceIds.length > 0
            ? data.deviceIds
            : undefined,
        businessTypes: data.businessTypes.length > 0 ? data.businessTypes : undefined,
      },
      pointType: tabInfo.pointType,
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

  // 场站变化后链路、点位、设备均已失效：只清空筛选与游标，不自动查询。
  const changeStation = (value: string) => {
    props.onStationChange(value)
    setLinkIds([])
    activeTabs.forEach((tab) => pagers.reset(tab.id))
    const nextMap = new Map(tabData)
    for (const [id, tab] of tabData) {
      nextMap.set(id, { ...tab, pointIds: [], deviceIds: [] })
    }
    setTabData(nextMap)
  }

  // 链路变化后点位失效：只清空各 Tab 点位与游标，不自动查询。
  const changeLinks = (value: string[]) => {
    setLinkIds(value)
    activeTabs.forEach((tab) => pagers.reset(tab.id))
    const nextMap = new Map(tabData)
    for (const [id, tab] of tabData) {
      nextMap.set(id, { ...tab, pointIds: [] })
    }
    setTabData(nextMap)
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
                    <div className="snapshot-mismatch-tooltip-title">时序库 tag 与关系库映射不一致</div>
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
                <span className="snapshot-mismatch-badge">标签不一致</span>
              </Tooltip>
            )}
          </span>
        )
      },
    })

    // 点位ID（固定）：关系库映射优先，时序库无记录时仍展示。
    columns.push({
      title: '点位ID',
      key: 'pointId',
      width: 260,
      fixed: 'left',
      ellipsis: true,
      render: (_, item) => {
        const value = item.point?.pointId || item.record?.pointId
        return value ? <CopyableText text={value} label="点位ID" /> : '-'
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
    const tabInfo = activeTabs.find(t => t.id === tabId)
    if (!tabInfo) return null

    const data = tabData.get(tabId)
    if (!data) return null
    const pager = pagers.getPager(tabId)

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
              pointTypes={[pointType]}
              value={data.pointIds}
              onChange={(val) => patchFilter(tabId, { pointIds: Array.isArray(val) ? val : (val ? [val] : []) })}
              mode="multiple"
              placeholder={`选择${pointTypeLabel(pointType)}点位（可多选）`}
              style={{ width: 300 }}
            />
            <DeviceSelect
              settings={props.settings}
              stationId={props.stationId}
              value={data.onlyUnboundDevice ? [] : data.deviceIds}
              onChange={(val) => patchFilter(tabId, { deviceIds: Array.isArray(val) ? val : (val ? [val] : []) })}
              mode="multiple"
              placeholder="选择设备"
              style={{ width: 250 }}
              disabled={data.onlyUnboundDevice}
            />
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
              onClick={() => runLatestQuery(tabId)}
              loading={pager.loading}
              disabled={!props.stationId}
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
            locale={{ emptyText: '选择站点后点击刷新快照' }}
            scroll={{ x: totalWidth }}
            size="small"
          />
        </Card>
      </div>
    )
  }

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>实时快照</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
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
            placeholder="选择链路（可多选）"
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
          <div style={{ textAlign: 'center', padding: '60px 0', color: 'var(--text-3)' }}>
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
            const pager = pagers.getPager(tabInfo.id)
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
                <div className="snapshot-mismatch-panel-title">时序库 tag 与关系库映射不一致</div>
                {getLatestTagMismatches(selected).map((mismatch) => (
                  <div key={mismatch.label} className="snapshot-mismatch-tooltip-row">
                    <span>{mismatch.label}</span>
                    <span>关系库：{mismatch.relation}</span>
                    <span>时序库：{mismatch.tsdb}</span>
                  </div>
                ))}
                <div className="snapshot-mismatch-panel-hint">
                  可在点位管理 / 设备管理中勾选该点位执行「批量同步标签」，刷新时序库 tag。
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
