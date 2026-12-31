import { Select, Segmented, Tag, message } from 'antd'
import { useState, useEffect, useRef } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { displayUnassigned } from '../lib/format'
import type { PointMappingItem, PointType } from '../types'
import { pointTypeColor, pointTypeLabel } from '../types'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { CopyableDetailValue, DetailCard, useDetailCard } from './DetailCard'
import { OPTION_TAG_COLORS, OPTION_TAG_STYLE } from './optionTagStyles'
import { TagOverflowPopover } from './TagOverflowPopover'
import { BindingHashValue } from './PointIdentity'

type MatchMode = 'fuzzy' | 'exact'

// 点位 ID 规范：<linkId>_<coa>_<ioa>，linkId 为 h+base36，后两段为十进制。
const POINT_ID_PATTERN = /^h[0-9a-z]+_\d+_\d+$/i

function looksLikePointID(value: string): boolean {
  return POINT_ID_PATTERN.test(value.trim())
}

interface PointSelectProps {
  settings: Settings
  stationId?: string
  /** 允许场站为空时加载全部点位（筛选条件相互独立场景使用）。 */
  allowAll?: boolean
  /** 链路技术标识多选：只返回属于这些链路的点位。 */
  linkIds?: string[]
  deviceIds?: string[]
  businessType?: string
  /** 点位类型多选过滤；为空表示全部类型。 */
  pointTypes?: PointType[]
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
  const detailCard = useDetailCard()
  const [points, setPoints] = useState<PointMappingItem[]>([])
  const [loading, setLoading] = useState(false)
  const [searchKeyword, setSearchKeyword] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [matchMode, setMatchMode] = useState<MatchMode>('fuzzy')
  const [nextPageToken, setNextPageToken] = useState('')
  const [hasMore, setHasMore] = useState(false)
  const requestSeq = useRef(0)
  const loadingRef = useRef(false)

  const allowAll = props.allowAll === true

  async function loadPoints(station: string, keyword: string = '', token: string = '', append: boolean = false, mode: MatchMode = matchMode) {
    const seq = ++requestSeq.current
    if (!station && !allowAll) {
      loadingRef.current = false
      setPoints([])
      setHasMore(false)
      setNextPageToken('')
      setLoading(false)
      return
    }
    const trimmed = keyword.trim()
    const exact = mode === 'exact'
    // 精确模式下只接受完整点位 ID，输入前缀时不请求后端（pointIds 会做格式校验）。
    if (exact && trimmed && !looksLikePointID(trimmed)) {
      loadingRef.current = false
      setPoints([])
      setHasMore(false)
      setNextPageToken('')
      setLoading(false)
      return
    }
    loadingRef.current = true
    setLoading(true)
    try {
      const res = await invoke<{ items?: PointMappingItem[]; nextPageToken?: string }>(
        props.settings,
        'iecscope.listPointsByCursor',
        {
          stationId: station || undefined,
          linkIds: props.linkIds && props.linkIds.length > 0 ? props.linkIds : undefined,
          deviceIds: props.deviceIds && props.deviceIds.length > 0 ? props.deviceIds : undefined,
          businessType: props.businessType || undefined,
          pointTypes: props.pointTypes && props.pointTypes.length > 0 ? props.pointTypes : undefined,
          keyword: !exact && trimmed ? trimmed : undefined,
          pointIds: exact && trimmed ? [trimmed] : undefined,
          pageSize: 50,
          pageToken: token || undefined,
        }
      )
      if (seq !== requestSeq.current) return
      const nextItems = res.items ?? []
      const nextToken = res.nextPageToken ?? ''
      setPoints((prev) => (append ? [...prev, ...nextItems] : nextItems))
      setNextPageToken(nextToken)
      setHasMore(Boolean(nextToken))
      setSearchKeyword(trimmed)
    } catch (error) {
      if (seq !== requestSeq.current) return
      message.error('加载点位失败')
    } finally {
      if (seq === requestSeq.current) {
        loadingRef.current = false
        setLoading(false)
      }
    }
  }

  function handleSearch(value: string) {
    setSearchInput(value)
    if (props.stationId || allowAll) {
      void loadPoints(props.stationId || '', value, '', false)
    }
  }

  function switchMatchMode(mode: MatchMode) {
    setMatchMode(mode)
    if (props.stationId || allowAll) {
      void loadPoints(props.stationId || '', searchInput, '', false, mode)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && !loadingRef.current && (props.stationId || allowAll)) {
      void loadPoints(props.stationId || '', searchKeyword, nextPageToken, true, matchMode)
    }
  }

  // 数组 props 放进依赖会因每次渲染的新引用导致重复请求，这里用拼接后的字符串做稳定依赖。
  const linkIdsKey = (props.linkIds ?? []).join(',')
  const pointTypesKey = (props.pointTypes ?? []).join(',')
  const deviceIdsKey = (props.deviceIds ?? []).join(',')
  useEffect(() => {
    if (props.stationId || allowAll) {
      void loadPoints(props.stationId || '', '', '', false)
    } else {
      requestSeq.current++
      loadingRef.current = false
      setPoints([])
      setSearchKeyword('')
      setSearchInput('')
      setNextPageToken('')
      setHasMore(false)
      setLoading(false)
    }
  }, [props.stationId, linkIdsKey, deviceIdsKey, props.businessType, pointTypesKey, allowAll])

