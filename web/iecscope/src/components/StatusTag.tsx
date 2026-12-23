import type { ReactNode } from 'react'

export type StatusTone = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'accent'

interface Props {
  tone?: StatusTone
  running?: boolean
  children: ReactNode
}

/** 统一状态胶囊：圆点 + 文案，颜色全部走主题变量，自动适配浅色/深色/暗淡。 */
export function StatusTag(props: Props) {
  const { tone = 'neutral', running = false, children } = props
  return (
    <span className={`status-tag status-tag-${tone}${running ? ' status-tag-running' : ''}`}>
      {children}
    </span>
  )
}
