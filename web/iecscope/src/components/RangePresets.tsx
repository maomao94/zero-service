import { Button, Space } from 'antd'
import dayjs from 'dayjs'
import type { Dayjs } from 'dayjs'

export interface TimeRangePreset {
  label: string
  range: () => [Dayjs, Dayjs]
}

// TIME_RANGE_PRESETS 时间范围快捷档位，供下拉面板与快捷按钮共用，
// 保证两个入口给出的区间完全一致。
export const TIME_RANGE_PRESETS: TimeRangePreset[] = [
  {
    label: '最近 1 小时',
    range: () => [dayjs().subtract(1, 'hour'), dayjs()],
  },
  {
    label: '最近 24 小时',
    range: () => [dayjs().subtract(24, 'hour'), dayjs()],
  },
  {
    label: '最近 7 天',
    range: () => [dayjs().subtract(7, 'day'), dayjs()],
  },
  {
    label: '最近 30 天',
    range: () => [dayjs().subtract(30, 'day'), dayjs()],
  },
  {
    label: '今天',
    range: () => [dayjs().startOf('day'), dayjs().endOf('day')],
  },
  {
    label: '昨天',
    range: () => [dayjs().subtract(1, 'day').startOf('day'), dayjs().subtract(1, 'day').endOf('day')],
  },
]

interface RangePresetsProps {
  onChange: (start: Dayjs, end: Dayjs) => void
  disabled?: boolean
}

// RangePresets 时间范围快捷选择，统一 Series / Stats / Records 页面交互。
export function RangePresets(props: RangePresetsProps) {
  return (
    <Space size={4} wrap>
      {TIME_RANGE_PRESETS.map((preset) => (
        <Button
          key={preset.label}
          size="small"
          disabled={props.disabled}
          onClick={() => {
            const [start, end] = preset.range()
            props.onChange(start, end)
          }}
        >
          {preset.label}
        </Button>
      ))}
    </Space>
  )
}
