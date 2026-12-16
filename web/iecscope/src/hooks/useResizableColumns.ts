import { useCallback, useState } from 'react'
import type { ColumnsType } from 'antd/es/table'
import type { ResizableHeaderCellProps } from '../components/ResizableTitle'

const MIN_COLUMN_WIDTH = 60
// 未显式声明宽度的列也给一个默认宽度，保证所有表头都能拖拽调整。
const DEFAULT_COLUMN_WIDTH = 160

type AnyColumn = ColumnsType<any>[number]

function columnKeyOf(column: AnyColumn, index: number): string {
  if (column.key !== undefined && column.key !== null) return String(column.key)
  if (!('dataIndex' in column)) return `index:${index}`
  if (typeof column.dataIndex === 'string') return column.dataIndex
  if (Array.isArray(column.dataIndex)) return column.dataIndex.join('.')
  if (typeof column.title === 'string') return `title:${column.title}`
  return `index:${index}`
}

function columnWidthOf(column: AnyColumn): number {
  if (typeof column.width === 'number' && Number.isFinite(column.width)) return column.width
  if (typeof column.width === 'string') {
    const parsed = Number(column.width)
    if (Number.isFinite(parsed)) return parsed
  }
  return DEFAULT_COLUMN_WIDTH
}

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
      const resizedColumns = columns.map((column, index) => {
        const key = columnKeyOf(column, index)
        const baseWidth = columnWidthOf(column)
        const width = widths[key] ?? baseWidth
        totalWidth += width
        if ('children' in column && column.children) return column
        const prevOnHeaderCell = column.onHeaderCell
        return {
          ...column,
          width,
          onHeaderCell: (col: any) => ({
            ...prevOnHeaderCell?.(col),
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
