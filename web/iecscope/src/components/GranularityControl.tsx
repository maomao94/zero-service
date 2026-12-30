import { Select, Space } from 'antd'
import type { CSSProperties } from 'react'
import { GRANULARITIES } from '../lib/timeWindow'

interface GranularityControlProps {
  mode: 'auto' | 'manual'
  onModeChange: (mode: 'auto' | 'manual') => void
  value: number
  onChange: (value: number) => void
  style?: CSSProperties
}

/** 计数统计时间粒度：小时/天/月/年枚举，不与时长窗口选项混用。 */
export function GranularityControl({ mode, onModeChange, value, onChange, style }: GranularityControlProps) {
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
      <Select
        value={value}
        onChange={(next: number) => onChange(next)}
        disabled={mode === 'auto'}
        style={{ flex: 1 }}
        options={GRANULARITIES.map((item) => ({ label: item.label, value: item.value }))}
      />
    </Space.Compact>
  )
}
