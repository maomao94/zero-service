import { Select } from 'antd'
import type { CSSProperties } from 'react'
import type { IntervalChoice } from '../lib/timeWindow'

interface TimeWindowSelectProps {
  value?: string
  onChange?: (value: string) => void
  options: IntervalChoice[]
  disabled?: boolean
  style?: CSSProperties
  placeholder?: string
}

/** 统一时长窗口下拉：按 IntervalChoice.label 展示，值为后端 Go duration 文本。 */
export function TimeWindowSelect({ value, onChange, options, disabled, style, placeholder }: TimeWindowSelectProps) {
  return (
    <Select
      value={value}
      onChange={(next: string) => onChange?.(next)}
      disabled={disabled}
      style={style}
      placeholder={placeholder}
      options={options.map((item) => ({ label: item.label, value: item.go }))}
    />
  )
}
