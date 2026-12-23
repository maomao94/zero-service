import type { ReactNode } from 'react'
import { Badge, Tag } from 'antd'
import type { PresetStatusColorType } from 'antd/es/_util/colors'

export type StatusTone = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'accent'

interface Props {
  tone?: StatusTone
  running?: boolean
  children: ReactNode
}

// 状态色调映射到 Ant Design Tag 预设色，由主题 CSS 变量统一控制浅色/深色/暗淡配色。
const TONE_COLOR: Record<StatusTone, string> = {
  neutral: 'default',
  info: 'blue',
  success: 'green',
  warning: 'orange',
  danger: 'red',
  accent: 'cyan',
}

// 运行中统一使用 Badge processing 自带脉冲动画，不再自定义 keyframes。
const TONE_STATUS: Record<StatusTone, PresetStatusColorType> = {
  neutral: 'default',
  info: 'processing',
  success: 'success',
  warning: 'warning',
  danger: 'error',
  accent: 'processing',
}

/** 统一状态标签：Ant Design Tag + Badge，自动适配浅色/深色/暗淡主题。 */
export function StatusTag(props: Props) {
  const { tone = 'neutral', running = false, children } = props
  return (
    <Tag color={TONE_COLOR[tone]} style={{ marginInlineEnd: 0 }}>
      <Badge status={running ? 'processing' : TONE_STATUS[tone]} />
      <span>{children}</span>
    </Tag>
  )
}
