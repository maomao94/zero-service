import { Select, Tag, Tooltip, message } from 'antd'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LinkItem } from '../types'

interface LinkSelectProps {
  settings: Settings
  stationId?: string
  value?: string | string[]
  onChange?: (value: string | string[]) => void
  mode?: 'multiple' | 'tags'
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
}

export function LinkSelect(props: LinkSelectProps) {
  const [links, setLinks] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [pageNum, setPageNum] = useState(1)
  const [hasMore, setHasMore] = useState(false)

  async function loadLinks(station: string, keyword: string = '', page: number = 1, append: boolean = false) {
    if (!station) {
      setLinks([])
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ items: LinkItem[]; total: number }>(
        props.settings,
        'iecscope.listLinks',
        {
          stationId: station,
          keyword: keyword || undefined,
          pageSize: 50,
          pageNum: page,
        }
      )
      if (append) {
        setLinks([...links, ...(res.items ?? [])])
      } else {
        setLinks(res.items ?? [])
      }
      const total = res.total ?? 0
      setHasMore(page * 50 < total)
      setPageNum(page)
      setSearchKeyword(keyword)
    } catch (error) {
      message.error('加载装置失败')
    } finally {
      setLoading(false)
    }
  }

  function handleSearch(value: string) {
    if (props.stationId) {
      void loadLinks(props.stationId, value, 1, false)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && props.stationId) {
      void loadLinks(props.stationId, searchKeyword, pageNum + 1, true)
    }
  }

  useEffect(() => {
    if (props.stationId) {
      void loadLinks(props.stationId, '', 1, false)
    } else {
      setLinks([])
      setSearchKeyword('')
      setPageNum(1)
      setHasMore(false)
    }
  }, [props.stationId])

  return (
    <Select
      mode={props.mode}
      placeholder={props.placeholder || '选择装置'}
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
      options={links.map((l) => ({
        label: (
          <Tooltip
            title={
              <div>
                <div><strong>装置业务键：</strong>{l.linkKey}</div>
                <div><strong>装置ID：</strong>{l.linkId}</div>
                <div><strong>所属站点：</strong>{l.stationId}</div>
                <div><strong>关联点位：</strong>{l.pointCount}个</div>
              </div>
            }
            placement="right"
            mouseEnterDelay={0.3}
          >
            <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
              <div>{l.linkKey}</div>
              <div style={{ display: 'flex', gap: '4px' }}>
                <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  站点：{l.stationId}
                </Tag>
                <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  {l.pointCount}个点位
                </Tag>
              </div>
            </div>
          </Tooltip>
        ),
        value: l.linkId,
      }))}
    />
  )
}
