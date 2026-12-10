import { useState } from 'react'
import { Filter, X } from 'lucide-react'
import { PointType, POINT_TYPE_LABELS } from '../types'

export interface FilterValues {
  stationId?: string
  linkId?: string
  pointTypes?: PointType[]
  deviceId?: string
  businessTypes?: string[]
  startTime?: string
  endTime?: string
  activeWindow?: string
}

interface FilterPanelProps {
  values: FilterValues
  onChange: (values: FilterValues) => void
  onApply: () => void
  onReset: () => void
  fields?: Array<
    | 'stationId'
    | 'linkId'
    | 'pointTypes'
    | 'deviceId'
    | 'businessTypes'
    | 'timeRange'
    | 'activeWindow'
  >
  businessTypeOptions?: Array<{ code: string; name: string }>
}

export function FilterPanel({
  values,
  onChange,
  onApply,
  onReset,
  fields = ['stationId', 'linkId', 'pointTypes', 'timeRange'],
  businessTypeOptions = [],
}: FilterPanelProps) {
  const [expanded, setExpanded] = useState(false)

  const hasActiveFilters =
    values.stationId ||
    values.linkId ||
    (values.pointTypes && values.pointTypes.length > 0) ||
    values.deviceId ||
    (values.businessTypes && values.businessTypes.length > 0) ||
    values.startTime ||
    values.endTime

  const update = (patch: Partial<FilterValues>) => {
    onChange({ ...values, ...patch })
  }

  const availablePointTypes = Object.entries(POINT_TYPE_LABELS).map(([value, { label }]) => ({
    value: Number(value) as PointType,
    label,
  }))

  return (
    <div className="card">
      <div className="card-head">
        <h2>
          <Filter size={14} style={{ display: 'inline', marginRight: '6px', verticalAlign: 'middle' }} />
          筛选条件
        </h2>
        <div className="card-actions">
          {hasActiveFilters && (
            <button type="button" className="button ghost small" onClick={onReset}>
              <X size={12} />
              清空
            </button>
          )}
          <button
            type="button"
            className="button ghost small"
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? '收起' : '展开'}
          </button>
        </div>
      </div>

      {expanded && (
        <>
          <div className="filters">
            {fields.includes('stationId') && (
              <label className="field">
                <span className="field-label">站点 ID</span>
                <input
                  type="text"
                  className="text-input"
                  placeholder="可选，留空查全部"
                  value={values.stationId || ''}
                  onChange={(e) => update({ stationId: e.target.value.trim() })}
                />
              </label>
            )}

            {fields.includes('linkId') && (
              <label className="field">
                <span className="field-label">装置 ID</span>
                <input
                  type="text"
                  className="text-input"
                  placeholder="可选，留空查全部"
                  value={values.linkId || ''}
                  onChange={(e) => update({ linkId: e.target.value.trim() })}
                />
              </label>
            )}

            {fields.includes('deviceId') && (
              <label className="field">
                <span className="field-label">设备 ID</span>
                <input
                  type="text"
                  className="text-input"
                  placeholder="可选，留空查全部"
                  value={values.deviceId || ''}
                  onChange={(e) => update({ deviceId: e.target.value.trim() })}
                />
              </label>
            )}

            {fields.includes('pointTypes') && (
              <label className="field">
                <span className="field-label">点位类型</span>
                <select
                  className="text-input"
                  multiple
                  size={3}
                  value={values.pointTypes?.map(String) || []}
                  onChange={(e) => {
                    const selected = Array.from(e.target.selectedOptions).map((opt) =>
                      Number(opt.value)
                    ) as PointType[]
                    update({ pointTypes: selected.length > 0 ? selected : undefined })
                  }}
                  style={{ minHeight: '80px' }}
                >
                  {availablePointTypes.map(({ value, label }) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
                <span className="field-hint">按住 Ctrl/Cmd 多选</span>
              </label>
            )}

            {fields.includes('businessTypes') && businessTypeOptions.length > 0 && (
              <label className="field">
                <span className="field-label">业务类型</span>
                <select
                  className="text-input"
                  multiple
                  size={3}
                  value={values.businessTypes || []}
                  onChange={(e) => {
                    const selected = Array.from(e.target.selectedOptions).map((opt) => opt.value)
                    update({ businessTypes: selected.length > 0 ? selected : undefined })
                  }}
                  style={{ minHeight: '80px' }}
                >
                  {businessTypeOptions.map(({ code, name }) => (
                    <option key={code} value={code}>
                      {name}
                    </option>
                  ))}
                </select>
                <span className="field-hint">按住 Ctrl/Cmd 多选</span>
              </label>
            )}

            {fields.includes('timeRange') && (
              <>
                <label className="field">
                  <span className="field-label">开始时间</span>
                  <input
                    type="datetime-local"
                    className="text-input"
                    value={values.startTime || ''}
                    onChange={(e) => update({ startTime: e.target.value })}
                  />
                </label>

                <label className="field">
                  <span className="field-label">结束时间</span>
                  <input
                    type="datetime-local"
                    className="text-input"
                    value={values.endTime || ''}
                    onChange={(e) => update({ endTime: e.target.value })}
                  />
                </label>
              </>
            )}

            {fields.includes('activeWindow') && (
              <label className="field">
                <span className="field-label">活跃窗口</span>
                <input
                  type="text"
                  className="text-input"
                  placeholder="如 5m, 1h, 24h"
                  value={values.activeWindow || ''}
                  onChange={(e) => update({ activeWindow: e.target.value.trim() })}
                />
                <span className="field-hint">Go duration 格式</span>
              </label>
            )}
          </div>

          <div className="form-actions">
            <button type="button" className="button primary" onClick={onApply}>
              应用筛选
            </button>
            {hasActiveFilters && (
              <button type="button" className="button ghost" onClick={onReset}>
                清空筛选
              </button>
            )}
          </div>
        </>
      )}
    </div>
  )
}
