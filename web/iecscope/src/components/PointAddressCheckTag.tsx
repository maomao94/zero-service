import { Tag, Tooltip } from 'antd'
import { checkPointAddress, pointAddressIssue, pointAddressTooltip } from '../lib/pointAddress'

interface Props {
  pointId?: string
  coa?: number
  ioa?: number
}

// 关系库 COA/IOA 与点位 ID 编码地址不一致（或点位 ID 格式异常）时的提示标记。
export function PointAddressCheckTag(props: Props) {
  const { pointId, coa, ioa } = props
  const check = checkPointAddress(pointId, coa, ioa)
  const issue = pointAddressIssue(check)
  if (!issue) return null
  return (
    <Tooltip title={pointAddressTooltip(check)}>
      <Tag color="orange" style={{ marginInlineStart: 4, marginInlineEnd: 0 }}>
        {issue}
      </Tag>
    </Tooltip>
  )
}
