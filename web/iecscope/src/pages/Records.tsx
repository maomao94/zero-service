import { useState } from 'react'
import { Card, Tabs, Table, Button, Space, Select, Modal, message, Tag, Badge } from 'antd'
import { FileTextOutlined, CloseOutlined, CopyOutlined, PlusOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointRecord } from '../types'
import { PointType, BODY_FIELDS, getBodyKey, getBodyFieldValue, pointTypeLabel, pointTypeColor, resolvePointType } from '../types'
import type { BodyFieldDef } from '../types'
import { StationSelect, LinkSelect, PointSelect, BusinessTypeSelect, CopyableText, ColumnTitle, TimeRangePicker, ResizableTitle } from '../components'
import { useResizableColumns } from '../hooks/useResizableColumns'
import { useCotDict } from '../hooks/useCotDict'
import { useAsduDict } from '../hooks/useAsduDict'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { copyText } from '../lib/clipboard'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

interface TabData {
  records: PointRecord[]
  nextToken: string
  loading: boolean
  pageSize: number
  // 查询条件
  pointId: string
  startTime: dayjs.Dayjs
  endTime: dayjs.Dayjs
  desc: boolean
}

interface TabInfo {
  id: string
  // 点位数据类型由查询结果决定：QueryRecordsReq 不带 point_type，后端按点位自身类型
  // 选择超表并返回记录的 pointType。新建 Tab 时类型未知，首次查询成功后再回填。
  pointType: PointType
  createTime: number
}

const DEFAULT_PAGE_SIZE = 50
const TABLE_COMPONENTS = { header: { cell: ResizableTitle } }

