import { Select, Tag, message } from 'antd'
import type { DefaultOptionType } from 'antd/es/select'
import { useCallback, useEffect, useRef, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LinkItem } from '../types'
import { DetailCard, useDetailCard } from './DetailCard'
import { OPTION_TAG_COLORS, OPTION_TAG_STYLE } from './optionTagStyles'
import { TagOverflowPopover } from './TagOverflowPopover'

interface LinkSelectProps {
  settings: Settings
  stationId?: string
  /** 允许场站为空时加载全部链路（筛选条件相互独立场景使用）。 */
  allowAll?: boolean
  value?: string | string[]
  onChange?: (value: string | string[]) => void
  /** 选中链路后回传完整对象，便于展示/填充该链路的当前 IP、端口 */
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
  // 链路业务键是用户能看懂的稳定身份，link_id 只是由业务键派生的技术编码，仅用于接口传值。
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
    .some((field) => String(field ?? '').toLowerCase().includes(keyword))
}

const LINK_PAGE_SIZE = 20

export function LinkSelect(props: LinkSelectProps) {
  const detailCard = useDetailCard()
  const [links, setLinks] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)
  const loadingRef = useRef(false)
  const pageRef = useRef(1)
  const totalRef = useRef(0)
  const requestSeq = useRef(0)

  const allowAll = props.allowAll === true

  const loadPage = useCallback(
    async (station: string, page: number, reset: boolean) => {
      if (!station && !allowAll) {
        requestSeq.current++
        pageRef.current = 1
        totalRef.current = 0
        loadingRef.current = false
        setLinks([])
        setLoading(false)
        return
      }
      if (loadingRef.current && !reset) return
      const seq = reset ? ++requestSeq.current : requestSeq.current
      loadingRef.current = true
      setLoading(true)
      try {
        const res = await invoke<{ items: LinkItem[]; total?: number }>(
          props.settings,
          'iecscope.listLinks',
          {
            stationId: station || undefined,
            pageNum: page,
            pageSize: LINK_PAGE_SIZE,
          }
        )
        if (seq !== requestSeq.current) return
        const loaded = res.items ?? []
        totalRef.current = res.total ?? loaded.length
        pageRef.current = page
        setLinks((prev) => (reset ? loaded : [...prev, ...loaded]))
      } catch {
        if (seq === requestSeq.current) message.error('加载链路失败')
      } finally {
        if (seq === requestSeq.current) {
          loadingRef.current = false
          setLoading(false)
        }
      }
    },
    [allowAll, props.settings]
  )

  useEffect(() => {
    void loadPage(props.stationId || '', 1, true)
  }, [props.stationId, loadPage])

  const handlePopupScroll = (event: React.UIEvent<HTMLDivElement>) => {
    const target = event.currentTarget
    if ((!props.stationId && !allowAll) || loadingRef.current || links.length >= totalRef.current) return
    if (target.scrollHeight - target.scrollTop - target.clientHeight <= 32) {
      void loadPage(props.stationId || '', pageRef.current + 1, false)
    }
  }

  const selectedValues = Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  const handleChange = (value: string | string[]) => {
    props.onChange?.(value)
    if (props.onChangeLink) {
      const selectedId = Array.isArray(value) ? value[0] : value
      const selected = links.find((link) => link.linkId === selectedId)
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
        placeholder={props.placeholder || '选择链路'}
        value={props.value || undefined}
        onChange={handleChange}
        style={props.style || { width: 300 }}
        allowClear={props.allowClear !== false}
        showSearch={{ filterOption: filterLink }}
        loading={loading}
        onPopupScroll={handlePopupScroll}
        disabled={props.disabled || (!allowAll && !props.stationId)}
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
              onMouseEnter={(event) => {
                detailCard.show({
                  rect: event.currentTarget.getBoundingClientRect(),
                  copyText: linkLabel(link),
                  copyLabel: '链路业务键',
                  content: (
                    <div>
                      <div><strong>链路业务键：</strong>{link.linkKey}</div>
                      <div><strong>链路技术标识：</strong>{link.linkId}</div>
                      <div><strong>所属场站：</strong>{link.stationId}</div>
                      <div><strong>从站地址：</strong>{endpoint || '暂无'}</div>
                      <div><strong>点位数：</strong>{link.pointCount}</div>
                    </div>
                  ),
                })
              }}
              onMouseLeave={detailCard.scheduleHide}
              style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}
            >
                <div>{linkLabel(link)}</div>
                <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                  {link.stationId ? (
                    <Tag color={OPTION_TAG_COLORS.station} style={OPTION_TAG_STYLE}>
                      {link.stationId}
                    </Tag>
                  ) : null}
                  {endpoint && (
                    <Tag color={OPTION_TAG_COLORS.endpoint} style={OPTION_TAG_STYLE}>
                      {endpoint}
                    </Tag>
                  )}
                  <Tag color={OPTION_TAG_COLORS.count} style={OPTION_TAG_STYLE}>
                    {link.pointCount} 点位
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
