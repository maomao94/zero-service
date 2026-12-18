import { Select, Tag, message } from 'antd'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DeviceItem } from '../types'
import { DetailCard, useDetailCard } from './DetailCard'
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
  const detailCard = useDetailCard()
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [loading, setLoading] = useState(false)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [pageNum, setPageNum] = useState(1)
  const [hasMore, setHasMore] = useState(false)

  async function loadDevices(station: string, keyword: string = '', page: number = 1, append: boolean = false) {
    if (!station) {
      setDevices([])
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ items: DeviceItem[]; total: number }>(
        props.settings,
        'iecscope.listDevices',
        {
          stationId: station,
          linkIds: props.linkIds && props.linkIds.length > 0 ? props.linkIds : undefined,
          keyword: keyword || undefined,
          pageSize: 50,
          pageNum: page,
        }
      )
      if (append) {
        setDevices([...devices, ...(res.items ?? [])])
      } else {
        setDevices(res.items ?? [])
      }
      const total = res.total ?? 0
      setHasMore(page * 50 < total)
      setPageNum(page)
      setSearchKeyword(keyword)
    } catch (error) {
      message.error('加载设备失败')
    } finally {
      setLoading(false)
    }
  }

  function handleSearch(value: string) {
    if (props.stationId) {
      void loadDevices(props.stationId, value, 1, false)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && props.stationId) {
      void loadDevices(props.stationId, searchKeyword, pageNum + 1, true)
    }
  }

  useEffect(() => {
    if (props.stationId) {
      void loadDevices(props.stationId, '', 1, false)
    } else {
      setDevices([])
      setSearchKeyword('')
      setPageNum(1)
      setHasMore(false)
    }
  }, [props.stationId, props.linkIds])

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
            <div
              style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}
              onMouseEnter={(event) => {
                detailCard.show({
                  rect: event.currentTarget.getBoundingClientRect(),
                  copyText: d.deviceId,
                  copyLabel: '设备ID',
                  content: (
                    <div>
                      <div><strong>设备ID：</strong>{d.deviceId}</div>
                      <div><strong>设备名称：</strong>{d.deviceName || '-'}</div>
                      <div><strong>所属站点：</strong>{d.stationId}</div>
                      <div><strong>关联点位：</strong>{d.pointCount}个</div>
                    </div>
                  ),
                })
              }}
              onMouseLeave={detailCard.scheduleHide}
            >
              <div>{d.deviceId} {d.deviceName && `(${d.deviceName})`}</div>
              <div style={{ display: 'flex', gap: '4px' }}>
                <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  站点：{d.stationId}
                </Tag>
                <Tag color="green" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  {d.pointCount}个点位
                </Tag>
              </div>
            </div>
          ),
          value: d.deviceId,
        }))}
      />
      <DetailCard state={detailCard.state} onMouseEnter={detailCard.cancelHide} onMouseLeave={detailCard.scheduleHide} />
    </>
  )
}
