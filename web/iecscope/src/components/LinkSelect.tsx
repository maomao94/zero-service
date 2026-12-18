import { Select, Tag, message } from 'antd'
import type { DefaultOptionType } from 'antd/es/select'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LinkItem } from '../types'
import { DetailCard, useDetailCard } from './DetailCard'
import { TagOverflowPopover } from './TagOverflowPopover'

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

/** 选项携带完整链路对象，便于渲染与按业务键检索。 */
type LinkOption = DefaultOptionType & { link: LinkItem }

function linkLabel(link: LinkItem) {
  // 装置业务键是用户能看懂的稳定身份，link_id 只是由业务键派生的技术编码，仅用于接口传值。
  return link.linkKey || link.linkId
}

function linkEndpoint(link: LinkItem) {
  return link.host ? `${link.host}:${link.port}` : ''
}

function filterLink(input: string, option?: LinkOption) {
  const keyword = input.trim().toLowerCase()
  if (!keyword) return true
  const link = option?.link
  if (!link) return true
  return [link.linkKey, link.linkId, link.stationId, link.host, String(link.port ?? '')]
    .some((field) => field.toLowerCase().includes(keyword))
}

export function LinkSelect(props: LinkSelectProps) {
  const detailCard = useDetailCard()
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

  const selectedValues = Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  const handleChange = (value: string | string[]) => {
    props.onChange?.(value)
    if (props.onChangeLink) {
      const selected = links.find((link) => link.linkId === value)
      props.onChangeLink(selected)
    }
  }
  const linkTagLabel = (value: string | number) => {
    const link = links.find((item) => item.linkId === String(value))
    return link ? linkLabel(link) : String(value)
  }

  return (
    <>
      <Select
        mode={props.mode}
        placeholder={props.placeholder || '选择装置'}
        value={props.value || undefined}
        onChange={handleChange}
        style={props.style || { width: 300 }}
        allowClear={props.allowClear !== false}
        showSearch={{ filterOption: filterLink }}
        loading={loading}
        disabled={props.disabled || !props.stationId}
        maxTagCount="responsive"
        maxTagPlaceholder={(omittedValues) => (
          <TagOverflowPopover
            omittedValues={omittedValues}
            selectedValues={selectedValues}
            getLabel={linkTagLabel}
            onChange={(values) => handleChange(values.map(String))}
          />
        )}
        options={links.map<LinkOption>((link) => ({
          value: link.linkId,
          // 选中后展示业务键，link_id 不直接暴露在选项文案里。
          label: linkLabel(link),
          link,
        }))}
        optionRender={(option) => {
          const link = option.data.link
          const endpoint = linkEndpoint(link)
          return (
            <div
              style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}
              onMouseEnter={(event) => {
                detailCard.show({
                  rect: event.currentTarget.getBoundingClientRect(),
                  copyText: linkLabel(link),
                  copyLabel: '装置业务键',
                  content: (
                    <div>
                      <div><strong>装置业务键：</strong>{linkLabel(link)}</div>
                      <div><strong>技术标识：</strong>{link.linkId}</div>
                      <div><strong>所属站点：</strong>{link.stationId}</div>
                      <div><strong>从站地址：</strong>{endpoint || '暂无从站地址'}</div>
                      <div><strong>关联点位：</strong>{link.pointCount}个</div>
                    </div>
                  ),
                })
              }}
              onMouseLeave={detailCard.scheduleHide}
            >
              {/* link_key 最长 30 字节且无空格，强制换行避免长业务键在选项里被截断。 */}
              <div style={{ whiteSpace: 'normal', overflowWrap: 'anywhere' }}>{linkLabel(link)}</div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '4px', flexWrap: 'wrap' }}>
                <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  站点：{link.stationId}
                </Tag>
                <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                  {link.pointCount}个点位
                </Tag>
                {endpoint && (
                  <span style={{ fontSize: '11px', color: '#8c8c8c' }}>{endpoint}</span>
                )}
              </div>
            </div>
          )
        }}
      />
      <DetailCard state={detailCard.state} onMouseEnter={detailCard.cancelHide} onMouseLeave={detailCard.scheduleHide} />
    </>
  )
}
