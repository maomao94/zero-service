import { useEffect, useRef, useState } from 'react'
import { Button, Drawer, Input, Modal, Popconfirm, Space, Tag, Tooltip, message } from 'antd'
import { DeleteOutlined, EyeOutlined, PlusOutlined, TagsOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import { formatDisplayTime } from '../lib/format'
import type { Settings } from '../lib/api'
import {
  POINT_BIND_BATCH_LIMIT,
  bindTargetKey,
  unbindPointsFromTarget,
} from '../lib/pointBinding'
import type { PointBindTarget } from '../lib/pointBinding'
import type { PointMappingItem, PointType } from '../types'
import { pointTypeLabel } from '../types'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { EllipsisText } from './EllipsisText'
import { ResizableTable } from './ResizableTable'
import { StationSelect } from './StationSelect'
import { LinkSelect } from './LinkSelect'
import { PointSelect } from './PointSelect'
import { PointTypeMultiSelect } from './PointTypeSelect'
import { PointBindModal } from './PointBindModal'
import { PointMappingDetailModal } from './PointMappingDetailModal'
import { PointSubtableModal } from './PointSubtableModal'
import { PointAddressCheckTag } from './PointAddressCheckTag'
import { PointIdentity } from './PointIdentity'

interface Props {
  settings: Settings
  target: PointBindTarget | null
  open: boolean
  onClose: () => void
  /** 绑定/解绑成功后通知宿主页面刷新列表（如设备关联点位数）。 */
  onChanged?: () => void
}

// 关联点位抽屉：查看目标下已绑定点位，支持单条/批量解绑以及打开「绑定点位」弹窗。
export function PointBindingDrawer(props: Props) {
  const { settings, target, open } = props
  const { businessTypeLabel } = useBusinessTypes(settings)
  const targetKey = bindTargetKey(target)

  const [stationFilter, setStationFilter] = useState('')
  const [linkIds, setLinkIds] = useState<string[]>([])
  const [pointTypes, setPointTypes] = useState<number[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [searchInput, setSearchInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [items, setItems] = useState<PointMappingItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([])
  const [unbinding, setUnbinding] = useState(false)
  const [bindModalOpen, setBindModalOpen] = useState(false)
  const [refreshTick, setRefreshTick] = useState(0)
  const [pointDetailRecord, setPointDetailRecord] = useState<PointMappingItem | null>(null)
  const [subtableRecord, setSubtableRecord] = useState<PointMappingItem | null>(null)
  const requestSeq = useRef(0)

  const linkIdsKey = linkIds.join(',')
  const pointTypesKey = pointTypes.join(',')
  const pointIdsKey = pointIds.join(',')

  // 打开/切换目标时重置筛选、分页与勾选。
  useEffect(() => {
    if (!open) return
    setStationFilter('')
    setLinkIds([])
    setPointTypes([])
    setPointIds([])
    setSearchInput('')
    setKeyword('')
    setPageNum(1)
    setPageSize(20)
    setSelectedRowKeys([])
    setPointDetailRecord(null)
    setSubtableRecord(null)
  }, [open, targetKey])

  useEffect(() => {
    if (!open || !target) return
    const seq = ++requestSeq.current
    setLoading(true)
    void (async () => {
      try {
        const query: Record<string, unknown> = {
          pageSize,
          pageNum,
          keyword: keyword || undefined,
          linkIds: linkIds.length > 0 ? linkIds : undefined,
          pointTypes: pointTypes.length > 0 ? pointTypes : undefined,
          pointIds: pointIds.length > 0 ? pointIds : undefined,
        }
        if (target.type === 'device') {
          query.stationId = target.stationId
          query.deviceIds = [target.deviceId]
        } else {
          if (stationFilter) query.stationId = stationFilter
          query.businessType = target.code
        }
        const res = await invoke<{ items: PointMappingItem[]; total: number }>(
          settings,
          'iecscope.listPoints',
          query
        )
        if (seq !== requestSeq.current) return
        setItems(res.items ?? [])
        setTotal(res.total ?? 0)
        setSelectedRowKeys([])
      } catch (error) {
        if (seq !== requestSeq.current) return
        const msg = error instanceof Error ? error.message : String(error)
        message.error(`加载关联点位失败: ${msg}`)
      } finally {
        if (seq === requestSeq.current) setLoading(false)
      }
    })()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, targetKey, settings, stationFilter, linkIdsKey, pointTypesKey, pointIdsKey, keyword, pageNum, pageSize, refreshTick])

  async function doUnbind(pointIds: string[], stationId?: string) {
    if (!target || pointIds.length === 0) return
    if (pointIds.length > POINT_BIND_BATCH_LIMIT) {
      message.warning(`单次最多解绑 ${POINT_BIND_BATCH_LIMIT} 个点位，请分批操作`)
      return
    }
    const station = target.type === 'device' ? target.stationId : stationId || stationFilter
    if (target.type === 'businessType' && !station) {
      message.warning('请先选择场站后再解绑点位')
      return
    }
    setUnbinding(true)
    try {
      await unbindPointsFromTarget(settings, target, pointIds, station)
      message.success(`已解绑 ${pointIds.length} 个点位`)
      setSelectedRowKeys([])
      setRefreshTick((tick) => tick + 1)
      props.onChanged?.()
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`解绑失败: ${msg}`)
    } finally {
      setUnbinding(false)
    }
  }

  function handleBatchUnbind() {
    if (!target || selectedRowKeys.length === 0) return
    if (selectedRowKeys.length > POINT_BIND_BATCH_LIMIT) {
      message.warning(`单次最多解绑 ${POINT_BIND_BATCH_LIMIT} 个点位，请分批操作`)
      return
    }
    const count = selectedRowKeys.length
    let stationId: string | undefined
    if (target.type === 'businessType') {
      const stations = Array.from(
        new Set(
          items
            .filter((item) => selectedRowKeys.includes(item.pointId))
            .map((item) => item.stationId)
            .filter(Boolean)
        )
      )
      if (stations.length > 1) {
        message.warning('所选点位属于多个场站，请先筛选场站后再分批解绑')
        return
      }
      stationId = stations[0]
    }
    Modal.confirm({
      title: '确认批量解绑',
      content: `确定要解绑选中的 ${count} 个点位吗？解绑后这些点位将变为「未分配」。`,
      okText: '解绑',
      okType: 'danger',
      cancelText: '取消',
      onOk: () => doUnbind(selectedRowKeys.map(String), stationId),
    })
  }

  function handleSearch(value: string) {
    setSearchInput(value)
    setKeyword(value.trim())
    setPageNum(1)
    setRefreshTick((tick) => tick + 1)
  }

  const isBusinessType = target?.type === 'businessType'
  const resolvedStationId = target?.type === 'device' ? target.stationId : stationFilter || undefined
  const stationScope = resolvedStationId || ''
  const atLimit = selectedRowKeys.length >= POINT_BIND_BATCH_LIMIT
  // 二次兜底：仅展示当前场站内的点位，杜绝跨场站展示/解绑/绑定。
  const visibleItems = items.filter((item) => !stationScope || item.stationId === stationScope)

  const columns: ColumnsType<PointMappingItem> = [
    {
      title: '点位名称',
      dataIndex: 'pointName',
      key: 'pointName',
      width: 180,
      render: (text?: string) => (text ? <EllipsisText text={text} label="点位名称" /> : '-'),
    },
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 260,
      render: (text?: string, record?: PointMappingItem) =>
        text || record?.bindingHash ? (
          <PointIdentity
            pointId={text}
            bindingHash={record?.bindingHash}
            leading={text ? <PointAddressCheckTag pointId={text} coa={record?.coa} ioa={record?.ioa} /> : undefined}
            pointIdContent={text ? (
              <EllipsisText text={text} label="点位ID">
                <code style={{ color: 'var(--accent)' }}>{text}</code>
              </EllipsisText>
            ) : undefined}
          />
        ) : (
          '-'
        ),
    },
    ...(isBusinessType
      ? [
          {
            title: '场站',
            dataIndex: 'stationId',
            key: 'stationId',
            width: 100,
          } as ColumnsType<PointMappingItem>[number],
        ]
      : []),
    {
      title: '链路业务键',
      dataIndex: 'linkKey',
      key: 'linkKey',
      width: 140,
      render: (text?: string) => (text ? <EllipsisText text={text} label="链路业务键" /> : '-'),
    },
    {
      title: 'COA',
      dataIndex: 'coa',
      key: 'coa',
      width: 64,
      align: 'right',
    },
    {
      title: 'IOA',
      dataIndex: 'ioa',
      key: 'ioa',
      width: 64,
      align: 'right',
    },
    {
      title: '点位类型',
      dataIndex: 'pointType',
      key: 'pointType',
      width: 140,
      render: (value?: PointMappingItem['pointType']) => (value ? pointTypeLabel(value) : '-'),
    },
    ...(!isBusinessType
      ? [
          {
            title: '业务类型',
            dataIndex: 'businessType',
            key: 'businessType',
            width: 120,
            render: (text?: string) => businessTypeLabel(text),
          } as ColumnsType<PointMappingItem>[number],
        ]
      : []),
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 170,
      render: (text?: string) => formatDisplayTime(text),
    },
    {
      title: '操作',
      key: 'actions',
      width: 150,
      fixed: 'right',
      render: (_, record) => (
        <Space size={2}>
          <Tooltip title="子表结构与标签">
            <Button
              type="text"
              size="small"
              aria-label="子表结构与标签"
              icon={<TagsOutlined />}
              onClick={() => setSubtableRecord(record)}
            />
          </Tooltip>
          <Tooltip title="点位详情">
            <Button
              type="text"
              size="small"
              aria-label="点位详情"
              icon={<EyeOutlined />}
              onClick={() => setPointDetailRecord(record)}
            />
          </Tooltip>
          <Popconfirm
            title="确认解绑"
            description="解绑后该点位将变为「未分配」"
            okText="解绑"
            okButtonProps={{ danger: true }}
            cancelText="取消"
            onConfirm={() => doUnbind([record.pointId], record.stationId)}
          >
            <Button type="link" size="small" danger loading={unbinding}>
              解绑
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  const title =
    target?.type === 'device'
      ? `关联点位 - ${target.deviceName || target.deviceId}`
      : target
        ? `关联点位 - ${target.name || target.code}`
        : '关联点位'

  return (
    <>
      <Drawer
        title={title}
        width={1060}
        open={open}
        onClose={props.onClose}
        styles={{ body: { paddingTop: 16 } }}
      >
        {target && (
          <Space direction="vertical" size={16} style={{ width: '100%' }}>
            {target.type === 'device' ? (
              <div
                style={{
                  padding: '12px 14px',
                  background: 'var(--panel-2)',
                  border: '1px solid var(--border)',
                  borderRadius: 8,
                }}
              >
                <Space size={8} wrap>
                  <strong>{target.deviceName || target.deviceId}</strong>
                  {target.deviceType ? ` · ${target.deviceType}` : ''}
                  <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                    设备ID：{target.deviceId}
                  </Tag>
                  <Tag style={{ marginInlineEnd: 0 }}>场站：{target.stationId}</Tag>
                  {target.deptCode && <Tag style={{ marginInlineEnd: 0 }}>机构：{target.deptCode}</Tag>}
                </Space>
                <div style={{ marginTop: 6, color: 'var(--text-2)', fontSize: 13 }}>
                  当前关联 <strong style={{ color: 'var(--accent)' }}>{total}</strong> 个点位
                </div>
              </div>
            ) : (
              <div
                style={{
                  padding: '12px 14px',
                  background: 'var(--panel-2)',
                  border: '1px solid var(--border)',
                  borderRadius: 8,
                }}
              >
                <Space size={8} wrap>
                  <strong>{target.name || target.code}</strong>
                  <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                    业务类型编码：{target.code}
                  </Tag>
                </Space>
                <div style={{ marginTop: 6, color: 'var(--text-2)', fontSize: 13 }}>
                  当前关联 <strong style={{ color: 'var(--accent)' }}>{total}</strong> 个点位
                </div>
              </div>
            )}

            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
              <Space wrap>
                {isBusinessType && (
                  <StationSelect
                    settings={settings}
                    value={stationFilter}
                    onChange={(value) => {
                      setStationFilter(value || '')
                      setLinkIds([])
                      setPointIds([])
                      setPageNum(1)
                    }}
                    placeholder="选择场站"
                    style={{ width: 150 }}
                    allowClear
                  />
                )}
                <LinkSelect
                  settings={settings}
                  stationId={resolvedStationId}
                  value={linkIds}
                  onChange={(value) => {
                    setLinkIds(Array.isArray(value) ? value.map(String) : value ? [String(value)] : [])
                    setPointIds([])
                    setPageNum(1)
                  }}
                  mode="multiple"
                  placeholder={resolvedStationId ? '链路（可多选）' : '链路（先选场站）'}
                  style={{ width: 190 }}
                  allowClear
                />
                <PointTypeMultiSelect
                  value={pointTypes}
                  onChange={(value) => {
                    setPointTypes(value)
                    setPointIds([])
                    setPageNum(1)
                  }}
                  placeholder="点位类型（可多选）"
                  style={{ width: 190 }}
                  allowClear
                  maxCount={20}
                />
                <PointSelect
                  settings={settings}
                  stationId={resolvedStationId}
                  allowAll={isBusinessType}
                  linkIds={linkIds}
                  pointTypes={pointTypes as PointType[]}
                  deviceIds={target?.type === 'device' && target.deviceId ? [target.deviceId] : undefined}
                  businessType={isBusinessType ? target?.code : undefined}
                  value={pointIds}
                  onChange={(value) => {
                    setPointIds((Array.isArray(value) ? value : value ? [value] : []).slice(0, 200))
                    setPageNum(1)
                  }}
                  mode="multiple"
                  maxCount={200}
                  placeholder="点位（可多选）"
                  style={{ width: 210 }}
                  allowClear
                />
                <Input.Search
                  placeholder="点位ID / 点位名称 / 设备关键词"
                  allowClear
                  enterButton="查询"
                  value={searchInput}
                  onChange={(e) => {
                    const value = e.target.value
                    setSearchInput(value)
                    if (!value) {
                      setKeyword('')
                      setPageNum(1)
                    }
                  }}
                  onSearch={handleSearch}
                  style={{ width: 230 }}
                />
              </Space>
              <Space wrap>
                <Button
                  danger
                  icon={<DeleteOutlined />}
                  disabled={selectedRowKeys.length === 0}
                  loading={unbinding}
                  onClick={handleBatchUnbind}
                >
                  批量解绑 ({selectedRowKeys.length})
                </Button>
                <Tooltip title={isBusinessType && !stationFilter ? '请先选择场站，只支持在当前场站内绑定点位' : undefined}>
                  <Button
                    type="primary"
                    icon={<PlusOutlined />}
                    disabled={isBusinessType && !stationFilter}
                    onClick={() => setBindModalOpen(true)}
                  >
                    绑定点位
                  </Button>
                </Tooltip>
              </Space>
            </div>
            {atLimit && (
              <div style={{ color: 'var(--warn)', fontSize: 12 }}>
                已选点位达到单次上限 {POINT_BIND_BATCH_LIMIT} 个，如需继续请先完成本次解绑。
              </div>
            )}

            <ResizableTable
              columns={columns}
              dataSource={visibleItems}
              rowKey={(row) => row.pointId}
              loading={loading}
              size="small"
              rowSelection={{
                selectedRowKeys,
                onChange: (keys) => setSelectedRowKeys(keys),
                getCheckboxProps: (record) => ({
                  disabled: !selectedRowKeys.includes(record.pointId) && atLimit,
                }),
              }}
              pagination={{
                current: pageNum,
                pageSize,
                total,
                showSizeChanger: true,
                showQuickJumper: true,
                pageSizeOptions: ['20', '50', '100', '200'],
                showTotal: (count) => `共 ${count} 条`,
                onChange: (page, size) => {
                  setPageNum(page)
                  setPageSize(size || pageSize)
                },
              }}
              locale={{
                emptyText:
                  target.type === 'device'
                    ? '该设备暂未关联点位，点击「绑定点位」添加'
                    : stationFilter
                      ? '该业务类型在当前场站暂未关联点位，点击「绑定点位」添加'
                      : '该业务类型暂未关联点位，选择场站后可点击「绑定点位」添加',
              }}
              scroll={{ x: 980 }}
            />
          </Space>
        )}
      </Drawer>

      <PointBindModal
        settings={settings}
        target={target}
        open={open && bindModalOpen}
        initialStationId={stationFilter}
        onClose={() => setBindModalOpen(false)}
        onSuccess={() => {
          setRefreshTick((tick) => tick + 1)
          props.onChanged?.()
        }}
      />

      <PointMappingDetailModal
        record={pointDetailRecord}
        onClose={() => setPointDetailRecord(null)}
        businessTypeLabel={businessTypeLabel}
      />

      <PointSubtableModal
        settings={settings}
        record={subtableRecord}
        onClose={() => setSubtableRecord(null)}
      />
    </>
  )
}
