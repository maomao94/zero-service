import { useEffect, useMemo, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DictionaryItem } from '../types'

// COT 字典全局稳定，模块级缓存一次即可。
let cache: DictionaryItem[] | null = null
let cacheKey = ''
let inflight: Promise<DictionaryItem[]> | null = null

function keyOf(settings: Settings): string {
  return `${settings.baseUrl}|${settings.appId}`
}

async function loadCotDict(settings: Settings): Promise<DictionaryItem[]> {
  const key = keyOf(settings)
  if (cache && cacheKey === key) return cache
  if (inflight) return inflight
  inflight = invoke<{ categories: Array<{ code: string; items: DictionaryItem[] }> }>(
    settings,
    'iecscope.getDataDictionary',
    { categoryCodes: ['cot'] }
  )
    .then((res) => {
      const category = (res.categories ?? []).find((c) => c.code === 'cot')
      const items = category?.items ?? []
      cache = items
      cacheKey = key
      return items
    })
    .finally(() => {
      inflight = null
    })
  return inflight
}

export function useCotDict(settings: Settings, onError?: (m: string) => void) {
  const [items, setItems] = useState<DictionaryItem[]>(() => cache ?? [])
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
    loadCotDict(settings)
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
    const map = new Map<number, string>()
    for (const item of items) {
      map.set(item.value, item.nameZh || item.name)
    }
    return map
  }, [items])

  // 传送原因数值转展示名：找不到映射时回退原数值。
  const cotLabel = (cause?: number): string => {
    if (cause === undefined || cause === null) return '-'
    return labelMap.get(cause) ?? String(cause)
  }

  return { items, loading, labelMap, cotLabel }
}
