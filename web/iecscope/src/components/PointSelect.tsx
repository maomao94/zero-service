import { Select, Segmented, message } from 'antd'
import { useState, useEffect } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { displayUnassigned } from '../lib/format'
import type { PointMappingItem, PointType } from '../types'
import { pointTypeColor, pointTypeLabel } from '../types'
import { useBusinessTypes } from '../hooks/useBusinessTypes'
import { DetailCard, useDetailCard } from './DetailCard'
import { TagOverflowPopover } from './TagOverflowPopover'

type MatchMode = 'fuzzy' | 'exact'

// 点位 ID 规范：<linkId>_<coa>_<ioa>，linkId 为 h+base36，后两段为十进制。
const POINT_ID_PATTERN = /^h[0-9a-z]+_\d+_\d+$/i

function looksLikePointID(value: string): boolean {
  return POINT_ID_PATTERN.test(value.trim())
}

interface PointSelectProps {
  settings: Settings
  stationId?: string
  /** 装置（链路）技术标识多选：只返回属于这些装置的点位。 */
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
  const [pageNum, setPageNum] = useState(1)
  const [hasMore, setHasMore] = useState(false)

  async function loadPoints(station: string, keyword: string = '', page: number = 1, append: boolean = false, mode: MatchMode = matchMode) {
    if (!station) {
      setPoints([])
      return
    }
    const trimmed = keyword.trim()
    const exact = mode === 'exact'
    // 精确模式下只接受完整点位 ID，输入前缀时不请求后端（pointIds 会做格式校验）。
    if (exact && trimmed && !looksLikePointID(trimmed)) {
      setPoints([])
      setHasMore(false)
      setPageNum(1)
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
          pointTypes: props.pointTypes && props.pointTypes.length > 0 ? props.pointTypes : undefined,
          keyword: !exact && trimmed ? trimmed : undefined,
          pointIds: exact && trimmed ? [trimmed] : undefined,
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
      setSearchKeyword(trimmed)
    } catch (error) {
      message.error('加载点位失败')
    } finally {
      setLoading(false)
    }
  }

  function handleSearch(value: string) {
    setSearchInput(value)
    if (props.stationId) {
      void loadPoints(props.stationId, value, 1, false)
    }
  }

  function switchMatchMode(mode: MatchMode) {
    setMatchMode(mode)
    if (props.stationId) {
      void loadPoints(props.stationId, searchInput, 1, false, mode)
    }
  }

  function handleScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && hasMore && !loading && props.stationId) {
      void loadPoints(props.stationId, searchKeyword, pageNum + 1, true)
    }
  }

  // 数组 props 放进依赖会因每次渲染的新引用导致重复请求，这里用拼接后的字符串做稳定依赖。
  const linkIdsKey = (props.linkIds ?? []).join(',')
  const pointTypesKey = (props.pointTypes ?? []).join(',')
  useEffect(() => {
    if (props.stationId) {
      void loadPoints(props.stationId, '', 1, false)
    } else {
      setPoints([])
      setSearchKeyword('')
      setSearchInput('')
      setPageNum(1)
      setHasMore(false)
    }
  }, [props.stationId, linkIdsKey, props.deviceIds, props.businessType, pointTypesKey])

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
        disabled={props.disabled || !props.stationId}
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
                borderBottom: '1px solid rgba(5, 5, 5, 0.06)',
              }}
            >
              <span style={{ fontSize: 12, color: '#999' }}>点位匹配</span>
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
              style={{ display: 'flex', flexDirection: 'column', gap: 2, padding: '2px 0', minWidth: 0 }}
              onMouseEnter={(event) => {
                detailCard.show({
                  rect: event.currentTarget.getBoundingClientRect(),
                  copyText: p.pointId,
                  copyLabel: '点位ID',
                  content: (
                    <div>
                      <div><strong>点位ID：</strong>{p.pointId}</div>
                      <div><strong>点位名称：</strong>{p.pointName || '-'}</div>
                      <div><strong>所属站点：</strong>{p.stationId}</div>
                      <div><strong>所属装置：</strong>{p.linkKey}</div>
                      <div><strong>设备ID：</strong>{displayUnassigned(p.deviceId)}</div>
                      <div><strong>设备名称：</strong>{displayUnassigned(p.deviceName)}</div>
                      <div><strong>业务类型：</strong>{businessTypeLabel(p.businessType)}</div>
                      <div><strong>点位类型：</strong>{p.pointType ? pointTypeLabel(p.pointType) : '-'}</div>
                    </div>
                  ),
                })
              }}
              onMouseLeave={detailCard.scheduleHide}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 6, minWidth: 0 }}>
                <span
                  style={{
                    width: 7,
                    height: 7,
                    borderRadius: '50%',
                    flexShrink: 0,
                    background: p.pointType ? pointTypeColor(p.pointType) : '#bfbfbf',
                  }}
                />
                <span
                  style={{
                    fontSize: 13,
                    fontWeight: 600,
                    lineHeight: '18px',
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                >
                  {p.pointId}
                </span>
              </div>
              {p.pointName ? (
                <div
                  title={p.pointName}
                  style={{
                    fontSize: 12,
                    lineHeight: '18px',
                    color: '#595959',
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                >
                  <span style={{ color: '#ad6800', fontWeight: 500 }}>点位名称：</span>
                  {p.pointName}
                </div>
              ) : null}
              <div
                style={{
                  display: 'flex',
                  flexWrap: 'wrap',
                  gap: '2px 12px',
                  fontSize: 11,
                  lineHeight: '16px',
                }}
              >
                <span style={{ color: '#722ed1' }}>
                  站点：<span style={{ color: '#595959' }}>{p.stationId}</span>
                </span>
                <span style={{ color: '#1677ff' }}>
                  装置：<span style={{ color: '#595959' }}>{p.linkKey}</span>
                </span>
                {p.pointType ? (
                  <span style={{ color: pointTypeColor(p.pointType) }}>
                    点位类型：{pointTypeLabel(p.pointType)}
                  </span>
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
