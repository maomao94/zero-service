import type { ReactNode } from 'react'
import { Progress, Spin } from 'antd'
import { useElapsedClock } from '../lib/useElapsedClock'

interface TaskSpinnerProps {
  /** 进度状态：pending 等待处理，running 正在执行。 */
  state?: 'pending' | 'running'
  /** 圆环右侧展示的状态说明，例如「导入中 · 已处理 X 行」。 */
  meta: ReactNode
  /** 任务开始/创建时间，传入后每秒滚动展示已用时间。 */
  since?: string
  /** 滚动时间前缀，默认待处理为「已等待」、运行中为「已用」。 */
  elapsedLabel?: string
}

/** 等待/运行中任务指示器：Ant Design Spin + Progress，不再手写 SVG 圆环。 */
export function TaskSpinner(props: TaskSpinnerProps) {
  const { state = 'running', meta, since, elapsedLabel } = props
  const elapsedText = useElapsedClock(since)
  const timerLabel = elapsedLabel ?? (state === 'pending' ? '已等待' : '已用')

  return (
    <div className={`task-spinner task-spinner-${state}`} role="status" aria-live="polite">
      <Spin size="small" className="task-spinner-indicator" />
      <span className="task-spinner-body">
        <span className="task-spinner-meta" title={typeof meta === 'string' ? meta : undefined}>
          {meta}
        </span>
        {(state === 'running' || elapsedText) && (
          <span className="task-spinner-sub" aria-hidden="true">
            {state === 'running' && (
              <Progress
                percent={100}
                status="active"
                showInfo={false}
                size="small"
                className="task-spinner-progress"
              />
            )}
            {elapsedText && (
              <span className="task-spinner-elapsed" title={`开始于 ${since}`}>
                {timerLabel} {elapsedText}
              </span>
            )}
          </span>
        )}
      </span>
    </div>
  )
}
