import { useCallback, useEffect, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointItem, PointType } from '../types'
import { POINT_TYPES } from '../types'

interface PointSelectProps {
  settings: Settings
  pointType: number
  onPointTypeChange: (value: number) => void
  value: string
  onChange: (value: string) => void
  stationId?: string
  linkId?: string
  onStationChange?: (value: string) => void
  onLinkChange?: (value: string) => void
  onError: (message: string) => void
}

export function PointSelect(props: PointSelectProps) {
  const {
    settings,
    pointType,
    onPointTypeChange,
    value,
    onChange,
    stationId,
    linkId,
    onStationChange,
    onLinkChange,
    onError,
  } = props
  const [points, setPoints] = useState<PointItem[]>([])
  const [loading, setLoading] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const res = await invoke<{ points: PointItem[] }>(settings, 'iecscope.listPoints', {
        scope: { stationId: stationId ?? '', linkId: linkId ?? '' },
        pointType,
        pageSize: 500,
      })
      setPoints(res.points ?? [])
      onError('')
    } catch (error) {
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }, [settings, stationId, linkId, pointType, onError])

  useEffect(() => {
    void load()
  }, [load])

  return (
    <div className="point-select">
      <div className="point-select-filters">
        <input
          className="text-input"
          placeholder="站点 stationId（可选）"
          value={stationId ?? ''}
          onChange={(event) => onStationChange?.(event.target.value)}
        />
        <input
          className="text-input"
          placeholder="装置 linkId（可选）"
          value={linkId ?? ''}
          onChange={(event) => onLinkChange?.(event.target.value)}
        />
        <select
          className="text-input"
          value={pointType}
          onChange={(event) => onPointTypeChange(Number(event.target.value))}
        >
          {POINT_TYPES.map((item: { value: PointType; label: string }) => (
            <option key={item.value} value={item.value}>
              {item.label}
            </option>
          ))}
        </select>
        <button type="button" className="button ghost" onClick={() => void load()} disabled={loading}>
          {loading ? '加载中…' : '刷新点位'}
        </button>
      </div>
      <select className="text-input" value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">选择点位（{points.length} 个）</option>
        {points.map((point) => (
          <option key={point.pointId} value={point.pointId}>
            {point.pointId}
          </option>
        ))}
      </select>
    </div>
  )
}
