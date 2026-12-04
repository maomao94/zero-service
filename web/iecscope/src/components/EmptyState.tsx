import { LucideIcon } from 'lucide-react'

interface EmptyStateProps {
  icon?: LucideIcon
  message: string
  hint?: string
}

export function EmptyState({ icon: Icon, message, hint }: EmptyStateProps) {
  return (
    <div className="empty">
      {Icon && (
        <div style={{ marginBottom: '8px', display: 'flex', justifyContent: 'center' }}>
          <Icon size={32} strokeWidth={1.5} style={{ color: 'var(--ink-3)' }} />
        </div>
      )}
      <div style={{ fontWeight: 600, color: 'var(--ink-2)', marginBottom: '4px' }}>{message}</div>
      {hint && <div style={{ fontSize: '12px', color: 'var(--ink-3)' }}>{hint}</div>}
    </div>
  )
}
