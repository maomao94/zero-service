import { Descriptions, Modal } from 'antd'
import { UNASSIGNED_CODE, displayUnassigned } from '../lib/format'
import { pointTypeLabel } from '../types'
import type { PointMappingItem } from '../types'

interface Props {
  record: PointMappingItem | null
  onClose: () => void
  businessTypeLabel?: (code?: string) => string
}

// 点位映射详情弹窗：点位映射页与设备详情弹窗共用，保证详情字段展示一致。
export function PointMappingDetailModal(props: Props) {
  const { record, onClose, businessTypeLabel } = props
  const bizLabel = (code?: string) => {
    if (!code) return '-'
    if (code === UNASSIGNED_CODE) return '未分配'
    return businessTypeLabel ? businessTypeLabel(code) : code
  }

  return (
    <Modal
      title="点位映射详情"
      open={!!record}
      onCancel={onClose}
      footer={null}
      width={760}
    >
      {record && (
        <Descriptions
          bordered
          size="small"
          column={2}
          items={[
            { key: 'pointId', label: '点位ID', children: <code>{record.pointId || '-'}</code>, span: 2 },
            { key: 'pointName', label: '点位名称', children: record.pointName || '-', span: 2 },
            { key: 'stationId', label: '场站', children: record.stationId || '-' },
            { key: 'linkKey', label: '装置业务键', children: <code>{record.linkKey || '-'}</code> },
            { key: 'deviceId', label: '设备ID', children: displayUnassigned(record.deviceId) },
            { key: 'deviceName', label: '设备名称', children: displayUnassigned(record.deviceName) },
            { key: 'businessType', label: '业务类型', children: bizLabel(record.businessType) },
            { key: 'pointType', label: '点位类型', children: record.pointType ? pointTypeLabel(record.pointType) : '-' },
            {
              key: 'enablePush',
              label: '允许推送',
              children: (
                <span style={{ color: Number(record.enablePush) === 1 ? '#52c41a' : '#999' }}>
                  {Number(record.enablePush) === 1 ? '是' : '否'}
                </span>
              ),
            },
            { key: 'coa', label: 'COA', children: record.coa ?? '-' },
            { key: 'ioa', label: 'IOA', children: record.ioa ?? '-' },
            { key: 'host', label: '从站地址', children: record.host || '-' },
            { key: 'port', label: '端口', children: record.port ?? '-' },
            { key: 'deptCode', label: '机构编码', children: record.deptCode || '-' },
            { key: 'description', label: '备注', children: record.description || '-', span: 2 },
            { key: 'ext1', label: '扩展字段1', children: record.ext1 || '-' },
            { key: 'ext2', label: '扩展字段2', children: record.ext2 || '-' },
            { key: 'ext3', label: '扩展字段3', children: record.ext3 || '-' },
            { key: 'ext4', label: '扩展字段4', children: record.ext4 || '-' },
            { key: 'ext5', label: '扩展字段5', children: record.ext5 || '-' },
            { key: 'createTime', label: '创建时间', children: record.createTime || '-' },
            { key: 'updateTime', label: '更新时间', children: record.updateTime || '-' },
          ]}
        />
      )}
    </Modal>
  )
}
