import { useEffect, useState } from 'react'
import { Alert, Button, Modal, Space, Table, Tag, Tooltip, message } from 'antd'
import { ClearOutlined, DeleteColumnOutlined, TagsOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { displayUnassigned } from '../lib/format'
import type { ListPointSubtablesRes, PointMappingItem, PointSubtableInfo } from '../types'
import { pointTypeStable } from '../types'
import { BindingHashChip, BindingHashValue } from './PointIdentity'
import { CopyableText } from './CopyableText'
import { DangerConfirmModal } from './DangerConfirmModal'
import { PointSubtableModal } from './PointSubtableModal'
import { EllipsisText } from './EllipsisText'

interface Props {
  settings: Settings
  record: PointMappingItem | null
  onClose: () => void
}

const DEFAULT_PAGE_SIZE = 20

// 历史指纹子表弹窗：按 point_id 分页查询时序库中该点位存在的绑定指纹子表。
export function PointSubtableHistoryModal({ settings, record, onClose }: Props) {
  const [data, setData] = useState<ListPointSubtablesRes | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [refreshKey, setRefreshKey] = useState(0)
  const [detailTarget, setDetailTarget] = useState<{ record: PointMappingItem; bindingHash: string } | null>(null)
  const [clearRow, setClearRow] = useState<PointSubtableInfo | null>(null)
  const [deleteRow, setDeleteRow] = useState<PointSubtableInfo | null>(null)
  const [actionSubmitting, setActionSubmitting] = useState(false)

  const pointId = record?.pointId || ''
  const stable = record ? pointTypeStable(record.pointType) : ''

  useEffect(() => {
    setData(null)
    setError('')
    setPageNum(1)
    setPageSize(DEFAULT_PAGE_SIZE)
  }, [pointId, stable])

  useEffect(() => {
    if (!record || !pointId) {
      setLoading(false)
      return
    }
    let cancelled = false
    setLoading(true)
    setError('')
    void (async () => {
      try {
        const res = await invoke<ListPointSubtablesRes>(settings, 'iecscope.listPointSubtables', {
          pointId,
          stable: stable || undefined,
          pageNum,
          pageSize,
        })
        if (cancelled) return
        const items = res.items ?? []
        const total = Number(res.total ?? 0) || 0
        if (pageNum > 1 && items.length === 0 && total > 0) {
          setPageNum(Math.max(1, Math.ceil(total / pageSize)))
          return
        }
        setData({ items, total })
      } catch (err) {
        if (!cancelled) {
          setData(null)
          setError(err instanceof Error ? err.message : String(err))
        }
      } finally {
        if (!cancelled) setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [settings, record, pointId, stable, pageNum, pageSize, refreshKey])

  async function handleClear(row: PointSubtableInfo) {
    setActionSubmitting(true)
    try {
      const res = await invoke<{
        stable: string
        pointId: string
        table: string
        existed: boolean
        deletedRows: number
      }>(settings, 'iecscope.clearPointSubtable', {
        stable: row.stable,
        pointId: row.pointId,
        bindingHash: row.bindingHash,
      })
      if (!res.existed) {
        message.warning(`${res.table} 不存在，无需清空`)
      } else {
        const deleted = Number(res.deletedRows) || 0
        message.success(
          deleted > 0
            ? `已清空子表 ${res.table}，删除 ${deleted.toLocaleString('zh-CN')} 行数据`
            : `已清空子表 ${res.table}（无数据）`
        )
      }
      setClearRow(null)
      setRefreshKey((key) => key + 1)
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err)
      message.error(`清空历史数据失败: ${msg}`)
    } finally {
      setActionSubmitting(false)
    }
  }

  async function handleDelete(row: PointSubtableInfo) {
    setActionSubmitting(true)
    try {
      const res = await invoke<{ stable: string; pointId: string; table: string; existed: boolean }>(
        settings,
        'iecscope.deletePointSubtable',
        {
          stable: row.stable,
          pointId: row.pointId,
          bindingHash: row.bindingHash,
        }
      )
      if (res.existed) {
        message.success(`已删除子表 ${res.table}`)
      } else {
        message.warning(`${res.table} 不存在，无需删除`)
      }
      setDeleteRow(null)
      setRefreshKey((key) => key + 1)
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err)
      message.error(`删除子表失败: ${msg}`)
    } finally {
      setActionSubmitting(false)
    }
  }

  const total = Number(data?.total ?? 0) || 0

  const columns: ColumnsType<PointSubtableInfo> = [
    {
      title: '子表名',
      dataIndex: 'table',
      key: 'table',
      width: 330,
      render: (value: string) => (value ? <EllipsisText text={value} label="子表名"><code>{value}</code></EllipsisText> : '-'),
    },
    {
      title: '所属超表',
      dataIndex: 'stable',
      key: 'stable',
      width: 170,
      render: (value: string) => (value ? <code>{value}</code> : '-'),
    },
    {
      title: '绑定指纹',
      dataIndex: 'bindingHash',
      key: 'bindingHash',
      width: 330,
      render: (value: string) => {
        if (!value) return '-'
        const currentHash = (record?.bindingHash || '').trim()
        const isCurrent = !!currentHash && value === currentHash
        return (
          <Space size={4} wrap>
            <BindingHashChip value={value} tone={currentHash ? (isCurrent ? 'current' : 'history') : 'default'} />
            {currentHash ? (
              <Tag color={isCurrent ? 'blue' : 'orange'} style={{ marginInlineEnd: 0 }}>
                {isCurrent ? '当前' : '旧指纹'}
              </Tag>
            ) : null}
          </Space>
        )
      },
    },
    {
      title: '场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 100,
      render: (value: string) => value || '-',
    },
    {
      title: '链路',
      dataIndex: 'linkId',
      key: 'linkId',
      width: 170,
      render: (value: string) => (value ? <EllipsisText text={value} label="链路" /> : '-'),
    },
    {
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 170,
      render: (value: string) => displayUnassigned(value),
    },
    {
      title: '业务类型',
      dataIndex: 'businessType',
      key: 'businessType',
      width: 130,
      render: (value: string) => displayUnassigned(value),
    },
    {
      title: '操作',
      key: 'actions',
      width: 120,
      fixed: 'right',
      render: (_, row) => {
        const actionDisabled = !row.stable || !row.pointId || !row.bindingHash
        return (
          <Space size={4}>
            <Tooltip title="查看子表的字段和标签">
              <Button
                type="text"
                size="small"
                aria-label="子表结构与标签"
                icon={<TagsOutlined />}
                disabled={actionDisabled}
                onClick={() => record && setDetailTarget({ record, bindingHash: row.bindingHash })}
              />
            </Tooltip>
            <Tooltip title="清空该子表的历史数据（保留子表结构和标签）">
              <Button
                type="text"
                size="small"
                danger
                aria-label="清理数据"
                icon={<ClearOutlined />}
                disabled={actionDisabled}
                onClick={() => setClearRow(row)}
              />
            </Tooltip>
            <Tooltip title="删除该子表及全部历史数据">
              <Button
                type="text"
                size="small"
                danger
                aria-label="删除子表"
                icon={<DeleteColumnOutlined />}
                disabled={actionDisabled}
                onClick={() => setDeleteRow(row)}
              />
            </Tooltip>
          </Space>
        )
      },
    },
  ]

  return (
    <>
      <Modal
        title="历史指纹子表"
        open={!!record}
        onCancel={onClose}
        footer={null}
        width={1240}
        style={{ maxWidth: '94vw' }}
      >
        {record && (
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <div>
              <div>
                <strong>点位ID：</strong>
                {pointId ? <CopyableText text={pointId} label="点位ID" /> : '-'}
              </div>
              <div style={{ marginTop: 4 }}>
                <strong>绑定指纹：</strong>
                <BindingHashValue value={record.bindingHash} />
              </div>
              <div style={{ marginTop: 6, color: 'var(--text-2)', fontSize: 13 }}>
                点位名称：{record.pointName || '-'} · 时序库中共有 {total} 个绑定指纹子表
              </div>
            </div>
            {!pointId && <Alert type="warning" showIcon message="该点位缺少点位 ID，无法查询历史指纹子表" />}
            {error && <Alert type="error" showIcon message="读取历史指纹子表失败" description={error} />}
            {pointId && (
              <Table<PointSubtableInfo>
                rowKey="table"
                size="small"
                loading={loading}
                columns={columns}
                dataSource={data?.items ?? []}
                scroll={{ x: 1420 }}
                locale={{ emptyText: '该点位暂无历史指纹子表' }}
                pagination={{
                  current: pageNum,
                  pageSize,
                  total,
                  showSizeChanger: true,
                  showQuickJumper: true,
                  pageSizeOptions: ['20', '50', '100', '200'],
                  showTotal: (count) => `共 ${count} 个子表`,
                  onChange: (nextPage, nextSize) => {
                    if (nextSize !== pageSize) {
                      setPageSize(nextSize)
                      setPageNum(1)
                    } else {
                      setPageNum(nextPage)
                    }
                  },
                }}
              />
            )}
          </Space>
        )}
      </Modal>
      <DangerConfirmModal
        open={!!clearRow}
        title="清空历史数据"
        alertMessage="将清空该子表的全部历史数据，操作不可恢复"
        warning={
          <>
            将清空子表 <code>{clearRow?.table}</code> 的全部历史数据。
            点位配置和子表会保留，后续新数据仍会正常写入。
          </>
        }
        target={pointId}
        targetLabel="点位 ID"
        okText="确认清空"
        loading={actionSubmitting}
        onOk={() => {
          if (clearRow) return handleClear(clearRow)
        }}
        onCancel={() => setClearRow(null)}
      >
        {clearRow && (
          <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
            <div><strong>子表:</strong> <code>{clearRow.table}</code></div>
            <div><strong>绑定指纹:</strong> <BindingHashValue value={clearRow.bindingHash} /></div>
            <div><strong>点位名称:</strong> {record?.pointName || '-'}</div>
          </div>
        )}
      </DangerConfirmModal>
      <DangerConfirmModal
        open={!!deleteRow}
        title="删除子表"
        alertMessage="将删除该子表和全部历史数据，操作不可恢复"
        warning={
          <>
            将删除子表 <code>{deleteRow?.table}</code> 及其中全部历史数据。
            点位配置不受影响，后续有新数据时会自动重新创建子表。
          </>
        }
        target={pointId}
        targetLabel="点位 ID"
        okText="确认删除"
        loading={actionSubmitting}
        onOk={() => {
          if (deleteRow) return handleDelete(deleteRow)
        }}
        onCancel={() => setDeleteRow(null)}
      >
        {deleteRow && (
          <div style={{ padding: '12px', background: 'var(--bg-hover)', borderRadius: '4px' }}>
            <div><strong>子表:</strong> <code>{deleteRow.table}</code></div>
            <div><strong>绑定指纹:</strong> <BindingHashValue value={deleteRow.bindingHash} /></div>
            <div><strong>点位名称:</strong> {record?.pointName || '-'}</div>
          </div>
        )}
      </DangerConfirmModal>
      <PointSubtableModal
        settings={settings}
        record={detailTarget?.record ?? null}
        subtableBindingHash={detailTarget?.bindingHash}
        onClose={() => setDetailTarget(null)}
      />
    </>
  )
}
