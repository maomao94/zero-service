import { useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Typography } from 'antd'
import type { ReactNode } from 'react'

export interface DetailCardState {
  content: ReactNode
  rect: DOMRect
  copyText?: string
  copyLabel?: string
}

/**
 * 下拉选项详情卡状态：卡片由 Select 组件根节点渲染到 body，
 * 不依附于下拉选项生命周期，鼠标按下拖选时不会被下拉关闭卸载。
 */
export function useDetailCard() {
  const [state, setState] = useState<DetailCardState | null>(null)
  const hideTimer = useRef<number | undefined>(undefined)

  const cancelHide = () => {
    if (hideTimer.current !== undefined) {
      window.clearTimeout(hideTimer.current)
      hideTimer.current = undefined
    }
  }
  const show = (next: DetailCardState) => {
    cancelHide()
    setState(next)
  }
  const scheduleHide = () => {
    cancelHide()
    hideTimer.current = window.setTimeout(() => setState(null), 250)
  }

  return { state, show, cancelHide, scheduleHide }
}

interface Props {
  state: DetailCardState | null
  onMouseEnter: () => void
  onMouseLeave: () => void
}

const CARD_WIDTH = 320
const CARD_HEIGHT = 300

export function DetailCard({ state, onMouseEnter, onMouseLeave }: Props) {
  if (!state) return null

  const { rect } = state
  let left = rect.right + 12
  if (left + CARD_WIDTH > window.innerWidth - 8) left = rect.left - CARD_WIDTH - 12
  if (left < 8) left = 8
  let top = rect.top
  if (top + CARD_HEIGHT > window.innerHeight - 8) top = Math.max(8, window.innerHeight - CARD_HEIGHT - 8)

  return createPortal(
    <div
      onMouseEnter={onMouseEnter}
      onMouseLeave={onMouseLeave}
      style={{
        position: 'fixed',
        left,
        top,
        width: CARD_WIDTH,
        maxWidth: 'calc(100vw - 16px)',
        zIndex: 1300,
        padding: '10px 12px',
        fontSize: 12,
        lineHeight: 1.8,
        background: 'var(--bg-surface)',
        color: 'var(--text)',
        border: '1px solid var(--border)',
        borderRadius: 8,
        boxShadow: 'var(--shadow)',
        cursor: 'text',
        userSelect: 'text',
        WebkitUserSelect: 'text',
      }}
    >
      {state.content}
      {state.copyText && (
        <div style={{ marginTop: 6 }}>
          <Typography.Text
            copyable={{ text: state.copyText, tooltips: [`复制${state.copyLabel || '内容'}`, '已复制'] }}
            style={{ wordBreak: 'break-all', fontSize: 12 }}
          >
            {state.copyText}
          </Typography.Text>
        </div>
      )}
    </div>,
    document.body,
  )
}
