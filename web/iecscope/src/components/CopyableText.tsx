import { useRef } from 'react'
import { CopyOutlined } from '@ant-design/icons'
import { copyText } from '../lib/clipboard'
import { DetailCard, useDetailCard } from './DetailCard'

interface Props {
  text: string
  label?: string
}

// 固定列里的长文本：省略号截断，点击复制完整内容，悬浮展示可选中复制的详情卡。
export function CopyableText({ text, label = '内容' }: Props) {
  const detailCard = useDetailCard()
  const codeRef = useRef<HTMLElement>(null)
  const copy = () => void copyText(text, label)

  return (
    <>
      <span
        className="cell-copyable"
        role="button"
        tabIndex={0}
        onClick={(event) => {
          event.stopPropagation()
          copy()
        }}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault()
            event.stopPropagation()
            copy()
          }
        }}
        onMouseEnter={(event) => {
          const el = codeRef.current
          if (!el || el.scrollWidth <= el.clientWidth) {
            detailCard.scheduleHide()
            return
          }
          detailCard.show({
            rect: event.currentTarget.getBoundingClientRect(),
            copyText: text,
            copyLabel: label,
            content: (
              <code style={{ fontSize: 12, wordBreak: 'break-all' }}>{text}</code>
            ),
          })
        }}
        onMouseLeave={detailCard.scheduleHide}
      >
        <code ref={codeRef}>{text}</code>
        <CopyOutlined className="cell-copyable-icon" />
      </span>
      <DetailCard state={detailCard.state} onMouseEnter={detailCard.cancelHide} onMouseLeave={detailCard.scheduleHide} />
    </>
  )
}
