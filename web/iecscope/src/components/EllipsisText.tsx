import { useRef } from 'react'
import type { ReactNode } from 'react'
import { DetailCard, useDetailCard } from './DetailCard'

interface Props {
  text: string
  label?: string
  /** 自定义展示内容；默认直接展示 text，悬浮详情卡始终展示并复制完整 text。 */
  children?: ReactNode
}

// 长文本单元格：文本超出列宽时悬浮展示可选中复制的详情卡，避免原生 title 提示无法复制。
export function EllipsisText({ text, label = '内容', children }: Props) {
  const detailCard = useDetailCard()
  const textRef = useRef<HTMLSpanElement>(null)

  return (
    <>
      <span
        ref={textRef}
        style={{
          display: 'block',
          overflow: 'hidden',
          textOverflow: 'ellipsis',
          whiteSpace: 'nowrap',
        }}
        onMouseEnter={(event) => {
          const el = event.currentTarget
          if (el.scrollWidth <= el.clientWidth) {
            detailCard.scheduleHide()
            return
          }
          detailCard.show({
            rect: textRef.current?.getBoundingClientRect() ?? el.getBoundingClientRect(),
            copyText: text,
            copyLabel: label,
            content: <span style={{ wordBreak: 'break-all' }}>{text}</span>,
          })
        }}
        onMouseLeave={detailCard.scheduleHide}
      >
        {children ?? text}
      </span>
      <DetailCard state={detailCard.state} onMouseEnter={detailCard.cancelHide} onMouseLeave={detailCard.scheduleHide} />
    </>
  )
}
