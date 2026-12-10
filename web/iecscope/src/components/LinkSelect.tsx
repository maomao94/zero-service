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
  /** 选中装置后回传完整对象，便于展示/填充该链路的当前 IP、端口 */
  onChangeLink?: (link: LinkItem | undefined) => void
  mode?: 'multiple' | 'tags'
  disabled?: boolean
  style?: React.CSSProperties
  placeholder?: string
  allowClear?: boolean
}

export function LinkSelect(props: LinkSelectProps) {
  const [links, setLinks] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)

  async function loadLinks(station: string) {
    if (!station) {
      setLinks([])
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ items: LinkItem[] }>(
        props.settings,
        'iecscope.listLinks',
        {
          stationId: station,
        }
      )
      setLinks(res.items ?? [])
    } catch (error) {
      message.error('加载装置失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (props.stationId) {
      void loadLinks(props.stationId)
    } else {
      setLinks([])
    }
  }, [props.stationId])

  return (
    <Select
      mode={props.mode}
      placeholder={props.placeholder || '选择装置'}
      value={props.value || undefined}
      onChange={(value) => {
        props.onChange?.(value)
        if (props.onChangeLink) {
          const selected = links.find((link) => link.linkId === value)
          props.onChangeLink(selected)
        }
      }}
      style={props.style || { width: 250 }}
      allowClear={props.allowClear !== false}
      showSearch
      loading={loading}
      disabled={props.disabled || !props.stationId}
      filterOption={(input, option) =>
        (option?.value?.toString() ?? '').toLowerCase().includes(input.toLowerCase())
      }
      maxTagCount="responsive"
      options={links.map((l) => ({
        label: (
          <Tooltip
            title={
              <div>
                <div><strong>装置业务键：</strong>{l.linkKey}</div>
                <div><strong>装置ID：</strong>{l.linkId}</div>
                <div><strong>所属站点：</strong>{l.stationId}</div>
                <div><strong>从站地址：</strong>{l.host ? `${l.host}:${l.port}` : '暂无映射地址'}</div>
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
