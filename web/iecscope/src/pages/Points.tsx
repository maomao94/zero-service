import React, { useState } from 'react'
import { Card, Button, Input, Space, Select, message, Modal, Form, InputNumber, Radio, Tooltip, Alert, Checkbox } from 'antd'
import { SearchOutlined, PlusOutlined, EditOutlined, ClearOutlined, DeleteRowOutlined, DeleteColumnOutlined, EyeOutlined, TagsOutlined, HistoryOutlined, ReloadOutlined, UploadOutlined, DownloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatDisplayTime, UNASSIGNED_CODE, displayUnassigned } from '../lib/format'
import type { CreateExportTaskRes, PointMappingItem } from '../types'
import { LedgerType, PointType, pointTypeLabel, pointTypeStable } from '../types'
import { StationSelect, LinkSelect, DeviceSelect, PointSelect, BusinessTypeSelect, PointTypeSelect, PointTypeMultiSelect, EllipsisText, DangerConfirmModal, PointMappingDetailModal, PointSubtableModal, PointSubtableHistoryModal, PointAddressCheckTag, PointIdentity, BindingHashValue, ResizableTable } from '../components'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
  onOpenImport?: (ledgerType: LedgerType) => void
  onOpenDownloads?: () => void
  onOpenLinks?: (stationId: string) => void
}

