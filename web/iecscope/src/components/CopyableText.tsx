import { Tooltip } from 'antd'
import { CopyOutlined } from '@ant-design/icons'
import { copyText } from '../lib/clipboard'

interface Props {
  text: string
  label?: string
}

// 固定列里的长文本：省略号截断，悬浮查看全文，点击复制完整内容。
export function CopyableText({ text, label = '内容' }: Props) {
  const copy = () => void copyText(text, label)

  return (
    <Tooltip
      placement="topLeft"
      mouseEnterDelay={0.2}
      title={
        <span>
          {text}
          <br />
          <span style={{ opacity: 0.65 }}>点击复制</span>
        </span>
      }
    >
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
      >
        <code>{text}</code>
        <CopyOutlined className="cell-copyable-icon" />
      </span>
    </Tooltip>
  )
}
