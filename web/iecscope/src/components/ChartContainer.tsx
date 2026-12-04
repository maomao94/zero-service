import { ReactNode } from 'react'

interface ChartContainerProps {
  title?: string
  height?: number | string
  children: ReactNode
  actions?: ReactNode
}

export function ChartContainer({ title, height = 320, children, actions }: ChartContainerProps) {
  return (
    <div className="card">
      {title && (
        <div className="card-head">
          <h2>{title}</h2>
          {actions && <div className="card-actions">{actions}</div>}
        </div>
      )}
      <div style={{ height: typeof height === 'number' ? `${height}px` : height }}>
        {children}
      </div>
    </div>
  )
}
