import { useState } from 'react'
import { Card, Tabs, Table, Button, Space, Select, Modal, message, Tag, Badge, DatePicker } from 'antd'
import { FileTextOutlined, CloseOutlined, CopyOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointRecord, PointType } from '../types'
import { POINT_TYPE_LABELS, BODY_FIELDS, getBodyKey, pointTypeLabel, pointTypeColor, resolvePointType } from '../types'
import { StationSelect, LinkSelect, PointSelect, BusinessTypeSelect } from '../components'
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
  pointType: PointType
  createTime: number
}

const DEFAULT_PAGE_SIZE = 50

export function RecordsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [businessType, setBusinessType] = useState('')
  const [activeTabs, setActiveTabs] = useState<TabInfo[]>([])
  const [activeKey, setActiveKey] = useState<string>('')
  const [tabData, setTabData] = useState<Map<string, TabData>>(new Map())
  const [selected, setSelected] = useState<PointRecord | null>(null)
  const { cotLabel } = useCotDict(props.settings, props.onError)
  const { asduLabel } = useAsduDict(props.settings, props.onError)
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  // 初始化 tab 数据
  const initTabData = (_pointType: PointType): TabData => {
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

      const updatedData = new Map(tabData)
      updatedData.set(tabId, {
        ...data,
        records: loadMore ? [...data.records, ...(res.records ?? [])] : (res.records ?? []),
        nextToken: res.nextPageToken ?? '',
        loading: false,
      })
      setTabData(updatedData)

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

  // 切换分页大小
  const changePageSize = (tabId: string, size: number) => {
    updateFilter(tabId, 'pageSize', size)
  }

  // 生成表格列
  const generateColumns = (pointType: PointType): ColumnsType<PointRecord> => {
    const columns: ColumnsType<PointRecord> = []

    // 记录时间（固定）
    columns.push({
      title: '时间',
      dataIndex: 'ts',
      key: 'ts',
      width: 180,
      fixed: 'left',
    })

    // 点位ID（固定）
    columns.push({
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 200,
      ellipsis: true,
    })

    // 基础头：传送原因、应用数据类型、信息体时标、业务类型，统一前置。
    columns.push({
      title: '传送原因',
      dataIndex: 'cot',
      key: 'cot',
      width: 140,
      render: (val) => `${val} ${cotLabel(val)}`,
    })
    columns.push({
      title: '应用数据类型',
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
      title: '信息体时标',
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
      title: '公共地址',
      dataIndex: 'coa',
      key: 'coa',
      width: 80,
      align: 'right',
    })

    // 信息体字段（显示所有字段）
    const bodyFieldDefs = BODY_FIELDS[pointType] || []

    for (const fieldDef of bodyFieldDefs) {
      columns.push({
        title: fieldDef.label,
        key: fieldDef.key,
        width: 120,
        render: (_, record) => {
          // 从 record 自身读取并转换 pointType
          const recordPointType = resolvePointType(record.pointType)
          if (!recordPointType) return '-'

          // 根据 record 的 pointType 获取对应的 body 字段名
          const recordBodyKey = getBodyKey(recordPointType)
          if (!recordBodyKey) return '-'

          const body = (record as any)[recordBodyKey]
          if (!body) return '-'
          const value = body[fieldDef.key]
          if (value === undefined || value === null) return '-'
          return fieldDef.render ? fieldDef.render(value) : String(value)
        },
      })
    }

    // 操作列
    columns.push({
      title: '操作',
      key: 'action',
      width: 100,
      fixed: 'right',
      render: (_, record) => (
        <Button type="link" size="small" onClick={() => setSelected(record)}>
          详情
        </Button>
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

    return (
      <div>
        {/* 查询条件 */}
        <Card size="small" style={{ marginBottom: 16 }}>
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Space wrap>
              <PointSelect
                settings={props.settings}
                stationId={stationId}
                linkId={linkId}
                businessType={businessType || undefined}
                value={data.pointId}
                onChange={(val: string | string[]) => updateFilter(tabId, 'pointId', typeof val === 'string' ? val : '')}
                placeholder="选择点位"
                style={{ width: 350 }}
                disabled={!stationId}
              />
            </Space>
            <Space wrap>
              <DatePicker
                showTime
                value={data.startTime}
                onChange={(val) => val && updateFilter(tabId, 'startTime', val)}
                format="YYYY-MM-DD HH:mm:ss"
                placeholder="开始时间"
              />
              <DatePicker
                showTime
                value={data.endTime}
                onChange={(val) => val && updateFilter(tabId, 'endTime', val)}
                format="YYYY-MM-DD HH:mm:ss"
                placeholder="结束时间"
              />
              <Select
                value={data.desc ? 'desc' : 'asc'}
                onChange={(val) => updateFilter(tabId, 'desc', val === 'desc')}
                style={{ width: 100 }}
                options={[
                  { label: '降序', value: 'desc' },
                  { label: '升序', value: 'asc' },
                ]}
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
              disabled={!data.pointId}
            >
              查询记录
            </Button>
            {data.nextToken && (
              <Button onClick={() => queryRecords(tabId, true)} loading={data.loading}>
                加载更多
              </Button>
            )}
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
            columns={generateColumns(pointType)}
            dataSource={data.records}
            rowKey={(record, index) => `${record.ts}-${index}`}
            loading={data.loading}
            pagination={false}
            locale={{ emptyText: '选择点位并设置时间范围后查询' }}
            scroll={{ x: 2800 }}
            size="small"
          />
        </Card>
      </div>
    )
  }

  // 可选的数据类型（排除 UNKNOWN）
  const availableTypes = Object.entries(POINT_TYPE_LABELS)
    .filter(([value]) => Number(value) !== 20)
    .map(([value, { label }]) => ({
      label,
      value: Number(value),
    }))

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>原始记录</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          按业务类型筛选点位，查询单点位历史记录；支持多 Tab 对比与时间游标分页
        </p>
      </div>

      {/* 顶部过滤栏 */}
      <Card style={{ marginBottom: 16 }}>
        <Space wrap>
          <StationSelect
            settings={props.settings}
            value={stationId}
            onChange={(val) => setStationId(Array.isArray(val) ? val[0] || '' : val || '')}
            style={{ width: 200 }}
          />
          <LinkSelect
            settings={props.settings}
            stationId={stationId}
            value={linkId}
            onChange={(val) => setLinkId(Array.isArray(val) ? val[0] || '' : val || '')}
            style={{ width: 200 }}
          />
          <BusinessTypeSelect
            settings={props.settings}
            value={businessType}
            onChange={(val) => {
              setBusinessType(typeof val === 'string' ? val : '')
              // 业务类型变化后，已选点位可能不在新范围内，统一清空。
              const updated = new Map(tabData)
              for (const [id, tab] of updated) {
                updated.set(id, { ...tab, pointId: '', records: [], nextToken: '' })
              }
              setTabData(updated)
            }}
            placeholder="按业务类型筛选点位"
            style={{ width: 200 }}
          />
          <Select
            key={activeTabs.length}
            placeholder="选择数据类型添加 Tab"
            style={{ width: 240 }}
            onChange={(value) => value !== undefined && addTab(value as PointType)}
            value={undefined}
            options={availableTypes}
            showSearch
            filterOption={(input, option) =>
              (option?.label ?? '').toLowerCase().includes(input.toLowerCase())
            }
          />
        </Space>
      </Card>

      {/* 多 Tab 展示 */}
      {activeTabs.length === 0 ? (
        <Card>
          <div style={{ textAlign: 'center', padding: '60px 0', color: '#999' }}>
            <p style={{ fontSize: 16, marginBottom: 8 }}>选择站点和数据类型开始查询</p>
            <p style={{ fontSize: 14 }}>每个 Tab 对应一个数据类型，查询该类型下单个点位的历史记录</p>
          </div>
        </Card>
      ) : (
        <Tabs
          type="card"
          activeKey={activeKey}
          onChange={setActiveKey}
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
            <div style={{ display: 'flex', justifyContent: 'flex-end', marginBottom: 8 }}>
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
