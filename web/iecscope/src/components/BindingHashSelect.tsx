import type { CSSProperties } from 'react'
import { Select } from 'antd'

export const MAX_BINDING_HASHES = 100
// 绑定指纹固定 51 位：b + 50 位小写 base36，与后端 util.ValidBindingHash 一致。
const BINDING_HASH_PATTERN = /^b[0-9a-z]{50}$/

export function normalizeBindingHashList(values: string[]): string[] {
  return Array.from(new Set(values.map((value) => value.trim()).filter(Boolean)))
}

export function bindingHashError(values: string[]): string | null {
  if (values.length > MAX_BINDING_HASHES) {
    return `绑定指纹最多 ${MAX_BINDING_HASHES} 个`
  }
  const invalid = values.find((value) => !BINDING_HASH_PATTERN.test(value))
  if (invalid) {
    return `绑定指纹格式不正确：${invalid}（需为 51 位 b 开头的 base36 编码）`
  }
  return null
}

interface Props {
  value: string[]
  onChange: (values: string[]) => void
  placeholder?: string
  style?: CSSProperties
  disabled?: boolean
}

// 绑定指纹多选输入：粘贴完整 51 位指纹回车添加，精确匹配时序库 tag_binding_hash。
export function BindingHashSelect({ value, onChange, placeholder, style, disabled }: Props) {
  return (
    <Select
      mode="tags"
      allowClear
      disabled={disabled}
      value={value}
      tokenSeparators={[',', ' ', '\n']}
      onChange={(values: string[]) => onChange(normalizeBindingHashList(values))}
      placeholder={placeholder || '粘贴完整指纹（51 位），回车添加，可多选'}
      style={style}
    />
  )
}
