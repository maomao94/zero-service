import type { ReactNode } from 'react'
import { useElapsedClock } from '../lib/useElapsedClock'

interface TaskSpinnerProps {
  /** 进度状态：pending 缓慢旋转，running 正常旋转。 */
  state?: 'pending' | 'running'
  /** 圆环右侧展示的状态说明，例如「导入中 · 已处理 X 行」。 */
  meta: ReactNode
  /** 任务开始/创建时间，传入后每秒滚动展示已用时间。 */
  since?: string
  /** 滚动时间前缀，默认待处理为「已等待」、运行中为「已用」。 */
  elapsedLabel?: string
}

export function TaskSpinner(props: TaskSpinnerProps) {
  const { state = 'running', meta, since, elapsedLabel } = props
  const elapsedText = useElapsedClock(since)
  const timerLabel = elapsedLabel ?? (state === 'pending' ? '已等待' : '已用')

  return (
    <div className={`task-spinner task-spinner-${state}`} role="status" aria-live="polite">
      <span className="task-spinner-ring" aria-hidden="true">
        <svg className="task-spinner-svg" viewBox="0 0 24 24" width="18" height="18">
          <circle className="task-spinner-track" cx="12" cy="12" r="9" fill="none" strokeWidth="2.4" />
          <circle
            className="task-spinner-arc"
            cx="12"
            cy="12"
            r="9"
            fill="none"
            strokeWidth="2.4"
            strokeLinecap="round"
            strokeDasharray={state === 'pending' ? '14 42.5' : '42.5 14'}
          />
        </svg>
      </span>
      <span className="task-spinner-body">
        <span className="task-spinner-meta" title={typeof meta === 'string' ? meta : undefined}>
          {meta}
        </span>
        {(state === 'running' || elapsedText) && (
          <span className="task-spinner-sub" aria-hidden="true">
            {state === 'running' && (
              <span className="task-spinner-progress">
                <span className="task-spinner-progress-bar" />
              </span>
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