export function RecordsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [activeTabs, setActiveTabs] = useState<TabInfo[]>([])
  const [activeKey, setActiveKey] = useState<string>('')
  const [tabData, setTabData] = useState<Map<string, TabData>>(new Map())
  const [selected, setSelected] = useState<PointRecord | null>(null)
  const { cotLabel } = useCotDict(props.settings, props.onError)
  const { asduLabel } = useAsduDict(props.settings, props.onError)
  const { withResizableColumns } = useResizableColumns()
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  // 场站/装置/业务类型变化后，各 Tab 已选点位可能不在新范围内，统一清空点位与结果。
  const resetTabPoints = () => {
    setTabData((prev) => {
      const next = new Map(prev)
      for (const [id, tab] of next) {
        next.set(id, { ...tab, pointId: '', records: [], nextToken: '' })
      }
      return next
    })
    setActiveTabs((prev) => prev.map((t) => ({ ...t, pointType: PointType.UNKNOWN })))
  }

  // 写入查询条件并清空结果：游标只对产生它的那组条件成立，
  // 条件变了必须连结果和游标一起清掉，否则「加载更多」会拿新条件
  // 去续旧边界，翻出重复行或中间断层。
  const updateFilterAndReset = (tabId: string, patch: Partial<TabData>) => {
    setTabData((prev) => {
      const next = new Map(prev)
      const data = next.get(tabId)
      if (!data) return prev
      next.set(tabId, { ...data, ...patch, records: [], nextToken: '' })
      return next
    })
  }

  // 初始化 tab 数据
  const initTabData = (): TabData => {
    return {
      records: [],
      nextToken: '',
      loading: false,
      pageSize: DEFAULT_PAGE_SIZE,
      pointId: '',
      startTime: dayjs().startOf('day'),
      endTime: dayjs().endOf('day'),
      desc: true,
    }
  }

  // 生成唯一 Tab ID
  const generateTabId = () => `tab_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`

  // 添加新 tab：数据类型不预先选择，等查询结果回来后按记录的实际类型回填。
  const addTab = () => {
    const tabId = generateTabId()
    const newTab: TabInfo = {
      id: tabId,
      pointType: PointType.UNKNOWN,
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

  // 查询记录
  const queryRecords = async (tabId: string, loadMore = false) => {
    const tabInfo = activeTabs.find(t => t.id === tabId)
    if (!tabInfo) return

    const data = tabData.get(tabId)
    if (!data) return

    if (!data.pointId) {
      message.warning('请选择点位')
      return
    }

    // 时间范围必填且必须递增，否则后端只会返回空结果。
    if (!data.startTime.isBefore(data.endTime)) {
      message.error('开始时间必须早于结束时间')
      return
    }

    // 更新 loading 状态
    const newData = new Map(tabData)
    newData.set(tabId, { ...data, loading: true })
    setTabData(newData)

    try {
      const res = await invoke<{ records: PointRecord[]; nextPageToken: string }>(
        props.settings,
        'iecscope.queryRecords',
        {
          pointId: data.pointId,
          startTime: data.startTime.format('YYYY-MM-DD HH:mm:ss'),
          endTime: data.endTime.format('YYYY-MM-DD HH:mm:ss'),
          pageSize: data.pageSize,
          pageToken: loadMore ? data.nextToken : undefined,
          desc: data.desc,
        }
      )

      const batch = res.records ?? []
      const updatedData = new Map(tabData)
      updatedData.set(tabId, {
        ...data,
        records: loadMore ? [...data.records, ...batch] : batch,
        nextToken: res.nextPageToken ?? '',
        loading: false,
      })
      setTabData(updatedData)

      // 数据类型以返回记录为准：QueryRecordsReq 不带 point_type，后端按点位自身类型
      // 选超表并回填记录的 pointType，这里同步 Tab 类型，保证列集合与实际信息体一致。
      const actualType = batch.length > 0 ? resolvePointType(batch[0].pointType) : undefined
      const nextType = actualType ?? (loadMore ? tabInfo.pointType : PointType.UNKNOWN)
      if (nextType !== tabInfo.pointType) {
        setActiveTabs((prev) => prev.map((t) => (t.id === tabId ? { ...t, pointType: nextType } : t)))
      }

      if (!loadMore) {
        message.success(`加载了 ${res.records?.length ?? 0} 条记录`)
      }
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)

      const updatedData = new Map(tabData)
      updatedData.set(tabId, { ...data, loading: false })
      setTabData(updatedData)
    }
  }

  // 更新查询条件
  const updateFilter = (tabId: string, field: keyof TabData, value: any) => {
    const data = tabData.get(tabId)
    if (!data) return

    const updatedData = new Map(tabData)
    updatedData.set(tabId, { ...data, [field]: value })
    setTabData(updatedData)
  }

  // 同时更新时间范围：起止时间一次性写入，避免两次 setState 基于同一份旧状态互相覆盖。
  const updateTimeRange = (tabId: string, start: dayjs.Dayjs, end: dayjs.Dayjs) => {
    updateFilterAndReset(tabId, { startTime: start, endTime: end })
  }

  // 切换分页大小
  const changePageSize = (tabId: string, size: number) => {
    updateFilter(tabId, 'pageSize', size)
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
      width: 180,
      fixed: 'left',
      ellipsis: true,
      render: (value?: string) => value || '',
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
      ellipsis: true,
    })
    columns.push({
      title: '装置',
      dataIndex: 'linkId',
      key: 'linkId',
      width: 200,
      ellipsis: true,
      render: (value) => value || '-',
    })
    columns.push({
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 140,
      ellipsis: true,
      render: (value) => value || '-',
    })
    columns.push({
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 170,
      ellipsis: true,
      render: (value) => (value === '__unassigned__' ? '未分配' : value || '-'),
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
      width: 210,
      fixed: 'right',
      render: (_, record) => (
        <Space size={4}>
          <Button type="link" size="small" onClick={() => setSelected(record)}>
            详情
          </Button>
          <Button
            type="link"
            size="small"
            icon={<CopyOutlined />}
            disabled={!record.bodyRaw}
            onClick={() => void copyText(record.bodyRaw, 'bodyRaw')}
          >
            复制 bodyRaw
          </Button>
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

    // 列集合按记录的实际类型生成：同一点位的记录类型固定，拿不到记录时退回 Tab 已知类型。
    const recordType = data.records.length > 0 ? resolvePointType(data.records[0].pointType) : undefined
    const columnType = recordType ?? tabInfo.pointType
    const { columns, totalWidth } = withResizableColumns(generateColumns(columnType))

    return (
      <div>
        {/* 查询条件 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Space wrap>
              <PointSelect
                settings={props.settings}
                stationId={stationId}
                linkIds={linkIds}
                businessType={businessType || undefined}
                value={data.pointId}
                onChange={(val: string | string[]) => updateFilterAndReset(tabId, { pointId: typeof val === 'string' ? val : '' })}
                placeholder="选择点位"
                style={{ width: 350 }}
                disabled={!stationId}
              />
            </Space>
            <Space wrap>
              <TimeRangePicker
                start={data.startTime}
                end={data.endTime}
                onChange={(start, end) => updateTimeRange(tabId, start, end)}
              />
            </Space>
          </Space>
        </Card>

        {/* 操作栏 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space wrap>
            <Button
              type="primary"
              icon={<FileTextOutlined />}
              onClick={() => queryRecords(tabId, false)}
              loading={data.loading}
              disabled={!data.pointId || !data.startTime.isBefore(data.endTime)}
            >
              查询记录
            </Button>
            {data.nextToken && (
              <Button onClick={() => queryRecords(tabId, true)} loading={data.loading}>
                加载更多
              </Button>
            )}
            <Select
              value={data.desc ? 'desc' : 'asc'}
              onChange={(val) => updateFilterAndReset(tabId, { desc: val === 'desc' })}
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
            <span style={{ color: '#666' }}>共 {data.records.length} 条记录</span>
          </Space>
        </Card>

        {/* 数据表格 */}
        <Card>
          <Table
            className="fixed-left-table"
            components={TABLE_COMPONENTS}
            columns={columns}
            dataSource={data.records}
            rowKey={(record, index) => `${record.ts}-${index}`}
            loading={data.loading}
            pagination={false}
            locale={{ emptyText: '选择点位并设置时间范围后查询' }}
            scroll={{ x: totalWidth }}
            size="small"
          />
        </Card>
      </div>
    )
  }

  // 数据类型由查询结果决定，创建 Tab 不再需要预选类型。
  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>原始记录</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          按业务类型筛选点位，查询单点位历史记录；支持多 Tab 对比与时间游标分页。列表按返回记录的类型自动切换列集合，无需预先选择数据类型。
        </p>
      </div>

      {/* 顶部过滤栏 */}
      <Card style={{ marginBottom: 16 }}>
        <Space wrap>
          <StationSelect
            settings={props.settings}
            value={stationId}
            onChange={(val) => {
              setStationId(Array.isArray(val) ? val[0] || '' : val || '')
              // 场站变化后原装置不再有效，清空装置与各 Tab 已选点位。
              setLinkIds([])
              resetTabPoints()
            }}
            style={{ width: 200 }}
          />
          <LinkSelect
            settings={props.settings}
            stationId={stationId}
            value={linkIds}
            mode="multiple"
            placeholder="选择装置（可多选）"
            onChange={(val) => {
              setLinkIds(Array.isArray(val) ? val : val ? [val] : [])
              // 装置变化后已选点位可能不属于这些装置，清空点位避免按旧点位查询。
              resetTabPoints()
            }}
            style={{ width: 400 }}
          />
          <BusinessTypeSelect
            settings={props.settings}
            value={businessType}
            onChange={(val) => {
              setBusinessType(typeof val === 'string' ? val : '')
              // 业务类型变化后已选点位可能不在新范围内，清空点位与结果，Tab 类型也随之回到未知。
              resetTabPoints()
            }}
            placeholder="按业务类型筛选点位"
            style={{ width: 200 }}
          />
          <Button type="primary" ghost icon={<PlusOutlined />} onClick={addTab}>
            新增 Tab
          </Button>
        </Space>
      </Card>

      {/* 多 Tab 展示 */}
      {activeTabs.length === 0 ? (
        <Card>
          <div style={{ textAlign: 'center', padding: '60px 0', color: '#999' }}>
            <p style={{ fontSize: 16, marginBottom: 8 }}>选择站点并新增 Tab 开始查询</p>
            <p style={{ fontSize: 14 }}>每个 Tab 是一组独立查询条件，数据类型由返回记录自动判定并动态生成列</p>
          </div>
        </Card>
      ) : (
        <Tabs
          type="card"
          activeKey={activeKey}
          onChange={setActiveKey}
          items={activeTabs.map(tabInfo => {
            const data = tabData.get(tabInfo.id)
            const known = tabInfo.pointType !== PointType.UNKNOWN
            const baseLabel = known ? pointTypeLabel(tabInfo.pointType) : '待查询'
            const color = known ? pointTypeColor(tabInfo.pointType) : '#bfbfbf'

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
              <Button size="small" type="primary" icon={<CopyOutlined />} onClick={() => void copyText(JSON.stringify(selected, null, 2), '记录详情 JSON')}>
                复制 JSON
              </Button>
            </div>
            <pre style={{ background: '#f5f5f5', padding: '16px', borderRadius: '4px', overflow: 'auto', maxHeight: '600px' }}>
              {JSON.stringify(selected, null, 2)}
            </pre>
          </div>
        )}
      </Modal>
    </div>
  )
}
