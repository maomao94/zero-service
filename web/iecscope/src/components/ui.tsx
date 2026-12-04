import type { ReactNode } from 'react'

export function Card(props: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`card ${props.className ?? ''}`}>
      {(props.title || props.actions) && (
        <header className="card-head">
          <h2>{props.title}</h2>
          <div className="card-actions">{props.actions}</div>
        </header>
      )}
      {props.children}
    </section>
  )
}

export function Field(props: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="field">
      <span className="field-label">{props.label}</span>
      {props.children}
      {props.hint && <span className="field-hint">{props.hint}</span>}
    </label>
  )
}

export function ErrorBox(props: { message: string | null }) {
  if (!props.message) return null
  return <div className="error-box">{props.message}</div>
}

export function Empty(props: { text: string }) {
  return <div className="empty">{props.text}</div>
}

export function Loading(props: { text?: string }) {
  return (
    <div className="loading" role="status">
      <i className="spinner" />
      <span>{props.text ?? '加载中…'}</span>
    </div>
  )
}

export interface Column<T> {
  key: string
  title: string
  render: (row: T) => ReactNode
  align?: 'left' | 'right'
  width?: string
}

export function DataTable<T>(props: { columns: Column<T>[]; rows: T[]; rowKey: (row: T, index: number) => string; emptyText?: string }) {
  if (props.rows.length === 0) {
    return <Empty text={props.emptyText ?? '暂无数据'} />
  }
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            {props.columns.map((column) => (
              <th key={column.key} style={{ width: column.width, textAlign: column.align ?? 'left' }}>
                {column.title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {props.rows.map((row, index) => (
            <tr key={props.rowKey(row, index)}>
              {props.columns.map((column) => (
                <td key={column.key} style={{ textAlign: column.align ?? 'left' }}>
                  {column.render(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export function Stat(props: { label: string; value: ReactNode; tone?: 'ok' | 'warn' | 'muted' }) {
  return (
    <div className={`stat ${props.tone ?? ''}`}>
      <span>{props.label}</span>
      <b>{props.value}</b>
    </div>
  )
}

export function LineChart(props: { points: Array<{ ts: string; value: number }>; height?: number }) {
  const height = props.height ?? 220
  if (props.points.length === 0) {
    return <Empty text="暂无曲线数据" />
  }
  const width = 900
  const padX = 44
  const padY = 18
  const values = props.points.map((point) => point.value)
  const min = Math.min(...values)
  const max = Math.max(...values)
  const span = max - min || 1
  const innerW = width - padX * 2
  const innerH = height - padY * 2
  const coords = props.points.map((point, index) => {
    const x = padX + (props.points.length === 1 ? innerW / 2 : (index / (props.points.length - 1)) * innerW)
    const y = padY + innerH - ((point.value - min) / span) * innerH
    return `${x.toFixed(1)},${y.toFixed(1)}`
  })
  const first = props.points[0]
  const last = props.points[props.points.length - 1]
  return (
    <div className="chart">
      <svg viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" role="img" aria-label="时间序列曲线">
        <line x1={padX} y1={padY} x2={padX} y2={height - padY} className="axis" />
        <line x1={padX} y1={height - padY} x2={width - padX} y2={height - padY} className="axis" />
        <polyline points={coords.join(' ')} className="series" />
        <text x={4} y={padY + 4} className="axis-label">
          {max.toPrecision(5)}
        </text>
        <text x={4} y={height - padY} className="axis-label">
          {min.toPrecision(5)}
        </text>
      </svg>
      <div className="chart-foot">
        <span>{first.ts}</span>
        <span>{last.ts}</span>
      </div>
    </div>
  )
}
