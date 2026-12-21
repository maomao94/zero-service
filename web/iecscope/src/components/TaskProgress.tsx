import type { ReactNode } from 'react'
import { useElapsedClock } from '../lib/useElapsedClock'

export type TaskProgressStatus = 'normal' | 'active' | 'success' | 'exception' | 'warning'

interface TaskProgressProps {
  /** 进度百分比（0~100）；indeterminate 模式下忽略。 */
  percent?: number
  /** 右侧等宽展示的进度文案，通常为格式化后的百分比。 */
  label: string
  /** 左侧展示的状态与行数说明，例如「导出中 · 已导出 X / Y 行」。 */
  meta: ReactNode
  status?: TaskProgressStatus
  /** 总量未知时使用轻量不定进度动画。 */
  indeterminate?: boolean
  /** 任务开始/创建时间，传入后在进度条右侧每秒滚动展示已用时间。 */
  since?: string
  /** 滚动时间前缀，默认「已用」。 */
  elapsedLabel?: string
}

export function TaskProgress(props: TaskProgressProps) {
  const {
    percent = 0,
    label,
    meta,
    status = 'normal',
    indeterminate = false,
    since,
    elapsedLabel = '已用',
  } = props
  const elapsedText = useElapsedClock(since)
  const barPercent = indeterminate ? 100 : Math.min(100, Math.max(0, percent))
  const resolvedStatus = indeterminate ? 'active' : status
  const metaTitle = typeof meta === 'string' ? meta : undefined
  return (
    <div className={`task-progress task-progress-${resolvedStatus}${indeterminate ? ' task-progress-indeterminate' : ''}`}>
      <div className="task-progress-head">
        <span className="task-progress-meta" title={metaTitle}>
          {meta}
        </span>
        <span className="task-progress-percent">{label}</span>
      </div>
      <div className="task-progress-foot">
        <div
          className="task-progress-track"
          role="progressbar"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={indeterminate ? undefined : Math.round(barPercent)}
          aria-label={metaTitle ?? label}
        >
          <div className="task-progress-fill" style={{ width: `${barPercent}%` }} />
        </div>
        {elapsedText && (
          <span className="task-progress-elapsed" title={`开始于 ${since}`} aria-hidden="true">
            {elapsedLabel} {elapsedText}
          </span>
        )}
      </div>
    </div>
  )
}
