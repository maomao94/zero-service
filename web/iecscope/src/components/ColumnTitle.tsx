interface Props {
  label: string
  field?: string
}

// 表头：中文名 + 对应 JSON 字段名，两行展示，便于按字段回查从站模拟器配置。
export function ColumnTitle({ label, field }: Props) {
  if (!field) return <>{label}</>

  return (
    <span className="column-title">
      {label}
      <span className="column-title-field">({field})</span>
    </span>
  )
}
