// ========================================
// 枚举类型
// ========================================

export enum PointType {
  SINGLE_POINT = 0,
  DOUBLE_POINT = 1,
  MEASURED_SCALED = 2,
  MEASURED_NORMAL = 3,
  STEP_POSITION = 4,
  BIT_STRING32 = 5,
  MEASURED_FLOAT = 6,
  COUNTER = 7,
  PROTECTION_EVENT = 8,
  PACKED_START_EVENT = 9,
  PACKED_OUTPUT_CIRCUIT = 10,
  PACKED_SINGLE_POINT = 11,
  UNKNOWN = 20,
}

export enum PointValueType {
  UNSPECIFIED = 0,
  BOOL = 1,
  INT = 2,
  FLOAT = 3,
}

export enum AggregateFunc {
  UNSPECIFIED = 0,
  AVG = 1,
  MAX = 2,
  MIN = 3,
  FIRST = 4,
  LAST = 5,
  SUM = 6,
  COUNT = 7,
}

export enum PointStatsOrder {
  UNSPECIFIED = 0,
  DATA_COUNT_DESC = 1,
  LAST_TS_ASC = 2,
  LAST_TS_DESC = 3,
}

export enum EnergyGroup {
  UNSPECIFIED = 0,
  NONE = 1,
  STATION = 2,
  LINK = 3,
  POINT = 4,
  DEVICE = 5,
}

export enum TimeGranularity {
  UNSPECIFIED = 0,
  HOUR = 1,
  DAY = 2,
  MONTH = 3,
  YEAR = 4,
}

export enum RawColumnType {
  UNSPECIFIED = 0,
  BOOL = 1,
  TINYINT = 2,
  SMALLINT = 3,
  INT = 4,
  BIGINT = 5,
  UTINYINT = 6,
  USMALLINT = 7,
  UINT = 8,
  UBIGINT = 9,
  FLOAT = 10,
  DOUBLE = 11,
  BINARY = 12,
  VARBINARY = 13,
  VARCHAR = 14,
  NCHAR = 15,
  JSON = 16,
  TIMESTAMP = 17,
  GEOMETRY = 18,
  DECIMAL = 19,
}

// ========================================
// 通用过滤与参数
// ========================================

export interface Scope {
  stationId?: string
  linkId?: string
  pointIds?: string[]
  deviceIds?: string[]
  businessTypes?: string[]
}

export interface Downsample {
  interval: string
  func: AggregateFunc
}

// ========================================
// 站点与装置
// ========================================

export interface StationItem {
  stationId: string
  linkCount: number
  pointCount: number
}

export interface LinkItem {
  linkKey: string
  stationId: string
  pointCount: number
  linkId: string
}

// ========================================
// 点位
// ========================================

export interface PointItem {
  pointId: string
  stationId: string
  linkId: string
  pointType: PointType
  valueType: PointValueType
  coa: number
  ioa: number
  deviceId: string
  deviceName: string
  businessType: string
}

// PointMappingItem 点位管理行（关系库映射，不含时序最新值）。
export interface PointMappingItem {
  id: string
  createTime: string
  updateTime: string
  createUser: string
  updateUser: string
  deptCode: string
  stationId: string
  linkKey: string
  linkId: string
  host: string
  port: number
  pointId: string
  coa: number
  ioa: number
  deviceId: string
  deviceName: string
  businessType: string
  enablePush: number
  description: string
  ext1?: string
  ext2?: string
  ext3?: string
  ext4?: string
  ext5?: string
}

export interface PointRecord {
  ts: string
  pointId: string
  stationId: string
  linkId: string
  deviceId: string
  coa: number
  ioa: number
  cot: number
  value: number
  valueType: PointValueType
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
  pointType: PointType
  deviceName: string
  businessType: string
}

export interface LatestItem {
  point: PointItem
  record?: PointRecord
}

// ========================================
// 时间序列
// ========================================

export interface SeriesPoint {
  ts: string
  value: number
  valueType: PointValueType
}

// ========================================
// 统计数据
// ========================================

