import { Select, Tag, message } from 'antd'
import { useState, useEffect, useRef } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DeviceItem } from '../types'
import { DetailCard, useDetailCard } from './DetailCard'
import { OPTION_TAG_COLORS, OPTION_TAG_STYLE } from './optionTagStyles'
import { TagOverflowPopover } from './TagOverflowPopover'

interface DeviceSelectProps {
  settings: Settings
  stationId?: string
  /** 允许场站为空时加载全部设备（筛选条件相互独立场景使用）。 */
  allowAll?: boolean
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
  const detailCard = useDetailCard()
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [selectedDevices, setSelectedDevices] = useState<DeviceItem[]>([])
  const [loading, setLoading] = useState(false)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [nextPageToken, setNextPageToken] = useState('')
  const [hasMore, setHasMore] = useState(false)
  const requestSeq = useRef(0)
  const loadingRef = useRef(false)

  const allowAll = props.allowAll === true

  async function loadDevices(station: string, keyword: string = '', token: string = '', append: boolean = false) {
    const seq = ++requestSeq.current
    if (!station && !allowAll) {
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
          stationId: station || undefined,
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
    if (props.stationId || allowAll) {
      void loadDevices(props.stationId || '', value, '', false)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && !loadingRef.current && (props.stationId || allowAll)) {
      void loadDevices(props.stationId || '', searchKeyword, nextPageToken, true)
    }
  }

  const linkIdsKey = (props.linkIds ?? []).join(',')
  useEffect(() => {
    if (props.stationId || allowAll) {
      void loadDevices(props.stationId || '', '', '', false)
    } else {
      requestSeq.current++
      loadingRef.current = false
      setDevices([])
      setSearchKeyword('')
      setNextPageToken('')
      setHasMore(false)
      setLoading(false)
    }
  }, [props.stationId, linkIdsKey, allowAll])

  const selectedValues = Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  const selectedKey = JSON.stringify(selectedValues.map(String))

  // 编辑回显或筛选回显时，已选设备可能不在当前分页/搜索结果中，按 deviceIds 单独补查，避免下拉只显示裸设备ID。
  useEffect(() => {
    const ids = JSON.parse(selectedKey) as string[]
    if ((!props.stationId && !allowAll) || ids.length === 0) {
      setSelectedDevices([])
      return
    }
    const missing = ids.filter((id) => !devices.some((item) => item.deviceId === id))
    if (missing.length === 0) {
      setSelectedDevices([])
      return
    }
    let cancelled = false
    void invoke<{ items?: DeviceItem[] }>(props.settings, 'iecscope.listDevicesByCursor', {
      stationId: props.stationId || undefined,
      deviceIds: missing.slice(0, 100),
      pageSize: Math.min(Math.max(missing.length, 1), 200),
    })
      .then((res) => {
        if (!cancelled) setSelectedDevices(res.items ?? [])
      })
      .catch(() => {
        if (!cancelled) setSelectedDevices([])
      })
    return () => {
      cancelled = true
    }
  }, [props.stationId, selectedKey, devices, allowAll])

  const optionDevices = [...devices]
  const seenDeviceIds = new Set(devices.map((d) => d.deviceId))
  for (const device of selectedDevices) {
    if (!seenDeviceIds.has(device.deviceId)) {
      optionDevices.push(device)
      seenDeviceIds.add(device.deviceId)
    }
  }
  const deviceById = new Map(optionDevices.map((d) => [d.deviceId, d]))
  const deviceLabel = (value: string | number) => {
    const device = deviceById.get(String(value))
    if (!device) return String(value)
    return device.deviceName?.trim() || `${device.deviceId}（名称缺失）`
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
        disabled={props.disabled || (!allowAll && !props.stationId)}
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
        options={optionDevices.map((d) => ({
          label: deviceLabel(d.deviceId),
          value: d.deviceId,
          device: d,
        }))}
        optionRender={(option) => {
          const d = (option.data as { device?: DeviceItem }).device
          if (!d) return <div>{String(option.value ?? '')}</div>
          const hasName = Boolean(d.deviceName?.trim())
          return (
            <div
              onMouseEnter={(event) => {
                detailCard.show({
                  rect: event.currentTarget.getBoundingClientRect(),
                  copyText: d.deviceId,
                  copyLabel: '设备ID',
                  content: (
                    <div>
                      <div><strong>设备ID：</strong>{d.deviceId}</div>
                      <div><strong>设备名称：</strong>{hasName ? d.deviceName : '-'}</div>
                      <div><strong>设备类型：</strong>{d.deviceType || '-'}</div>
                      <div><strong>所属站点：</strong>{d.stationId}</div>
                      <div><strong>关联点位：</strong>{d.pointCount}个</div>
                    </div>
                  ),
                })
              }}
              onMouseLeave={detailCard.scheduleHide}
              style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}
            >
                <div
                  style={{
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                    color: hasName ? undefined : 'var(--warning, #d97706)',
                  }}
                >
                  {hasName ? d.deviceName : '设备名称缺失'}
                </div>
                <div style={{ fontSize: 12, lineHeight: '18px', color: 'var(--text-2)' }}>{d.deviceId}</div>
                <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                  {d.stationId ? (
                    <Tag color={OPTION_TAG_COLORS.station} style={OPTION_TAG_STYLE}>
                      {d.stationId}
                    </Tag>
                  ) : null}
                  {d.deviceType && (
                    <Tag color={OPTION_TAG_COLORS.deviceType} style={OPTION_TAG_STYLE}>
                      {d.deviceType}
                    </Tag>
                  )}
                  <Tag color={OPTION_TAG_COLORS.count} style={OPTION_TAG_STYLE}>
                    {d.pointCount}个点位
                  </Tag>
                </div>
            </div>
          )
        }}
      />
      <DetailCard state={detailCard.state} onMouseEnter={detailCard.cancelHide} onMouseLeave={detailCard.scheduleHide} />
    </>
  )
}
