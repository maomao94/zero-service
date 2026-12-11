import React, { useState } from 'react'
import { Card, Table, Button, Input, Space, Select, message, Modal, Form, InputNumber, Radio, Tag, Tooltip, Alert } from 'antd'
import { SearchOutlined, ReloadOutlined, PlusOutlined, EditOutlined, ClearOutlined, DeleteOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointMappingItem, StationItem, LinkItem, DeviceItem, TableSummary } from '../types'
import { StationSelect, LinkSelect, DeviceSelect, BusinessTypeSelect, DangerConfirmModal } from '../components'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

export function PointsPage(props: Props) {
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [keyword, setKeyword] = useState('')
  const [items, setItems] = useState<PointMappingItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [loading, setLoading] = useState(false)
  const [stations, setStations] = useState<StationItem[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])
  const [bizTypes, setBizTypes] = useState<{ code: string; name: string; enabled: boolean }[]>([])
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [pointOptions, setPointOptions] = useState<PointMappingItem[]>([])
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])
  const [modalVisible, setModalVisible] = useState(false)
  const [editMode, setEditMode] = useState(false)
  const [currentRecord, setCurrentRecord] = useState<PointMappingItem | null>(null)
  const [form] = Form.useForm()

  // 删除点位子表状态
  const [deleteRecord, setDeleteRecord] = useState<PointMappingItem | null>(null)
  const [deleteStable, setDeleteStable] = useState('')
  const [deleteStables, setDeleteStables] = useState<TableSummary[]>([])
  const [deleteStableLoading, setDeleteStableLoading] = useState(false)
  const [deleteSubmitting, setDeleteSubmitting] = useState(false)

  // 点位搜索状态
  const [pointSearchKeyword, setPointSearchKeyword] = useState('')
  const [pointPageNum, setPointPageNum] = useState(1)
  const [pointLoading, setPointLoading] = useState(false)
  const [pointHasMore, setPointHasMore] = useState(false)

  // 设备搜索状态
  const [deviceSearchKeyword, setDeviceSearchKeyword] = useState('')
  const [devicePageNum, setDevicePageNum] = useState(1)
  const [deviceLoading, setDeviceLoading] = useState(false)
  const [deviceHasMore, setDeviceHasMore] = useState(false)

  async function loadStations() {
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {})
      setStations(res.items ?? [])
    } catch (error) {
      message.error('加载场站失败')
    }
  }

  async function loadLinks(stationId: string) {
    if (!stationId) {
      setLinks([])
      return
    }
    try {
      const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
        stationId,
      })
      setLinks(res.items ?? [])
    } catch (error) {
      message.error('加载装置失败')
    }
  }

  async function loadBusinessTypes() {
    try {
      const res = await invoke<{ items: { code: string; name: string; enabled: boolean }[] }>(
        props.settings,
        'iecscope.listBusinessTypes',
        { includeDisabled: false }
      )
      setBizTypes((res.items ?? []).sort((a, b) => a.name.localeCompare(b.name)))
    } catch (error) {
      message.error('加载业务类型失败')
    }
  }

  async function loadDevices(stationId: string) {
    if (!stationId) {
      setDevices([])
      return
    }
    try {
      const res = await invoke<{ items: DeviceItem[]; total: number }>(
        props.settings,
        'iecscope.listDevices',
        { stationId, pageSize: 200, pageNum: 1 }
      )
      setDevices(res.items ?? [])
      setDeviceHasMore(res.total > 200)
      setDevicePageNum(1)
      setDeviceSearchKeyword('')
    } catch (error) {
      message.error('加载设备失败')
    }
  }

  async function loadPoints(stationId: string, linkId?: string) {
    if (!stationId) {
      setPointOptions([])
      return
    }
    try {
      // listPoints 的过滤参数是 linkKey（业务键），而全局状态存的是 linkId（技术标识）。
      // 需要从已加载的 links 列表中通过 linkId 反查 linkKey。
      const targetLink = links.find((l) => l.linkId === linkId)
      const res = await invoke<{ items: PointMappingItem[]; total: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId,
          linkKey: targetLink?.linkKey || undefined,
          pageSize: 200,
          pageNum: 1
        }
      )
      setPointOptions(res.items ?? [])
      setPointHasMore(res.total > 200)
      setPointPageNum(1)
      setPointSearchKeyword('')
    } catch (error) {
      message.error('加载点位列表失败')
    }
  }

  // 点位搜索函数
  async function searchPoints(keyword: string, page: number = 1, append: boolean = false) {
    if (!props.stationId) return
    setPointLoading(true)
    try {
      const res = await invoke<{ items: PointMappingItem[]; total: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: props.stationId,
          keyword: keyword || undefined,
          pageSize: 50,
          pageNum: page,
        }
      )
      if (append) {
        setPointOptions([...pointOptions, ...(res.items ?? [])])
      } else {
        setPointOptions(res.items ?? [])
      }
      const hasMore = page * 50 < res.total
      setPointHasMore(hasMore)
      setPointPageNum(page)
      setPointSearchKeyword(keyword)
    } catch (error) {
      message.error('搜索点位失败')
    } finally {
      setPointLoading(false)
    }
  }

  // 点位滚动加载
  function handlePointScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && pointHasMore && !pointLoading) {
      void searchPoints(pointSearchKeyword, pointPageNum + 1, true)
    }
  }

  // 设备搜索函数
  async function searchDevices(keyword: string, page: number = 1, append: boolean = false) {
    if (!props.stationId) return
    setDeviceLoading(true)
    try {
      const res = await invoke<{ items: DeviceItem[]; total: number }>(
        props.settings,
        'iecscope.listDevices',
        {
          stationId: props.stationId,
          keyword: keyword || undefined,
          pageSize: 50,
          pageNum: page,
        }
      )
      if (append) {
        setDevices([...devices, ...(res.items ?? [])])
      } else {
        setDevices(res.items ?? [])
      }
      const hasMore = page * 50 < res.total
      setDeviceHasMore(hasMore)
      setDevicePageNum(page)
      setDeviceSearchKeyword(keyword)
    } catch (error) {
      message.error('搜索设备失败')
    } finally {
      setDeviceLoading(false)
    }
  }

  // 设备滚动加载
  function handleDeviceScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && deviceHasMore && !deviceLoading) {
      void searchDevices(deviceSearchKeyword, devicePageNum + 1, true)
    }
  }

  React.useEffect(() => {
    if (stations.length === 0) void loadStations()
    if (bizTypes.length === 0) void loadBusinessTypes()
  }, [])

  // 加载links和devices（依赖stationId）
  React.useEffect(() => {
    void loadLinks(props.stationId)
    void loadDevices(props.stationId)
  }, [props.stationId])

  // 加载points（依赖stationId、linkId和links，因为loadPoints内部使用links.find反查linkKey）
  React.useEffect(() => {
    void loadPoints(props.stationId, props.linkId)
  }, [props.stationId, props.linkId, links])

  async function query(page: number, size?: number) {
    const actualSize = size ?? pageSize
    setLoading(true)
    setPageNum(page)
    if (size !== undefined) {
      setPageSize(size)
    }
    try {
      const res = await invoke<{ items: PointMappingItem[]; total: number; pageNum: number; pageSize: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: props.stationId || undefined,
          linkKey: props.linkId ? links.find(l => l.linkId === props.linkId)?.linkKey : undefined,
          deviceIds: deviceIds.length > 0 ? deviceIds : undefined,
          pointIds: pointIds.length > 0 ? pointIds : undefined,
          businessType: businessType || undefined,
          keyword: keyword || undefined,
          pageSize: actualSize,
          pageNum: page,
        }
      )
      setItems(res.items ?? [])
      setTotal(res.total ?? 0)
      message.success(`加载了 ${res.items?.length ?? 0} 条点位映射`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  // 新增点位映射
  async function createPointMapping(values: any) {
    try {
      const targetLink = links.find(l => l.linkId === values.linkId)
      await invoke(props.settings, 'ieccaller.createPointMapping', {
        station: values.station,
        linkKey: targetLink?.linkKey || values.linkId,
        host: values.host || undefined,
        port: values.port || undefined,
        coa: values.coa,
        ioa: values.ioa,
        deviceId: values.deviceId || undefined,
        businessType: values.businessType || undefined,
        enablePush: values.enablePush,
        description: values.description || undefined,
        deptCode: values.deptCode || undefined,
        ext1: values.ext1 || undefined,
        ext2: values.ext2 || undefined,
        ext3: values.ext3 || undefined,
        ext4: values.ext4 || undefined,
        ext5: values.ext5 || undefined,
      })
      message.success('新增成功')
      setModalVisible(false)
      form.resetFields()
      void query(pageNum)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`新增失败: ${msg}`)
    }
  }

  // 编辑点位映射
  async function updatePointMapping(values: any) {
    if (!currentRecord?.id) return
    try {
      await invoke(props.settings, 'ieccaller.updatePointMapping', {
        id: String(currentRecord.id),
        deviceId: values.deviceId || undefined,
        businessType: values.businessType || undefined,
        enablePush: values.enablePush,
        description: values.description || undefined,
        ext1: values.ext1 || undefined,
        ext2: values.ext2 || undefined,
        ext3: values.ext3 || undefined,
        ext4: values.ext4 || undefined,
        ext5: values.ext5 || undefined,
      })
      message.success('更新成功')
      setModalVisible(false)
      form.resetFields()
      setCurrentRecord(null)
      void query(pageNum)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`更新失败: ${msg}`)
    }
  }

  // 批量清空缓存
  async function clearCache() {
    if (selectedRowKeys.length === 0) {
      message.warning('请先选择要清空缓存的点位')
      return
    }
    Modal.confirm({
      title: '确认清空缓存',
      content: `确定要清空 ${selectedRowKeys.length} 个点位的缓存吗？`,
      onOk: async () => {
        try {
          const res = await invoke<{ clearedCount: number }>(
            props.settings,
            'ieccaller.clearPointMappingCache',
            {
              keys: selectedRowKeys.map(String),
            }
          )
          message.success(`成功清空 ${res.clearedCount} 个点位的缓存`)
          setSelectedRowKeys([])
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          message.error(`清空缓存失败: ${msg}`)
        }
      },
    })
  }

  // 加载超表目录：删除点位子表需要显式指定所属超表。
  async function loadStables() {
    setDeleteStableLoading(true)
    try {
      const res = await invoke<{ tables: TableSummary[] }>(props.settings, 'iecscope.listTables', {})
      setDeleteStables(
        (res.tables ?? []).slice().sort((a, b) => a.stable.localeCompare(b.stable))
      )
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`加载超表目录失败: ${msg}`)
    } finally {
      setDeleteStableLoading(false)
    }
  }

  // 打开删除子表确认弹窗。
  function openDeleteSubtable(record: PointMappingItem) {
    setDeleteRecord(record)
    setDeleteStable('')
    if (deleteStables.length === 0) void loadStables()
  }

  // 删除点位子表：后端按 <超表前缀>_<pointId> 删除，子表不存在时幂等返回。
  async function deletePointSubtable() {
    const record = deleteRecord
    if (!record || !deleteStable) return
    setDeleteSubmitting(true)
    try {
      const res = await invoke<{ stable: string; pointId: string; table: string; existed: boolean }>(
        props.settings,
        'iecscope.deletePointSubtable',
        {
          stable: deleteStable,
          pointId: record.pointId,
        }
      )
      if (res.existed) {
        message.success(`已删除子表 ${res.table}`)
      } else {
        message.warning(`${res.table} 不存在，无需删除（幂等成功）`)
      }
      setDeleteRecord(null)
      setDeleteStable('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`删除点表失败: ${msg}`)
    } finally {
      setDeleteSubmitting(false)
    }
  }

  async function handleSubmit() {
    try {
      const values = await form.validateFields()
      if (editMode) {
        await updatePointMapping(values)
      } else {
        await createPointMapping(values)
      }
    } catch (error) {
      console.error('表单验证失败', error)
    }
  }

  function openCreateModal() {
    setEditMode(false)
    setCurrentRecord(null)
    form.resetFields()
    setModalVisible(true)
    // 如果已选择场站，加载该场站的设备列表
    if (props.stationId) {
      void loadDevices(props.stationId)
    }
  }

  function openEditModal(record: PointMappingItem) {
    setEditMode(true)
    setCurrentRecord(record)
    form.setFieldsValue({
      deviceId: record.deviceId,
      businessType: record.businessType,
      enablePush: record.enablePush,
      description: record.description,
      ext1: record.ext1 || '',
      ext2: record.ext2 || '',
      ext3: record.ext3 || '',
      ext4: record.ext4 || '',
      ext5: record.ext5 || '',
    })
    setModalVisible(true)
    // 加载该点位所属场站的设备列表
    void loadDevices(record.stationId)
  }

  const columns: ColumnsType<PointMappingItem> = [
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 200,
      fixed: 'left',
      render: (text) => <code style={{ fontSize: '12px', color: '#1890ff' }}>{text}</code>,
    },
    {
      title: '场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 120,
    },
    {
      title: '机构编码',
      dataIndex: 'deptCode',
      key: 'deptCode',
      width: 120,
      render: (text) => text || '-',
    },
    {
      title: '装置业务键',
      dataIndex: 'linkKey',
      key: 'linkKey',
      width: 150,
      render: (text) => <code style={{ fontSize: '12px' }}>{text}</code>,
    },
    {
      title: '从站地址',
      dataIndex: 'host',
      key: 'host',
      width: 150,
    },
    {
      title: '端口',
      dataIndex: 'port',
      key: 'port',
      width: 80,
      align: 'right',
    },
    {
      title: 'COA',
      dataIndex: 'coa',
      key: 'coa',
      width: 80,
      align: 'right',
    },
    {
      title: 'IOA',
      dataIndex: 'ioa',
      key: 'ioa',
      width: 80,
      align: 'right',
    },
    {
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 150,
      render: (text) => {
        if (text === '__unassigned__') return '未分配'
        return text || '-'
      },
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 150,
      render: (text) => text || '-',
    },
    {
      title: '业务类型',
      dataIndex: 'businessType',
      key: 'businessType',
      width: 120,
      render: (text) => {
        if (!text) return '-'
        return bizTypes.find((item) => item.code === text)?.name ?? text
      },
    },
    {
      title: '允许推送',
      dataIndex: 'enablePush',
      key: 'enablePush',
      width: 100,
      render: (val) => (
        <span style={{ color: Number(val) === 1 ? '#52c41a' : '#d9d9d9' }}>
          {Number(val) === 1 ? '是' : '否'}
        </span>
      ),
    },
    {
      title: '备注',
      dataIndex: 'description',
      key: 'description',
      width: 200,
      render: (text) => text || '-',
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 160,
      render: (text) => text || '-',
    },
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 160,
      render: (text) => text || '-',
    },
    {
      title: '操作',
      key: 'action',
      width: 190,
      fixed: 'right',
      render: (_, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEditModal(record)}
          >
            编辑
          </Button>
          <Tooltip title={record.pointId ? '删除该点位在时序库中的子表及全部数据' : '该映射缺少点位 ID，无法定位子表'}>
            <Button
              type="link"
              size="small"
              danger
              icon={<DeleteOutlined />}
              disabled={!record.pointId}
              onClick={() => openDeleteSubtable(record)}
            >
              删除点表
            </Button>
          </Tooltip>
        </Space>
      ),
    },
  ]

  const rowSelection = {
    selectedRowKeys,
    onChange: setSelectedRowKeys,
  }

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>点位映射</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          查询关系库点位配置信息（映射关系、业务归属），支持新增、编辑、批量清空缓存与删除时序子表。单次最多返回 200 条，建议使用筛选条件精确查询
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <StationSelect
              settings={props.settings}
              value={props.stationId}
              onChange={props.onStationChange}
              style={{ width: 200 }}
              placeholder="选择场站"
              allowClear
            />
            <LinkSelect
              settings={props.settings}
              stationId={props.stationId}
              value={props.linkId}
              onChange={(val: string | string[]) => props.onLinkChange(Array.isArray(val) ? val[0] || '' : val || '')}
              placeholder="选择装置"
              style={{ width: 250 }}
              allowClear
            />
            <Select
              mode="tags"
              placeholder="设备ID（可多选）"
              value={deviceIds}
              onChange={setDeviceIds}
              style={{ width: 250 }}
              allowClear
              showSearch
              disabled={!props.stationId}
              loading={deviceLoading}
              onSearch={(value) => {
                if (value) {
                  void searchDevices(value, 1, false)
                } else {
                  void loadDevices(props.stationId)
                }
              }}
              onPopupScroll={handleDeviceScroll}
              options={devices.map((d) => ({
                label: (
                  <Tooltip
                    title={
                      <div>
                        <div><strong>设备ID：</strong>{d.deviceId}</div>
                        <div><strong>设备名称：</strong>{d.deviceName || '-'}</div>
                        <div><strong>所属站点：</strong>{d.stationId}</div>
                        <div><strong>关联点位：</strong>{d.pointCount}个</div>
                      </div>
                    }
                    placement="right"
                    mouseEnterDelay={0.3}
                  >
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                      <div>{d.deviceId} {d.deviceName && `(${d.deviceName})`}</div>
                      <div style={{ display: 'flex', gap: '4px' }}>
                        <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          站点：{d.stationId}
                        </Tag>
                        <Tag color="green" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          {d.pointCount}个点位
                        </Tag>
                      </div>
                    </div>
                  </Tooltip>
                ),
                value: d.deviceId
              }))}
              filterOption={false}
              maxTagCount="responsive"
            />
            <Select
              placeholder="业务类型"
              value={businessType || undefined}
              onChange={(value) => setBusinessType(value || '')}
              style={{ width: 180 }}
              allowClear
              showSearch
              options={bizTypes.map((bt) => ({ label: `${bt.name} (${bt.code})`, value: bt.code }))}
            />
            <Select
              mode="tags"
              placeholder="点位ID（可多选或输入，最多200个）"
              value={pointIds}
              onChange={setPointIds}
              style={{ width: 280 }}
              allowClear
              showSearch
              loading={pointLoading}
              disabled={!props.stationId}
              onSearch={(value) => {
                if (value) {
                  void searchPoints(value, 1, false)
                } else {
                  void loadPoints(props.stationId, props.linkId)
                }
              }}
              onPopupScroll={handlePointScroll}
              maxTagCount="responsive"
              maxCount={200}
              options={pointOptions.map((p) => ({
                label: (
                  <Tooltip
                    title={
                      <div>
                        <div><strong>点位ID：</strong>{p.pointId}</div>
                        <div><strong>所属站点：</strong>{p.stationId}</div>
                        <div><strong>所属装置：</strong>{p.linkKey}</div>
                        <div><strong>设备ID：</strong>{p.deviceId || '-'}</div>
                        <div><strong>设备名称：</strong>{p.deviceName || '-'}</div>
                        <div><strong>业务类型：</strong>{p.businessType ? (bizTypes.find((item) => item.code === p.businessType)?.name ?? p.businessType) : '-'}</div>
                      </div>
                    }
                    placement="right"
                    mouseEnterDelay={0.3}
                  >
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                      <div>{p.pointId}</div>
                      <div style={{ display: 'flex', gap: '4px' }}>
                        <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          站点：{p.stationId}
                        </Tag>
                        <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          装置：{p.linkKey}
                        </Tag>
                      </div>
                    </div>
                  </Tooltip>
                ),
                value: p.pointId
              }))}
              filterOption={false}
            />
            <Input
              placeholder="搜索点位ID/设备ID/设备名称"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              style={{ width: 240 }}
              allowClear
              onPressEnter={() => void query(1)}
            />
          </Space>
          <Space>
            <Button type="primary" icon={<SearchOutlined />} onClick={() => void query(1)} loading={loading}>
              查询点位
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => void query(pageNum)} loading={loading}>
              刷新
            </Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreateModal}>
              新增点位映射
            </Button>
            <Button
              icon={<ClearOutlined />}
              onClick={clearCache}
              disabled={selectedRowKeys.length === 0}
            >
              批量清空缓存 ({selectedRowKeys.length})
            </Button>
          </Space>
        </Space>
      </Card>

      <Card title={`点位映射（${items.length} / ${total}）`}>
        <Table
          columns={columns}
          dataSource={items}
          rowKey="pointId"
          loading={loading}
          rowSelection={rowSelection}
          pagination={{
            current: pageNum,
            pageSize: pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (t) => `共 ${t} 条`,
            pageSizeOptions: ['20', '50', '100', '200'],
            onChange: (page, size) => {
              setPageNum(page)
              setPageSize(size || pageSize)
              void query(page, size || pageSize)
            },
          }}
          locale={{ emptyText: '暂无数据。请选择场站或输入筛选条件后点击「查询点位」' }}
          scroll={{ x: 1400 }}
        />
      </Card>

      {/* 新增/编辑对话框 */}
      <Modal
        title={editMode ? '编辑点位映射' : '新增点位映射'}
        open={modalVisible}
        onOk={handleSubmit}
        onCancel={() => {
          setModalVisible(false)
          form.resetFields()
          setCurrentRecord(null)
        }}
        okText="确定"
        cancelText="取消"
        width={700}
      >
        <Form
          form={form}
          layout="vertical"
          autoComplete="off"
        >
          {!editMode && (
            <>
              <Alert
                message="建议通过主站自动初始化点位"
                description="手动创建点位映射较为繁琐，建议使用主站的自动初始化功能批量创建点位配置"
                type="info"
                showIcon
                style={{ marginBottom: 16 }}
                closable
              />
              <Form.Item
                label="场站标识"
                name="station"
                rules={[{ required: true, message: '请选择场站' }]}
              >
                <StationSelect
                  settings={props.settings}
                  placeholder="选择场站"
                  allowClear
                />
              </Form.Item>
              <Form.Item
                label="选择装置"
                name="linkId"
                rules={[{ required: true, message: '请选择装置' }]}
              >
                <LinkSelect
                  settings={props.settings}
                  stationId={form.getFieldValue('station')}
                  placeholder="选择装置"
                  allowClear
                />
              </Form.Item>
              <Space style={{ width: '100%' }} size="large">
                <Form.Item
                  label="从站地址（可选）"
                  name="host"
                  style={{ marginBottom: 0 }}
                >
                  <Input placeholder="例如: 192.168.1.100" style={{ width: 200 }} />
                </Form.Item>
                <Form.Item
                  label="端口（可选）"
                  name="port"
                  style={{ marginBottom: 0 }}
                >
                  <InputNumber placeholder="2404" min={1} max={65535} style={{ width: 120 }} />
                </Form.Item>
              </Space>
              <Space style={{ width: '100%' }} size="large">
                <Form.Item
                  label="公共地址 (COA)"
                  name="coa"
                  rules={[{ required: true, message: '请输入 COA' }]}
                  style={{ marginBottom: 0 }}
                >
                  <InputNumber placeholder="1" min={0} max={65535} style={{ width: 150 }} />
                </Form.Item>
                <Form.Item
                  label="信息对象地址 (IOA)"
                  name="ioa"
                  rules={[{ required: true, message: '请输入 IOA' }]}
                  style={{ marginBottom: 0 }}
                >
                  <InputNumber placeholder="1" min={0} max={16777215} style={{ width: 150 }} />
                </Form.Item>
              </Space>
            </>
          )}
          {editMode && (
            <div style={{ padding: '12px', background: '#f5f5f5', borderRadius: '4px', marginBottom: 16 }}>
              <div><strong>点位ID:</strong> {currentRecord?.pointId}</div>
              <div><strong>场站:</strong> {currentRecord?.stationId}</div>
              <div><strong>装置业务键:</strong> {currentRecord?.linkKey}</div>
              <div><strong>COA:</strong> {currentRecord?.coa} / <strong>IOA:</strong> {currentRecord?.ioa}</div>
            </div>
          )}
          <Form.Item
            label="设备ID（可选）"
            name="deviceId"
          >
            <DeviceSelect
              settings={props.settings}
              stationId={form.getFieldValue('station')}
              placeholder="选择设备或留空"
              allowClear
            />
          </Form.Item>
          <Form.Item
            label="业务类型（可选）"
            name="businessType"
          >
            <BusinessTypeSelect
              settings={props.settings}
              placeholder="选择业务类型或留空"
              allowClear
            />
          </Form.Item>
          <Form.Item
            label="是否允许推送"
            name="enablePush"
            rules={[{ required: true, message: '请选择是否允许推送' }]}
            initialValue={1}
          >
            <Radio.Group>
              <Radio value={1}>允许</Radio>
              <Radio value={0}>不允许</Radio>
            </Radio.Group>
          </Form.Item>
          <Form.Item
            label="备注"
            name="description"
          >
            <Input.TextArea rows={3} placeholder="可选" />
          </Form.Item>
          <Form.Item
            label="扩展字段1"
            name="ext1"
            tooltip="用于主题拆分和业务透传，例如: alarm, normal, control"
          >
            <Input placeholder="可选，例如: alarm" maxLength={64} />
          </Form.Item>
          <Form.Item
            label="扩展字段2"
            name="ext2"
          >
            <Input placeholder="可选" maxLength={64} />
          </Form.Item>
          <Form.Item
            label="扩展字段3"
            name="ext3"
          >
            <Input placeholder="可选" maxLength={64} />
          </Form.Item>
          <Form.Item
            label="扩展字段4"
            name="ext4"
          >
            <Input placeholder="可选" maxLength={64} />
          </Form.Item>
          <Form.Item
            label="扩展字段5"
            name="ext5"
          >
            <Input placeholder="可选" maxLength={64} />
          </Form.Item>
          {!editMode && (
            <Form.Item
              label="机构代码（可选）"
              name="deptCode"
            >
              <Input placeholder="可选" />
            </Form.Item>
          )}
        </Form>
      </Modal>

      {/* 删除点位子表确认对话框 */}
      <DangerConfirmModal
        open={!!deleteRecord}
        title="删除点位子表"
        warning={
          <>
            将删除点位 <code>{deleteRecord?.pointId}</code> 在所选超表下的子表及其全部历史数据，删除后不可恢复。
            写入侧已支持按需自动重建子表，删除后无需重启服务。
          </>
        }
        target={deleteRecord?.pointId ?? ''}
        targetLabel="点位 ID"
        okText="删除子表"
        loading={deleteSubmitting}
        okDisabled={!deleteStable}
        onOk={deletePointSubtable}
        onCancel={() => {
          setDeleteRecord(null)
          setDeleteStable('')
        }}
      >
        {deleteRecord && (
          <>
            <div style={{ padding: '12px', background: '#f5f5f5', borderRadius: '4px' }}>
              <div><strong>点位ID:</strong> {deleteRecord.pointId}</div>
              <div><strong>场站:</strong> {deleteRecord.stationId}</div>
              <div><strong>装置业务键:</strong> {deleteRecord.linkKey}</div>
              <div><strong>COA:</strong> {deleteRecord.coa} / <strong>IOA:</strong> {deleteRecord.ioa}</div>
            </div>
            <div style={{ marginTop: 12 }}>
              <div style={{ marginBottom: 6 }}>
                所属超表 <span style={{ color: '#ff4d4f' }}>*</span>
              </div>
              <Select
                style={{ width: '100%' }}
                showSearch
                allowClear
                loading={deleteStableLoading}
                value={deleteStable || undefined}
                onChange={(value) => setDeleteStable(value || '')}
                placeholder="选择该点位数据所在的超表"
                optionFilterProp="label"
                options={deleteStables.map((item) => ({
                  label: item.comment ? `${item.stable}（${item.comment}）` : item.stable,
                  value: item.stable,
                }))}
              />
              <div style={{ color: '#999', fontSize: 12, marginTop: 6 }}>
                子表名由超表前缀 + 点位 ID 生成。选错超表不会删除任何数据，并会提示子表不存在。
              </div>
            </div>
          </>
        )}
      </DangerConfirmModal>
    </div>
  )
}
