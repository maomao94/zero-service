import { useEffect, useMemo, useState } from 'react'
import { Alert, Descriptions, Modal, Space, Spin, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { UNASSIGNED_CODE } from '../lib/format'
import { checkPointAddress, pointAddressDescription } from '../lib/pointAddress'
import { PointAddressCheckTag } from './PointAddressCheckTag'
import { pointTypeLabel, pointTypeStable } from '../types'
import type { PointMappingItem } from '../types'

interface SubtableTag {
  name: string
  value: string
  comment?: string
}

interface DescribePointSubtableRes {
  database: string
  stable: string
  pointId: string
  table: string
  existed: boolean
  tags: SubtableTag[]
  ddl: string
}

interface TagRow extends SubtableTag {
  expected?: string
  synced?: boolean
}

interface Props {
  settings: Settings
  record: PointMappingItem | null
  onClose: () => void
}

function expectedTagValue(value?: string): string {
  const trimmed = String(value ?? '').trim()
  return trimmed || UNASSIGNED_CODE
}

// 点位子表结构与标签弹窗：直接调用 iecscope 查看 TDengine 子表实际 tag 值，
// 并与关系库当前映射对比，用于确认标签是否已同步。
export function PointSubtableModal(props: Props) {
  const { settings, record, onClose } = props
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [data, setData] = useState<DescribePointSubtableRes | null>(null)

  const stable = record ? pointTypeStable(record.pointType) : ''
  const pointId = record?.pointId || ''
  const addressCheck = record ? checkPointAddress(record.pointId, record.coa, record.ioa) : null

  useEffect(() => {
    if (!record) {
      setData(null)
      setError('')
      setLoading(false)
      return
    }
    if (!pointId) {
      setData(null)
      setError('该点位缺少点位 ID，无法定位子表')
      return
    }
    if (!stable) {
      setData(null)
      setError('该点位类型未指定或未建模，无法确定所属超表')
      return
    }
    let cancelled = false
    setLoading(true)
    setError('')
    void (async () => {
      try {
        const res = await invoke<DescribePointSubtableRes>(settings, 'iecscope.describePointSubtable', {
          stable,
          pointId,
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
  }, [record, pointId, stable, settings])

  const rows = useMemo<TagRow[]>(() => {
    if (!data || !record) return []
    const expectedByName: Record<string, string> = {
      tag_device_id: expectedTagValue(record.deviceId),
      tag_business_type: expectedTagValue(record.businessType),
    }
    return (data.tags ?? []).map((tag) => {
      const expected = expectedByName[tag.name]
      return {
        ...tag,
        expected,
        synced: expected === undefined ? undefined : tag.value === expected,
      }
    })
  }, [data, record])

  const hasUnsynced = rows.some((row) => row.synced === false)

  const columns: ColumnsType<TagRow> = [
    {
      title: '标签名',
      dataIndex: 'name',
      key: 'name',
      width: 170,
      render: (value: string) => <code>{value || '-'}</code>,
    },
    {
      title: '当前 tag 值',
      dataIndex: 'value',
      key: 'value',
      width: 190,
      render: (value: string) => <code>{value || '-'}</code>,
    },
    {
      title: '关系库映射值',
      dataIndex: 'expected',
      key: 'expected',
      width: 190,
      render: (value?: string) => (value ? <code>{value}</code> : '-'),
    },
    {
      title: '说明',
      dataIndex: 'comment',
      key: 'comment',
      render: (value?: string) => value || '-',
    },
    {
      title: '同步状态',
      key: 'synced',
      width: 110,
      render: (_, row) => {
        if (row.synced === undefined) return '-'
        return row.synced ? <Tag color="green">已同步</Tag> : <Tag color="orange">未同步</Tag>
      },
    },
  ]

  return (
    <Modal
      title="点位子表结构与标签"
      open={!!record}
      onCancel={onClose}
      footer={null}
      width={920}
    >
      {record && (
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Descriptions
            bordered
            size="small"
            column={2}
            items={[
              {
                key: 'pointId',
                label: '点位ID',
                span: 2,
                children: (
                  <Space size={4}>
                    <code>{record.pointId || '-'}</code>
                    <PointAddressCheckTag pointId={record.pointId} coa={record.coa} ioa={record.ioa} />
                  </Space>
                ),
              },
              { key: 'pointName', label: '点位名称', children: record.pointName || '-', span: 2 },
              { key: 'pointType', label: '点位类型', children: record.pointType ? pointTypeLabel(record.pointType) : '-' },
              { key: 'stable', label: '所属超表', children: <code>{stable || '-'}</code> },
              { key: 'database', label: 'TDengine 库', children: <code>{data?.database || '-'}</code> },
              {
                key: 'table',
                label: '子表',
                children: <code>{data?.table || '-'}</code>,
                span: 2,
              },
              {
                key: 'device',
                label: '关系库设备',
                children: <code>{expectedTagValue(record.deviceId)}</code>,
              },
              {
                key: 'businessType',
                label: '关系库业务类型',
                children: <code>{expectedTagValue(record.businessType)}</code>,
              },
              {
                key: 'relationAddress',
                label: '关系库 COA / IOA',
                children: <code>{record.coa ?? '-'} / {record.ioa ?? '-'}</code>,
              },
              {
                key: 'pointIdAddress',
                label: '点位ID 解析 COA / IOA',
                children: addressCheck?.parsed ? (
                  <code>{addressCheck.parsed.coa} / {addressCheck.parsed.ioa}</code>
                ) : (
                  '-'
                ),
              },
            ]}
          />

          {addressCheck && (addressCheck.mismatch || addressCheck.invalidFormat) && (
            <Alert
              type="warning"
              showIcon
              message={addressCheck.invalidFormat ? '点位ID格式异常' : '关系库 COA/IOA 与点位ID 不一致'}
              description={pointAddressDescription(addressCheck)}
            />
          )}

          {loading && (
            <div style={{ padding: '32px 0', textAlign: 'center' }}>
              <Spin tip="正在读取 TDengine 子表结构与标签..." />
            </div>
          )}
          {!loading && error && <Alert type="error" showIcon message="读取子表信息失败" description={error} />}
          {!loading && !error && data && !data.existed && (
            <Alert
              type="info"
              showIcon
              message="子表尚未落库"
              description="该点位还没有写入 TDengine。首次数据写入时会按当前关系库映射自动创建子表并写入标签。"
            />
          )}
          {!loading && !error && data?.existed && (
            <>
              {hasUnsynced ? (
                <Alert
                  type="warning"
                  showIcon
                  message="子表标签与关系库映射不一致"
                  description="可勾选该点位后点击「批量同步标签」重试，或重新保存点位触发自动同步。"
                />
              ) : (
                <Alert type="success" showIcon message="设备与业务类型标签已与关系库映射一致" />
              )}
              <Table<TagRow>
                rowKey="name"
                size="small"
                pagination={false}
                columns={columns}
                dataSource={rows}
                locale={{ emptyText: '未读取到标签信息' }}
              />
              <div>
                <Typography.Text strong>子表 DDL</Typography.Text>
                {data.ddl ? (
                  <pre
                    style={{
                      marginTop: 8,
                      padding: 12,
                      background: 'var(--bg-hover)',
                      borderRadius: 4,
                      overflow: 'auto',
                      whiteSpace: 'pre-wrap',
                      wordBreak: 'break-all',
                      fontSize: 12,
                    }}
                  >
                    {data.ddl}
                  </pre>
                ) : (
                  <Alert
                    style={{ marginTop: 8 }}
                    type="info"
                    showIcon
                    message="未能读取 CREATE TABLE 语句，本次仅展示标签当前值"
                  />
                )}
              </div>
            </>
          )}
        </Space>
      )}
    </Modal>
  )
}
