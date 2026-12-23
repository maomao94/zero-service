import { Pagination, Select, Space, Typography } from 'antd'

interface CursorPaginationProps {
  /** 当前页，0 基。 */
  page: number
  pageSize: number
  /** 当前页是否还有下一页游标。 */
  hasNext: boolean
  /** 当前页展示的数据量。 */
  currentCount: number
  /** 当前页数据量单位，默认「条」。 */
  countUnit?: string
  /** 若接口返回总数则展示总数。 */
  total?: number
  loading?: boolean
  disabled?: boolean
  pageSizeOptions?: number[]
  onChangePage: (targetPage: number) => void
  onPageSizeChange?: (pageSize: number) => void
  className?: string
}

const DEFAULT_PAGE_SIZE_OPTIONS = [20, 50, 100, 200]

/**
 * 统一游标分页条：
 * - 交互控件完全使用 Ant Design Pagination + Select；
 * - 后端只返回 nextPageToken，因此按当前页与 hasNext 构造等价页数，
 *   仅允许上一页/下一页（不会出现无游标可用的跳页）；
 * - 展示口径统一为「第 x 页 · 本页 y 条」，主题跟随 Ant Design Token。
 */
export function CursorPagination(props: CursorPaginationProps) {
  const {
    page,
    pageSize,
    hasNext,
    currentCount,
    countUnit = '条',
    total,
    loading = false,
    disabled = false,
    pageSizeOptions = DEFAULT_PAGE_SIZE_OPTIONS,
    onChangePage,
    onPageSizeChange,
    className,
  } = props

  const pageCount = page + 1 + (hasNext ? 1 : 0)
  const totalForPagination = pageCount * pageSize
  const controlDisabled = disabled || loading

  return (
    <Space wrap size={8} className={`cursor-pagination ${className ?? ''}`}>
      <Pagination
        simple
        current={page + 1}
        pageSize={pageSize}
        total={totalForPagination}
        disabled={controlDisabled}
        onChange={(nextPage) => onChangePage(nextPage - 1)}
      />
      {onPageSizeChange && (
        <Select
          value={pageSize}
          disabled={controlDisabled}
          style={{ width: 112 }}
          aria-label="每页条数"
          onChange={onPageSizeChange}
          options={pageSizeOptions.map((size) => ({ label: `${size} 条/页`, value: size }))}
        />
      )}
      <Typography.Text type="secondary" className="cursor-pagination-summary">
        第 {page + 1} 页 · 本页 {currentCount.toLocaleString()} {countUnit}
        {typeof total === 'number' ? ` · 共 ${total.toLocaleString()} ${countUnit}` : hasNext ? ' · 还有更多' : ''}
      </Typography.Text>
    </Space>
  )
}
