import { useCallback, useEffect, useRef, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DeviceItem, LinkItem, StationItem } from '../types'

const ALL_PAGE_SIZE = 200

async function loadAllPages<T>(
  fetchPage: (pageNum: number, pageSize: number) => Promise<{ items: T[]; total?: number }>
): Promise<T[]> {
  const all: T[] = []
  let page = 1
  while (true) {
    const res = await fetchPage(page, ALL_PAGE_SIZE)
    const loaded = res.items ?? []
    all.push(...loaded)
    if (
      loaded.length === 0 ||
      (res.total !== undefined ? all.length >= res.total : loaded.length < ALL_PAGE_SIZE)
    ) {
      return all
    }
    page += 1
  }
}

// ============ 活跃窗口预设选择器 ============
const ACTIVE_WINDOWS = [
  { value: '1m', label: '1 分钟' },
  { value: '5m', label: '5 分钟' },
  { value: '15m', label: '15 分钟' },
  { value: '30m', label: '30 分钟' },
  { value: '1h', label: '1 小时' },
  { value: '6h', label: '6 小时' },
  { value: '12h', label: '12 小时' },
  { value: '24h', label: '24 小时' },
]

export function ActiveWindowSelect({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const current = ACTIVE_WINDOWS.find((w) => w.value === value)?.label ?? value
  return (
    <select className="text-input" value={ACTIVE_WINDOWS.some((w) => w.value === value) ? value : ''} onChange={(e) => onChange(e.target.value || '5m')}>
      {!ACTIVE_WINDOWS.some((w) => w.value === value) && value && <option value="">{current}</option>}
      {ACTIVE_WINDOWS.map((w) => (
        <option key={w.value} value={w.value}>{w.label}</option>
      ))}
    </select>
  )
}

// ============ 站点下拉（连接网关后自动拉取） ============
export function StationSelect({
  settings,
  value,
  onChange,
  onError,
  allowAll = true,
}: {
  settings: Settings
  value: string
  onChange: (v: string) => void
  onError: (m: string) => void
  allowAll?: boolean
}) {
  const [stations, setStations] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)
  const fetched = useRef(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const items = await loadAllPages<StationItem>((pageNum, pageSize) =>
        invoke<{ items: StationItem[]; total?: number }>(settings, 'iecscope.listStations', {
          pageNum,
          pageSize,
        })
      )
      setStations(items)
      fetched.current = true
    } catch (error) {
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }, [settings, onError])

  useEffect(() => {
    if (!fetched.current) void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [settings])

  return (
    <select
      className="text-input"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      disabled={loading}
    >
      {allowAll && <option value="">全部场站</option>}
      {stations.map((s) => (
        <option key={s.stationId} value={s.stationId}>
          {s.stationId}（{s.linkCount} 装置 / {s.pointCount} 点位）
        </option>
      ))}
      {loading && <option disabled>加载中…</option>}
    </select>
  )
}

// ============ 装置下拉（随站点自动拉取） ============
export function LinkSelect({
  settings,
  stationId,
  value,
  onChange,
  onError,
  allowAll = true,
}: {
  settings: Settings
  stationId: string
  value: string
  onChange: (v: string) => void
  onError: (m: string) => void
  allowAll?: boolean
}) {
  const [links, setLinks] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    let cancelled = false
    async function load() {
      setLoading(true)
      try {
        const items = await loadAllPages<LinkItem>((pageNum, pageSize) =>
          invoke<{ items: LinkItem[]; total?: number }>(settings, 'iecscope.listLinks', {
            stationId: stationId || undefined,
            pageNum,
            pageSize,
          })
        )
        if (!cancelled) setLinks(items)
      } catch (error) {
        if (!cancelled) onError(error instanceof Error ? error.message : String(error))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [settings, stationId, onError])

  return (
    <select
      className="text-input"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      disabled={loading}
    >
      {allowAll && <option value="">全部装置</option>}
      {links.map((l) => (
        <option key={l.linkId} value={l.linkId}>
          {l.linkKey || l.linkId}（{l.pointCount} 点位）
        </option>
      ))}
      {loading && <option disabled>加载中…</option>}
    </select>
  )
}

// ============ 设备下拉（关键词搜索 + 分页拉取） ============
export function DeviceSelect({
  settings,
  stationId,
  linkId,
  value,
  onChange,
  onError,
}: {
  settings: Settings
  stationId?: string
  linkId?: string
  value: string
  onChange: (v: string) => void
  onError: (m: string) => void
}) {
  const [keyword, setKeyword] = useState('')
  const [searchText, setSearchText] = useState('')
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const boxRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    function onDocClick(e: MouseEvent) {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDocClick)
    return () => document.removeEventListener('mousedown', onDocClick)
  }, [])

  async function search(kw: string) {
    setLoading(true)
    setKeyword(kw)
    try {
      const res = await invoke<{ items: DeviceItem[]; nextPageToken: string }>(settings, 'iecscope.listDevices', {
        stationId: stationId || undefined,
        linkId: linkId || undefined,
        keyword: kw || undefined,
        pageSize: 100,
      })
      setDevices(res.items ?? [])
    } catch (error) {
      onError(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const selected = devices.find((d) => d.deviceId === value)

  return (
    <div className="device-combo" ref={boxRef}>
      <div className="device-combo-input" onClick={() => setOpen(!open)}>
        {selected ? (
          <span>
            <b>{selected.deviceName || selected.deviceId}</b>
            <small> · {selected.pointCount} 点位</small>
          </span>
        ) : value ? (
          <span>{value}</span>
        ) : (
          <span className="placeholder">全部设备</span>
        )}
        <span className="caret">▾</span>
      </div>
      {open && (
        <div className="device-combo-panel">
          <input
            className="text-input"
            placeholder="输入关键词搜索设备…"
            value={searchText}
            onChange={(e) => setSearchText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void search(searchText)
            }}
            autoFocus
          />
          <div className="device-combo-list">
            <div
              className="device-combo-item"
              onClick={() => {
                onChange('')
                setOpen(false)
              }}
            >
              全部设备
            </div>
            {loading && <div className="device-combo-item muted">搜索中…</div>}
            {!loading && keyword !== '' && devices.length === 0 && (
              <div className="device-combo-item muted">无匹配设备</div>
            )}
            {devices.map((d) => (
              <div
                key={d.deviceId}
                className={`device-combo-item ${d.deviceId === value ? 'active' : ''}`}
                onClick={() => {
                  onChange(d.deviceId)
                  setOpen(false)
                }}
              >
                <b>{d.deviceName || d.deviceId}</b>
                <small>
                  {d.deviceId} · {d.pointCount} 点位
                </small>
              </div>
            ))}
            {!loading && keyword === '' && devices.length === 0 && (
              <button
                type="button"
                className="button small"
                style={{ margin: '6px auto', display: 'block' }}
                onClick={() => void search('')}
              >
                加载设备列表
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
