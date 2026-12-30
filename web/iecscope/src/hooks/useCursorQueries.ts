import { useEffect, useMemo, useRef, useState } from 'react'
import { useQueries } from '@tanstack/react-query'
import type { QueryKey } from '@tanstack/react-query'

/**
 * 游标分页单页结果。后端接口统一返回 nextPageToken（无总数、无上一页游标）。
 * 因此每个分页实例维护一份 pageTokens 游标栈，只作为分页契约适配层，
 * 请求调度、缓存、加载态、错误态和竞态则统一交给 TanStack Query。
 */
export interface CursorPage<T, M = unknown> {
  items: T[]
  nextPageToken: string
  /** 可选接口附加元信息（如总数、采样时间），随分页结果缓存。 */
  meta?: M
}

export interface CursorQueryOptions<T, P, M = unknown> {
  /** 为一次分页请求生成 TanStack Query 缓存键。 */
  queryKey: (params: P, pageToken: string, requestId: number) => QueryKey
  /** 请求单页数据，signal 用于页面切换或重置时取消在途请求。 */
  /** reportPartial 可在整页全部完成前上报增量数据，用于并发多点位逐个渲染。 */
  queryFn: (
    params: P,
    pageToken: string,
    signal: AbortSignal,
    reportPartial: (page: CursorPage<T, M>) => void,
  ) => Promise<CursorPage<T, M>>
  /** 任意分页请求失败时回调一次。 */
  onError?: (id: string, error: unknown) => void
  /** 任意一页加载成功时回调一次。 */
  onPageSuccess?: (id: string, page: CursorPage<T, M>, pageIndex: number) => void
  /** 新一轮查询的首屏加载成功时回调一次。 */
  onFirstPageSuccess?: (id: string, page: CursorPage<T, M>) => void
  /** 已加载分页的缓存保鲜时间，默认 5 分钟。 */
  staleTime?: number
}

export interface CursorPagerView<T, P, M = unknown> {
  items: T[]
  page: number
  hasNext: boolean
  nextPageToken: string
  loading: boolean
  error: unknown
  params: P | null
  /** 当前页附带元信息。 */
  meta: M | undefined
  /** 当前页是否已成功加载（空列表也算已加载）。 */
  loaded: boolean
}

export interface CursorQueriesResult<T, P, M = unknown> {
  /** 用新的查询快照从第 0 页发起查询。 */
  run: (id: string, params: P) => void
  /** 翻到指定页：仅允许上一页/已访问过的历史页，或使用当前页 nextPageToken 前进一页。 */
  goTo: (id: string, targetPage: number) => void
  next: (id: string) => void
  prev: (id: string) => void
  /** 清空某个分页实例及其结果（筛选条件变化时调用）。 */
  reset: (id: string) => void
  getPager: (id: string) => CursorPagerView<T, P, M>
  hasPager: (id: string) => boolean
}

interface InternalPager<P> {
  params: P
  page: number
  pageTokens: string[]
  requestId: number
}

const EMPTY_VIEW = {
  items: [],
  page: 0,
  hasNext: false,
  nextPageToken: '',
  loading: false,
  error: null,
  params: null,
  meta: undefined,
  loaded: false,
} satisfies CursorPagerView<never, never, never>

/**
 * 统一的多实例游标分页状态管理：
 * - 单页场景可只使用一个固定 id；
 * - 多 Tab 场景每个 Tab 独立 id，各自保留查询快照、游标栈与缓存；
 * - 每页只向表格暴露当前页数据，避免累积全量行拖垮 DOM。
 */
