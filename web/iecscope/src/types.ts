export interface StationItem {
  stationId: string
  linkCount: number
  pointCount: number
  activePointCount: number
  dataCount: number
  firstTs: string
  lastTs: string
}

export interface LinkItem {
  linkId: string
  stationId: string
  pointCount: number
  activePointCount: number
  dataCount: number
  firstTs: string
  lastTs: string
}

export interface PointItem {
  pointId: string
  stationId: string
  linkId: string
  pointType: number
  valueType: number
}

export interface PointRecord {
  ts: string
  pointId: string
  stationId: string
  linkId: string
  deviceId: string
  value: number
  valueType: number
  qds: number
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  asdu: string
  asduTypeId: number
  bodyTime: string
  bodyRaw?: string
  pointType: number
}

export interface LatestItem {
  point: PointItem
  found: boolean
  record?: PointRecord
}

export interface SeriesPoint {
  ts: string
  value: number
  valueType: number
}

export interface TypeStat {
  pointType: number
  pointCount: number
  activePointCount: number
  dataCount: number
  firstTs: string
  lastTs: string
}

export interface PointStat {
  pointId: string
  stationId: string
  linkId: string
  deviceId: string
  pointType: number
  dataCount: number
  invalidCount: number
  firstTs: string
  lastTs: string
  found: boolean
  lastValue: number
  lastValueType: number
}

export interface ConsumptionSample {
  ts: string
  stationId: string
  linkId: string
  pointId: string
  consumption: number
  sampleCount: number
  pointCount: number
  counterReset: boolean
}

export interface AnalogSample {
  ts: string
  stationId: string
  linkId: string
  pointId: string
  avg: number
  max: number
  min: number
  sampleCount: number
  pointCount: number
}

export interface RawColumn {
  name: string
  type: number
  typeName: string
}

export interface RawRow {
  values: string[]
}

export interface RawResult {
  columns: RawColumn[]
  rows: RawRow[]
  truncated: boolean
  elapsedMs: number
}

export interface DictionaryItem {
  code: string
  name: string
  nameZh: string
  description: string
  value: number
  parent: string
}

export interface DictionaryCategory {
  code: string
  name: string
  items: DictionaryItem[]
}

export interface TableColumn {
  name: string
  kind: string
}

export interface TableSchema {
  stable: string
  columns: TableColumn[]
  tags: TableColumn[]
}

export const POINT_TYPES: Array<{ value: number; label: string; short: string }> = [
  { value: 0, label: '单点遥信', short: 'YX' },
  { value: 1, label: '双点遥信', short: 'YX2' },
  { value: 2, label: '标度化遥测', short: 'YC' },
  { value: 3, label: '归一化遥测', short: 'YC' },
  { value: 4, label: '步位置', short: 'STEP' },
  { value: 5, label: '32 位状态', short: 'BIT32' },
  { value: 6, label: '短浮点遥测', short: 'YCF' },
  { value: 7, label: '累计量', short: 'KWH' },
  { value: 8, label: '继电保护事件', short: 'EVT' },
  { value: 9, label: '成组启动事件', short: 'EVT' },
  { value: 10, label: '成组输出电路', short: 'OCI' },
  { value: 11, label: '成组单点', short: 'SCD' },
  { value: 20, label: '未知类型', short: 'UNK' },
]

export function pointTypeLabel(value: number | undefined) {
  return POINT_TYPES.find((item) => item.value === (value ?? 0))?.label ?? `类型 ${value}`
}

export function pointTypeShort(value: number | undefined) {
  return POINT_TYPES.find((item) => item.value === (value ?? 0))?.short ?? String(value)
}
