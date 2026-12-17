import { useEffect, useMemo, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { UNASSIGNED_CODE } from '../lib/format'
import type { BusinessTypeItem } from '../types'

// 业务类型字典是全局稳定的，模块级缓存一次即可，避免每个页面重复请求。
let cache: BusinessTypeItem[] | null = null
let cacheKey = ''
let inflight: Promise<BusinessTypeItem[]> | null = null

function keyOf(settings: Settings): string {
  return `${settings.baseUrl}|${settings.appId}`
}

async function loadBusinessTypes(settings: Settings): Promise<BusinessTypeItem[]> {
  const key = keyOf(settings)
  if (cache && cacheKey === key) return cache
  if (inflight) return inflight
  inflight = invoke<{ items: BusinessTypeItem[] }>(settings, 'iecscope.listBusinessTypes', {
    includeDisabled: false,
  })
    .then((res) => {
      const items = (res.items ?? []).slice().sort((a, b) => a.sort - b.sort)
      cache = items
      cacheKey = key
      return items
    })
    .finally(() => {
      inflight = null
    })
  return inflight
}

export function useBusinessTypes(settings: Settings, onError?: (m: string) => void) {
  const [items, setItems] = useState<BusinessTypeItem[]>(() => cache ?? [])
  const [loading, setLoading] = useState(() => cache === null)

  useEffect(() => {
    let cancelled = false
    const key = keyOf(settings)
    if (cache && cacheKey === key) {
      setItems(cache)
      setLoading(false)
      return
    }
    setLoading(true)
    loadBusinessTypes(settings)
      .then((res) => {
        if (!cancelled) setItems(res)
      })
      .catch((error) => {
        if (!cancelled) onError?.(error instanceof Error ? error.message : String(error))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings])

  const labelMap = useMemo(() => {
    const map = new Map<string, string>()
    for (const item of items) {
      map.set(item.code, item.name)
    }
    return map
  }, [items])

  // 业务类型编码转展示名：空值显示 '-'，未分配按字典显示「未分配」，找不到映射时回退原编码。
  const businessTypeLabel = (code?: string): string => {
    if (!code) return '-'
    if (code === UNASSIGNED_CODE) return '未分配'
    return labelMap.get(code) ?? code
  }

  return { items, loading, labelMap, businessTypeLabel }
}
