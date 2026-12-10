import { useEffect, useMemo, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DictionaryItem } from '../types'

// ASDU 类型字典是全局稳定的，模块级缓存一次即可。
let cache: DictionaryItem[] | null = null
let cacheKey = ''
let inflight: Promise<DictionaryItem[]> | null = null

function keyOf(settings: Settings): string {
  return `${settings.baseUrl}|${settings.appId}`
}

async function loadAsduDict(settings: Settings): Promise<DictionaryItem[]> {
  const key = keyOf(settings)
  if (cache && cacheKey === key) return cache
  if (inflight) return inflight
  inflight = invoke<{ categories: Array<{ code: string; items: DictionaryItem[] }> }>(
    settings,
    'iecscope.getDataDictionary',
    { categoryCodes: ['asdu_type'] }
  )
    .then((res) => {
      const category = (res.categories ?? []).find((c) => c.code === 'asdu_type')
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

export function useAsduDict(settings: Settings, onError?: (m: string) => void) {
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
    loadAsduDict(settings)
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

  // 同时支持按编码（M_ME_NC_1）和按数值类型（13）回退查询。
  const { byCode, byValue } = useMemo(() => {
    const codeMap = new Map<string, DictionaryItem>()
    const valueMap = new Map<number, DictionaryItem>()
    for (const item of items) {
      if (item.code) codeMap.set(item.code, item)
      valueMap.set(item.value, item)
    }
    return { byCode: codeMap, byValue: valueMap }
  }, [items])

  // ASDU 编码转中文名：优先按编码，其次按 asduTypeId，找不到时回退原编码。
  const asduLabel = (code?: string, typeId?: number): string => {
    const item = (code ? byCode.get(code) : undefined) ?? (typeId !== undefined ? byValue.get(typeId) : undefined)
    if (item) return item.nameZh || item.name || code || String(typeId)
    return code || (typeId !== undefined ? String(typeId) : '-')
  }

  return { items, loading, byCode, byValue, asduLabel }
}
