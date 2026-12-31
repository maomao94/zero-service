import { useEffect, useState } from 'react'
import { Alert, Button, Modal, Space, Table, Tag } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { displayUnassigned } from '../lib/format'
import type { ListPointSubtablesRes, PointMappingItem, PointSubtableInfo } from '../types'
import { pointTypeStable } from '../types'
import { BindingHashChip, BindingHashValue } from './PointIdentity'
import { CopyableText } from './CopyableText'
import { PointSubtableModal } from './PointSubtableModal'
import { EllipsisText } from './EllipsisText'

interface Props {
  settings: Settings
  record: PointMappingItem | null
  onClose: () => void
}

const DEFAULT_PAGE_SIZE = 20

// 历史指纹子表弹窗：按 point_id 分页查询时序库中该点位存在的所有绑定指纹子表。
export function PointSubtableHistoryModal({ settings, record, onClose }: Props) {
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [data, setData] = useState<ListPointSubtablesRes | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [detailRecord, setDetailRecord] = useState<PointMappingItem | null>(null)

  const pointId = record?.pointId || ''
  const stable = record ? pointTypeStable(record.pointType) : ''

  useEffect(() => {
    setPageNum(1)
    setPageSize(DEFAULT_PAGE_SIZE)
    setData(null)
    setError('')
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
        if (!cancelled) setData(res)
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
  }, [settings, record, pointId, stable, pageNum, pageSize])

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
      width: 110,
      render: (_, row) => (
        <Button
          type="link"
          size="small"
          onClick={() => record && setDetailRecord({ ...record, bindingHash: row.bindingHash })}
        >
          结构与标签
        </Button>
      ),
    },
  ]

  return (
    <>
      <Modal
        title="历史指纹子表"
        open={!!record}
        onCancel={onClose}
        footer={null}
        width={1180}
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
                scroll={{ x: 1360 }}
                locale={{ emptyText: '该点位暂无历史指纹子表' }}
                pagination={{
                  current: pageNum,
                  pageSize,
                  total,
                  showSizeChanger: true,
                  pageSizeOptions: ['10', '20', '50', '100'],
                  showTotal: (total) => `共 ${total} 个子表`,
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
      <PointSubtableModal
        settings={settings}
        record={detailRecord}
        onClose={() => setDetailRecord(null)}
      />
    </>
  )
}
