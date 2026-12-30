import { Select } from 'antd'
import dayjs from 'dayjs'
import type { Dayjs } from 'dayjs'

export interface TimeRangePreset {
  key: string
  label: string
  range: () => [Dayjs, Dayjs]
}

export interface TimeRangePresetGroup {
  key: string
  label: string
  presets: TimeRangePreset[]
}

// TIME_RANGE_PRESET_GROUPS 时间范围快捷档位分组：
// 「最近」按点击时刻相对倒推，「自然日」按当天/昨天整天计算。
// 供快捷范围下拉与自然日高亮匹配共用，保证区间口径一致。
export const TIME_RANGE_PRESET_GROUPS: TimeRangePresetGroup[] = [
  {
    key: 'relative',
    label: '最近',
    presets: [
      { key: 'last-30m', label: '最近 30 分钟', range: () => [dayjs().subtract(30, 'minute'), dayjs()] },
      { key: 'last-1h', label: '最近 1 小时', range: () => [dayjs().subtract(1, 'hour'), dayjs()] },
      { key: 'last-6h', label: '最近 6 小时', range: () => [dayjs().subtract(6, 'hour'), dayjs()] },
      { key: 'last-12h', label: '最近 12 小时', range: () => [dayjs().subtract(12, 'hour'), dayjs()] },
      { key: 'last-24h', label: '最近 24 小时', range: () => [dayjs().subtract(24, 'hour'), dayjs()] },
      { key: 'last-7d', label: '最近 7 天', range: () => [dayjs().subtract(7, 'day'), dayjs()] },
      { key: 'last-30d', label: '最近 30 天', range: () => [dayjs().subtract(30, 'day'), dayjs()] },
    ],
  },
  {
    key: 'calendar',
    label: '自然日',
    presets: [
      { key: 'today', label: '今天', range: () => [dayjs().startOf('day'), dayjs().endOf('day')] },
      {
        key: 'yesterday',
        label: '昨天',
        range: () => [dayjs().subtract(1, 'day').startOf('day'), dayjs().subtract(1, 'day').endOf('day')],
      },
    ],
  },
]

export const TIME_RANGE_PRESETS: TimeRangePreset[] = TIME_RANGE_PRESET_GROUPS.flatMap((group) => group.presets)

export function findTimeRangePreset(key: string): TimeRangePreset | undefined {
  return TIME_RANGE_PRESETS.find((preset) => preset.key === key)
}

// matchCalendarPresetKey 仅按自然日档位做精确匹配，
// 用于外部重置时间范围后恢复下拉高亮（相对档位依赖点击时刻，不参与反推）。
export function matchCalendarPresetKey(start: Dayjs, end: Dayjs): string | undefined {
  const group = TIME_RANGE_PRESET_GROUPS.find((item) => item.key === 'calendar')
  if (!group) return undefined
  const startMs = start.valueOf()
  const endMs = end.valueOf()
  const matched = group.presets.find((preset) => {
    const [presetStart, presetEnd] = preset.range()
    return presetStart.valueOf() === startMs && presetEnd.valueOf() === endMs
  })
  return matched?.key
}

interface RangePresetsProps {
  // value 为当前命中的快捷档位 key，未命中时展示占位文案。
  value?: string
  onChange: (start: Dayjs, end: Dayjs, key: string) => void
  disabled?: boolean
}

// RangePresets 时间范围快捷选择，统一 Series / Stats / Records 页面交互。
// 档位按「最近 / 自然日」分组收纳在同一选择器内，避免按钮排布过长。
export function RangePresets(props: RangePresetsProps) {
  return (
    <Select
      className="time-range-preset-select"
      value={props.value}
      placeholder="快捷范围"
      aria-label="快捷时间范围"
      disabled={props.disabled}
      options={TIME_RANGE_PRESET_GROUPS.map((group) => ({
        label: group.label,
        options: group.presets.map((preset) => ({ label: preset.label, value: preset.key })),
      }))}
      onChange={(key: string) => {
        const preset = findTimeRangePreset(key)
        if (!preset) return
        const [start, end] = preset.range()
        props.onChange(start, end, preset.key)
      }}
    />
  )
}
