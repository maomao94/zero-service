import { useEffect, useRef } from 'react'
import type { MouseEvent as ReactMouseEvent, ReactNode, ThHTMLAttributes } from 'react'

const MIN_COLUMN_WIDTH = 60

export interface ResizableHeaderCellProps extends ThHTMLAttributes<HTMLTableCellElement> {
  width?: number
  onResize?: (width: number) => void
  children?: ReactNode
}

// 可拖拽调整列宽的表头单元格：在表头右侧边缘监听鼠标拖动。
export function ResizableTitle({
  width,
  onResize,
  children,
  style,
  className,
  ...restProps
}: ResizableHeaderCellProps) {
  const cleanupRef = useRef<(() => void) | null>(null)

  useEffect(() => () => cleanupRef.current?.(), [])

  const handleMouseDown = (event: ReactMouseEvent<HTMLSpanElement>) => {
    if (!width || !onResize) return
    event.preventDefault()
    event.stopPropagation()
    cleanupRef.current?.()

    const startX = event.clientX
    const startWidth = width

    const handleMouseMove = (moveEvent: MouseEvent) => {
      const nextWidth = Math.max(MIN_COLUMN_WIDTH, startWidth + moveEvent.clientX - startX)
      onResize(nextWidth)
    }
    const handleMouseUp = () => {
      cleanupRef.current?.()
    }

    cleanupRef.current = () => {
      document.removeEventListener('mousemove', handleMouseMove)
      document.removeEventListener('mouseup', handleMouseUp)
      document.body.classList.remove('column-resizing')
      cleanupRef.current = null
    }

    document.addEventListener('mousemove', handleMouseMove)
    document.addEventListener('mouseup', handleMouseUp)
    document.body.classList.add('column-resizing')
  }

  if (!width || !onResize) {
    return (
      <th {...restProps} className={className} style={style}>
        {children}
      </th>
    )
  }

  return (
    <th
      {...restProps}
      className={`${className ?? ''} column-resize-cell`.trim()}
      style={style}
    >
      {children}
      <span
        className="column-resize-handle"
        role="separator"
        aria-orientation="vertical"
        onMouseDown={handleMouseDown}
      />
    </th>
  )
}
