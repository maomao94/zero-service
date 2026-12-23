import { useRef, useState } from 'react'
import { CopyOutlined } from '@ant-design/icons'
import { Popover, Typography } from 'antd'
import { copyText } from '../lib/clipboard'

interface Props {
  text: string
  label?: string
}

// 固定列里的长文本：省略号截断，点击复制完整内容，超出列宽时悬浮查看并复制全文。
export function CopyableText({ text, label = '内容' }: Props) {
  const inputRef = useRef<HTMLSpanElement>(null)
  const [open, setOpen] = useState(false)

  return (
    <Popover
      open={open}
      trigger="hover"
      placement="topLeft"
      mouseEnterDelay={0.25}
      destroyOnHidden
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          setOpen(false)
          return
        }
        const el = inputRef.current
        if (el && el.scrollWidth > el.clientWidth) setOpen(true)
      }}
      content={
        <div style={{ maxWidth: 320 }}>
          <Typography.Text
            copyable={{ text, tooltips: [`复制${label}`, '已复制'] }}
            style={{ fontSize: 12, wordBreak: 'break-all' }}
          >
            {text}
          </Typography.Text>
        </div>
      }
    >
      <span
        className="cell-copyable"
        role="button"
        tabIndex={0}
        onClick={(event) => {
          event.stopPropagation()
          void copyText(text, label)
        }}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault()
            event.stopPropagation()
            void copyText(text, label)
          }
        }}
      >
        <span ref={inputRef} style={{ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
          <code>{text}</code>
        </span>
        <CopyOutlined className="cell-copyable-icon" />
      </span>
    </Popover>
  )
}
