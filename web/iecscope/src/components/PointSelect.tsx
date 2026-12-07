import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointMappingItem } from '../types'
import { StationSelect } from './selects'
import { useBusinessTypes } from '../hooks/useBusinessTypes'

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

function display(value?: string): string {
  if (!value || value === '__unassigned__') return '-'
  return value
}

export function PointSelect(props: PointSelectProps) {
  const { settings, value, onChange, stationId, onStationChange, onError } = props
  const [points, setPoints] = useState<PointMappingItem[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [hovered, setHovered] = useState<PointMappingItem | null>(null)
  const boxRef = useRef<HTMLDivElement>(null)
  const { businessTypeLabel } = useBusinessTypes(settings, onError)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const res = await invoke<{ items: PointMappingItem[] }>(settings, 'iecscope.listPoints', {
        stationId: stationId ?? undefined,
        pageSize: 500,
        pageNum: 1,
      })
      setPoints(res.items ?? [])
      onError('')
    } catch (error) {
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }, [settings, stationId, onError])

  useEffect(() => {
    void load()
  }, [load])

  // 点击组件外部关闭下拉。
  useEffect(() => {
    function onDocClick(e: MouseEvent) {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDocClick)
    return () => document.removeEventListener('mousedown', onDocClick)
  }, [])

  const filtered = useMemo(() => {
    const kw = search.trim().toLowerCase()
    if (!kw) return points
    return points.filter((p) => {
      const hay = [p.pointId, p.stationId, p.linkKey, p.deviceId, p.deviceName, businessTypeLabel(p.businessType)]
        .join(' ')
        .toLowerCase()
      return hay.includes(kw)
    })
  }, [points, search, businessTypeLabel])

  const selected = points.find((p) => p.pointId === value) ?? null
  const detail = hovered ?? selected

  return (
    <div className="point-select">
      <div className="point-select-filters">
        <StationSelect
          settings={settings}
          value={stationId ?? ''}
          onChange={(v) => onStationChange?.(v)}
          onError={onError}
        />
        <button type="button" className="button ghost" onClick={() => void load()} disabled={loading}>
          {loading ? '加载中…' : '刷新点位'}
        </button>
      </div>

      <div className="point-combo" ref={boxRef}>
        <div className="point-combo-input" onClick={() => setOpen((v) => !v)}>
          <span className="mono">{selected ? selected.pointId : `选择点位（${points.length} 个）`}</span>
          <span className="caret">▾</span>
        </div>
        {open && (
          <div className="point-combo-panel">
            <input
              className="text-input"
              placeholder="搜索 pointId / 设备 / 业务类型…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              autoFocus
            />
            <div className="point-combo-list">
              <div
                className="point-combo-item"
                onClick={() => {
                  onChange('')
                  setOpen(false)
                }}
              >
                <span className="placeholder">全部点位</span>
              </div>
              {loading && <div className="point-combo-item muted">加载中…</div>}
              {!loading && filtered.length === 0 && <div className="point-combo-item muted">无匹配点位</div>}
              {filtered.map((point) => (
                <div
                  key={point.pointId}
                  className={`point-combo-item ${point.pointId === value ? 'active' : ''}`}
                  onMouseEnter={() => setHovered(point)}
                  onClick={() => {
                    onChange(point.pointId)
                    setOpen(false)
                  }}
                >
                  <span className="mono">{point.pointId}</span>
                  <small>{businessTypeLabel(point.businessType)}</small>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {detail && (
        <div className="point-detail-card">
          <div className="point-detail-head">
            <span className="mono">{detail.pointId}</span>
          </div>
          <div className="point-detail-grid">
            <div>
              <span>场站</span>
              <b>{display(detail.stationId)}</b>
            </div>
            <div>
              <span>装置链路</span>
              <b className="mono">{display(detail.linkKey)}</b>
            </div>
            <div>
              <span>业务类型</span>
              <b>{businessTypeLabel(detail.businessType)}</b>
            </div>
            <div>
              <span>COA</span>
              <b>{detail.coa}</b>
            </div>
            <div>
              <span>IOA</span>
              <b>{detail.ioa}</b>
            </div>
            <div>
              <span>设备 ID</span>
              <b className="mono">{display(detail.deviceId)}</b>
            </div>
            <div>
              <span>设备名称</span>
              <b>{display(detail.deviceName)}</b>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
