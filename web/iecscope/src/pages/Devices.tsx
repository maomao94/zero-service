import { useEffect, useState } from 'react'
import { AutoComplete, Card, Button, Input, Space, Modal, Form, Tag, message, Tooltip } from 'antd'
import { SearchOutlined, PlusOutlined, EditOutlined, DeleteOutlined, ClearOutlined, EyeOutlined, ReloadOutlined, SyncOutlined, TagsOutlined, UploadOutlined, DownloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import { formatDisplayTime } from '../lib/format'
import type { Settings } from '../lib/api'
import type { CreateExportTaskRes, DeviceItem, PointMappingItem } from '../types'
import { LedgerType, pointTypeLabel } from '../types'
import { StationSelect, LinkSelect, DeviceSelect, PointSelect, EllipsisText, PointMappingDetailModal, PointSubtableModal, PointBindingDrawer, ResizableTable } from '../components'
import type { PointBindTarget } from '../lib/pointBinding'
import { syncPointMappingTags } from '../lib/pointTagSync'
import { useBusinessTypes } from '../hooks/useBusinessTypes'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onError: (message: string) => void
  onOpenImport?: (ledgerType: LedgerType) => void
  onOpenDownloads?: () => void
}

/** 设备类型常用建议值；仅作输入提示，不限制业务用户自定义。 */
const DEVICE_TYPE_SUGGESTIONS = ['一次设备', '二次装置', '在线监测装置', '采集网关', '传感器', '辅助设备', '其他']

interface DeviceQueryOverrides {
  stationId?: string
  linkIds?: string[]
  deviceIds?: string[]
  pointIds?: string[]
  deviceType?: string
}