export interface TypeStat {
  pointType: PointType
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
  pointType: PointType
  dataCount: number
  invalidCount: number
  firstTs: string
  lastTs: string
  lastValue: number
  lastValueType: PointValueType
  deviceName: string
  businessType: string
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
  deviceId: string
  deviceName: string
  businessType: string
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
  deviceId: string
  deviceName: string
  businessType: string
}

export interface CountSample {
  ts: string
  stationId: string
  linkId: string
  pointId: string
  deviceId: string
  deviceName: string
  count: number
  bucket: string
}

// ========================================
// SQL 查询
// ========================================

export interface RawColumn {
  name: string
  type: RawColumnType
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

// ========================================
// 字典与元数据
// ========================================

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

export interface BusinessTypeItem {
  code: string
  name: string
  sort: number
  enabled: boolean
}

export interface DeviceItem {
  id: string
  createTime: string
  updateTime: string
  deptCode: string
  stationId: string
  deviceId: string
  deviceName: string
  pointCount: number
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

// ========================================
// 请求参数
// ========================================

export interface ListStationsReq {
  stationId?: string
}

export interface ListLinksReq {
  stationId?: string
  linkKey?: string
}

export interface ListPointsReq {
  stationId?: string
  linkKey?: string
  deviceId?: string
  businessType?: string
  keyword?: string
  pageSize?: number
  pageNum?: number
}

export interface QueryLatestReq {
  scope?: Scope
  pointType?: PointType
  pageSize?: number
  pageToken?: string
  includeBodyRaw?: boolean
}

export interface QuerySeriesReq {
  pointId: string
  startTime?: string
  endTime?: string
  pageSize?: number
  pageToken?: string
  desc?: boolean
  downsample?: Downsample
}

export interface QueryRecordsReq {
  pointId: string
  startTime?: string
  endTime?: string
  pageSize?: number
  pageToken?: string
  desc?: boolean
  includeBodyRaw?: boolean
}

export interface QueryTypeStatsReq {
  scope?: Scope
  pointTypes?: PointType[]
  startTime?: string
  endTime?: string
  activeWindow?: string
}

export interface QueryPointStatsReq {
  scope?: Scope
  pointType?: PointType
  startTime?: string
  endTime?: string
  lastTsBefore?: string
  order?: PointStatsOrder
  pageSize?: number
  pageToken?: string
}

export interface QueryConsumptionReq {
  scope?: Scope
  startTime: string
  endTime: string
  interval: string
  groupBy?: EnergyGroup
  pageSize?: number
  pageToken?: string
}

export interface QueryPointConsumptionReq {
  scope?: Scope
  startTime: string
  endTime: string
  interval: string
  pageSize?: number
  pageToken?: string
}

export interface QueryAnalogStatsReq {
  scope?: Scope
  pointType?: PointType
  startTime: string
  endTime: string
  interval: string
  groupBy?: EnergyGroup
  pageSize?: number
  pageToken?: string
}

export interface QueryPointAnalogStatsReq {
  scope?: Scope
  pointType?: PointType
  startTime: string
  endTime: string
  interval: string
  pageSize?: number
  pageToken?: string
}

export interface QueryCountStatsReq {
  scope?: Scope
  pointType?: PointType
  startTime: string
  endTime: string
  granularity: TimeGranularity
  groupBy?: EnergyGroup
  pageSize?: number
  pageToken?: string
}

export interface QueryRawReq {
  sql: string
  maxRows?: number
  timeoutMs?: number
}

export interface GetDataDictionaryReq {
  categoryCodes?: string[]
}

export interface ListBusinessTypesReq {
  includeDisabled?: boolean
}

export interface ListDevicesReq {
  stationId?: string
  linkIds?: string[]
  keyword?: string
  pageSize?: number
  pageNum?: number
  deptCode?: string
  pointIds?: string[]
}

export interface ListTablesReq {
  stable?: string
}

// ========================================
// 响应类型
// ========================================

export interface ListStationsRes {
  items: StationItem[]
}

export interface ListLinksRes {
  items: LinkItem[]
}

export interface ListPointsRes {
  items: PointMappingItem[]
  total: number
  pageNum: number
  pageSize: number
}

export interface QueryLatestRes {
  items: LatestItem[]
  nextPageToken: string
}

export interface QuerySeriesRes {
  pointId: string
  points: SeriesPoint[]
  nextPageToken: string
}

export interface QueryRecordsRes {
  records: PointRecord[]
  nextPageToken: string
}

export interface QueryTypeStatsRes {
  items: TypeStat[]
}

export interface QueryPointStatsRes {
  items: PointStat[]
  nextPageToken: string
}

export interface QueryConsumptionRes {
  samples: ConsumptionSample[]
  nextPageToken: string
}

export interface QueryAnalogStatsRes {
  samples: AnalogSample[]
  nextPageToken: string
}

export interface QueryCountStatsRes {
  samples: CountSample[]
  nextPageToken: string
}

export interface GetDataDictionaryRes {
  categories: DictionaryCategory[]
}

export interface ListBusinessTypesRes {
  items: BusinessTypeItem[]
}

export interface ListDevicesRes {
  items: DeviceItem[]
  total: number
  pageNum: number
  pageSize: number
}

export interface ListTablesRes {
  tables: TableSchema[]
}

// ========================================
// UI 辅助类型
// ========================================

export const POINT_TYPE_LABELS: Record<PointType, { label: string; short: string; color: string }> = {
  [PointType.SINGLE_POINT]: { label: '单点遥信', short: 'YX', color: '#3b82f6' },
  [PointType.DOUBLE_POINT]: { label: '双点遥信', short: 'YX2', color: '#6366f1' },
  [PointType.MEASURED_SCALED]: { label: '标度化遥测', short: 'YC', color: '#8b5cf6' },
  [PointType.MEASURED_NORMAL]: { label: '归一化遥测', short: 'YCN', color: '#a855f7' },
  [PointType.STEP_POSITION]: { label: '步位置', short: 'STEP', color: '#d946ef' },
  [PointType.BIT_STRING32]: { label: '32位状态', short: 'BIT32', color: '#ec4899' },
  [PointType.MEASURED_FLOAT]: { label: '短浮点遥测', short: 'YCF', color: '#f43f5e' },
  [PointType.COUNTER]: { label: '累计量', short: 'KWH', color: '#f59e0b' },
  [PointType.PROTECTION_EVENT]: { label: '继电保护事件', short: 'EVT', color: '#eab308' },
  [PointType.PACKED_START_EVENT]: { label: '成组启动事件', short: 'PEVT', color: '#84cc16' },
  [PointType.PACKED_OUTPUT_CIRCUIT]: { label: '成组输出电路', short: 'OCI', color: '#22c55e' },
  [PointType.PACKED_SINGLE_POINT]: { label: '成组单点', short: 'SCD', color: '#10b981' },
  [PointType.UNKNOWN]: { label: '未知类型', short: 'UNK', color: '#6b7280' },
}

// 兼容现有代码的 POINT_TYPES 数组
export const POINT_TYPES = Object.entries(POINT_TYPE_LABELS).map(([value, { label, short }]) => ({
  value: Number(value) as PointType,
  label,
  short,
}))

export const AGGREGATE_FUNC_LABELS: Record<AggregateFunc, string> = {
  [AggregateFunc.UNSPECIFIED]: '未指定',
  [AggregateFunc.AVG]: '平均值',
  [AggregateFunc.MAX]: '最大值',
  [AggregateFunc.MIN]: '最小值',
  [AggregateFunc.FIRST]: '首值',
  [AggregateFunc.LAST]: '末值',
  [AggregateFunc.SUM]: '求和',
  [AggregateFunc.COUNT]: '计数',
}

export const ENERGY_GROUP_LABELS: Record<EnergyGroup, string> = {
  [EnergyGroup.UNSPECIFIED]: '未指定',
  [EnergyGroup.NONE]: '整体汇总',
  [EnergyGroup.STATION]: '按站点',
  [EnergyGroup.LINK]: '按装置',
  [EnergyGroup.POINT]: '按点位',
  [EnergyGroup.DEVICE]: '按设备',
}

export const TIME_GRANULARITY_LABELS: Record<TimeGranularity, string> = {
  [TimeGranularity.UNSPECIFIED]: '未指定',
  [TimeGranularity.HOUR]: '小时',
  [TimeGranularity.DAY]: '天',
  [TimeGranularity.MONTH]: '月',
  [TimeGranularity.YEAR]: '年',
}

// proto JSON 返回的字符串枚举名 → 数字映射（后端用 protojson 序列化时 enum 为字符串）
const POINT_TYPE_FROM_STRING: Record<string, PointType> = {
  POINT_TYPE_SINGLE_POINT: PointType.SINGLE_POINT,
  POINT_TYPE_DOUBLE_POINT: PointType.DOUBLE_POINT,
  POINT_TYPE_MEASURED_SCALED: PointType.MEASURED_SCALED,
  POINT_TYPE_MEASURED_NORMAL: PointType.MEASURED_NORMAL,
  POINT_TYPE_STEP_POSITION: PointType.STEP_POSITION,
  POINT_TYPE_BIT_STRING32: PointType.BIT_STRING32,
  POINT_TYPE_MEASURED_FLOAT: PointType.MEASURED_FLOAT,
  POINT_TYPE_COUNTER: PointType.COUNTER,
  POINT_TYPE_PROTECTION_EVENT: PointType.PROTECTION_EVENT,
  POINT_TYPE_PACKED_START_EVENT: PointType.PACKED_START_EVENT,
  POINT_TYPE_PACKED_OUTPUT_CIRCUIT: PointType.PACKED_OUTPUT_CIRCUIT,
  POINT_TYPE_PACKED_SINGLE_POINT: PointType.PACKED_SINGLE_POINT,
  POINT_TYPE_UNKNOWN: PointType.UNKNOWN,
}

function resolvePointType(value: PointType | string | number | undefined): PointType | undefined {
  if (value === undefined || value === null) return undefined
  if (typeof value === 'string') {
    const mapped = POINT_TYPE_FROM_STRING[value]
    if (mapped !== undefined) return mapped
    const n = Number(value)
    return Number.isNaN(n) ? undefined : (n as PointType)
  }
  return value as PointType
}

export function pointTypeLabel(value?: PointType | string | number): string {
  const resolved = resolvePointType(value)
  if (resolved === undefined) return String(value ?? '未知')
  return POINT_TYPE_LABELS[resolved]?.label ?? `类型 ${resolved}`
}

export function pointTypeShort(value?: PointType | string | number): string {
  const resolved = resolvePointType(value)
  if (resolved === undefined) return 'UNK'
  return POINT_TYPE_LABELS[resolved]?.short ?? String(resolved)
}

export function pointTypeColor(value?: PointType | string | number): string {
  const resolved = resolvePointType(value)
  if (resolved === undefined) return '#6b7280'
  return POINT_TYPE_LABELS[resolved]?.color ?? '#6b7280'
}

export function valueTypeLabel(value?: PointValueType): string {
  switch (value) {
    case PointValueType.BOOL: return '布尔'
    case PointValueType.INT: return '整数'
    case PointValueType.FLOAT: return '浮点'
    default: return '未知'
  }
}

export function qualityLabel(_qds: number, ov: boolean, bl: boolean, sb: boolean, nt: boolean, iv: boolean): string {
  const flags: string[] = []
  if (iv) flags.push('无效')
  if (nt) flags.push('非当前')
  if (sb) flags.push('取代')
  if (bl) flags.push('闭锁')
  if (ov) flags.push('溢出')
  if (flags.length === 0) return '正常'
  return flags.join('·')
}

export function formatNumber(value: number, decimals = 2): string {
  if (!Number.isFinite(value)) return String(value)
  return value.toFixed(decimals)
}

export function formatCount(count: number): string {
  if (count >= 1_000_000) return `${(count / 1_000_000).toFixed(1)}M`
  if (count >= 1_000) return `${(count / 1_000).toFixed(1)}K`
  return String(count)
}

export function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`
  if (ms < 3_600_000) return `${Math.floor(ms / 60_000)}m ${Math.floor((ms % 60_000) / 1000)}s`
  return `${Math.floor(ms / 3_600_000)}h ${Math.floor((ms % 3_600_000) / 60_000)}m`
}
