import { Field } from './ui'

interface Props {
  value: string
  onChange: (value: string) => void
  label?: string
  hint?: string
}

const OPTIONS = [
  { value: '1m', label: '1 分钟' },
  { value: '5m', label: '5 分钟' },
  { value: '10m', label: '10 分钟' },
  { value: '30m', label: '30 分钟' },
  { value: '1h', label: '1 小时' },
  { value: '3h', label: '3 小时' },
  { value: '6h', label: '6 小时' },
  { value: '12h', label: '12 小时' },
  { value: '24h', label: '24 小时' },
]

export function IntervalSelect({ value, onChange, label, hint }: Props) {
  return (
    <Field label={label || '统计粒度'} hint={hint || '时间窗口大小'}>
      <select className="text-input" value={value} onChange={(e) => onChange(e.target.value)}>
        {OPTIONS.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
    </Field>
  )
}