export function useCursorQueries<T, P, M = unknown>(
  options: CursorQueryOptions<T, P, M>,
): CursorQueriesResult<T, P, M> {
  const { queryKey, queryFn, staleTime = 5 * 60_000 } = options
  const [entries, setEntries] = useState<Record<string, InternalPager<P>>>({})
  const [partialById, setPartialById] = useState<Record<string, { attempt: string; page: CursorPage<T, M> }>>({})
  const nextRequestIdRef = useRef(0)
  const callbacksRef = useRef({
    onError: options.onError,
    onPageSuccess: options.onPageSuccess,
    onFirstPageSuccess: options.onFirstPageSuccess,
  })
  const notifiedRef = useRef<Set<string>>(new Set())

  useEffect(() => {
    callbacksRef.current = {
      onError: options.onError,
      onPageSuccess: options.onPageSuccess,
      onFirstPageSuccess: options.onFirstPageSuccess,
    }
  }, [options.onError, options.onPageSuccess, options.onFirstPageSuccess])

  const entryList = useMemo(() => Object.entries(entries), [entries])

  const queries = useQueries({
    queries: entryList.map(([id, pager]) => {
      const pageToken = pager.pageTokens[pager.page] ?? ''
      const attempt = `${pager.requestId}|${pager.page}|${pageToken}`
      return {
        queryKey: queryKey(pager.params, pageToken, pager.requestId),
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          queryFn(pager.params, pageToken, signal, (partial) => {
            if (signal.aborted) return
            setPartialById((prev) => ({ ...prev, [id]: { attempt, page: partial } }))
          }),
        enabled: true,
        staleTime,
        gcTime: 10 * 60_000,
        retry: false,
        refetchOnWindowFocus: false,
      }
    }),
  })

  const resultsById = useMemo(() => {
    const map = new Map<string, (typeof queries)[number]>()
    entryList.forEach(([id], index) => {
      const result = queries[index]
      if (result) map.set(id, result)
    })
    return map
  }, [entryList, queries])

  useEffect(() => {
    for (const [id, pager] of entryList) {
      const result = resultsById.get(id)
      if (!result) continue
      const pageToken = pager.pageTokens[pager.page] ?? ''
      const attempt = `${id}|${pager.requestId}|${pager.page}|${pageToken}`
      if (result.isError && !notifiedRef.current.has(`error|${attempt}`)) {
        notifiedRef.current.add(`error|${attempt}`)
        callbacksRef.current.onError?.(id, result.error)
      }
      if (result.isSuccess && !notifiedRef.current.has(`success|${attempt}`)) {
        notifiedRef.current.add(`success|${attempt}`)
        const page: CursorPage<T, M> = {
          items: result.data?.items ?? [],
          nextPageToken: result.data?.nextPageToken ?? '',
          meta: result.data?.meta,
        }
        callbacksRef.current.onPageSuccess?.(id, page, pager.page)
        if (pager.page === 0) {
          callbacksRef.current.onFirstPageSuccess?.(id, page)
        }
      }
    }
  }, [entryList, resultsById])

  function run(id: string, params: P) {
    const requestId = ++nextRequestIdRef.current
    setEntries((prev) => ({
      ...prev,
      [id]: { params, page: 0, pageTokens: [''], requestId },
    }))
  }

  function reset(id: string) {
    setEntries((prev) => {
      if (!(id in prev)) return prev
      const next = { ...prev }
      delete next[id]
      return next
    })
    setPartialById((prev) => {
      if (!(id in prev)) return prev
      const next = { ...prev }
      delete next[id]
      return next
    })
  }

  function goTo(id: string, targetPage: number) {
    const pager = entries[id]
    if (!pager || targetPage < 0 || targetPage === pager.page) return
    if (targetPage === pager.page + 1) {
      const nextToken = resultsById.get(id)?.data?.nextPageToken ?? ''
      if (!nextToken) return
      setEntries((prev) => {
        const current = prev[id]
        if (!current) return prev
        const pageTokens = [...current.pageTokens]
        pageTokens[targetPage] = nextToken
        return { ...prev, [id]: { ...current, page: targetPage, pageTokens } }
      })
      return
    }
    if (targetPage < pager.page && pager.pageTokens[targetPage] !== undefined) {
      setEntries((prev) => {
        const current = prev[id]
        if (!current) return prev
        return { ...prev, [id]: { ...current, page: targetPage } }
      })
    }
  }

  function getPager(id: string): CursorPagerView<T, P, M> {
    const pager = entries[id]
    if (!pager) return { ...EMPTY_VIEW }
    const result = resultsById.get(id)
    const pageToken = pager.pageTokens[pager.page] ?? ''
    const attempt = `${pager.requestId}|${pager.page}|${pageToken}`
    const partial = partialById[id]
    const showPartial = result?.isFetching === true && partial?.attempt === attempt
    return {
      items: showPartial ? (partial?.page.items ?? []) : (result?.data?.items ?? []),
      page: pager.page,
      hasNext: !showPartial && Boolean(result?.data?.nextPageToken),
      nextPageToken: showPartial ? (partial?.page.nextPageToken ?? '') : (result?.data?.nextPageToken ?? ''),
      loading: result?.isFetching ?? false,
      error: result?.isError ? result.error : null,
      params: pager.params,
      meta: showPartial ? partial?.page.meta : result?.data?.meta,
      loaded: result?.isSuccess ?? false,
    }
  }

  return {
    run,
    goTo,
    next: (id) => goTo(id, (entries[id]?.page ?? -1) + 1),
    prev: (id) => goTo(id, (entries[id]?.page ?? 0) - 1),
    reset,
    getPager,
    hasPager: (id) => Boolean(entries[id]),
  }
}
