import { Button, Space } from 'antd'
import dayjs from 'dayjs'
import type { Dayjs } from 'dayjs'

interface RangePresetsProps {
  onChange: (start: Dayjs, end: Dayjs) => void
}

const PRESETS: Array<{ label: string; range: () => [Dayjs, Dayjs] }> = [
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
    range: () => [dayjs().startOf('day'), dayjs()],
  },
  {
    label: '昨天',
    range: () => [dayjs().subtract(1, 'day').startOf('day'), dayjs().subtract(1, 'day').endOf('day')],
  },
]

// RangePresets 时间范围快捷选择，统一 Series / Stats 页面交互。
export function RangePresets(props: RangePresetsProps) {
  return (
    <Space size={4} wrap>
      {PRESETS.map((preset) => (
        <Button
          key={preset.label}
          size="small"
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
