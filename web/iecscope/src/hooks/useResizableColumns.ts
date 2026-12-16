import { useCallback, useState } from 'react'
import type { ColumnsType } from 'antd/es/table'
import type { ResizableHeaderCellProps } from '../components/ResizableTitle'

const MIN_COLUMN_WIDTH = 60

// 维护各列的拖拽宽度，并把宽度与 onResize 注入到表头单元格。
export function useResizableColumns() {
  const [widths, setWidths] = useState<Record<string, number>>({})

  const resizeColumn = useCallback((key: string, width: number) => {
    const nextWidth = Math.max(MIN_COLUMN_WIDTH, Math.round(width))
    setWidths((prev) => {
      if (prev[key] === nextWidth) return prev
      return { ...prev, [key]: nextWidth }
    })
  }, [])

  const withResizableColumns = useCallback(
    <T,>(columns: ColumnsType<T>) => {
      let totalWidth = 0
      const resizedColumns = columns.map((column) => {
        const key = column.key === undefined || column.key === null ? undefined : String(column.key)
        const baseWidth = typeof column.width === 'number' ? column.width : undefined
        const width = key && widths[key] !== undefined ? widths[key] : baseWidth
        if (width !== undefined) totalWidth += width
        if (!key || width === undefined) return column
        return {
          ...column,
          width,
          onHeaderCell: () =>
            ({
              width,
              onResize: (nextWidth: number) => resizeColumn(key, nextWidth),
            }) as ResizableHeaderCellProps,
        }
      })
      return { columns: resizedColumns, totalWidth }
    },
    [resizeColumn, widths],
  )

  return { withResizableColumns }
}
