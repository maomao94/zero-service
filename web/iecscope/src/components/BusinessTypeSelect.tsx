import { useEffect, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { BusinessTypeItem } from '../types'
import { Field } from './ui'

interface Props {
  value: string
  onChange: (value: string) => void
  settings: Settings
  label?: string
  hint?: string
  includeAll?: boolean  // 是否包含"全部"选项
}

export function BusinessTypeSelect({ value, onChange, settings, label, hint, includeAll = true }: Props) {
  const [items, setItems] = useState<BusinessTypeItem[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    async function load() {
      setLoading(true)
      try {
        const res = await invoke<{ items: BusinessTypeItem[] }>(settings, 'iecscope.listBusinessTypes', {
          includeDisabled: false,  // 只显示启用的业务类型
        })
        // 按 sort 排序
        const sorted = (res.items ?? []).sort((a, b) => a.sort - b.sort)
        setItems(sorted)
      } catch (error) {
        console.error('Failed to load business types:', error)
      } finally {
        setLoading(false)
      }
    }
    void load()
  }, [settings])

  return (
    <Field label={label || '业务类型'} hint={hint || '按业务类型筛选'}>
      <select
        className="text-input"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={loading}
      >
        {includeAll && <option value="">全部</option>}
        {items.map((item) => (
          <option key={item.code} value={item.code}>
            {item.name}
          </option>
        ))}
      </select>
    </Field>
  )
}
