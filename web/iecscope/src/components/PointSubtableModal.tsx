import { useEffect, useMemo, useState } from 'react'
import { Alert, Descriptions, Modal, Space, Spin, Table, Tag, Tooltip, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { UNASSIGNED_CODE } from '../lib/format'
import { checkPointAddress, pointAddressDescription } from '../lib/pointAddress'
import { PointAddressCheckTag } from './PointAddressCheckTag'
import { BindingHashValue } from './PointIdentity'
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

interface Props {
  settings: Settings
  record: PointMappingItem | null
  /** 指定要查看的子表指纹版本；缺省使用关系库当前绑定指纹。 */
  subtableBindingHash?: string
  onClose: () => void
}

function expectedTagValue(value?: string): string {
  const trimmed = String(value ?? '').trim()
  return trimmed || UNASSIGNED_CODE
}

// 点位子表结构与标签弹窗：直接调用 iecscope 查看 TDengine 子表实际 tag 值与 DDL。
// TAG 在子表创建时固定写入，设备/业务类型变化会生成新的绑定指纹子表。
export function PointSubtableModal(props: Props) {
  const { settings, record, onClose } = props
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [data, setData] = useState<DescribePointSubtableRes | null>(null)

  const stable = record ? pointTypeStable(record.pointType) : ''
  const pointId = record?.pointId || ''
  const relationBindingHash = (record?.bindingHash || '').trim()
  const bindingHash = (props.subtableBindingHash || relationBindingHash).trim()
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
    if (!bindingHash) {
      setData(null)
      setError('该点位缺少绑定指纹，无法定位子表')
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
          bindingHash,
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
  }, [record, pointId, stable, bindingHash, settings])

  const rows = useMemo<SubtableTag[]>(() => data?.tags ?? [], [data])

  // 关系库当前映射对应的期望 tag 值，用于发现人为改库或历史版本差异。
  const expectedTagValues = useMemo(() => {
    const expected = new Map<string, string>()
    if (!record) return expected
    expected.set('tag_station', expectedTagValue(record.stationId))
    expected.set('tag_link_id', expectedTagValue(record.linkId))
    expected.set('tag_point_id', expectedTagValue(record.pointId))
    expected.set('tag_binding_hash', expectedTagValue(record.bindingHash))
    expected.set('tag_device_id', expectedTagValue(record.deviceId))
    expected.set('tag_business_type', expectedTagValue(record.businessType))
    return expected
  }, [record])

  const tagMismatches = useMemo(() => {
    const mismatches: Array<{ name: string; actual: string; expected: string }> = []
    for (const row of rows) {
      const expected = expectedTagValues.get(row.name)
      if (expected === undefined) continue
      const actual = expectedTagValue(row.value)
      if (actual !== expected) {
        mismatches.push({ name: row.name, actual: row.value || UNASSIGNED_CODE, expected })
      }
    }
    return mismatches
  }, [rows, expectedTagValues])
  const mismatchMap = useMemo(() => new Map(tagMismatches.map((item) => [item.name, item])), [tagMismatches])

  const columns: ColumnsType<SubtableTag> = [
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
      width: 230,
      render: (value: string, row: SubtableTag) => {
        const mismatch = mismatchMap.get(row.name)
        return (
          <Space size={4} wrap>
            <code style={mismatch ? { color: 'var(--ant-color-error, #ff4d4f)', fontWeight: 600 } : undefined}>
              {value || '-'}
            </code>
            {mismatch && (
              <Tooltip title={`关系库当前值：${mismatch.expected}`}>
                <Tag color="error" style={{ marginInlineEnd: 0 }}>
                  与关系库不一致
                </Tag>
              </Tooltip>
            )}
          </Space>
        )
      },
    },
    {
      title: '说明',
      dataIndex: 'comment',
      key: 'comment',
      render: (value?: string) => value || '-',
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
                  <Space size={6} wrap>
                    <code>{record.pointId || '-'}</code>
                    <PointAddressCheckTag pointId={record.pointId} coa={record.coa} ioa={record.ioa} />
                  </Space>
                ),
              },
              {
                key: 'bindingHash',
                label: props.subtableBindingHash ? '查看版本绑定指纹' : '绑定指纹',
                span: 2,
                children: <BindingHashValue value={bindingHash} />,
              },
              ...(props.subtableBindingHash && bindingHash !== relationBindingHash
                ? [
                    {
                      key: 'relationBindingHash',
                      label: '关系库绑定指纹',
                      span: 2,
                      children: <BindingHashValue value={record.bindingHash} />,
                    },
                  ]
                : []),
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
              {tagMismatches.length > 0 && (
                <Alert
                  type="warning"
                  showIcon
                  message={`TDengine 标签与关系库存在 ${tagMismatches.length} 处不一致`}
                  description={tagMismatches
                    .map((item) => `${item.name}：当前 ${item.actual}，关系库 ${item.expected}`)
                    .join('；')}
                />
              )}
              <Table<SubtableTag>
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
