import { Select, message } from 'antd'
import { useCallback, useEffect, useRef, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationItem } from '../types'

interface StationSelectProps {
  settings: Settings
  value?: string
  onChange?: (value: string) => void
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
}

const STATION_PAGE_SIZE = 20

export function StationSelect(props: StationSelectProps) {
  const [stations, setStations] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)
  const loadingRef = useRef(false)
  const pageRef = useRef(1)
  const totalRef = useRef(0)
  const requestSeq = useRef(0)

  const loadPage = useCallback(
    async (page: number, reset: boolean) => {
      if (loadingRef.current && !reset) return
      const seq = reset ? ++requestSeq.current : requestSeq.current
      loadingRef.current = true
      setLoading(true)
      try {
        const res = await invoke<{ items: StationItem[]; total?: number }>(
          props.settings,
          'iecscope.listStations',
          { pageNum: page, pageSize: STATION_PAGE_SIZE }
        )
        if (seq !== requestSeq.current) return
        const loaded = res.items ?? []
        totalRef.current = res.total ?? loaded.length
        pageRef.current = page
        setStations((prev) => (reset ? loaded : [...prev, ...loaded]))
      } catch {
        if (seq === requestSeq.current) message.error('加载场站失败')
      } finally {
        if (seq === requestSeq.current) {
          loadingRef.current = false
          setLoading(false)
        }
      }
    },
    [props.settings]
  )

  useEffect(() => {
    void loadPage(1, true)
  }, [loadPage])

  const handlePopupScroll = (event: React.UIEvent<HTMLDivElement>) => {
    const target = event.currentTarget
    if (loadingRef.current || stations.length >= totalRef.current) return
    if (target.scrollHeight - target.scrollTop - target.clientHeight <= 32) {
      void loadPage(pageRef.current + 1, false)
    }
  }

  return (
    <Select
      placeholder={props.placeholder || '选择场站'}
      value={props.value || undefined}
      onChange={props.onChange}
      style={props.style || { width: 200 }}
      allowClear={props.allowClear !== false}
      showSearch
      loading={loading}
      disabled={props.disabled}
      onPopupScroll={handlePopupScroll}
      options={stations.map((s) => ({
        label: `${s.stationId}（${s.linkCount} 链路 / ${s.pointCount} 点位 / ${s.deviceCount ?? 0} 设备）`,
        value: s.stationId,
      }))}
      filterOption={(input, option) =>
        (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
      }
    />
  )
}