export function DevicesPage(props: Props) {
  const { businessTypeLabel } = useBusinessTypes(props.settings, props.onError)

  // 筛选条件
  const stationId = props.stationId
  const [linkIds, setLinkIds] = useState<string[]>(props.linkId ? [props.linkId] : [])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [deviceType, setDeviceType] = useState('')
  const [keyword, setKeyword] = useState('')

  // 分页数据
  const [items, setItems] = useState<DeviceItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [loading, setLoading] = useState(false)
  const [exporting, setExporting] = useState(false)

  // 多选
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])

  // CRUD 对话框
  const [modalVisible, setModalVisible] = useState(false)
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create')
  const [form] = Form.useForm()

  // 详情弹窗（查看设备绑定的点位）
  const [detailModalVisible, setDetailModalVisible] = useState(false)
  const [currentDevice, setCurrentDevice] = useState<DeviceItem | null>(null)
  const [devicePoints, setDevicePoints] = useState<PointMappingItem[]>([])
  const [devicePointsLoading, setDevicePointsLoading] = useState(false)
  const [devicePointsTotal, setDevicePointsTotal] = useState(0)
  const [devicePointsPageNum, setDevicePointsPageNum] = useState(1)
  const [devicePointsPageSize, setDevicePointsPageSize] = useState(20)
  const [pointDetailRecord, setPointDetailRecord] = useState<PointMappingItem | null>(null)
  const [subtableRecord, setSubtableRecord] = useState<PointMappingItem | null>(null)
  const [selectedDevicePointKeys, setSelectedDevicePointKeys] = useState<React.Key[]>([])
  const [syncingDeviceTags, setSyncingDeviceTags] = useState(false)

  // 关联点位抽屉（绑定/解绑点位）
  const [bindTarget, setBindTarget] = useState<PointBindTarget | null>(null)

  // 查询设备列表（常规分页）
  async function queryDevices(page: number, size: number, overrides: DeviceQueryOverrides = {}) {
    setLoading(true)
    const queryStationId = overrides.stationId ?? stationId
    const queryLinkIds = overrides.linkIds ?? linkIds
    const queryDeviceIds = overrides.deviceIds ?? deviceIds
    const queryPointIds = overrides.pointIds ?? pointIds
    const queryDeviceType = overrides.deviceType ?? deviceType
    try {
      const res = await invoke<{ items: DeviceItem[]; total: number; pageNum: number; pageSize: number }>(
        props.settings,
        'iecscope.listDevices',
        {
          stationId: queryStationId || undefined,
          linkIds: queryLinkIds.length > 0 ? queryLinkIds : undefined,
          deviceIds: queryDeviceIds.length > 0 ? queryDeviceIds : undefined,
          pointIds: queryPointIds.length > 0 ? queryPointIds : undefined,
          deviceType: queryDeviceType.trim() || undefined,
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

  // 按当前筛选条件导出设备台账（CSV），创建任务后跳转下载中心查看进度并下载。
  async function handleExport() {
    setExporting(true)
    try {
      const filter: Record<string, unknown> = {}
      if (stationId) filter.stationId = stationId
      if (linkIds.length > 0) filter.linkIds = linkIds
      if (deviceIds.length > 0) filter.deviceIds = deviceIds
      if (pointIds.length > 0) filter.pointIds = pointIds
      if (deviceType.trim()) filter.deviceType = deviceType.trim()
      if (keyword.trim()) filter.keyword = keyword.trim()
      await invoke<CreateExportTaskRes>(props.settings, 'iecscope.createExportTask', {
        ledgerType: LedgerType.DEVICE,
        filter,
      })
      message.success('导出任务已创建，请在下载中心查看')
      props.onOpenDownloads?.()
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`发起导出失败：${msg}`)
    } finally {
      setExporting(false)
    }
  }

  // 从站点/链路详情跳转进入或场站/链路变化时，只同步筛选条件，不自动查询。
  useEffect(() => {
    const nextLinkIds = props.linkId ? [props.linkId] : []
    setLinkIds(nextLinkIds)
    setDeviceIds([])
    setPointIds([])
    setPageNum(1)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.stationId, props.linkId])

  // 重置筛选条件并清空当前结果，不自动查询。
  function resetFilters() {
    props.onStationChange('')
    setLinkIds([])
    setDeviceIds([])
    setPointIds([])
    setDeviceType('')
    setKeyword('')
    setSelectedRowKeys([])
    setPageNum(1)
    setItems([])
    setTotal(0)
  }

  // 加载设备绑定的点位列表
  async function loadDevicePoints(device: DeviceItem, page: number, size: number) {
    setDevicePointsLoading(true)
    try {
      const res = await invoke<{ items: PointMappingItem[]; total: number }>(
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

  // 打开关联点位抽屉，从设备侧管理绑定/解绑点位
  function openPointBindingDrawer(device: DeviceItem) {
    setBindTarget({
      type: 'device',
      stationId: device.stationId,
      deviceId: device.deviceId,
      deviceName: device.deviceName,
      deviceType: device.deviceType,
      deptCode: device.deptCode,
    })
  }

  // 打开设备详情弹窗
  function showDeviceDetails(device: DeviceItem) {
    setCurrentDevice(device)
    setDetailModalVisible(true)
    setDevicePointsPageNum(1)
    setDevicePointsPageSize(20)
    setSelectedDevicePointKeys([])
    setSubtableRecord(null)
    void loadDevicePoints(device, 1, 20)
  }

  // 批量同步设备详情中勾选点位已落库 TDengine 子表的设备与业务类型标签。
  function batchSyncDeviceTags() {
    if (selectedDevicePointKeys.length === 0) {
      message.warning('请先选择要同步标签的点位')
      return
    }
    const pointIds = selectedDevicePointKeys.map(String)
    Modal.confirm({
      title: '确认同步时序标签',
      content: `将按关系库当前映射刷新所选 ${pointIds.length} 个点位已落库 TDengine 子表的设备与业务类型标签；未落库或点位类型未知的点位会自动跳过。`,
      okText: '同步标签',
      cancelText: '取消',
      onOk: async () => {
        setSyncingDeviceTags(true)
        try {
          const res = await syncPointMappingTags(props.settings, pointIds)
          message.success(`时序标签同步完成：更新 ${res.synced} 个，跳过 ${res.skipped} 个`)
          setSelectedDevicePointKeys([])
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          message.error(`时序标签同步失败: ${msg}`)
        } finally {
          setSyncingDeviceTags(false)
        }
      },
    })
  }

  // 创建设备
  async function createDevice(values: any) {
    try {
      await invoke(props.settings, 'ieccaller.createDevice', {
        station: values.station,
        deviceId: values.deviceId,
        deviceName: values.deviceName,
        deviceType: values.deviceType?.trim() || '',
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
        deviceType: values.deviceType?.trim() || '',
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
  async function deleteDevice(record: DeviceItem) {
    // 后端同样会校验关联点位；这里提前提示，避免发送注定失败的删除请求。
    if (record.pointCount > 0) {
      Modal.warning({
        title: '无法删除',
        content: `设备 ${record.deviceId} 下还有 ${record.pointCount} 个关联点位，请先点击「关联点位数」进入「关联点位」解绑后再删除。`,
        okText: '知道了',
      })
      return
    }
    Modal.confirm({
      title: '确认删除',
      content: `确定要删除设备 ${record.deviceId} 吗？删除后不可恢复。`,
      okText: '删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          await invoke(props.settings, 'ieccaller.deleteDevice', {
            id: record.id,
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
      deviceType: device.deviceType,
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
      render: (text) => <code style={{ color: 'var(--accent)' }}>{text}</code>,
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 240,
      render: (text) => text || '-',
    },
    {
      title: '设备类型',
      dataIndex: 'deviceType',
      key: 'deviceType',
      width: 150,
      render: (text) => (text ? <Tag color="blue">{text}</Tag> : '-'),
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
      render: (val, record) =>
        val != null ? (
          <Tooltip title="点击管理关联点位">
            <Button
              type="link"
              size="small"
              style={{ padding: 0, height: 'auto' }}
              onClick={() => openPointBindingDrawer(record)}
            >
              {Number(val).toLocaleString()}
            </Button>
          </Tooltip>
        ) : (
          '-'
        ),
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 180,
      render: (text) => formatDisplayTime(text),
    },
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 180,
      render: (text) => formatDisplayTime(text),
    },
    {
      title: '操作',
      key: 'actions',
      width: 112,
      fixed: 'right',
      render: (_, record) => (
        <Space size={4}>
          <Tooltip title="查看详情">
            <Button
              type="text"
              aria-label="详情"
              size="small"
              icon={<EyeOutlined />}
              onClick={() => showDeviceDetails(record)}
            />
          </Tooltip>
          <Tooltip title="编辑">
            <Button
              type="text"
              aria-label="编辑"
              size="small"
              icon={<EditOutlined />}
              onClick={() => openEditModal(record)}
            />
          </Tooltip>
          <Tooltip title="删除">
            <Button
              type="text"
              aria-label="删除"
              size="small"
              danger
              icon={<DeleteOutlined />}
              onClick={() => deleteDevice(record)}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>设备管理</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          设备信息维护，支持新增、编辑、删除、分页查询和批量清空设备缓存
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <StationSelect
              settings={props.settings}
              value={stationId}
              onChange={(val) => { props.onStationChange(val || ''); setPageNum(1); }}
              style={{ width: 200 }}
              placeholder="选择场站"
              allowClear
            />
            <LinkSelect
              settings={props.settings}
              stationId={stationId}
              value={linkIds}
              onChange={(val) => { setLinkIds(val as string[]); setPageNum(1); }}
              mode="tags"
              placeholder="选择链路（可多选）"
              style={{ width: 360 }}
              allowClear
            />
            <DeviceSelect
              settings={props.settings}
              stationId={stationId}
              linkIds={linkIds}
              value={deviceIds}
              onChange={(val) => { setDeviceIds(val as string[]); setPageNum(1); }}
              mode="tags"
              placeholder="选择设备（可多选）"
              style={{ width: 300 }}
              allowClear
            />
            <PointSelect
              settings={props.settings}
              stationId={stationId}
              linkIds={linkIds}
              deviceIds={deviceIds}
              value={pointIds}
              onChange={(val) => { setPointIds(val as string[]); setPageNum(1); }}
              mode="tags"
              placeholder="选择点位（可多选）"
              style={{ width: 300 }}
              allowClear
              maxCount={200}
            />
            <Input
              placeholder="设备ID/名称关键词"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              style={{ width: 220 }}
              allowClear
              onPressEnter={() => { setPageNum(1); void queryDevices(1, pageSize); }}
            />
            <AutoComplete
              value={deviceType}
              onChange={(value) => { setDeviceType(value || ''); setPageNum(1); }}
              options={DEVICE_TYPE_SUGGESTIONS.map((value) => ({ value }))}
              style={{ width: 190 }}
              allowClear
              placeholder="设备类型过滤"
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
              onClick={resetFilters}
            >
              重置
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
            <Button
              icon={<UploadOutlined />}
              onClick={() => props.onOpenImport?.(LedgerType.DEVICE)}
            >
              导入台账
            </Button>
            <Button
              icon={<DownloadOutlined />}
              loading={exporting}
              title="按当前筛选条件导出 CSV 台账到下载中心"
              onClick={() => void handleExport()}
            >
              导出台账
            </Button>
          </Space>
        </Space>
      </Card>

      <Card title={`设备列表（共 ${total} 条）`}>
        <ResizableTable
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
            <StationSelect
              settings={props.settings}
              placeholder="选择场站"
              disabled={modalMode === 'edit'}
            />
          </Form.Item>
          <Form.Item
            label="设备ID"
            name="deviceId"
            rules={[
              { required: true, message: '请输入设备ID' },
              { max: 64, message: '设备ID长度不能超过64个字符' },
              {
                pattern: /^[^\u0000-\u001f\u007f-\u009f\s/+#{}]+$/,
                message: '设备ID不能包含空白、/、+、#、{、}、控制字符等非法字符',
              },
            ]}
            extra="设备ID会用于 MQTT topic 拼接：1~64 字节，不能包含空白、/、+、#、{、} 及控制字符"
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
            label="设备类型"
            name="deviceType"
            rules={[
              { required: true, message: '请输入或选择设备类型' },
              { max: 64, message: '设备类型长度不能超过64个字符' },
            ]}
            extra="可由业务自定义填写，如：一次设备、二次装置、在线监测装置、采集网关、传感器、辅助设备、其他"
          >
            <AutoComplete
              options={DEVICE_TYPE_SUGGESTIONS.map((value) => ({ value }))}
              placeholder="选择或输入设备类型"
              filterOption={(inputValue, option) =>
                String(option?.value ?? '').toLowerCase().includes(inputValue.toLowerCase())
              }
            />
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
          setPointDetailRecord(null)
          setSubtableRecord(null)
          setSelectedDevicePointKeys([])
        }}
        footer={null}
        width={1000}
      >
        {currentDevice && (
          <div style={{ marginBottom: 16 }}>
            <Space direction="vertical" size="small" style={{ width: '100%' }}>
              <div><strong>场站：</strong>{currentDevice.stationId}</div>
              <div><strong>设备名称：</strong>{currentDevice.deviceName || '-'}</div>
              <div><strong>设备类型：</strong>{currentDevice.deviceType || '-'}</div>
              <div><strong>机构编码：</strong>{currentDevice.deptCode || '-'}</div>
              <div><strong>关联点位数：</strong>{currentDevice.pointCount ?? '-'}</div>
            </Space>
          </div>
        )}

        <div style={{ display: 'flex', justifyContent: 'flex-end', marginBottom: 12 }}>
          <Tooltip title="按关系库当前映射刷新勾选点位已落库 TDengine 子表的设备与业务类型标签">
            <Button
              icon={<SyncOutlined />}
              disabled={selectedDevicePointKeys.length === 0}
              loading={syncingDeviceTags}
              onClick={batchSyncDeviceTags}
            >
              批量同步标签 ({selectedDevicePointKeys.length})
            </Button>
          </Tooltip>
        </div>

        <ResizableTable
          columns={[
            {
              title: '点位ID',
              dataIndex: 'pointId',
              key: 'pointId',
              width: 200,
              render: (text) => <code style={{ color: 'var(--accent)' }}>{text}</code>,
            },
            {
              title: '点位名称',
              dataIndex: 'pointName',
              key: 'pointName',
              width: 260,
              render: (text?: string) => (text ? <EllipsisText text={text} label="点位名称" /> : ''),
            },
            {
              title: '点位类型',
              dataIndex: 'pointType',
              key: 'pointType',
              width: 150,
              render: (value?: PointMappingItem['pointType']) => (value ? pointTypeLabel(value) : '-'),
            },
            {
              title: '业务类型',
              dataIndex: 'businessType',
              key: 'businessType',
              width: 150,
              render: (text) => businessTypeLabel(text),
            },
            {
              title: '更新时间',
              dataIndex: 'updateTime',
              key: 'updateTime',
              width: 180,
              render: (text) => formatDisplayTime(text),
            },
            {
              title: '操作',
              key: 'actions',
              width: 120,
              fixed: 'right',
              render: (_, record) => (
                <Space size={2}>
                  <Tooltip title="子表结构与标签">
                    <Button
                      type="text"
                      aria-label="子表结构与标签"
                      size="small"
                      icon={<TagsOutlined />}
                      onClick={() => setSubtableRecord(record)}
                    />
                  </Tooltip>
                  <Tooltip title="详情">
                    <Button
                      type="text"
                      aria-label="详情"
                      size="small"
                      icon={<EyeOutlined />}
                      onClick={() => setPointDetailRecord(record)}
                    />
                  </Tooltip>
                </Space>
              ),
            },
          ]}
          dataSource={devicePoints}
          rowKey={(row) => row.pointId}
          loading={devicePointsLoading}
          rowSelection={{
            selectedRowKeys: selectedDevicePointKeys,
            onChange: setSelectedDevicePointKeys,
          }}
          pagination={{
            current: devicePointsPageNum,
            pageSize: devicePointsPageSize,
            total: devicePointsTotal,
            showSizeChanger: true,
            showTotal: (total) => `共 ${total} 条`,
            onChange: (page, size) => {
              setSelectedDevicePointKeys([])
              if (currentDevice) {
                void loadDevicePoints(currentDevice, page, size)
              }
            },
          }}
          scroll={{ x: 1000 }}
          size="small"
        />
      </Modal>

      {/* 点位详情弹窗 */}
      <PointMappingDetailModal
        record={pointDetailRecord}
        onClose={() => setPointDetailRecord(null)}
        businessTypeLabel={businessTypeLabel}
      />

      {/* 点位子表结构与标签弹窗 */}
      <PointSubtableModal
        settings={props.settings}
        record={subtableRecord}
        onClose={() => setSubtableRecord(null)}
      />

      {/* 关联点位抽屉：查看/绑定/解绑设备下点位 */}
      <PointBindingDrawer
        settings={props.settings}
        target={bindTarget}
        open={!!bindTarget}
        onClose={() => setBindTarget(null)}
        onChanged={() => void queryDevices(pageNum, pageSize)}
      />
    </div>
  )
}
