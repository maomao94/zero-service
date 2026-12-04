import { Field } from './ui'

interface Props {
  value: string
  onChange: (value: string) => void
  label?: string
  hint?: string
}

const OPTIONS = [
  // 分钟级
  { value: '5m', label: '5 分钟' },
  { value: '10m', label: '10 分钟' },
  { value: '30m', label: '30 分钟' },
  // 小时级
  { value: '1h', label: '1 小时' },
  { value: '3h', label: '3 小时' },
  { value: '6h', label: '6 小时' },
  { value: '12h', label: '12 小时' },
  { value: '24h', label: '24 小时' },
  // 天级（用小时表示，Go duration 不支持 d）
  { value: '48h', label: '2 天' },
  { value: '72h', label: '3 天' },
  { value: '168h', label: '7 天' },
  { value: '336h', label: '14 天' },
  { value: '720h', label: '30 天' },
]

export function ActiveWindowSelect({ value, onChange, label, hint }: Props) {
  return (
    <Field label={label || '活跃窗口'} hint={hint || '点位活跃判定时间范围'}>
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
