import type { ReactNode } from 'react'

// 表单字段布局壳：仅负责标签/提示的排版，输入控件统一使用 Ant Design。
export function Field(props: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="field">
      <span className="field-label">{props.label}</span>
      {props.children}
      {props.hint && <span className="field-hint">{props.hint}</span>}
    </label>
  )
}
