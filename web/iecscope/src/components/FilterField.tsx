import type { ReactNode } from 'react'

interface FilterFieldProps {
  label: ReactNode
  required?: boolean
  hint?: ReactNode
  children: ReactNode
  className?: string
}

/** 统一筛选字段布局：标签行（主标签 + 可选提示）在上，控件占满列宽。 */
export function FilterField({ label, required = false, hint, children, className = '' }: FilterFieldProps) {
  return (
    <div className={`filter-field ${className}`}>
      <div className="filter-field-label">
        <span className="filter-field-name">
          {label}
          {required && (
            <span className="filter-field-required" aria-hidden="true">
              *
            </span>
          )}
        </span>
        {hint && <span className="filter-field-hint">{hint}</span>}
      </div>
      <div className="filter-field-control">{children}</div>
    </div>
  )
}

/** 标准四列栅格（窄屏自动折叠为 1/2/3 列）。 */
export const FILTER_COL = { xs: 24, sm: 12, lg: 8, xl: 6 } as const
/** 双列宽字段（点位、长下拉等）。 */
export const FILTER_COL_WIDE = { xs: 24, lg: 16, xl: 12 } as const
/** 整行字段（时间范围、告警、长说明）。 */
export const FILTER_COL_FULL = { span: 24 } as const
