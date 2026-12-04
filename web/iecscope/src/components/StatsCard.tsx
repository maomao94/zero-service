import { LucideIcon } from 'lucide-react'
import { formatCount } from '../types'

interface StatsCardProps {
  label: string
  value: number | string
  icon?: LucideIcon
  variant?: 'default' | 'ok' | 'warn'
  hint?: string
  format?: boolean
}

export function StatsCard({ label, value, icon: Icon, variant = 'default', hint, format = true }: StatsCardProps) {
  const displayValue = typeof value === 'number' && format ? formatCount(value) : value

  return (
    <div className={`stat ${variant}`}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '4px' }}>
        <span>{label}</span>
        {Icon && <Icon size={14} style={{ color: 'var(--ink-3)' }} />}
      </div>
      <b>{displayValue}</b>
      {hint && <span style={{ fontSize: '11px', marginTop: '2px', display: 'block' }}>{hint}</span>}
    </div>
  )
}
