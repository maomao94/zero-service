import { Select, Space } from 'antd'
import type { CSSProperties } from 'react'
import type { IntervalChoice } from '../lib/timeWindow'
import { TimeWindowSelect } from './TimeWindowSelect'

interface StatWindowControlProps {
  mode: 'auto' | 'manual'
  onModeChange: (mode: 'auto' | 'manual') => void
  value?: string
  onChange: (value: string) => void
  options: IntervalChoice[]
  style?: CSSProperties
}

/** 累计量/模拟量统计窗口：自动模式展示规划结果，手动模式可选具体时长。 */
export function StatWindowControl({ mode, onModeChange, value, onChange, options, style }: StatWindowControlProps) {
  return (
    <Space.Compact style={style ?? { width: '100%' }}>
      <Select
        value={mode}
        onChange={(next: 'auto' | 'manual') => onModeChange(next)}
        style={{ width: 100 }}
        options={[
          { label: '自动', value: 'auto' },
          { label: '手动', value: 'manual' },
        ]}
      />
      <TimeWindowSelect
        value={value}
        onChange={onChange}
        options={options}
        disabled={mode === 'auto'}
        style={{ flex: 1 }}
      />
    </Space.Compact>
  )
}
