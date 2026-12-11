import { Select, Tag, Tooltip, message } from 'antd'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointMappingItem } from '../types'
import { useBusinessTypes } from '../hooks/useBusinessTypes'

interface PointSelectProps {
  settings: Settings
  stationId?: string
  /** 装置（链路）技术标识多选：只返回属于这些装置的点位。 */
  linkIds?: string[]
  deviceIds?: string[]
  businessType?: string
  value?: string | string[]
  onChange?: (value: string | string[]) => void
  mode?: 'multiple' | 'tags'
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
  maxCount?: number
}

export function PointSelect(props: PointSelectProps) {
  const { businessTypeLabel } = useBusinessTypes(props.settings)
  const [points, setPoints] = useState<PointMappingItem[]>([])
  const [loading, setLoading] = useState(false)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [pageNum, setPageNum] = useState(1)
  const [hasMore, setHasMore] = useState(false)

  async function loadPoints(station: string, keyword: string = '', page: number = 1, append: boolean = false) {
    if (!station) {
      setPoints([])
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ items: PointMappingItem[]; total: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: station,
          linkIds: props.linkIds && props.linkIds.length > 0 ? props.linkIds : undefined,
          deviceIds: props.deviceIds && props.deviceIds.length > 0 ? props.deviceIds : undefined,
          businessType: props.businessType || undefined,
          keyword: keyword || undefined,
          pageSize: 50,
          pageNum: page,
        }
      )
      if (append) {
        setPoints([...points, ...(res.items ?? [])])
      } else {
        setPoints(res.items ?? [])
      }
      const total = res.total ?? 0
      setHasMore(page * 50 < total)
      setPageNum(page)
      setSearchKeyword(keyword)
    } catch (error) {
      message.error('加载点位失败')
    } finally {
      setLoading(false)
    }
  }

  function handleSearch(value: string) {
    if (props.stationId) {
      void loadPoints(props.stationId, value, 1, false)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && props.stationId) {
      void loadPoints(props.stationId, searchKeyword, pageNum + 1, true)
    }
  }

  // linkIds 是数组，直接放进依赖会因每次渲染的新数组引用导致重复请求，这里用拼接后的字符串做稳定依赖。
  const linkIdsKey = (props.linkIds ?? []).join(',')
  useEffect(() => {
    if (props.stationId) {
      void loadPoints(props.stationId, '', 1, false)
    } else {
      setPoints([])
      setSearchKeyword('')
      setPageNum(1)
      setHasMore(false)
    }
  }, [props.stationId, linkIdsKey, props.deviceIds, props.businessType])

  return (
    <Select
      mode={props.mode}
      placeholder={props.placeholder || '选择点位'}
      value={props.value || undefined}
      onChange={props.onChange}
      style={props.style || { width: 300 }}
      allowClear={props.allowClear !== false}
      showSearch
      loading={loading}
      disabled={props.disabled || !props.stationId}
      onSearch={handleSearch}
      onPopupScroll={handleScroll}
      filterOption={false}
      maxTagCount="responsive"
      maxCount={props.maxCount}
      options={points.map((p) => ({
        label: (
          <Tooltip
            title={
              <div>
                <div><strong>点位ID：</strong>{p.pointId}</div>
                <div><strong>所属站点：</strong>{p.stationId}</div>
                <div><strong>所属装置：</strong>{p.linkKey}</div>
                <div><strong>设备ID：</strong>{p.deviceId || '-'}</div>
                <div><strong>设备名称：</strong>{p.deviceName || '-'}</div>
                <div><strong>业务类型：</strong>{businessTypeLabel(p.businessType)}</div>
              </div>
            }
            placement="right"
            mouseEnterDelay={0.3}
          >
            <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
              <div>{p.pointId}</div>
              <div style={{ display: 'flex', gap: '4px' }}>
                <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  站点：{p.stationId}
                </Tag>
                <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  装置：{p.linkKey}
                </Tag>
              </div>
            </div>
          </Tooltip>
        ),
        value: p.pointId,
      }))}
    />
  )
}