export function PointsPage(props: Props) {
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [onlyUnboundDevice, setOnlyUnboundDevice] = useState(false)
  const [pointIds, setPointIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [pointTypes, setPointTypes] = useState<PointType[]>([])
  const [keyword, setKeyword] = useState('')
  const [items, setItems] = useState<PointMappingItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [loading, setLoading] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [bizTypes, setBizTypes] = useState<{ code: string; name: string; enabled: boolean }[]>([])
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])
  const [modalVisible, setModalVisible] = useState(false)
  const [editMode, setEditMode] = useState(false)
  const [currentRecord, setCurrentRecord] = useState<PointMappingItem | null>(null)
  const [detailRecord, setDetailRecord] = useState<PointMappingItem | null>(null)
  const [subtableRecord, setSubtableRecord] = useState<PointMappingItem | null>(null)
  const [historyRecord, setHistoryRecord] = useState<PointMappingItem | null>(null)
  const [form] = Form.useForm()
  // 弹窗内场站是动态字段，getFieldValue 不会触发重渲染；用 useWatch 保证切换场站后设备/链路下拉同步刷新。
  const watchedStation = Form.useWatch('station', form)
  // 勾选「仅显示未绑定设备」时走服务端 __unassigned__ 过滤，并与设备ID多选互斥。
  const effectiveDeviceIds = onlyUnboundDevice ? [UNASSIGNED_CODE] : deviceIds

  // 删除点位子表状态
  const [deleteRecord, setDeleteRecord] = useState<PointMappingItem | null>(null)
  const [deleteSubmitting, setDeleteSubmitting] = useState(false)
  const deleteStable = deleteRecord ? pointTypeStable(deleteRecord.pointType) : ''

  // 清空点位子表数据状态（保留子表结构与标签）
  const [clearRecord, setClearRecord] = useState<PointMappingItem | null>(null)
  const [clearSubmitting, setClearSubmitting] = useState(false)
  const clearStable = clearRecord ? pointTypeStable(clearRecord.pointType) : ''

  // 删除点位状态（关系库真删除，保留时序库子表结构与历史数据）
  const [mappingDeleteRecord, setMappingDeleteRecord] = useState<PointMappingItem | null>(null)
  const [mappingDeleteSubmitting, setMappingDeleteSubmitting] = useState(false)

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

  React.useEffect(() => {
    if (bizTypes.length === 0) void loadBusinessTypes()
  }, [])

  // 场站/链路筛选变化只重置选中行与页码，不清空其他筛选条件（各筛选条件相互独立）。
  React.useEffect(() => {
    setSelectedRowKeys([])
    setPageNum(1)
  }, [props.stationId, props.linkId])

  // 重置筛选条件并清空当前结果，不自动查询。
  function resetFilters() {
    props.onStationChange('')
    props.onLinkChange('')
    setDeviceIds([])
    setOnlyUnboundDevice(false)
    setPointIds([])
    setBusinessType('')
    setPointTypes([])
    setKeyword('')
    setSelectedRowKeys([])
    setPageNum(1)
    setItems([])
    setTotal(0)
  }

  // 按当前筛选条件导出点表台账（CSV），创建任务后跳转下载中心查看进度并下载。
  async function handleExport() {
    if (!props.stationId) {
      message.warning('导出点表台账前请先选择场站')
      return
    }
    setExporting(true)
    try {
      const filter: Record<string, unknown> = { stationId: props.stationId }
      if (props.linkId) filter.linkIds = [props.linkId]
      if (effectiveDeviceIds.length > 0) filter.deviceIds = effectiveDeviceIds
      if (pointIds.length > 0) filter.pointIds = pointIds
      if (businessType) filter.businessType = businessType
      if (pointTypes.length > 0) filter.pointTypes = pointTypes
      if (keyword.trim()) filter.keyword = keyword.trim()
      await invoke<CreateExportTaskRes>(props.settings, 'iecscope.createExportTask', {
        ledgerType: LedgerType.POINT,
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
          linkIds: props.linkId ? [props.linkId] : undefined,
          deviceIds: effectiveDeviceIds.length > 0 ? effectiveDeviceIds : undefined,
          pointIds: pointIds.length > 0 ? pointIds : undefined,
          businessType: businessType || undefined,
          pointTypes: pointTypes.length > 0 ? pointTypes : undefined,
          keyword: keyword || undefined,
          pageSize: actualSize,
          pageNum: page,
        }
      )
      setItems(res.items ?? [])
      setTotal(res.total ?? 0)
      message.success(`加载了 ${res.items?.length ?? 0} 条点位`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  // 新增点位
  async function createPointMapping(values: any) {
    try {
      await invoke(props.settings, 'iecscope.createPointMapping', {
        station: values.station,
        linkKey: values.linkKey,
        coa: values.coa,
        ioa: values.ioa,
        pointName: values.pointName?.trim() || undefined,
        deviceId: values.deviceId || undefined,
        businessType: values.businessType || undefined,
        pointType: values.pointType,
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

  // 编辑点位
  async function updatePointMapping(values: any) {
    if (!currentRecord?.id) return
    try {
      await invoke(props.settings, 'iecscope.updatePointMapping', {
        id: String(currentRecord.id),
        // 整条表单提交：编辑区字段全部显式传值，留空传空串清空/恢复未分配。
        pointName: values.pointName || '',
        deviceId: values.deviceId || '',
        businessType: values.businessType || '',
        pointType: values.pointType,
        enablePush: values.enablePush,
        description: values.description || '',
        ext1: values.ext1 || '',
        ext2: values.ext2 || '',
        ext3: values.ext3 || '',
        ext4: values.ext4 || '',
        ext5: values.ext5 || '',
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

  // 打开删除子表确认弹窗：超表由点位类型自动推导。
  function openDeleteSubtable(record: PointMappingItem) {
    setDeleteRecord(record)
  }

  // 打开清空点位子表数据确认弹窗：超表由点位类型自动推导。
  function openClearSubtable(record: PointMappingItem) {
    setClearRecord(record)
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
          bindingHash: record.bindingHash ?? '',
        }
      )
      if (res.existed) {
        message.success(`已删除子表 ${res.table}`)
      } else {
        message.warning(`${res.table} 不存在，无需删除（幂等成功）`)
      }
      setDeleteRecord(null)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`删除点表失败: ${msg}`)
    } finally {
      setDeleteSubmitting(false)
    }
  }

  // 清空点位子表数据：后端按 <超表前缀>_<pointId> 执行 DELETE，保留子表结构与标签。
  async function clearPointSubtable() {
    const record = clearRecord
    if (!record || !clearStable) return
    setClearSubmitting(true)
    try {
      const res = await invoke<{
        stable: string
        pointId: string
        table: string
        existed: boolean
        deletedRows: number
      }>(props.settings, 'iecscope.clearPointSubtable', {
        stable: clearStable,
        pointId: record.pointId,
        bindingHash: record.bindingHash ?? '',
      })
      if (!res.existed) {
        message.warning(`${res.table} 不存在，无需清空（幂等成功）`)
      } else {
        const deleted = Number(res.deletedRows) || 0
        message.success(
          deleted > 0
            ? `已清空子表 ${res.table}，删除 ${deleted.toLocaleString('zh-CN')} 行数据`
            : `已清空子表 ${res.table}（无数据）`
        )
      }
      setClearRecord(null)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`清空点表数据失败: ${msg}`)
    } finally {
      setClearSubmitting(false)
    }
  }

  // 删除点位：真删关系库点位记录，保留时序库子表结构与历史数据。
  async function deletePointMapping() {
    const record = mappingDeleteRecord
    if (!record?.id) return
    setMappingDeleteSubmitting(true)
    try {
      await invoke(props.settings, 'ieccaller.deletePointMapping', {
        id: String(record.id),
      })
      message.success('删除点位成功')
      setMappingDeleteRecord(null)
      setSelectedRowKeys((prev) => prev.filter((key) => String(key) !== String(record.pointId)))
      void query(pageNum)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`删除点位失败: ${msg}`)
    } finally {
      setMappingDeleteSubmitting(false)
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
  }

  function openEditModal(record: PointMappingItem) {
    setEditMode(true)
    setCurrentRecord(record)
    form.setFieldsValue({
      pointName: record.pointName || '',
      deviceId: record.deviceId === UNASSIGNED_CODE ? '' : record.deviceId,
      businessType: record.businessType === UNASSIGNED_CODE ? '' : record.businessType,
      pointType: record.pointType || undefined,
      enablePush: record.enablePush,
      description: record.description,
      ext1: record.ext1 || '',
      ext2: record.ext2 || '',
      ext3: record.ext3 || '',
      ext4: record.ext4 || '',
      ext5: record.ext5 || '',
    })
    setModalVisible(true)
  }

  const columns: ColumnsType<PointMappingItem> = [
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 380,
      fixed: 'left',
      render: (value?: string, record?: PointMappingItem) =>
        value || record?.bindingHash ? (
          <PointIdentity
            pointId={value}
            bindingHash={record?.bindingHash}
            leading={value ? <PointAddressCheckTag pointId={value} coa={record?.coa} ioa={record?.ioa} /> : undefined}
          />
        ) : (
          '-'
        ),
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
      width: 160,
      render: (value?: PointType) => (value ? pointTypeLabel(value) : '-'),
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
      title: '链路业务键',
      dataIndex: 'linkKey',
      key: 'linkKey',
      width: 200,
      render: (text: string, record) =>
        props.onOpenLinks ? (
          <Button type="link" size="small" style={{ padding: 0 }} onClick={() => props.onOpenLinks?.(record.stationId)}>
            <code style={{ fontSize: '12px' }}>{text}</code>
          </Button>
        ) : (
          <code style={{ fontSize: '12px' }}>{text}</code>
        ),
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
      render: (text) => displayUnassigned(text),
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 220,
      render: (text) => text || '-',
    },
    {
      title: '业务类型',
      dataIndex: 'businessType',
      key: 'businessType',
      width: 120,
      render: (text) => {
        if (!text) return '-'
        if (text === UNASSIGNED_CODE) return '未分配'
        return bizTypes.find((item) => item.code === text)?.name ?? text
      },
    },
    {
      title: '允许推送',
      dataIndex: 'enablePush',
      key: 'enablePush',
      width: 100,
      render: (val) => (
        <span style={{ color: Number(val) === 1 ? 'var(--ok)' : 'var(--border)' }}>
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
      render: (text) => formatDisplayTime(text),
    },
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 160,
      render: (text) => formatDisplayTime(text),
    },
    {
      title: '操作',
      key: 'action',
      width: 252,
      fixed: 'right',
      render: (_, record) => (
        <Space size={4}>
          <Tooltip title="查看该点位的历史指纹子表（分页）">
            <Button
              type="text"
              aria-label="历史指纹子表"
              size="small"
              icon={<HistoryOutlined />}
              disabled={!record.pointId}
              onClick={() => setHistoryRecord(record)}
            />
          </Tooltip>
          <Tooltip title="查看该点位当前子表的结构、TAG 与建表语句">
            <Button
              type="text"
              aria-label="子表结构与标签"
              size="small"
              icon={<TagsOutlined />}
              onClick={() => setSubtableRecord(record)}
            />
          </Tooltip>
          <Tooltip title="编辑点位配置">
            <Button
              type="text"
              aria-label="编辑"
              size="small"
              icon={<EditOutlined />}
              onClick={() => openEditModal(record)}
            />
          </Tooltip>
          <Tooltip title="查看点位详情">
            <Button
              type="text"
              aria-label="详情"
              size="small"
              icon={<EyeOutlined />}
              onClick={() => setDetailRecord(record)}
            />
          </Tooltip>
          <Tooltip title={record.pointId ? '清空该点位的历史数据（不删除点位配置，保留子表结构和 TAG）' : '该点位缺少点位 ID，无法定位子表'}>
            <Button
              type="text"
              aria-label="清空数据"
              size="small"
              danger
              icon={<ClearOutlined />}
              disabled={!record.pointId}
              onClick={() => openClearSubtable(record)}
            />
          </Tooltip>
          <Tooltip title="删除点位配置（仅删除关系库记录，保留时序库子表和历史数据）">
            <Button
              type="text"
              aria-label="删除点位"
              size="small"
              danger
              icon={<DeleteRowOutlined />}
              onClick={() => setMappingDeleteRecord(record)}
            />
          </Tooltip>
          <Tooltip title={record.pointId ? '删除时序子表（同时删除子表结构、TAG 和全部历史数据）' : '该点位缺少点位 ID，无法定位子表'}>
            <Button
              type="text"
              aria-label="删除点表"
              size="small"
              danger
              icon={<DeleteColumnOutlined />}
              disabled={!record.pointId}
              onClick={() => openDeleteSubtable(record)}
            />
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
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>点位管理</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          查询关系库点位配置信息（点位归属、业务类型），支持新增、编辑、删除点位、批量清空缓存、查看历史指纹子表与删除时序子表。单次最多返回 200 条，建议使用筛选条件精确查询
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
              allowAll
              value={props.linkId}
              onChange={(val: string | string[]) => props.onLinkChange(Array.isArray(val) ? val[0] || '' : val || '')}
              placeholder="选择链路"
              style={{ width: 300 }}
              allowClear
            />
            <DeviceSelect
              settings={props.settings}
              allowAll
              value={deviceIds}
              onChange={(value) => setDeviceIds(Array.isArray(value) ? value : value ? [value] : [])}
              mode="tags"
              placeholder="设备ID（可多选）"
              style={{ width: 250 }}
              allowClear
              disabled={onlyUnboundDevice}
            />
            <Tooltip title="勾选后仅查询未绑定设备的点位；取消勾选可按设备ID筛选">
              <Checkbox
                checked={onlyUnboundDevice}
                onChange={(e) => {
                  const checked = e.target.checked
                  setOnlyUnboundDevice(checked)
                  if (checked) setDeviceIds([])
                  setPageNum(1)
                }}
              >
                仅显示未绑定设备
              </Checkbox>
            </Tooltip>
            <Select
              placeholder="业务类型"
              value={businessType || undefined}
              onChange={(value) => setBusinessType(value || '')}
              style={{ width: 180 }}
              allowClear
              showSearch
              options={bizTypes.map((bt) => ({
                label: bt.code === UNASSIGNED_CODE ? bt.name || '未分配' : `${bt.name} (${bt.code})`,
                value: bt.code,
              }))}
            />
            <PointTypeMultiSelect
              value={pointTypes}
              onChange={setPointTypes}
              placeholder="点位类型（可多选）"
              style={{ width: 280 }}
              allowClear
              maxCount={20}
            />
            <PointSelect
              settings={props.settings}
              allowAll
              pointTypes={pointTypes.length > 0 ? pointTypes : undefined}
              value={pointIds}
              onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
              mode="tags"
              placeholder="点位ID（可多选或输入，最多200个）"
              style={{ width: 280 }}
              allowClear
              maxCount={200}
            />
            <Input
              placeholder="搜索点位ID/点位名称/设备ID/设备名称"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              style={{ width: 240 }}
              allowClear
              onPressEnter={() => void query(1)}
            />
          </Space>
          <Space>
            <Button type="primary" icon={<SearchOutlined />} onClick={() => void query(1)} loading={loading}>
              查询
            </Button>
            <Button icon={<ReloadOutlined />} onClick={resetFilters}>
              重置
            </Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreateModal}>
              新增点位
            </Button>
            <Button
              icon={<ClearOutlined />}
              onClick={clearCache}
              disabled={selectedRowKeys.length === 0}
            >
              批量清空缓存 ({selectedRowKeys.length})
            </Button>
            <Button
              icon={<UploadOutlined />}
              onClick={() => props.onOpenImport?.(LedgerType.POINT)}
            >
              导入台账
            </Button>
            <Button
              icon={<DownloadOutlined />}
              loading={exporting}
              title="按当前场站及筛选条件导出 CSV 台账到下载中心，需先选择场站"
              onClick={() => void handleExport()}
            >
              导出台账
            </Button>
          </Space>
        </Space>
      </Card>

      <Card title={`点位列表（${items.length} / ${total}）`}>
        <ResizableTable
          className="fixed-left-table"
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
          locale={{ emptyText: '暂无数据。请选择场站或输入筛选条件后点击「查询」' }}
          scroll={{ x: 1600 }}
        />
      </Card>

      {/* 新增/编辑对话框 */}
      <Modal
        title={editMode ? '编辑点位' : '新增点位'}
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
                description="手动创建点位较为繁琐，建议使用主站的自动初始化功能批量创建点位配置"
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
              <Form.Item name="linkKey" hidden>
                <Input />
              </Form.Item>
              <Form.Item
                label="选择链路"
                name="linkId"
                rules={[{ required: true, message: '请选择链路' }]}
              >
                <LinkSelect
                  settings={props.settings}
                  stationId={watchedStation}
                  placeholder="选择链路"
                  allowClear
                  onChangeLink={(link) => form.setFieldValue('linkKey', link?.linkKey || '')}
                />
              </Form.Item>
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
            <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px', marginBottom: 16 }}>
              <div><strong>点位ID:</strong> {currentRecord?.pointId}</div>
              <div><strong>绑定指纹:</strong> <BindingHashValue value={currentRecord?.bindingHash} /></div>
              <div><strong>场站:</strong> {currentRecord?.stationId}</div>
              <div><strong>链路业务键:</strong> {currentRecord?.linkKey}</div>
              <div><strong>COA:</strong> {currentRecord?.coa} / <strong>IOA:</strong> {currentRecord?.ioa}</div>
            </div>
          )}
          <Form.Item
            label="点位名称（可选）"
            name="pointName"
            rules={[{ max: 128, message: '点位名称长度不能超过128个字符' }]}
          >
            <Input placeholder="用于监控平台展示与搜索" />
          </Form.Item>
          <Form.Item
            label="设备ID（可选）"
            name="deviceId"
            extra="设备ID会用于 MQTT topic 拼接，不能包含空白、/、+、#、{、} 及控制字符"
          >
            <DeviceSelect
              settings={props.settings}
              stationId={editMode ? currentRecord?.stationId : (watchedStation || props.stationId)}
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
            label="点位类型"
            name="pointType"
            rules={[{ required: true, message: '请选择点位类型' }]}
            tooltip="用于定位时序库超表与推送类型校验；填写错误时采集侧会跳过推送并打印错误日志"
          >
            <PointTypeSelect style={{ width: '100%' }} placeholder="选择点位类型" />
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

      {/* 点位详情对话框 */}
      <PointMappingDetailModal
        record={detailRecord}
        onClose={() => setDetailRecord(null)}
        businessTypeLabel={(code) => {
          if (!code) return '-'
          if (code === UNASSIGNED_CODE) return '未分配'
          return bizTypes.find((item) => item.code === code)?.name ?? code
        }}
      />

      {/* 点位子表结构与标签对话框 */}
      <PointSubtableModal
        settings={props.settings}
        record={subtableRecord}
        onClose={() => setSubtableRecord(null)}
      />

      {/* 历史指纹子表对话框 */}
      <PointSubtableHistoryModal
        settings={props.settings}
        record={historyRecord}
        onClose={() => setHistoryRecord(null)}
      />

      {/* 删除点位子表确认对话框 */}
      <DangerConfirmModal
        open={!!deleteRecord}
        title="删除时序子表"
        alertMessage="将删除时序子表和其中的全部历史数据，操作不可恢复"
        warning={
          <>
            将删除点位 <code>{deleteRecord?.pointId}</code> {deleteStable ? <>在超表 <code>{deleteStable}</code> 下的</> : '对应的'}整个时序子表，
            该子表的表结构、TAG 和全部历史数据都会永久删除；关系库中的点位配置不受影响。
            后续该点位有新数据上报时会重新创建子表，无需重启服务。
          </>
        }
        target={deleteRecord?.pointId ?? ''}
        targetLabel="点位 ID"
        okText="确认删除时序子表"
        loading={deleteSubmitting}
        okDisabled={!deleteStable}
        onOk={deletePointSubtable}
        onCancel={() => setDeleteRecord(null)}
      >
        {deleteRecord && (
          <>
            <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
              <div><strong>点位ID:</strong> {deleteRecord.pointId}</div>
              <div><strong>绑定指纹:</strong> <BindingHashValue value={deleteRecord.bindingHash} /></div>
              <div><strong>点位类型:</strong> {pointTypeLabel(deleteRecord.pointType)}</div>
              <div><strong>所属超表:</strong> {deleteStable ? <code>{deleteStable}</code> : '无法确定（点位类型未指定）'}</div>
              <div><strong>场站:</strong> {deleteRecord.stationId}</div>
              <div><strong>链路业务键:</strong> {deleteRecord.linkKey}</div>
              <div><strong>COA:</strong> {deleteRecord.coa} / <strong>IOA:</strong> {deleteRecord.ioa}</div>
            </div>
            <div style={{ color: 'var(--text-3)', fontSize: 12, marginTop: 12 }}>
              系统按点位类型确定所属超表；该操作只删除时序库中的子表，不会删除关系库点位配置。
            </div>
            {!deleteStable && (
              <Alert
                type="warning"
                showIcon
                style={{ marginTop: 12 }}
                message="当前点位缺少点位类型，无法确定所属超表，请先完善点位类型后再操作。"
              />
            )}
          </>
        )}
      </DangerConfirmModal>

      {/* 清空点位子表数据确认对话框 */}
      <DangerConfirmModal
        open={!!clearRecord}
        title="清空点位历史数据"
        alertMessage="将删除该点位子表中的全部历史数据，操作不可恢复"
        warning={
          <>
            将删除点位 <code>{clearRecord?.pointId}</code> {clearStable ? <>在超表 <code>{clearStable}</code> 下的</> : '对应的'}时序子表中的全部历史数据。
            关系库中的点位配置、子表表结构和 TAG 都会保留；清空后新上报的数据仍会写入这张子表。数据删除后不可恢复。
          </>
        }
        target={clearRecord?.pointId ?? ''}
        targetLabel="点位 ID"
        okText="确认清空历史数据"
        loading={clearSubmitting}
        okDisabled={!clearStable}
        onOk={clearPointSubtable}
        onCancel={() => setClearRecord(null)}
      >
        {clearRecord && (
          <>
            <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
              <div><strong>点位ID:</strong> {clearRecord.pointId}</div>
              <div><strong>绑定指纹:</strong> <BindingHashValue value={clearRecord.bindingHash} /></div>
              <div><strong>点位类型:</strong> {pointTypeLabel(clearRecord.pointType)}</div>
              <div><strong>所属超表:</strong> {clearStable ? <code>{clearStable}</code> : '无法确定（点位类型未指定）'}</div>
              <div><strong>场站:</strong> {clearRecord.stationId}</div>
              <div><strong>链路业务键:</strong> {clearRecord.linkKey}</div>
              <div><strong>COA:</strong> {clearRecord.coa} / <strong>IOA:</strong> {clearRecord.ioa}</div>
            </div>
            <div style={{ color: 'var(--text-3)', fontSize: 12, marginTop: 12 }}>
              只清空时序库中的历史数据，不会删除关系库点位配置，也不会删除子表结构和 TAG。
            </div>
            {!clearStable && (
              <Alert
                type="warning"
                showIcon
                style={{ marginTop: 12 }}
                message="当前点位缺少点位类型，无法确定所属超表，请先完善点位类型后再操作。"
              />
            )}
          </>
        )}
      </DangerConfirmModal>

      {/* 删除点位确认对话框 */}
      <DangerConfirmModal
        open={!!mappingDeleteRecord}
        title="删除点位配置"
        alertMessage="将删除关系库中的点位配置，操作不可恢复"
        warning={
          <>
            将从关系库中删除点位 <code>{mappingDeleteRecord?.pointId || mappingDeleteRecord?.id}</code> 的配置记录，
            点位名称、设备绑定、业务类型等配置信息会一起删除。时序库中的子表、TAG 和历史数据不会被删除；
            后续该点位重新上报时会按新映射重新创建点位配置。
          </>
        }
        target={mappingDeleteRecord?.pointId || mappingDeleteRecord?.id || ''}
        targetLabel={mappingDeleteRecord?.pointId ? '点位 ID' : '记录 ID'}
        okText="确认删除点位配置"
        loading={mappingDeleteSubmitting}
        onOk={deletePointMapping}
        onCancel={() => setMappingDeleteRecord(null)}
      >
        {mappingDeleteRecord && (
          <>
            <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
              <div><strong>点位ID:</strong> {mappingDeleteRecord.pointId || '-'}</div>
              <div><strong>绑定指纹:</strong> <BindingHashValue value={mappingDeleteRecord.bindingHash} /></div>
              <div><strong>点位名称:</strong> {mappingDeleteRecord.pointName || '-'}</div>
              <div><strong>场站:</strong> {mappingDeleteRecord.stationId}</div>
              <div><strong>链路业务键:</strong> {mappingDeleteRecord.linkKey}</div>
              <div><strong>COA:</strong> {mappingDeleteRecord.coa} / <strong>IOA:</strong> {mappingDeleteRecord.ioa}</div>
            </div>
            <Alert
              type="info"
              showIcon
              style={{ marginTop: 12 }}
              message="时序库历史数据不受影响"
              description="此操作只删除关系库点位配置。如需清理历史数据，请使用「清空历史数据」；如需删除子表、TAG 和历史数据，请使用「删除时序子表」。"
            />
          </>
        )}
      </DangerConfirmModal>
    </div>
  )
}
