import { Select } from 'antd'
import { POINT_TYPES } from '../types'

interface PointTypeSelectProps {
  value?: number
  onChange?: (value: number) => void
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
}

export function PointTypeSelect(props: PointTypeSelectProps) {
  return (
    <Select
      placeholder={props.placeholder || '点位类型'}
      value={props.value}
      onChange={props.onChange}
      style={props.style || { width: 200 }}
      allowClear={props.allowClear}
      disabled={props.disabled}
      options={POINT_TYPES.map((pt) => ({
        label: pt.label,
        value: pt.value,
      }))}
    />
  )
}
