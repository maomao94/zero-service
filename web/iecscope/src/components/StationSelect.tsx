import { Select, message } from 'antd'
import { useState, useEffect } from 'react'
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

export function StationSelect(props: StationSelectProps) {
  const [stations, setStations] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)

  async function loadStations() {
    setLoading(true)
    try {
      const res = await invoke<{ items: StationItem[] }>(
        props.settings,
        'iecscope.listStations',
        {}
      )
      setStations(res.items ?? [])
    } catch (error) {
      message.error('加载场站失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadStations()
  }, [])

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
      options={stations.map((s) => ({
        label: `${s.stationId}（${s.linkCount} 装置 / ${s.pointCount} 点位 / ${s.deviceCount ?? 0} 设备）`,
        value: s.stationId,
      }))}
      filterOption={(input, option) =>
        (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
      }
    />
  )
}
