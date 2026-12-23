import { useMemo, useRef, useState } from 'react'

export interface ChartPoint {
  ts: string
  value: number
}

interface Props {
  points: ChartPoint[]
  height?: number
}

const W = 960
const PAD_L = 64
const PAD_R = 18
const PAD_T = 16
const PAD_B = 36

function tickLabel(value: number): string {
  if (Math.abs(value) >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (Math.abs(value) >= 10_000) return `${(value / 1000).toFixed(1)}k`
  if (Math.abs(value) >= 1) return value.toFixed(Math.abs(value) >= 100 ? 0 : 2)
  return value.toPrecision(3)
}

function timeLabel(ts: string): string {
  // yyyy-MM-dd HH:mm:ss(.SSSSSS) → HH:mm:ss
  const match = ts.match(/\d{2}:\d{2}:\d{2}/)
  return match ? match[0] : ts
}

export function TimeSeriesChart({ points, height = 300 }: Props) {
  const wrapRef = useRef<HTMLDivElement>(null)
  const [hover, setHover] = useState<number | null>(null)

  const geometry = useMemo(() => {
    const values = points.map((point) => Number(point.value ?? 0))
    const rawMin = Math.min(...values)
    const rawMax = Math.max(...values)
    const span = rawMax - rawMin || Math.abs(rawMax) || 1
    const min = rawMin - span * 0.08
    const max = rawMax + span * 0.08
    const innerW = W - PAD_L - PAD_R
    const innerH = height - PAD_T - PAD_B
    const x = (index: number) => PAD_L + (points.length === 1 ? innerW / 2 : (index / (points.length - 1)) * innerW)
    const y = (value: number) => PAD_T + innerH - ((value - min) / (max - min)) * innerH
    const coords = points.map((point, index) => ({ x: x(index), y: y(Number(point.value ?? 0)), point }))
    const line = coords.map((item, index) => `${index === 0 ? 'M' : 'L'}${item.x.toFixed(2)},${item.y.toFixed(2)}`).join(' ')
    const area = `${line} L${coords[coords.length - 1].x.toFixed(2)},${(height - PAD_B).toFixed(2)} L${coords[0].x.toFixed(2)},${(height - PAD_B).toFixed(2)} Z`
    const ticks = Array.from({ length: 5 }, (_, index) => {
      const value = min + ((max - min) * index) / 4
      return { value, y: y(value) }
    })
    return { coords, line, area, ticks, min, max }
  }, [points, height])

  if (points.length === 0) {
    return <div className="empty">暂无曲线数据</div>
  }

  const active = hover === null ? null : geometry.coords[hover]
  const first = points[0]
  const mid = points[Math.floor(points.length / 2)]
  const last = points[points.length - 1]

  function handleMove(event: React.MouseEvent<HTMLDivElement>) {
    const rect = wrapRef.current?.getBoundingClientRect()
    if (!rect) return
    const ratio = (event.clientX - rect.left) / rect.width
    const x = ratio * W
    const innerW = W - PAD_L - PAD_R
    const position = (x - PAD_L) / innerW
    const index = Math.round(position * (points.length - 1))
    setHover(Math.max(0, Math.min(points.length - 1, index)))
  }

  return (
    <div className="ts-chart" ref={wrapRef} onMouseMove={handleMove} onMouseLeave={() => setHover(null)}>
      <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" role="img" aria-label="时间序列曲线">
        <defs>
          <linearGradient id="ts-area" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" style={{ stopColor: 'var(--accent)' }} stopOpacity="0.28" />
            <stop offset="100%" style={{ stopColor: 'var(--accent)' }} stopOpacity="0.02" />
          </linearGradient>
        </defs>
        {geometry.ticks.map((tick) => (
          <g key={tick.y}>
            <line x1={PAD_L} y1={tick.y} x2={W - PAD_R} y2={tick.y} className="grid-line" />
            <text x={PAD_L - 8} y={tick.y + 4} className="axis-label" textAnchor="end">
              {tickLabel(tick.value)}
            </text>
          </g>
        ))}
        <line x1={PAD_L} y1={height - PAD_B} x2={W - PAD_R} y2={height - PAD_B} className="axis" />
        <path d={geometry.area} fill="url(#ts-area)" />
        <path d={geometry.line} className="series-line" />
        {points.length <= 400 &&
          geometry.coords.map((item, index) => <circle key={index} cx={item.x} cy={item.y} r={1.6} className="series-dot" />)}
        {active && (
          <g>
            <line x1={active.x} y1={PAD_T} x2={active.x} y2={height - PAD_B} className="crosshair" />
            <circle cx={active.x} cy={active.y} r={4} className="series-active" />
          </g>
        )}
        <text x={PAD_L} y={height - 12} className="axis-label">
          {timeLabel(first.ts)}
        </text>
        {points.length > 2 && (
          <text x={W / 2} y={height - 12} className="axis-label" textAnchor="middle">
            {timeLabel(mid.ts)}
          </text>
        )}
        {points.length > 2 && (
          <text x={W - PAD_R} y={height - 12} className="axis-label" textAnchor="end">
            {timeLabel(last.ts)}
          </text>
        )}
      </svg>
      <div className="ts-axis-dates">
        <span>{first.ts.slice(0, 10)}</span>
        {first.ts.slice(0, 10) !== last.ts.slice(0, 10) && <span>{last.ts.slice(0, 10)}</span>}
      </div>
      {active && (
        <div
          className="ts-tooltip"
          style={{
            left: `${Math.min(88, Math.max(2, (active.x / W) * 100))}%`,
          }}
        >
          <b>{Number(active.point.value ?? 0).toLocaleString('zh-CN', { maximumFractionDigits: 4 })}</b>
          <span>{active.point.ts}</span>
        </div>
      )}
    </div>
  )
}
