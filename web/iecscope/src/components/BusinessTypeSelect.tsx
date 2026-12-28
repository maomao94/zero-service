import { Select, message } from 'antd'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { UNASSIGNED_CODE } from '../lib/format'
import type { BusinessTypeItem } from '../types'
import { TagOverflowPopover } from './TagOverflowPopover'

interface BusinessTypeSelectProps {
  settings: Settings
  value?: string | string[]
  onChange?: (value: string | string[]) => void
  mode?: 'multiple' | 'tags'
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
  includeDisabled?: boolean
}

export function BusinessTypeSelect(props: BusinessTypeSelectProps) {
  const [bizTypes, setBizTypes] = useState<BusinessTypeItem[]>([])
  const [loading, setLoading] = useState(false)

  async function loadBusinessTypes() {
    setLoading(true)
    try {
      const res = await invoke<{ items: BusinessTypeItem[] }>(
        props.settings,
        'iecscope.listBusinessTypes',
        {
          includeDisabled: props.includeDisabled || false,
        }
      )
      setBizTypes((res.items ?? []).sort((a, b) => a.sort - b.sort))
    } catch (error) {
      message.error('加载业务类型失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadBusinessTypes()
  }, [props.includeDisabled])

  const selectedValues = Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  const optionLabel = (item: BusinessTypeItem) =>
    item.code === UNASSIGNED_CODE ? item.name || '未分配' : `${item.name} (${item.code})`
  const businessTypeLabel = (value: string | number) => {
    const item = bizTypes.find((bt) => bt.code === String(value))
    return item ? optionLabel(item) : String(value)
  }

  return (
    <Select
      mode={props.mode}
      placeholder={props.placeholder || '选择业务类型'}
      value={props.value || undefined}
      onChange={props.onChange}
      style={props.style || { width: 200 }}
      allowClear={props.allowClear !== false}
      showSearch
      loading={loading}
      disabled={props.disabled}
      maxTagCount="responsive"
      maxTagPlaceholder={(omittedValues) => (
        <TagOverflowPopover
          omittedValues={omittedValues}
          selectedValues={selectedValues}
          getLabel={businessTypeLabel}
          onChange={(values) => props.onChange?.(values.map(String))}
        />
      )}
      options={bizTypes.map((bt) => ({
        label: optionLabel(bt),
        value: bt.code,
      }))}
      filterOption={(input, option) =>
        (option?.label ?? '').toString().toLowerCase().includes(input.toLowerCase())
      }
    />
  )
}
