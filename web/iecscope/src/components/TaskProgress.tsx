import type { ReactNode } from 'react'
import { Progress, Skeleton } from 'antd'
import type { ProgressProps } from 'antd'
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
  /** 总量未知时使用 Ant Design Skeleton 内置的流动动画。 */
  indeterminate?: boolean
  /** 任务开始/创建时间，传入后在进度条右侧每秒滚动展示已用时间。 */
  since?: string
  /** 滚动时间前缀，默认「已用」。 */
  elapsedLabel?: string
}

/** 基于 Ant Design Progress / Skeleton 的任务进度展示，不再手写动画与进度条 DOM。 */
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
  const barPercent = Math.min(100, Math.max(0, percent))
  const metaTitle = typeof meta === 'string' ? meta : undefined
  const progressStatus: ProgressProps['status'] =
    status === 'warning' ? 'exception' : (status as ProgressProps['status'])
  const strokeColor =
    status === 'warning' ? 'var(--warn)' : status === 'normal' ? 'var(--text-3)' : undefined

  return (
    <div className={`task-progress task-progress-${status}`}>
      <div className="task-progress-head">
        <span className="task-progress-meta" title={metaTitle}>
          {meta}
        </span>
        <span className="task-progress-percent">{label}</span>
      </div>
      <div className="task-progress-foot">
        {indeterminate ? (
          <Skeleton.Input active size="small" className="task-progress-skeleton" />
        ) : (
          <Progress
            percent={Math.round(barPercent)}
            status={progressStatus}
            strokeColor={strokeColor}
            showInfo={false}
            size="small"
            className="task-progress-bar"
            aria-label={metaTitle ?? label}
          />
        )}
        {elapsedText && (
          <span className="task-progress-elapsed" title={`开始于 ${since}`} aria-hidden="true">
            {elapsedLabel} {elapsedText}
          </span>
        )}
      </div>
    </div>
  )
}
