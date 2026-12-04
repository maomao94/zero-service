import { Field } from './ui'

interface Props {
  value: number
  onChange: (value: number) => void
  label?: string
  hint?: string
  includePoint?: boolean  // 是否包含点位级分组（仅点位级接口支持）
}

// EnergyGroup 枚举值（来自 proto）
const OPTIONS_BASE = [
  { value: 0, label: '全局聚合' },      // NONE
  { value: 1, label: '按场站分组' },    // STATION
  { value: 2, label: '按装置分组' },    // LINK
  { value: 3, label: '按设备分组' },    // DEVICE
]

const OPTIONS_WITH_POINT = [
  ...OPTIONS_BASE,
  { value: 4, label: '按点位分组' },    // POINT
]

export function GroupBySelect({ value, onChange, label, hint, includePoint = false }: Props) {
  const options = includePoint ? OPTIONS_WITH_POINT : OPTIONS_BASE

  return (
    <Field label={label || '分组维度'} hint={hint || '统计结果的聚合维度'}>
      <select className="text-input" value={value} onChange={(e) => onChange(Number(e.target.value))}>
        {options.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
    </Field>
  )
}
