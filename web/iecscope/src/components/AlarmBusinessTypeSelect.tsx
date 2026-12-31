import { Select } from 'antd'

export interface AlarmBusinessTypeOption {
  value: string
  label: string
}

// 告警业务类型下拉当前只有 alarm；后续新增可进入告警页的业务类型时在此扩展即可。
export const ALARM_BUSINESS_TYPE_OPTIONS: AlarmBusinessTypeOption[] = [
  { value: 'alarm', label: '告警 (alarm)' },
]

interface AlarmBusinessTypeSelectProps {
  value?: string
  onChange?: (value: string) => void
  style?: React.CSSProperties
  placeholder?: string
  disabled?: boolean
}

export function AlarmBusinessTypeSelect(props: AlarmBusinessTypeSelectProps) {
  return (
    <Select
      value={props.value || ALARM_BUSINESS_TYPE_OPTIONS[0].value}
      onChange={(value) => props.onChange?.(String(value || ''))}
      style={props.style || { width: 200 }}
      placeholder={props.placeholder || '告警业务类型'}
      disabled={props.disabled}
      allowClear={false}
      options={ALARM_BUSINESS_TYPE_OPTIONS}
    />
  )
}
