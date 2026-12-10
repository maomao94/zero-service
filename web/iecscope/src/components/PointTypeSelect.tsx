import { Select, Tag } from 'antd'
import { POINT_TYPE_LABELS, PointType } from '../types'

interface PointTypeOption {
  value: number
  label: string
  en: string
  short: string
}

interface PointTypeSelectProps {
  value?: number
  onChange?: (value: number) => void
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
  // 只展示指定类型；缺省展示除 UNKNOWN 外的全部类型。
  types?: PointType[]
}

// 点位类型选择器：中文名 + 英文分类名双列展示。
// en 取自后端 dictionary.PointTypeName（asdutype 常量名），与落库超表一一对应
// （如 SinglePoint → iec_single_point），用于区分中文名相近的类型；
// 搜索同时匹配中文、英文、短名与类型编号，避免只能靠中文名查找。
export function PointTypeSelect(props: PointTypeSelectProps) {
  const allowed = props.types && props.types.length > 0 ? new Set<number>(props.types) : null
  const options: PointTypeOption[] = Object.entries(POINT_TYPE_LABELS)
    .map(([value, meta]) => ({
      value: Number(value),
      label: meta.label,
      en: meta.en,
      short: meta.short,
    }))
    .filter((item) => (allowed ? allowed.has(item.value) : item.value !== PointType.UNKNOWN))

  return (
    <Select<number, PointTypeOption>
      placeholder={props.placeholder || '点位类型'}
      value={props.value}
      onChange={props.onChange}
      style={props.style || { width: 220 }}
      allowClear={props.allowClear}
      disabled={props.disabled}
      options={options}
      showSearch
      popupMatchSelectWidth={false}
      optionRender={(option) => (
        <span style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <span>{option.data.label}</span>
          <Tag color="blue" style={{ marginInlineEnd: 0, fontFamily: 'monospace' }}>
            {option.data.en}
          </Tag>
        </span>
      )}
      filterOption={(input, option) => {
        const keyword = input.trim().toLowerCase()
        if (!keyword || !option) return true
        return [option.label, option.en, option.short, String(option.value)]
          .some((text) => String(text ?? '').toLowerCase().includes(keyword))
      }}
    />
  )
}
