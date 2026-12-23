import type { ReactNode } from 'react'
import { Popover, Typography } from 'antd'

interface DetailPopoverProps {
  /** 触发表情的触发元素。 */
  children: ReactNode
  /** 悬浮详情内容。 */
  content: ReactNode
  /** 可选：在详情底部提供一键复制的完整文本。 */
  copyText?: string
  copyLabel?: string
}

/**
 * 下拉选项/长文本的悬浮详情：基于 Ant Design Popover + Typography，
 * 替代自研 portal 定位与延迟隐藏逻辑，内容可选中并支持一键复制。
 */
export function DetailPopover({ children, content, copyText, copyLabel = '内容' }: DetailPopoverProps) {
  return (
    <Popover
      trigger="hover"
      placement="rightTop"
      mouseEnterDelay={0.25}
      destroyOnHidden
      content={
        <div style={{ maxWidth: 320, fontSize: 12, lineHeight: 1.8 }}>
          {content}
          {copyText && (
            <div style={{ marginTop: 6 }}>
              <Typography.Text
                copyable={{ text: copyText, tooltips: [`复制${copyLabel}`, '已复制'] }}
                style={{ wordBreak: 'break-all' }}
              >
                {copyText}
              </Typography.Text>
            </div>
          )}
        </div>
      }
    >
      {children}
    </Popover>
  )
}
