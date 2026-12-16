import { Table } from 'antd'
import type { TableProps } from 'antd'
import { ResizableTitle } from './ResizableTitle'
import { useResizableColumns } from '../hooks/useResizableColumns'

// 统一的表格出口：自动为所有列启用表头拖拽调宽，并按当前列宽计算横向滚动宽度。
export function ResizableTable<T extends object = object>(props: TableProps<T>) {
  const { columns, components, scroll, ...rest } = props
  const { withResizableColumns } = useResizableColumns()
  const { columns: resizedColumns, totalWidth } = withResizableColumns(columns ?? [])

  const mergedComponents = {
    ...components,
    header: {
      ...components?.header,
      cell: ResizableTitle,
    },
  }

  return (
    <Table<T>
      {...rest}
      components={mergedComponents}
      columns={resizedColumns as TableProps<T>['columns']}
      scroll={{ ...scroll, x: totalWidth }}
    />
  )
}
