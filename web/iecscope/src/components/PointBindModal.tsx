import { useEffect, useMemo, useRef, useState } from 'react'
import type { CSSProperties } from 'react'
import {
  Alert,
  Button,
  Checkbox,
  Input,
  Modal,
  Popover,
  Space,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd'
import { ReloadOutlined, TagsOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { UNASSIGNED_CODE } from '../lib/format'
import {
  POINT_BIND_BATCH_LIMIT,
  bindPointsToTarget,
  bindTargetKey,
  boundTargetValue,
  isPointBound,
} from '../lib/pointBinding'
import type { PointBindTarget } from '../lib/pointBinding'
import type { PointMappingItem, PointType } from '../types'
import { pointTypeLabel } from '../types'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { EllipsisText } from './EllipsisText'
import { ResizableTable } from './ResizableTable'
import { LinkSelect } from './LinkSelect'
import { PointSelect } from './PointSelect'
import { PointSubtableModal } from './PointSubtableModal'
import { PointAddressCheckTag } from './PointAddressCheckTag'
import { PointIdentity } from './PointIdentity'
import { PointTypeMultiSelect } from './PointTypeSelect'

interface Props {
  settings: Settings
  target: PointBindTarget | null
  open: boolean
  /** 业务类型场景下，沿用抽屉已选场站并锁定，禁止跨场站绑定。 */
  initialStationId?: string
  onClose: () => void
  onSuccess?: (count: number) => void
}

// 状态标签单行省略，避免已绑定设备/业务类型文案过长撑坏列宽。
const statusTagStyle: CSSProperties = {
  marginInlineEnd: 0,
  maxWidth: '100%',
  overflow: 'hidden',
  textOverflow: 'ellipsis',
  whiteSpace: 'nowrap',
  display: 'inline-block',
  verticalAlign: 'middle',
}

// 绑定点位弹窗：跨页多选未绑定点位，单次最多 200 个。
export function PointBindModal(props: Props) {
  const { settings, target, open } = props
  const { businessTypeLabel } = useBusinessTypes(settings)
  const targetKey = bindTargetKey(target)

  const [linkIds, setLinkIds] = useState<string[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [pointTypes, setPointTypes] = useState<number[]>([])
  const [searchInput, setSearchInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [queryTick, setQueryTick] = useState(0)
  const [onlyUnbound, setOnlyUnbound] = useState(true)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [items, setItems] = useState<PointMappingItem[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [selected, setSelected] = useState<Map<string, PointMappingItem>>(new Map())
  const [selectedOpen, setSelectedOpen] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [subtableRecord, setSubtableRecord] = useState<PointMappingItem | null>(null)
  const requestSeq = useRef(0)

  // 设备绑定锁定设备所属场站；业务类型绑定锁定抽屉已选场站，均禁止跨场站。
  const lockedStationId = target?.type === 'device' ? target.stationId : props.initialStationId || ''
  const linkIdsKey = linkIds.join(',')
  const pointIdsKey = pointIds.join(',')
  const pointTypesKey = pointTypes.join(',')

  // 打开/切换绑定目标时重置筛选与已选点位。
  useEffect(() => {
    if (!open) return
    setLinkIds([])
    setPointIds([])
    setPointTypes([])
    setSearchInput('')
    setKeyword('')
    setOnlyUnbound(true)
    setPageNum(1)
    setPageSize(20)
    setSelected(new Map())
    setSelectedOpen(false)
    setSubtableRecord(null)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, targetKey])

  useEffect(() => {
    if (!open || !target) return
    if (!lockedStationId) {
      setItems([])
      setTotal(0)
      setLoading(false)
      return
    }
    const seq = ++requestSeq.current
    setLoading(true)
    void (async () => {
      try {
        // 未绑定统一落 __unassigned__：直接复用现有 ListPointsReq 的设备/业务类型过滤实现服务端筛选。
        const unboundQuery =
          onlyUnbound && target.type === 'device'
            ? { deviceIds: [UNASSIGNED_CODE] }
            : onlyUnbound && target.type === 'businessType'
              ? { businessType: UNASSIGNED_CODE }
              : {}
        const res = await invoke<{ items: PointMappingItem[]; total: number }>(
          settings,
          'iecscope.listPoints',
          {
            stationId: lockedStationId,
            linkIds: linkIds.length > 0 ? linkIds : undefined,
            pointIds: pointIds.length > 0 ? pointIds : undefined,
            pointTypes: pointTypes.length > 0 ? pointTypes : undefined,
            keyword: keyword || undefined,
            ...unboundQuery,
            pageSize,
            pageNum,
          }
        )
        if (seq !== requestSeq.current) return
        setItems(res.items ?? [])
        setTotal(res.total ?? 0)
      } catch (error) {
        if (seq !== requestSeq.current) return
        const msg = error instanceof Error ? error.message : String(error)
        message.error(`加载点位失败: ${msg}`)
      } finally {
        if (seq === requestSeq.current) setLoading(false)
      }
    })()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, targetKey, settings, lockedStationId, linkIdsKey, pointIdsKey, pointTypesKey, keyword, onlyUnbound, pageNum, pageSize, queryTick])

  const visibleItems = useMemo(() => {
    if (!target || !lockedStationId) return []
    // 二次兜底：只展示目标场站内的点位，杜绝跨场站展示/绑定。
    const stationScoped = items.filter((item) => item.stationId === lockedStationId)
    if (!onlyUnbound) return stationScoped
    return stationScoped.filter((item) => !isPointBound(item, target))
  }, [items, onlyUnbound, target, lockedStationId])

  const selectedKeys = useMemo(() => Array.from(selected.keys()), [selected])
  const atLimit = selected.size >= POINT_BIND_BATCH_LIMIT

  function handleSearch(value: string) {
    setSearchInput(value)
    setKeyword(value.trim())
    setPageNum(1)
    setQueryTick((tick) => tick + 1)
  }

  function handleReset() {
    setLinkIds([])
    setPointIds([])
    setPointTypes([])
    setSearchInput('')
    setKeyword('')
    setOnlyUnbound(true)
    setPageNum(1)
  }

  function addSelection(records: PointMappingItem[]) {
    if (!target) return
    setSelected((prev) => {
      const next = new Map(prev)
      let skippedLimit = 0
      for (const record of records) {
        if (record.stationId !== lockedStationId) continue
        if (isPointBound(record, target)) continue
        if (next.has(record.pointId)) continue
        if (next.size >= POINT_BIND_BATCH_LIMIT) {
          skippedLimit++
          continue
        }
        next.set(record.pointId, record)
      }
      if (skippedLimit > 0) {
        message.warning(`单次最多绑定 ${POINT_BIND_BATCH_LIMIT} 个点位，已忽略 ${skippedLimit} 个，请分批提交`)
      }
      return next
    })
  }

  function removeSelection(pointIds: string[]) {
    setSelected((prev) => {
      const next = new Map(prev)
      for (const id of pointIds) next.delete(id)
      return next
    })
  }

  async function handleSubmit() {
    if (!target || selected.size === 0) return
    if (!lockedStationId) {
      message.warning('请先选择场站后再绑定点位')
      return
    }
    const selectedRecords = Array.from(selected.values())
    if (selectedRecords.some((item) => item.stationId !== lockedStationId)) {
      message.error('所选点位存在跨场站数据，已阻止绑定，请重新选择当前场站点位')
      return
    }
    if (selected.size > POINT_BIND_BATCH_LIMIT) {
      message.warning(`单次最多绑定 ${POINT_BIND_BATCH_LIMIT} 个点位`)
      return
    }
    const pointIds = Array.from(selected.keys())
    setSubmitting(true)
    try {
      await bindPointsToTarget(settings, target, pointIds, lockedStationId)
      message.success(`已绑定 ${pointIds.length} 个点位`)
      setSelected(new Map())
      setSelectedOpen(false)
      props.onSuccess?.(pointIds.length)
      props.onClose()
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`绑定失败: ${msg}`)
    } finally {
      setSubmitting(false)
    }
  }

  function renderBindingStatus(record: PointMappingItem) {
    if (!target) return '-'
    if (!isPointBound(record, target)) {
      return <Tag color="green">未绑定</Tag>
    }
    const boundValue = boundTargetValue(record, target)
    if (target.type === 'device') {
      if (boundValue === target.deviceId) {
        return <Tag color="blue">已绑定当前设备</Tag>
      }
      const name = record.deviceName ? `（${record.deviceName}）` : ''
      return (
        <Tag color="orange" style={{ ...statusTagStyle }} title={`已绑定：${boundValue}${name}`}>
          已绑定：{boundValue}
        </Tag>
      )
    }
    if (boundValue === target.code) {
      return <Tag color="blue" style={statusTagStyle}>已绑定当前业务类型</Tag>
    }
    return (
      <Tag color="orange" style={statusTagStyle} title={`已绑定：${businessTypeLabel(boundValue)}（${boundValue}）`}>
        已绑定：{businessTypeLabel(boundValue)}
      </Tag>
    )
  }

  // 弹窗场站已锁定，无需重复展示场站列；列宽合计 850 + 勾选列，1040 弹窗内不出现横向滚动条。
  const columns: ColumnsType<PointMappingItem> = [
    {
      title: '点位名称',
      dataIndex: 'pointName',
      key: 'pointName',
      width: 160,
      render: (text?: string) => (text ? <EllipsisText text={text} label="点位名称" /> : '-'),
    },
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 250,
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
    {
      title: '链路业务键',
      dataIndex: 'linkKey',
      key: 'linkKey',
      width: 130,
      render: (text?: string) => (text ? <EllipsisText text={text} label="链路业务键" /> : '-'),
    },
    {
      title: '点位类型',
      dataIndex: 'pointType',
      key: 'pointType',
      width: 140,
      render: (value?: PointMappingItem['pointType']) => (value ? pointTypeLabel(value) : '-'),
    },
    {
      title: '当前状态',
      key: 'bindingStatus',
      width: 210,
      render: (_, record) => renderBindingStatus(record),
    },
    {
      title: '操作',
      key: 'actions',
      width: 72,
      align: 'center',
      render: (_, record) => (
        <Tooltip title="子表结构与标签">
          <Button
            type="text"
            size="small"
            aria-label="子表结构与标签"
            icon={<TagsOutlined />}
            onClick={() => setSubtableRecord(record)}
          />
        </Tooltip>
      ),
    },
  ]

  const targetTitle = !target
    ? '绑定点位'
    : target.type === 'device'
      ? `绑定点位 — ${target.deviceName || target.deviceId}${target.deviceType ? ` · ${target.deviceType}` : ''}（${target.deviceId}）`
      : `绑定点位 — ${target.name || target.code}（${target.code}）`

  return (
    <>
      <Modal
        title={targetTitle}
        open={open}
        onCancel={props.onClose}
        maskClosable={false}
        width={1040}
        style={{ top: 32 }}
        footer={
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
          <Space size={4} wrap>
            <span>
              已选{' '}
              <strong style={{ color: selected.size > 0 ? 'var(--accent)' : undefined }}>{selected.size}</strong> /{' '}
              {POINT_BIND_BATCH_LIMIT} 个点位
            </span>
            <Popover
              open={selectedOpen}
              onOpenChange={setSelectedOpen}
              trigger="click"
              placement="topLeft"
              title={`已选点位（${selected.size}）`}
              content={
                <div style={{ width: 420, maxHeight: 240, overflow: 'auto', display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                  {selectedKeys.map((pointId) => {
                    const point = selected.get(pointId)
                    return (
                      <Tag
                        key={pointId}
                        closable
                        onClose={(e) => {
                          e.preventDefault()
                          removeSelection([pointId])
                        }}
                        color="blue"
                        style={{ marginInlineEnd: 0 }}
                      >
                        {point?.pointName ? `${point.pointName}（${pointId}）` : pointId}
                      </Tag>
                    )
                  })}
                </div>
              }
            >
              <Button type="link" size="small" disabled={selected.size === 0} style={{ paddingInline: 4 }}>
                查看已选
              </Button>
            </Popover>
            <Button
              type="link"
              size="small"
              danger
              disabled={selected.size === 0}
              onClick={() => {
                setSelected(new Map())
                setSelectedOpen(false)
              }}
            >
              清空已选
            </Button>
            {atLimit && <Typography.Text type="warning">已达单次上限 {POINT_BIND_BATCH_LIMIT} 个</Typography.Text>}
          </Space>
          <Space>
            <Button onClick={props.onClose}>取消</Button>
            <Button
              type="primary"
              loading={submitting}
              disabled={selected.size === 0 || !lockedStationId}
              onClick={() => void handleSubmit()}
            >
              确认绑定{selected.size > 0 ? ` (${selected.size})` : ''}
            </Button>
          </Space>
        </div>
      }
    >
      <Space direction="vertical" size={12} style={{ width: '100%' }}>
        {lockedStationId ? (
          <Alert
            type="info"
            showIcon
            message={`场站 ${lockedStationId} 已锁定，仅可绑定当前场站内未绑定${target?.type === 'device' ? '设备' : '业务类型'}的点位，禁止跨场站绑定`}
          />
        ) : (
          <Alert type="warning" showIcon message="请先在关联点位抽屉选择场站后再绑定点位" />
        )}

        <Space direction="vertical" size={10} style={{ width: '100%' }}>
          <Space wrap size={[8, 8]}>
            <LinkMultiPicker
              settings={settings}
              stationId={lockedStationId || undefined}
              value={linkIds}
              onChange={(value) => {
                setLinkIds(value)
                setPointIds([])
                setPageNum(1)
              }}
            />
            <PointTypeMultiPicker
              value={pointTypes}
              onChange={(value) => {
                setPointTypes(value)
                setPointIds([])
                setPageNum(1)
              }}
            />
            <PointSelect
              settings={settings}
              stationId={lockedStationId || undefined}
              linkIds={linkIds}
              pointTypes={pointTypes as PointType[]}
              value={pointIds}
              onChange={(value) => {
                setPointIds((Array.isArray(value) ? value : value ? [value] : []).slice(0, POINT_BIND_BATCH_LIMIT))
                setPageNum(1)
              }}
              mode="multiple"
              maxCount={POINT_BIND_BATCH_LIMIT}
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
              style={{ width: 300 }}
            />
          </Space>
          <Space wrap size={[12, 8]} align="center">
            <Tooltip
              title={
                target?.type === 'businessType'
                  ? '勾选后仅显示尚未分配业务类型的点位；取消勾选可查看已绑定其他业务类型的点位（不可勾选，需先解绑）'
                  : '勾选后仅显示尚未绑定设备的点位；取消勾选可查看已绑定其他设备的点位（不可勾选，需先解绑）'
              }
            >
              <Checkbox
                checked={onlyUnbound}
                onChange={(e) => {
                  setOnlyUnbound(e.target.checked)
                  setPageNum(1)
                }}
              >
                仅显示未绑定
              </Checkbox>
            </Tooltip>
            <Button icon={<ReloadOutlined />} onClick={handleReset}>
              重置
            </Button>
          </Space>
        </Space>
        <ResizableTable
          columns={columns}
          dataSource={visibleItems}
          rowKey={(row) => row.pointId}
          loading={loading}
          size="small"
          tableLayout="fixed"
          rowSelection={{
            selectedRowKeys: selectedKeys,
            preserveSelectedRowKeys: true,
            onSelect: (record, selectedRow) => {
              if (selectedRow) {
                addSelection([record])
              } else {
                removeSelection([record.pointId])
              }
            },
            onSelectAll: (selectedAll, _selectedRows, changeRows) => {
              if (selectedAll) {
                addSelection(changeRows)
              } else {
                removeSelection(changeRows.map((row) => row.pointId))
              }
            },
            getCheckboxProps: (record) => ({
              disabled:
                !target ||
                !lockedStationId ||
                record.stationId !== lockedStationId ||
                isPointBound(record, target) ||
                (!selected.has(record.pointId) && atLimit),
            }),
          }}
          pagination={{
            current: pageNum,
            pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            pageSizeOptions: ['10', '20', '50', '100'],
            showTotal: (count) => `共 ${count} 条`,
            onChange: (page, size) => {
              setPageNum(page)
              setPageSize(size || pageSize)
            },
          }}
          locale={{
            emptyText: !lockedStationId
              ? '请先选择场站'
              : onlyUnbound
                ? `当前场站暂无可绑定的未绑定${target?.type === 'device' ? '设备' : '业务类型'}点位`
                : '当前筛选条件下暂无点位',
          }}
          scroll={{ y: 320 }}
        />
      </Space>
      </Modal>

      <PointSubtableModal
        settings={settings}
        record={subtableRecord}
        onClose={() => setSubtableRecord(null)}
      />
    </>
  )
}

// 以下两个包装组件复用项目已有下拉组件，避免在此文件重复实现选项加载逻辑。
function LinkMultiPicker(props: {
  settings: Settings
  stationId?: string
  value: string[]
  onChange: (value: string[]) => void
}) {
  return (
    <LinkSelect
      settings={props.settings}
      stationId={props.stationId}
      value={props.value}
      onChange={(value) => props.onChange(Array.isArray(value) ? value.map(String) : value ? [String(value)] : [])}
      mode="multiple"
      placeholder="链路（可多选）"
      style={{ width: 190 }}
      allowClear
    />
  )
}

function PointTypeMultiPicker(props: {
  value: number[]
  onChange: (value: number[]) => void
}) {
  return (
    <PointTypeMultiSelect
      value={props.value}
      onChange={props.onChange}
      placeholder="点位类型（可多选）"
      style={{ width: 200 }}
      allowClear
      maxCount={20}
    />
  )
}
