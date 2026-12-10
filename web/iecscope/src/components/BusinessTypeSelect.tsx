import { Select, message } from 'antd'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { BusinessTypeItem } from '../types'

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
      options={bizTypes.map((bt) => ({
        label: `${bt.name} (${bt.code})`,
        value: bt.code,
      }))}
      filterOption={(input, option) =>
        (option?.label ?? '').toString().toLowerCase().includes(input.toLowerCase())
      }
    />
  )
}
