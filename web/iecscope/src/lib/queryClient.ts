import { QueryClient } from '@tanstack/react-query'

// 全局唯一的 TanStack Query 客户端：统一管理请求缓存、去重、竞态与取消。
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // 内部管理系统操作多为显式刷新，避免切回窗口时反复触发查询。
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
      staleTime: 30_000,
      gcTime: 10 * 60_000,
      // 业务错误由页面统一提示，不在底层静默重试。
      retry: false,
    },
    mutations: {
      retry: false,
    },
  },
})
