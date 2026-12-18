import { Button, Popover, Tag } from 'antd'
import type { MouseEvent, ReactNode } from 'react'

interface TagOverflowPopoverProps {
  omittedValues: readonly { value?: unknown }[]
  selectedValues: readonly (string | number)[]
  getLabel: (value: string | number) => ReactNode
  onChange: (values: Array<string | number>) => void
}

/**
 * 多选下拉折叠后的 "+ N ..." 标签：点击打开已选项浮层，可逐项删除或清空。
 * 避免直接展开全部已选项把筛选栏撑高，同时保证折叠项仍然可查看和修改。
 */
export function TagOverflowPopover(props: TagOverflowPopoverProps) {
  const { omittedValues, selectedValues, getLabel, onChange } = props
  const values = omittedValues
    .map((item) => item.value)
    .filter((value): value is string | number => typeof value === 'string' || typeof value === 'number')
  if (values.length === 0) return null

  const remove = (target: string | number) => {
    onChange(selectedValues.filter((value) => String(value) !== String(target)))
  }

  const stopEvent = (event: MouseEvent) => event.stopPropagation()

  const content = (
    <div
      onMouseDown={stopEvent}
      onClick={stopEvent}
      style={{ width: 320, maxHeight: 320, overflowY: 'auto' }}
    >
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8 }}>
        <span style={{ fontWeight: 600 }}>已选 {values.length} 项</span>
        <Button
          type="link"
          size="small"
          style={{ padding: 0, height: 'auto' }}
          onClick={() => onChange([])}
        >
          清空
        </Button>
      </div>
      <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: 6 }}>
        {values.map((value) => (
          <Tag
            key={String(value)}
            closable
            onClose={(event) => {
              event.preventDefault()
              event.stopPropagation()
              remove(value)
            }}
            style={{
              margin: 0,
              maxWidth: '100%',
              whiteSpace: 'normal',
              wordBreak: 'break-all',
              lineHeight: 1.5,
            }}
          >
            {getLabel(value)}
          </Tag>
        ))}
      </div>
    </div>
  )

  return (
    <Popover trigger="click" placement="bottomLeft" content={content}>
      <Tag
        onMouseDown={(event) => event.stopPropagation()}
        style={{ cursor: 'pointer', margin: 0, userSelect: 'none' }}
      >
        + {values.length} ...
      </Tag>
    </Popover>
  )
}
