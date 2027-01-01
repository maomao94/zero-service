import { Col, Input, Select } from 'antd'
import { PointType, alarmTypeOptions, pointTypeLabel } from '../types'
import { FilterField, FILTER_COL } from './FilterField'

export interface AlarmCriteria {
  pointType?: PointType
  alarmType?: string
  ruleCode?: string
}

const types = [PointType.SINGLE_POINT, PointType.DOUBLE_POINT, PointType.MEASURED_FLOAT]

export function alarmPointTypes(value: AlarmCriteria) {
  return value.pointType ? [value.pointType] : types
}

export function AlarmFilters({ value, onChange, onPointTypeChange, compact }: {
  value: AlarmCriteria
  onChange: (value: AlarmCriteria) => void
  onPointTypeChange: () => void
  compact?: boolean
}) {
  const col = compact ? { xs: 24, sm: 12, lg: 8 } : FILTER_COL
  return <>
    <Col {...col}>
      <FilterField label="点位类型">
        <Select style={{ width: '100%' }} allowClear placeholder="全部" value={value.pointType}
          options={types.map(type => ({ value: type, label: pointTypeLabel(type) }))}
          onChange={pointType => {
            onChange({ ...value, pointType })
            onPointTypeChange()
          }} />
      </FilterField>
    </Col>
    <Col {...col}>
      <FilterField label="告警类型">
        <Select style={{ width: '100%' }} value={value.alarmType ?? ''} options={alarmTypeOptions}
          onChange={alarmType => onChange({ ...value, alarmType: alarmType || undefined })} />
      </FilterField>
    </Col>
    <Col {...col}>
      <FilterField label="规则编码">
        <Input allowClear maxLength={64} placeholder="例如 humidity_high" value={value.ruleCode ?? ''}
          onChange={event => onChange({ ...value, ruleCode: event.target.value.trim() || undefined })} />
      </FilterField>
    </Col>
  </>
}
