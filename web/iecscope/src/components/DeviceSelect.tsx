import { Select, Tag, message } from 'antd'
import { useState, useEffect, useRef } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DeviceItem } from '../types'
import { DetailPopover } from './DetailPopover'
import { TagOverflowPopover } from './TagOverflowPopover'

interface DeviceSelectProps {
  settings: Settings
  stationId?: string
  linkIds?: string[]
  value?: string | string[]
  onChange?: (value: string | string[]) => void
  mode?: 'multiple' | 'tags'
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
}

export function DeviceSelect(props: DeviceSelectProps) {
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [loading, setLoading] = useState(false)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [nextPageToken, setNextPageToken] = useState('')
  const [hasMore, setHasMore] = useState(false)
  const requestSeq = useRef(0)
  const loadingRef = useRef(false)

  async function loadDevices(station: string, keyword: string = '', token: string = '', append: boolean = false) {
    const seq = ++requestSeq.current
    if (!station) {
      loadingRef.current = false
      setDevices([])
      setHasMore(false)
      setNextPageToken('')
      setLoading(false)
      return
    }
    loadingRef.current = true
    setLoading(true)
    try {
      const res = await invoke<{ items?: DeviceItem[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.listDevicesByCursor',
        {
          stationId: station,
          linkIds: props.linkIds && props.linkIds.length > 0 ? props.linkIds : undefined,
          keyword: keyword || undefined,
          pageSize: 50,
          pageToken: token || undefined,
        }
      )
      if (seq !== requestSeq.current) return
      const nextItems = res.items ?? []
      const nextToken = res.nextPageToken ?? ''
      setDevices((prev) => (append ? [...prev, ...nextItems] : nextItems))
      setNextPageToken(nextToken)
      setHasMore(Boolean(nextToken))
      setSearchKeyword(keyword)
    } catch (error) {
      if (seq !== requestSeq.current) return
      message.error('加载设备失败')
    } finally {
      if (seq === requestSeq.current) {
        loadingRef.current = false
        setLoading(false)
      }
    }
  }

  function handleSearch(value: string) {
    if (props.stationId) {
      void loadDevices(props.stationId, value, '', false)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && !loadingRef.current && props.stationId) {
      void loadDevices(props.stationId, searchKeyword, nextPageToken, true)
    }
  }

  const linkIdsKey = (props.linkIds ?? []).join(',')
  useEffect(() => {
    if (props.stationId) {
      void loadDevices(props.stationId, '', '', false)
    } else {
      requestSeq.current++
      loadingRef.current = false
      setDevices([])
      setSearchKeyword('')
      setNextPageToken('')
      setHasMore(false)
      setLoading(false)
    }
  }, [props.stationId, linkIdsKey])

  const selectedValues = Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  const deviceLabel = (value: string | number) => {
    const device = devices.find((item) => item.deviceId === String(value))
    if (!device) return String(value)
    return device.deviceName ? `${device.deviceId} (${device.deviceName})` : device.deviceId
  }

  return (
    <>
      <Select
        mode={props.mode}
        placeholder={props.placeholder || '选择设备'}
        value={props.value || undefined}
        onChange={props.onChange}
        style={props.style || { width: 250 }}
        allowClear={props.allowClear !== false}
        showSearch
        loading={loading}
        disabled={props.disabled || !props.stationId}
        onSearch={handleSearch}
        onPopupScroll={handleScroll}
        filterOption={false}
        maxTagCount="responsive"
        maxTagPlaceholder={(omittedValues) => (
          <TagOverflowPopover
            omittedValues={omittedValues}
            selectedValues={selectedValues}
            getLabel={deviceLabel}
            onChange={(values) => props.onChange?.(values.map(String))}
          />
        )}
        options={devices.map((d) => ({
          label: (
            <DetailPopover
              copyText={d.deviceId}
              copyLabel="设备ID"
              content={
                <div>
                  <div><strong>设备ID：</strong>{d.deviceId}</div>
                  <div><strong>设备名称：</strong>{d.deviceName || '-'}</div>
                  <div><strong>设备类型：</strong>{d.deviceType || '-'}</div>
                  <div><strong>所属站点：</strong>{d.stationId}</div>
                  <div><strong>关联点位：</strong>{d.pointCount}个</div>
                </div>
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                <div>{d.deviceId} {d.deviceName && `(${d.deviceName})`}</div>
                <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                  {d.deviceType && (
                    <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                      {d.deviceType}
                    </Tag>
                  )}
                  <Tag color="green" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                    {d.pointCount}个点位
                  </Tag>
                </div>
              </div>
            </DetailPopover>
          ),
          value: d.deviceId,
        }))}
      />
    </>
  )
}
