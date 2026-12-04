import { ChevronRight } from 'lucide-react'

interface PaginationProps {
  hasMore: boolean
  loading: boolean
  onLoadMore: () => void
  pageSize?: number
  currentCount?: number
}

export function Pagination({ hasMore, loading, onLoadMore, pageSize, currentCount }: PaginationProps) {
  if (!hasMore && (!currentCount || currentCount === 0)) {
    return null
  }

  return (
    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginTop: '12px' }}>
      <div style={{ fontSize: '12px', color: 'var(--ink-3)' }}>
        {currentCount !== undefined && pageSize && (
          <span>已显示 {currentCount} 条记录{hasMore && '，还有更多'}</span>
        )}
      </div>
      {hasMore && (
        <button
          type="button"
          className="button"
          onClick={onLoadMore}
          disabled={loading}
        >
          {loading ? (
            <>
              <span className="spinner" />
              加载中...
            </>
          ) : (
            <>
              <ChevronRight size={14} />
              加载更多
            </>
          )}
        </button>
      )}
    </div>
  )
}
