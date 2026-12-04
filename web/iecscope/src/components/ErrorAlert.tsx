import { AlertCircle } from 'lucide-react'

interface ErrorAlertProps {
  message: string
  onDismiss?: () => void
}

export function ErrorAlert({ message, onDismiss }: ErrorAlertProps) {
  return (
    <div className="error-box" role="alert">
      <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
        <AlertCircle size={16} />
        <span>{message}</span>
      </div>
      {onDismiss && (
        <button type="button" className="button ghost small" onClick={onDismiss}>
          关闭
        </button>
      )}
    </div>
  )
}
