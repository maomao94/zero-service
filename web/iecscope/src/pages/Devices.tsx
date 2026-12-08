import { useState, useEffect } from 'react'
import { Card, Table, Button, Input, Space, Select, Modal, Form, message, Tag, Tooltip } from 'antd'
import { SearchOutlined, PlusOutlined, EditOutlined, DeleteOutlined, ReloadOutlined, ClearOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationItem, LinkItem, DeviceItem } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function DevicesPage(props: Props) {
  // 筛选条件
  const [stationId, setStationId] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  const [keyword, setKeyword] = useState('')

  // 分页数据
  const [items, setItems] = useState<DeviceItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [loading, setLoading] = useState(false)

  // 下拉选项
  const [stations, setStations] = useState<StationItem[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])

  // 多选
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])

  // CRUD 对话框
  const [modalVisible, setModalVisible] = useState(false)
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create')
  const [form] = Form.useForm()

  // 详情弹窗（查看设备绑定的点位）
  const [detailModalVisible, setDetailModalVisible] = useState(false)
  const [currentDevice, setCurrentDevice] = useState<DeviceItem | null>(null)
  const [devicePoints, setDevicePoints] = useState<any[]>([])
  const [devicePointsLoading, setDevicePointsLoading] = useState(false)
  const [devicePointsTotal, setDevicePointsTotal] = useState(0)
  const [devicePointsPageNum, setDevicePointsPageNum] = useState(1)
  const [devicePointsPageSize, setDevicePointsPageSize] = useState(20)

  // 加载场站列表
  async function loadStations() {
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {})
      setStations(res.items ?? [])
    } catch (error) {
      message.error('加载场站失败')
    }
  }

  // 加载装置列表
  async function loadLinks(station: string) {
    if (!station) {
      setLinks([])
      return
    }
    try {
      const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
        stationId: station,
      })
      setLinks(res.items ?? [])
    } catch (error) {
      message.error('加载装置失败')
    }
  }

  // 初始化
  useEffect(() => {
    if (stations.length === 0) void loadStations()
  }, [])

  useEffect(() => {
    void loadLinks(stationId)
  }, [stationId])

  // 查询设备列表（常规分页）
  async function queryDevices(page: number, size: number) {
    setLoading(true)
    try {
      const res = await invoke<{ items: DeviceItem[]; total: number; pageNum: number; pageSize: number }>(
        props.settings,
        'iecscope.listDevices',
        {
          stationId: stationId || undefined,
          linkIds: linkIds.length > 0 ? linkIds : undefined,
          keyword: keyword || undefined,
          pageSize: size,
          pageNum: page,
        }
      )
      setItems(res.items ?? [])
      setTotal(res.total ?? 0)
      setPageNum(res.pageNum ?? page)
      setPageSize(res.pageSize ?? size)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  // 加载设备绑定的点位列表
  async function loadDevicePoints(device: DeviceItem, page: number, size: number) {
    setDevicePointsLoading(true)
    try {
      const res = await invoke<{ items: any[]; total: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: device.stationId,
          deviceIds: [device.deviceId],
          pageSize: size,
          pageNum: page,
        }
      )
      setDevicePoints(res.items ?? [])
      setDevicePointsTotal(res.total ?? 0)
      setDevicePointsPageNum(page)
      setDevicePointsPageSize(size)
    } catch (error) {
      message.error('加载设备点位失败')
    } finally {
      setDevicePointsLoading(false)
    }
  }

  // 打开设备详情弹窗
  function showDeviceDetails(device: DeviceItem) {
    setCurrentDevice(device)
    setDetailModalVisible(true)
    setDevicePointsPageNum(1)
    setDevicePointsPageSize(20)
    void loadDevicePoints(device, 1, 20)
  }

  // 创建设备
  async function createDevice(values: any) {
    try {
      await invoke(props.settings, 'ieccaller.createDevice', {
        station: values.station,
        deviceId: values.deviceId,
        deviceName: values.deviceName,
        deptCode: values.deptCode || '',
      })
      message.success('创建成功')
      setModalVisible(false)
      form.resetFields()
      void queryDevices(pageNum, pageSize)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`创建失败: ${msg}`)
    }
  }

  // 更新设备
  async function updateDevice(values: any) {
    try {
      await invoke(props.settings, 'ieccaller.updateDevice', {
        id: values.id,
        deviceName: values.deviceName,
        deptCode: values.deptCode || '',
      })
      message.success('更新成功')
      setModalVisible(false)
      form.resetFields()
      void queryDevices(pageNum, pageSize)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`更新失败: ${msg}`)
    }
  }

  // 删除设备
  async function deleteDevice(id: string, deviceId: string) {
    Modal.confirm({
      title: '确认删除',
      content: `确定要删除设备 ${deviceId} 吗？如果该设备有关联点位，删除将失败。`,
      okText: '删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          await invoke(props.settings, 'ieccaller.deleteDevice', {
            id,
          })
          message.success('删除成功')
          void queryDevices(pageNum, pageSize)
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          message.error(`删除失败: ${msg}`)
        }
      },
    })
  }

  // 批量清空设备缓存
  async function clearDeviceCache() {
    if (selectedRowKeys.length === 0) {
      message.warning('请先选择要清空缓存的设备')
      return
    }

    // 解析 selectedRowKeys（格式: station-deviceId）
    const deviceInfos = selectedRowKeys.map((key) => {
      const parts = String(key).split('-')
      return {
        station: parts[0],
        deviceId: parts.slice(1).join('-'), // 处理 deviceId 中可能包含 '-' 的情况
      }
    })

    Modal.confirm({
      title: '确认清空缓存',
      content: `确定要清空 ${selectedRowKeys.length} 个设备下所有点位的缓存吗？`,
      onOk: async () => {
        try {
          const res = await invoke<{ clearedCount: number }>(
            props.settings,
            'ieccaller.clearPointMappingCache',
            {
              deviceInfos,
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

  // 打开新增对话框
  function openCreateModal() {
    setModalMode('create')
    form.resetFields()
    if (stationId) {
      form.setFieldsValue({ station: stationId })
    }
    setModalVisible(true)
  }

  // 打开编辑对话框
  function openEditModal(device: DeviceItem) {
    setModalMode('edit')
    form.setFieldsValue({
      id: device.id,
      station: device.stationId,
      deviceId: device.deviceId,
      deviceName: device.deviceName,
      deptCode: device.deptCode,
    })
    setModalVisible(true)
  }

  // 提交表单
  async function handleSubmit() {
    try {
      const values = await form.validateFields()
      if (modalMode === 'create') {
        await createDevice(values)
      } else {
        await updateDevice(values)
      }
    } catch (error) {
      console.error('表单验证失败', error)
    }
  }

  const columns: ColumnsType<DeviceItem> = [
    {
      title: '场站',
      dataIndex: 'stationId',
      key: 'station',
      width: 120,
    },
    {
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 200,
      render: (text) => <code style={{ color: '#1890ff' }}>{text}</code>,
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 200,
      render: (text) => text || '-',
    },
    {
      title: '机构编码',
      dataIndex: 'deptCode',
      key: 'deptCode',
      width: 150,
      render: (text) => text || '-',
    },
    {
      title: '关联点位数',
      dataIndex: 'pointCount',
      key: 'pointCount',
      width: 120,
      align: 'right',
      render: (val) => (val != null ? Number(val).toLocaleString() : '-'),
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 180,
      render: (text) => text || '-',
    },
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 180,
      render: (text) => text || '-',
    },
    {
      title: '操作',
      key: 'actions',
      width: 150,
      fixed: 'right',
      render: (_, record) => (
        <Space size="small">
          <Button
            type="link"
            size="small"
            icon={<SearchOutlined />}
            onClick={() => showDeviceDetails(record)}
          >
            详情
          </Button>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEditModal(record)}
          >
            编辑
          </Button>
          <Button
            type="link"
            size="small"
            danger
            icon={<DeleteOutlined />}
            onClick={() => deleteDevice(record.id, record.deviceId)}
          >
            删除
          </Button>
        </Space>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>设备管理</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          设备信息维护，支持新增、编辑、删除、分页查询和批量清空设备缓存
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <Select
              placeholder="选择场站"
              value={stationId || undefined}
              onChange={(val) => { setStationId(val || ''); setPageNum(1); }}
              style={{ width: 200 }}
              allowClear
              showSearch
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
            />
            <Select
              mode="tags"
              placeholder="选择装置（可多选）"
              value={linkIds}
              onChange={(val) => { setLinkIds(val); setPageNum(1); }}
              style={{ width: 300 }}
              allowClear
              showSearch
              disabled={!stationId}
              options={links.map((l) => ({ 
                label: (
                  <Tooltip 
                    title={
                      <div>
                        <div><strong>装置业务键：</strong>{l.linkKey}</div>
                        <div><strong>装置ID：</strong>{l.linkId}</div>
                        <div><strong>所属站点：</strong>{l.stationId}</div>
                        <div><strong>关联点位：</strong>{l.pointCount}个</div>
                      </div>
                    }
                    placement="right"
                    mouseEnterDelay={0.3}
                  >
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                      <div>{l.linkKey}</div>
                      <div style={{ display: 'flex', gap: '4px' }}>
                        <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          站点：{l.stationId}
                        </Tag>
                        <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          {l.pointCount}个点位
                        </Tag>
                      </div>
                    </div>
                  </Tooltip>
                ),
                value: l.linkId 
              }))}
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              maxTagCount="responsive"
            />
            <Input
              placeholder="设备ID/名称关键词"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              style={{ width: 250 }}
              allowClear
              onPressEnter={() => { setPageNum(1); void queryDevices(1, pageSize); }}
            />
          </Space>
          <Space>
            <Button
              type="primary"
              icon={<SearchOutlined />}
              onClick={() => { setPageNum(1); void queryDevices(1, pageSize); }}
              loading={loading}
            >
              查询
            </Button>
            <Button
              icon={<ReloadOutlined />}
              onClick={() => void queryDevices(pageNum, pageSize)}
              loading={loading}
            >
              刷新
            </Button>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={openCreateModal}
            >
              新增设备
            </Button>
            <Button
              icon={<ClearOutlined />}
              onClick={clearDeviceCache}
              disabled={selectedRowKeys.length === 0}
            >
              批量清空缓存 ({selectedRowKeys.length})
            </Button>
          </Space>
        </Space>
      </Card>

      <Card title={`设备列表（共 ${total} 条）`}>
        <Table
          columns={columns}
          dataSource={items}
          rowKey={(record) => `${record.stationId}-${record.deviceId}`}
          loading={loading}
          rowSelection={{
            selectedRowKeys,
            onChange: setSelectedRowKeys,
          }}
          pagination={{
            current: pageNum,
            pageSize: pageSize,
            total: total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (total) => `共 ${total} 条`,
            pageSizeOptions: ['20', '50', '100', '200', '500', '1000'],
            onChange: (page, size) => {
              setPageNum(page)
              setPageSize(size || pageSize)
              void queryDevices(page, size || pageSize)
            },
          }}
          locale={{ emptyText: '点击「查询」开始检索' }}
          scroll={{ x: 1300 }}
        />
      </Card>

      {/* CRUD 对话框 */}
      <Modal
        title={modalMode === 'create' ? '新增设备' : '编辑设备'}
        open={modalVisible}
        onOk={handleSubmit}
        onCancel={() => { setModalVisible(false); form.resetFields(); }}
        okText="确定"
        cancelText="取消"
        width={600}
      >
        <Form
          form={form}
          layout="vertical"
          autoComplete="off"
        >
          {modalMode === 'edit' && (
            <Form.Item name="id" noStyle>
              <Input type="hidden" />
            </Form.Item>
          )}
          <Form.Item
            label="场站"
            name="station"
            rules={[{ required: true, message: '请选择场站' }]}
          >
            <Select
              placeholder="选择场站"
              showSearch
              disabled={modalMode === 'edit'}
              options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
            />
          </Form.Item>
          <Form.Item
            label="设备ID"
            name="deviceId"
            rules={[
              { required: true, message: '请输入设备ID' },
              { max: 64, message: '设备ID长度不能超过64个字符' },
            ]}
          >
            <Input placeholder="设备ID（站点内唯一）" disabled={modalMode === 'edit'} />
          </Form.Item>
          <Form.Item
            label="设备名称"
            name="deviceName"
            rules={[
              { required: true, message: '请输入设备名称' },
              { max: 128, message: '设备名称长度不能超过128个字符' },
            ]}
          >
            <Input placeholder="设备名称" />
          </Form.Item>
          <Form.Item
            label="机构编码"
            name="deptCode"
            rules={[{ max: 64, message: '机构编码长度不能超过64个字符' }]}
          >
            <Input placeholder="机构编码（可选）" />
          </Form.Item>
        </Form>
      </Modal>

      {/* 设备详情弹窗 - 显示绑定的点位列表 */}
      <Modal
        title={`设备详情 - ${currentDevice?.deviceId || ''}`}
        open={detailModalVisible}
        onCancel={() => {
          setDetailModalVisible(false)
          setCurrentDevice(null)
          setDevicePoints([])
        }}
        footer={null}
        width={1000}
      >
        {currentDevice && (
          <div style={{ marginBottom: 16 }}>
            <Space direction="vertical" size="small" style={{ width: '100%' }}>
              <div><strong>场站：</strong>{currentDevice.stationId}</div>
              <div><strong>设备名称：</strong>{currentDevice.deviceName || '-'}</div>
              <div><strong>机构编码：</strong>{currentDevice.deptCode || '-'}</div>
              <div><strong>关联点位数：</strong>{currentDevice.pointCount ?? '-'}</div>
            </Space>
          </div>
        )}
        
        <Table
          columns={[
            {
              title: '点位ID',
              dataIndex: 'pointId',
              key: 'pointId',
              width: 200,
              render: (text) => <code style={{ color: '#1890ff' }}>{text}</code>,
            },
            {
              title: '点位类型',
              dataIndex: 'pointType',
              key: 'pointType',
              width: 100,
            },
            {
              title: '业务类型',
              dataIndex: 'businessType',
              key: 'businessType',
              width: 150,
              render: (text) => text === '__unassigned__' ? '未分配' : text || '-',
            },
            {
              title: '更新时间',
              dataIndex: 'updateTime',
              key: 'updateTime',
              width: 180,
            },
          ]}
          dataSource={devicePoints}
          rowKey={(row) => row.pointId}
          loading={devicePointsLoading}
          pagination={{
            current: devicePointsPageNum,
            pageSize: devicePointsPageSize,
            total: devicePointsTotal,
            showSizeChanger: true,
            showTotal: (total) => `共 ${total} 条`,
            onChange: (page, size) => {
              if (currentDevice) {
                void loadDevicePoints(currentDevice, page, size)
              }
            },
          }}
          scroll={{ x: 800 }}
          size="small"
        />
      </Modal>
    </div>
  )
}