  // tags 模式允许手动输入完整点位 ID；搜索关键字不能作为点位值写入，
  // 否则筛选条件里会出现 "2001" 这类非法标签。
  function handleChange(value: string | string[]) {
    if (!props.onChange) return
    if (props.mode !== 'tags') {
      props.onChange(value)
      return
    }
    const list = (Array.isArray(value) ? value : [value]).filter(
      (item) => points.some((p) => p.pointId === item) || looksLikePointID(item)
    )
    props.onChange(list)
  }

  const selectedValues = Array.isArray(props.value) ? props.value : props.value ? [props.value] : []
  const pointLabel = (value: string | number) => {
    const point = points.find((item) => item.pointId === String(value))
    return point?.pointName || String(value)
  }

  return (
    <>
      <Select
        mode={props.mode}
        placeholder={props.placeholder || '选择点位'}
        value={props.value || undefined}
        onChange={handleChange}
        style={props.style || { width: 300 }}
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
            getLabel={pointLabel}
            onChange={(values) => handleChange(values.map(String))}
          />
        )}
        maxCount={props.maxCount}
        notFoundContent={
          matchMode === 'exact' && searchInput && !looksLikePointID(searchInput)
            ? '精确模式请输入完整点位ID'
            : undefined
        }
        popupRender={(menu) => (
          <div>
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 12,
                padding: '4px 8px 8px',
                marginBottom: 4,
                borderBottom: '1px solid var(--border)',
              }}
            >
              <span style={{ fontSize: 12, color: 'var(--text-3)' }}>点位匹配</span>
              <Segmented
                size="small"
                value={matchMode}
                options={[
                  { label: '模糊', value: 'fuzzy' },
                  { label: '精确', value: 'exact' },
                ]}
                onChange={(value) => switchMatchMode(value as MatchMode)}
              />
            </div>
            {menu}
          </div>
        )}
        options={points.map((p) => ({
          value: p.pointId,
          // 选中后的标签保持紧凑；完整信息由 optionRender 与详情浮层展示。
          label: p.pointName || p.pointId,
          point: p,
        }))}
        optionRender={(option) => {
          const p = (option.data as { point?: PointMappingItem }).point
          if (!p) {
            return <div>{String(option.value ?? '')}</div>
          }
          return (
            <div
              onMouseEnter={(event) => {
                detailCard.show({
                  rect: event.currentTarget.getBoundingClientRect(),
                  content: (
                    <div>
                      <div><strong>点位ID：</strong><CopyableDetailValue text={p.pointId} label="点位ID" /></div>
                      {p.bindingHash ? (
                        <div><strong>绑定指纹：</strong><BindingHashValue value={p.bindingHash} /></div>
                      ) : null}
                      <div><strong>点位名称：</strong>{p.pointName || '-'}</div>
                      <div><strong>所属站点：</strong>{p.stationId}</div>
                      <div><strong>所属链路：</strong>{p.linkKey}</div>
                      <div><strong>设备ID：</strong>{displayUnassigned(p.deviceId)}</div>
                      <div><strong>设备名称：</strong>{displayUnassigned(p.deviceName)}</div>
                      <div><strong>业务类型：</strong>{businessTypeLabel(p.businessType)}</div>
                      <div><strong>点位类型：</strong>{p.pointType ? pointTypeLabel(p.pointType) : '-'}</div>
                    </div>
                  ),
                })
              }}
              onMouseLeave={detailCard.scheduleHide}
              style={{
                display: 'flex',
                flexDirection: 'column',
                gap: '2px',
                overflow: 'hidden',
                textOverflow: 'ellipsis',
                whiteSpace: 'nowrap',
              }}
            >
                <div
                  style={{
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                >
                  {p.pointId}
                </div>
                {p.pointName ? (
                  <div
                    title={p.pointName}
                    style={{
                      fontSize: 12,
                      lineHeight: '18px',
                      color: 'var(--text-2)',
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {p.pointName}
                  </div>
                ) : null}
                {p.bindingHash ? (
                  <div
                    style={{
                      fontFamily: 'var(--mono)',
                      fontSize: 11,
                      lineHeight: '16px',
                      color: 'var(--text-3)',
                      whiteSpace: 'normal',
                      wordBreak: 'break-all',
                    }}
                  >
                    绑定指纹：{p.bindingHash}
                  </div>
                ) : null}
                <div style={{ display: 'flex', gap: '4px', flexWrap: 'wrap' }}>
                  {p.stationId ? (
                    <Tag color={OPTION_TAG_COLORS.station} style={OPTION_TAG_STYLE}>
                      {p.stationId}
                    </Tag>
                  ) : null}
                  {p.linkKey ? (
                    <Tag color={OPTION_TAG_COLORS.link} style={OPTION_TAG_STYLE}>
                      {p.linkKey}
                    </Tag>
                  ) : null}
                  {p.pointType ? (
                    <Tag color={pointTypeColor(p.pointType)} style={OPTION_TAG_STYLE}>
                      {pointTypeLabel(p.pointType)}
                    </Tag>
                  ) : null}
                </div>
              </div>
          )
        }}
      />
      <DetailCard state={detailCard.state} onMouseEnter={detailCard.cancelHide} onMouseLeave={detailCard.scheduleHide} />
    </>
  )
}
