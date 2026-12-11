import { useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { CopyOutlined } from '@ant-design/icons'
import type { ReactNode } from 'react'
import { copyText } from '../lib/clipboard'

export interface DetailCardState {
  content: ReactNode
  rect: DOMRect
  copyText?: string
  copyLabel?: string
}

// 悬浮详情卡：独立于下拉浮层渲染到 body，避免鼠标按下时下拉关闭导致详情被卸载、无法拖选文字。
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

const CARD_WIDTH = 280
const CARD_HEIGHT = 210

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
        zIndex: 1300,
        padding: '10px 12px',
        background: '#ffffff',
        color: '#0f2029',
        border: '1px solid #dae4e7',
        borderRadius: 8,
        boxShadow: '0 6px 24px rgba(15, 32, 41, 0.18)',
        cursor: 'text',
        userSelect: 'text',
        WebkitUserSelect: 'text',
      }}
    >
      <div style={{ position: 'relative', paddingRight: state.copyText ? 20 : 0 }}>{state.content}</div>
      {state.copyText && (
        <span
          role="button"
          tabIndex={0}
          title={`复制${state.copyLabel || '内容'}`}
          style={{ position: 'absolute', top: 8, right: 8, cursor: 'pointer', opacity: 0.7 }}
          onClick={(event) => {
            event.stopPropagation()
            void copyText(state.copyText!, state.copyLabel || '内容')
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') {
              event.preventDefault()
              event.stopPropagation()
              void copyText(state.copyText!, state.copyLabel || '内容')
            }
          }}
        >
          <CopyOutlined style={{ fontSize: 12 }} />
        </span>
      )}
    </div>,
    document.body,
  )
}
