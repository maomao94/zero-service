import { useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { Popover, Typography } from 'antd'

interface Props {
  text: string
  label?: string
  /** 自定义展示内容；默认直接展示 text，悬浮详情始终展示并复制完整 text。 */
  children?: ReactNode
}

// 长文本单元格：文本超出列宽时用 Ant Design Popover 展示可选中复制的完整内容。
export function EllipsisText({ text, label = '内容', children }: Props) {
  const textRef = useRef<HTMLSpanElement>(null)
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
        const el = textRef.current
        if (el && el.scrollWidth > el.clientWidth) setOpen(true)
      }}
      content={
        <Typography.Text
          copyable={{ text, tooltips: [`复制${label}`, '已复制'] }}
          style={{ maxWidth: 360, fontSize: 12, wordBreak: 'break-all' }}
        >
          {text}
        </Typography.Text>
      }
    >
      <span
        ref={textRef}
        style={{ display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}
      >
        {children ?? text}
      </span>
    </Popover>
  )
}
