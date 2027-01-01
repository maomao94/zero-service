// ========================================
// 枚举类型
// ========================================

// 与后端 iecscope.PointType / 消息体 pointType 同一套编号：
// 0 保留为 UNSPECIFIED 未指定，有效类型从 1 开始。
export enum PointType {
  SINGLE_POINT = 1,
  DOUBLE_POINT = 2,
  MEASURED_SCALED = 3,
  MEASURED_NORMAL = 4,
  STEP_POSITION = 5,
  BIT_STRING32 = 6,
  MEASURED_FLOAT = 7,
  COUNTER = 8,
  PROTECTION_EVENT = 9,
  PACKED_START_EVENT = 10,
  PACKED_OUTPUT_CIRCUIT = 11,
  PACKED_SINGLE_POINT = 12,
  UNKNOWN = 21,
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

// 导入中心台账类型，与后端数据库原值一致。
export enum LedgerType {
  UNSPECIFIED = '',
  DEVICE = 'device',
  POINT = 'point',
}

// 导入中心任务状态，与后端数据库状态原值一致。
export enum ImportTaskStatus {
  UNSPECIFIED = '',
  PENDING = 'pending',
  RUNNING = 'running',
  SUCCEEDED = 'succeeded',
  FAILED = 'failed',
  STOPPED = 'stopped',
}

// 下载中心导出格式，与后端数据库原值一致。
export enum LedgerExportFormat {
  UNSPECIFIED = '',
  XLSX = 'xlsx',
  CSV = 'csv',
}

// 下载中心任务状态，与后端数据库状态原值一致。
export enum ExportTaskStatus {
  UNSPECIFIED = '',
  PENDING = 'pending',
  RUNNING = 'running',
  SUCCEEDED = 'succeeded',
  FAILED = 'failed',
  EXPIRED = 'expired',
  STOPPED = 'stopped',
}

export interface ImportTaskItem {
  id: string
  createTime: string
  updateTime: string
  createUser: string
  ledgerType: LedgerType | string
  fileName: string
  status: ImportTaskStatus | string
  total: number | string
  created: number | string
  updated: number | string
  skipped: number | string
  ignored: number | string
  errorMessage: string
  errorFilePath: string
  sourceFilePath: string
  durationMs: number | string
  startTime: string
  finishTime: string
}

export interface CreateImportTaskRes {
  task: ImportTaskItem
}

export interface ListImportTasksRes {
  items: ImportTaskItem[]
  total: number | string
  pageNum: number | string
  pageSize: number | string
}

export interface StopImportTaskReq {
  id: string
}

export interface StopImportTaskRes {
  task: ImportTaskItem
}

export interface ExportTaskItem {
  id: string
  createTime: string
  updateTime: string
  createUser: string
  ledgerType: LedgerType | string
  format: LedgerExportFormat | string
  fileName: string
  status: ExportTaskStatus | string
  total: number | string
  exported: number | string
  fileSize: number | string
  errorMessage: string
  filePath: string
  durationMs: number | string
  startTime: string
  finishTime: string
  expiresAt: string
}

export interface CreateExportTaskRes {
  task: ExportTaskItem
}

export interface ListExportTasksRes {
  items: ExportTaskItem[]
  total: number | string
  pageNum: number | string
  pageSize: number | string
}

export interface StopExportTaskReq {
  id: string
}

export interface StopExportTaskRes {
  task: ExportTaskItem
}

// ========================================
// 通用过滤与参数
// ========================================

export interface Scope {
  stationId?: string
  /** 链路技术标识多选；单链路时传长度为 1 的数组。 */
  linkIds?: string[]
  pointIds?: string[]
  deviceIds?: string[]
  businessTypes?: string[]
  /** 绑定指纹多选过滤，精确匹配 tag_binding_hash。 */
  bindingHashes?: string[]
}

export interface Downsample {
  interval: string
  func: AggregateFunc
}

// ========================================
// 站点与链路
// ========================================

export interface StationItem {
  stationId: string
  linkCount: number
  pointCount: number
  /** 设备数量，来自关系库 iec_device */
  deviceCount: number
}

export interface StationDetail {
  stationId: string
  linkCount: number
  pointCount: number
  deviceCount: number
  /** 已绑定设备数：至少关联 1 个点位的设备数 */
  boundDeviceCount: number
  /** 未绑定设备数 */
  unboundDeviceCount: number
  /** 已绑定点位数 */
  boundPointCount: number
  /** 未绑定点位数 */
  unboundPointCount: number
  /** 已绑定业务类型的点位数 */
  businessTypeBoundPointCount: number
  /** 未绑定业务类型的点位数 */
  businessTypeUnboundPointCount: number
}

export interface LinkDetail {
  stationId: string
  linkKey: string
  linkId: string
  host: string
  port: number
  pointCount: number
  boundPointCount: number
  unboundPointCount: number
  /** 已绑定设备数：链路下点位关联的去重设备数 */
  deviceCount: number
  businessTypeBoundPointCount: number
  /** 未绑定业务类型的点位数 */
  businessTypeUnboundPointCount: number
}

export interface LinkItem {
  linkKey: string
  stationId: string
  pointCount: number
  linkId: string
  /** 从站 IP/域名，取该链路最近一次映射记录，仅用于展示 */
  host: string
  /** 从站端口，与 host 同源 */
  port: number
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
  pointName: string
  businessType: string
  bindingHash?: string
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
  pointId: string
  bindingHash?: string
  coa: number
  ioa: number
  deviceId: string
  deviceName: string
  deviceType?: string
  pointName: string
  businessType: string
  pointType: PointType
  enablePush: number
  description: string
  ext1?: string
  ext2?: string
  ext3?: string
  ext4?: string
  ext5?: string
}

// ========================================
// 点位信息体（oneof body 分支）
// ========================================

// 步位置值
export interface StepPosition {
  val: number
  hasTransient: boolean
}

// 累计量值
export interface BinaryCounterReading {
  counterReading: number
  seqNumber: number
  hasCarry: boolean
  isAdjusted: boolean
  isInvalid: boolean
}

// 单点遥信
export interface SinglePointInfo {
  ioa: number
  value: boolean
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 双点遥信
export interface DoublePointInfo {
  ioa: number
  value: number
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 标度化遥测
export interface MeasuredValueScaledInfo {
  ioa: number
  value: number
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 归一化遥测
export interface MeasuredValueNormalInfo {
  ioa: number
  value: number
  nva: number
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 步位置
export interface StepPositionInfo {
  ioa: number
  value: StepPosition
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 32位比特串
export interface BitString32Info {
  ioa: number
  value: number
  bsi: string
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 短浮点遥测
export interface MeasuredValueFloatInfo {
  ioa: number
  value: number
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  time: string
}

// 累计量
export interface BinaryCounterReadingInfo {
  ioa: number
  value: BinaryCounterReading
  time: string
}

// 继电保护事件
export interface EventOfProtectionEquipmentInfo {
  ioa: number
  event: number
  qdp: number
  qdpDesc: string
  ei: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  msec: number
  time: string
}

// 成组启动事件
export interface PackedStartEventsOfProtectionEquipmentInfo {
  ioa: number
  event: number
  gs: boolean
  sl1: boolean
  sl2: boolean
  sl3: boolean
  sie: boolean
  srd: boolean
  res1: boolean
  res2: boolean
  qdp: number
  qdpDesc: string
  ei: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  msec: number
  time: string
}

// 成组输出电路
export interface PackedOutputCircuitInfo {
  ioa: number
  oci: number
  gc: boolean
  cl1: boolean
  cl2: boolean
  cl3: boolean
  res1: boolean
  res2: boolean
  res3: boolean
  res4: boolean
  qdp: number
  qdpDesc: string
  ei: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  msec: number
  time: string
}

// 成组单点
export interface PackedSinglePointWithSCDInfo {
  ioa: number
  scd: number
  st: string
  cd: string
  qds: number
  qdsDesc: string
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
}

// PointRecord 点位记录：公共头 + oneof body
// body 只是 oneof 名字，JSON 中不存在，信息体直接以分支键挂在记录对象上
export interface PointRecord {
  // ==== 公共头字段 ====
  ts: string
  pointId: string
  stationId: string
  linkId: string
  deviceId: string
  coa: number
  ioa: number
  cot: number
  asdu: string
  asduTypeId: number
  bodyTime: string
  bodyRaw: string // 始终返回，包含派生字段
  pointType: PointType
  deviceName: string
  pointName: string
  businessType: string
  relationBindingHash?: string
  tsdbBindingHash?: string

  // ==== oneof body 分支（JSON 中只会出现其中一个）====
  singlePoint?: SinglePointInfo
  doublePoint?: DoublePointInfo
  measuredScaled?: MeasuredValueScaledInfo
  measuredNormal?: MeasuredValueNormalInfo
  stepPosition?: StepPositionInfo
  bitString32?: BitString32Info
  measuredFloat?: MeasuredValueFloatInfo
  counter?: BinaryCounterReadingInfo
  protectionEvent?: EventOfProtectionEquipmentInfo
  packedStartEvent?: PackedStartEventsOfProtectionEquipmentInfo
  packedOutputCircuit?: PackedOutputCircuitInfo
  packedSinglePoint?: PackedSinglePointWithSCDInfo
}

export interface LatestItem {
  point: PointItem
  // 时序库最新记录；字段缺失表示关系库存在点位但时序库暂无数据。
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
  firstTs: string
  lastTs: string
  lastValue: number
  lastValueType: PointValueType
  deviceName: string
  pointName: string
  businessType: string
  relationBindingHash?: string
  tsdbBindingHash?: string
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
  pointName: string
  businessType: string
  relationBindingHash?: string
  tsdbBindingHash?: string
}

export interface AnalogSample {
  ts: string
  stationId: string
  linkId: string
  pointId: string
  avg: number
  max: number
  min: number
  firstValue: number
  lastValue: number
  delta: number
  sampleCount: number
  pointCount: number
  deviceId: string
  deviceName: string
  pointName: string
  businessType: string
  relationBindingHash?: string
  tsdbBindingHash?: string
}

export interface CountSample {
  ts: string
  stationId: string
  linkId: string
  pointId: string
  deviceId: string
  deviceName: string
  pointName: string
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

export interface RawCell {
  value: string
  isNull: boolean
  truncated: boolean
}

export interface RawRow {
  cells: RawCell[]
}

export interface RawResult {
  queryId: string
  database: string
  columns: RawColumn[]
  rows: RawRow[]
  rowCount: number
  rowLimit: number
  truncated: boolean
  elapsedMs: number
  executedAt: string
  warnings: string[]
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
  /** 设备类型：业务自定义自由文本，空串表示未分类。 */
  deviceType: string
  pointCount: number
}

export interface TableColumn {
  name: string
  kind: string
  typeName: string
  comment: string
  isValue: boolean
}

export interface TableSummary {
  stable: string
  comment: string
  valueColumn: string
  columnCount: number
  tagCount: number
}

export interface TableDetail {
  database: string
  summary: TableSummary
  columns: TableColumn[]
  tags: TableColumn[]
  ddl: string
}

// ========================================
// 请求参数
// ========================================

export interface ListStationsReq {
  stationId?: string
  pageNum?: number
  pageSize?: number
}

export interface ListLinksReq {
  stationId?: string
  linkKey?: string
  pageNum?: number
  pageSize?: number
}

export interface GetStationDetailReq {
  /** 业务站点标识，必填 */
  stationId: string
}

export interface GetLinkDetailReq {
  /** 业务站点标识，必填 */
  stationId: string
  /** 链路业务键，与 linkId 至少传一个 */
  linkKey?: string
  /** 链路技术标识，与 linkKey 至少传一个 */
  linkId?: string
}

export interface ListPointsReq {
  stationId?: string
  /** 链路技术标识多选过滤；单链路时传长度为 1 的数组。 */
  linkIds?: string[]
  deviceIds?: string[]
  pointIds?: string[]
  deviceId?: string
  businessType?: string
  /** 点位类型多选过滤；为空表示全部类型。 */
  pointTypes?: PointType[]
  keyword?: string
  pageSize?: number
  pageNum?: number
}

export interface ListPointsByCursorReq {
  stationId?: string
  /** 链路技术标识多选过滤；单链路时传长度为 1 的数组。 */
  linkIds?: string[]
  deviceIds?: string[]
  pointIds?: string[]
  deviceId?: string
  businessType?: string
  /** 点位类型多选过滤；为空表示全部类型。 */
  pointTypes?: PointType[]
  keyword?: string
  pageSize?: number
  pageToken?: string
}

export interface QueryLatestReq {
  scope?: Scope
  pointType?: PointType
  pageSize?: number
  pageToken?: string
}

export interface QuerySeriesReq {
  pointType?: PointType
  pointId: string
  startTime?: string
  endTime?: string
  pageSize?: number
  pageToken?: string
  desc?: boolean
  downsample?: Downsample
  /** 绑定指纹多选过滤，最多 100 个；精确匹配 tag_binding_hash。 */
  bindingHashes?: string[]
}

// ValueRange 主值数值区间：上下界各自可选，未传表示该侧不限。
export interface ValueRange {
  minValue?: number
  /** 下界是否开区间：false=大于等于，true=严格大于。 */
  minExclusive?: boolean
  maxValue?: number
  /** 上界是否开区间：false=小于等于，true=严格小于。 */
  maxExclusive?: boolean
}

// ValueFilter 主值过滤：range / boolValue / doublePointValues 三者互斥。
// range 只对数值型点位生效；boolValue 只对单点遥信生效，不传表示全部，false 表示"否"；
// doublePointValues 只对双点遥信生效，空数组/不传表示全部，取值 0~3。
export interface ValueFilter {
  range?: ValueRange
  boolValue?: boolean
  doublePointValues?: number[]
}

export interface QueryRecordsReq {
  /** 点位类型，必填；决定超表、主值列与列集合。 */
  pointType: PointType
  /** 点位集合，最多 200 个；为空表示该类型下全部点位（必须带起止时间）。 */
  pointIds?: string[]
  startTime?: string
  endTime?: string
  pageSize?: number
  pageToken?: string
  desc?: boolean
  valueFilter?: ValueFilter
  /** 业务站点过滤，可选；按 tag_station 过滤，未选点位时可限定整类查询范围。 */
  stationId?: string
  /** 传送原因多选过滤，取值 0~47，空表示全部。 */
  cots?: number[]
  /** 链路技术标识多选过滤，最多 100 个。 */
  linkIds?: string[]
  /** 业务类型编码多选过滤，最多 50 个。 */
  businessTypes?: string[]
  /** 业务设备标识多选过滤，最多 100 个；按 tag_device_id 过滤。 */
  deviceIds?: string[]
  /** 绑定指纹多选过滤，最多 100 个；精确匹配 tag_binding_hash。 */
  bindingHashes?: string[]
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
  cellMaxChars?: number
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
  deviceIds?: string[]
  keyword?: string
  pageSize?: number
  pageNum?: number
  deptCode?: string
  pointIds?: string[]
  deviceType?: string
}

export interface ListDevicesByCursorReq {
  stationId?: string
  linkIds?: string[]
  deviceIds?: string[]
  keyword?: string
  pageSize?: number
  pageToken?: string
  deptCode?: string
  pointIds?: string[]
  deviceType?: string
}

export interface ListTablesReq {
  keyword?: string
}

export interface DescribeTableReq {
  stable: string
}

export interface DeletePointSubtableReq {
  stable: string
  pointId: string
}

export interface ClearPointSubtableReq {
  stable: string
  pointId: string
}

export interface ClearStableDataReq {
  stable: string
}


// ========================================
// 响应类型
// ========================================

export interface ListStationsRes {
  items: StationItem[]
  total: number
}

export interface ListLinksRes {
  items: LinkItem[]
  total: number
}

export type GetStationDetailRes = StationDetail

export type GetLinkDetailRes = LinkDetail

export interface ListPointsRes {
  items: PointMappingItem[]
  total: number
  pageNum: number
  pageSize: number
}

export interface ListPointsByCursorRes {
  items: PointMappingItem[]
  nextPageToken: string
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

export interface QueryChangesReq {
  /** 点位类型，必填且只能为离散状态类。 */
  pointType: PointType
  scope?: Scope
  startTime: string
  endTime: string
  pageSize?: number
  pageToken?: string
  desc?: boolean
}

export interface PointChange {
  pointId: string
  pointName: string
  stationId: string
  linkId: string
  coa: number
  ioa: number
  deviceId: string
  deviceName: string
  businessType: string
  ts: string
  prevTs: string
  prevValue: number
  value: number
  valueType: PointValueType
  relationBindingHash?: string
  tsdbBindingHash?: string
}

export interface QueryChangesRes {
  changes: PointChange[]
  nextPageToken: string
}

export interface PointSubtableInfo {
  table: string
  stable: string
  pointId: string
  bindingHash: string
  stationId: string
  linkId: string
  deviceId: string
  businessType: string
}

export interface ListPointSubtablesRes {
  items: PointSubtableInfo[]
  total: number
}

export const alarmTypeOptions = [
  { label: '全部', value: '' },
  { label: '信号告警', value: 'signal' },
  { label: '状态异常', value: 'abnormal' },
  { label: '上限告警', value: 'high' },
  { label: '下限告警', value: 'low' },
]

export interface AlarmEvent {
  ts: string
  msgId: string
  traceId: string
  stationId: string
  linkId: string
  pointId: string
  pointName: string
  coa: number
  ioa: number
  deviceId: string
  deviceName: string
  deviceType: string
  businessType: string
  ioaValue: number
  pointType: number
  asduTypeId: number
  alarmType: string
  ruleCode: string
  threshold?: number
  qds: number
  ov: boolean
  bl: boolean
  sb: boolean
  nt: boolean
  iv: boolean
  qdsDesc: string
  cot: number
  bodyRaw: string
  relationBindingHash?: string
  tsdbBindingHash?: string
}

export interface QueryAlarmEventsRes {
  events: AlarmEvent[]
  nextPageToken: string
}

export interface QueryAlarmCountStatsReq {
  scope?: Scope
  startTime: string
  endTime: string
  granularity: TimeGranularity
  groupBy?: EnergyGroup
  alarmType?: string
  pointType?: number
  ruleCode?: string
}

export interface QueryAlarmCountStatsRes {
  samples: CountSample[]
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

export interface ListDevicesByCursorRes {
  items: DeviceItem[]
  nextPageToken: string
}

export interface ListTablesRes {
  database: string
  tables: TableSummary[]
}

export interface DeletePointSubtableRes {
  stable: string
  pointId: string
  table: string
  existed: boolean
}

export interface ClearPointSubtableRes {
  stable: string
  pointId: string
  table: string
  existed: boolean
  deletedRows: number
}

export interface ClearStableDataRes {
  stable: string
  deletedRows: number
}


// ========================================
// UI 辅助类型
// ========================================

// en 为后端 dictionary.PointTypeName 的英文分类名（asdutype.DataType 常量名），
// 与落库超表一一对应（如 SinglePoint → iec_single_point），用于区分中文名相近的类型。
export const POINT_TYPE_LABELS: Record<PointType, { label: string; short: string; en: string; color: string }> = {
  [PointType.SINGLE_POINT]: { label: '单点遥信', short: 'YX', en: 'SinglePoint', color: '#3b82f6' },
  [PointType.DOUBLE_POINT]: { label: '双点遥信', short: 'YX2', en: 'DoublePoint', color: '#6366f1' },
  [PointType.MEASURED_SCALED]: { label: '标度化遥测值', short: 'YC', en: 'MeasuredValueScaled', color: '#8b5cf6' },
  [PointType.MEASURED_NORMAL]: { label: '归一化遥测值', short: 'YCN', en: 'MeasuredValueNormal', color: '#a855f7' },
  [PointType.STEP_POSITION]: { label: '步位置信息', short: 'STEP', en: 'StepPosition', color: '#d946ef' },
  [PointType.BIT_STRING32]: { label: '32 位比特串', short: 'BIT32', en: 'BitString32', color: '#ec4899' },
  [PointType.MEASURED_FLOAT]: { label: '短浮点遥测值', short: 'YCF', en: 'MeasuredValueFloat', color: '#f43f5e' },
  [PointType.COUNTER]: { label: '累计量', short: 'KWH', en: 'IntegratedTotals', color: '#f59e0b' },
  [PointType.PROTECTION_EVENT]: { label: '继电保护事件', short: 'EVT', en: 'EventOfProtectionEquipment', color: '#eab308' },
  [PointType.PACKED_START_EVENT]: { label: '继电保护成组启动事件', short: 'PEVT', en: 'PackedStartEventsOfProtectionEquipment', color: '#84cc16' },
  [PointType.PACKED_OUTPUT_CIRCUIT]: { label: '继电保护成组输出电路信息', short: 'OCI', en: 'PackedOutputCircuitInfo', color: '#22c55e' },
  [PointType.PACKED_SINGLE_POINT]: { label: '带变位检出的成组单点信息', short: 'SCD', en: 'PackedSinglePointWithSCD', color: '#10b981' },
  [PointType.UNKNOWN]: { label: '未知类型', short: 'UNK', en: 'UNKNOWN', color: '#6b7280' },
}

// 点位类型与 TDengine 超表一一对应（与 common/iec104/rawpoint 常量保持一致）。
export const POINT_TYPE_STABLE: Record<PointType, string> = {
  [PointType.SINGLE_POINT]: 'iec_single_point',
  [PointType.DOUBLE_POINT]: 'iec_double_point',
  [PointType.MEASURED_SCALED]: 'iec_measured_value_scaled',
  [PointType.MEASURED_NORMAL]: 'iec_measured_value_normal',
  [PointType.STEP_POSITION]: 'iec_step_position',
  [PointType.BIT_STRING32]: 'iec_bit_string32',
  [PointType.MEASURED_FLOAT]: 'iec_measured_value_float',
  [PointType.COUNTER]: 'iec_integrated_totals',
  [PointType.PROTECTION_EVENT]: 'iec_event_of_protection_equipment',
  [PointType.PACKED_START_EVENT]: 'iec_packed_start_events_of_protection_equipment',
  [PointType.PACKED_OUTPUT_CIRCUIT]: 'iec_packed_output_circuit_info',
  [PointType.PACKED_SINGLE_POINT]: 'iec_packed_single_point_with_scd',
  [PointType.UNKNOWN]: 'iec_unknown',
}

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
  [EnergyGroup.LINK]: '按链路',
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

export function resolveLedgerType(value: LedgerType | string | number | undefined): LedgerType | undefined {
  if (value === undefined || value === null) return undefined
  const raw = String(value).trim().toLowerCase()
  if (raw === '' || raw === '0' || raw === 'unspecified' || raw === 'ledger_type_unspecified') return undefined
  if (raw === 'device' || raw === '1' || raw === 'ledger_type_device') return LedgerType.DEVICE
  if (raw === 'point' || raw === '2' || raw === 'ledger_type_point') return LedgerType.POINT
  return undefined
}

export function resolveImportTaskStatus(value: ImportTaskStatus | string | number | undefined): ImportTaskStatus | undefined {
  if (value === undefined || value === null) return undefined
  switch (String(value).trim().toLowerCase()) {
    case ImportTaskStatus.PENDING:
      return ImportTaskStatus.PENDING
    case ImportTaskStatus.RUNNING:
      return ImportTaskStatus.RUNNING
    case ImportTaskStatus.SUCCEEDED:
      return ImportTaskStatus.SUCCEEDED
    case ImportTaskStatus.FAILED:
      return ImportTaskStatus.FAILED
    case ImportTaskStatus.STOPPED:
      return ImportTaskStatus.STOPPED
    default:
      return undefined
  }
}

export function resolveExportTaskStatus(value: ExportTaskStatus | string | number | undefined): ExportTaskStatus | undefined {
  if (value === undefined || value === null) return undefined
  switch (String(value).trim().toLowerCase()) {
    case ExportTaskStatus.PENDING:
      return ExportTaskStatus.PENDING
    case ExportTaskStatus.RUNNING:
      return ExportTaskStatus.RUNNING
    case ExportTaskStatus.SUCCEEDED:
      return ExportTaskStatus.SUCCEEDED
    case ExportTaskStatus.FAILED:
      return ExportTaskStatus.FAILED
    case ExportTaskStatus.EXPIRED:
      return ExportTaskStatus.EXPIRED
    case ExportTaskStatus.STOPPED:
      return ExportTaskStatus.STOPPED
    default:
      return undefined
  }
}

export function resolveExportFormat(value: LedgerExportFormat | string | number | undefined): LedgerExportFormat {
  const raw = value === undefined || value === null ? '' : String(value).trim().toLowerCase()
  if (raw === 'xlsx' || raw === '1' || raw === 'ledger_export_format_xlsx') return LedgerExportFormat.XLSX
  return LedgerExportFormat.CSV
}

export function resolvePointType(value: PointType | string | number | undefined): PointType | undefined {
  if (value === undefined || value === null) return undefined
  if (typeof value === 'string') {
    if (value === 'POINT_TYPE_UNSPECIFIED') return undefined
    const mapped = POINT_TYPE_FROM_STRING[value]
    if (mapped !== undefined) return mapped
    const n = Number(value)
    return Number.isNaN(n) || n === 0 ? undefined : (n as PointType)
  }
  return value === 0 ? undefined : (value as PointType)
}

export function resolvePointValueType(
  value: PointValueType | string | number | undefined,
): PointValueType | undefined {
  if (value === undefined || value === null) return undefined
  if (typeof value === 'number') return Number.isNaN(value) ? undefined : (value as PointValueType)
  const normalized = value.trim().toUpperCase()
  if (normalized === '' || normalized === 'POINT_VALUE_TYPE_UNSPECIFIED' || normalized === 'UNSPECIFIED') {
    return PointValueType.UNSPECIFIED
  }
  if (normalized === 'POINT_VALUE_TYPE_BOOL' || normalized === 'BOOL') return PointValueType.BOOL
  if (normalized === 'POINT_VALUE_TYPE_INT' || normalized === 'INT' || normalized === 'INTEGER') return PointValueType.INT
  if (normalized === 'POINT_VALUE_TYPE_FLOAT' || normalized === 'FLOAT' || normalized === 'DOUBLE') return PointValueType.FLOAT
  const n = Number(value)
  return Number.isNaN(n) ? undefined : (n as PointValueType)
}

export function pointTypeLabel(value?: PointType | string | number): string {
  if (value === 0 || value === '0' || value === 'POINT_TYPE_UNSPECIFIED') return '未指定'
  const resolved = resolvePointType(value)
  if (resolved === undefined) return String(value ?? '未知')
  return POINT_TYPE_LABELS[resolved]?.label ?? `类型 ${resolved}`
}

// 根据点位类型推导落库超表；点位类型未指定或无法识别时返回空串。
export function pointTypeStable(value?: PointType | string | number): string {
  const resolved = resolvePointType(value)
  if (resolved === undefined) return ''
  return POINT_TYPE_STABLE[resolved] ?? ''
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

// 比特串展开：左侧为最高位，右侧为 bit0，长度固定为 width。
// 用于把 value/scd/event 这类位掩码按 0/1 展示，避免十进制或十六进制看不出位含义。
export function formatBits(value: number, width = 32): string {
  const mask = width >= 32 ? 0xffffffff : (1 << width) - 1
  return ((value & mask) >>> 0).toString(2).padStart(width, '0')
}

// 位串排版：每 group 位一组、每行 perLine 位，32 位串拆成两行 4 位分组，
// 便于按位对齐阅读，避免连续 32 个 0/1 连成一条难以数位。
export function formatBitGroups(bits: string | number, group = 4, perLine = 16): string {
  const clean = String(bits ?? '').replace(/\s+/g, '')
  if (!clean) return ''
  const groups: string[] = []
  for (let i = 0; i < clean.length; i += group) groups.push(clean.slice(i, i + group))
  const groupsPerLine = Math.max(1, Math.floor(perLine / group))
  const lines: string[] = []
  for (let i = 0; i < groups.length; i += groupsPerLine) {
    lines.push(groups.slice(i, i + groupsPerLine).join(' '))
  }
  return lines.join('\n')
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

// ========================================
// 信息体字段定义（用于动态表格列生成）
// ========================================

export interface BodyFieldDef {
  key: string
  label: string
  // 对应消息体 JSON 字段名，表头展示用；缺省与 key 相同。
  jsonKey?: string
  type: 'boolean' | 'number' | 'string' | 'object'
  // 列宽，缺省 120；比特串这类定长文本需要更宽。
  width?: number
  // 单元格样式类，比特串用等宽且不换行，避免 32 位串被拆行误读。
  className?: string
  render?: (value: any) => string
}

// 读取信息体字段值，key 支持 value.counterReading 这类嵌套路径。
export function getBodyFieldValue(body: any, key: string): any {
  return key.split('.').reduce((current, part) => {
    if (current === undefined || current === null) return undefined
    return current[part]
  }, body)
}

// 每个点位类型的信息体字段定义
export const BODY_FIELDS: Record<PointType, BodyFieldDef[]> = {
  [PointType.SINGLE_POINT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '值', jsonKey: 'value', type: 'boolean', render: (v) => `${v ? '合/动作' : '分/未动作'}（${String(v)}）` },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.DOUBLE_POINT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '双点状态', jsonKey: 'value', type: 'number', render: (v) => `${['中间/不确定', '开', '合', '不确定'][v] || String(v)}（${String(v)}）` },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.MEASURED_SCALED]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '标度化值', jsonKey: 'value', type: 'number' },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.MEASURED_NORMAL]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '归一化值', jsonKey: 'value', type: 'number' },
    { key: 'nva', label: '归一化浮点', jsonKey: 'nva', type: 'number' },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.STEP_POSITION]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '步位置', jsonKey: 'value.val', type: 'object', render: (v) => `${v?.val ?? 0}${v?.hasTransient ? ' (瞬变)' : ''}` },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.BIT_STRING32]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '32位比特串', jsonKey: 'value', type: 'number', width: 165, className: 'cell-bits', render: (v) => formatBitGroups(formatBits(v, 32)) },
    { key: 'bsi', label: '位串', jsonKey: 'bsi', type: 'string', width: 165, className: 'cell-bits', render: (v) => formatBitGroups(String(v ?? '')) },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.MEASURED_FLOAT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value', label: '短浮点值', jsonKey: 'value', type: 'number' },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.COUNTER]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'value.counterReading', label: '累计量值', jsonKey: 'value.counterReading', type: 'number' },
    { key: 'value.seqNumber', label: '顺序号', jsonKey: 'value.seqNumber', type: 'number' },
    { key: 'value.hasCarry', label: '进位', jsonKey: 'value.hasCarry', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'value.isAdjusted', label: '调整', jsonKey: 'value.isAdjusted', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'value.isInvalid', label: '无效', jsonKey: 'value.isInvalid', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.PROTECTION_EVENT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'event', label: '事件状态', jsonKey: 'event', type: 'number' },
    { key: 'qdp', label: '保护品质字', type: 'number' },
    { key: 'qdpDesc', label: '保护品质描述', type: 'string' },
    { key: 'ei', label: '时间无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'msec', label: '经过时间(ms)', jsonKey: 'msec', type: 'number' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.PACKED_START_EVENT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'event', label: '启动事件', jsonKey: 'event', type: 'number', width: 110, className: 'cell-bits', render: (v) => formatBitGroups(formatBits(v, 8)) },
    { key: 'gs', label: '总启动', type: 'boolean', render: (v) => v ? '启动' : '未启动' },
    { key: 'sl1', label: 'A相启动', type: 'boolean', render: (v) => v ? '启动' : '未启动' },
    { key: 'sl2', label: 'B相启动', type: 'boolean', render: (v) => v ? '启动' : '未启动' },
    { key: 'sl3', label: 'C相启动', type: 'boolean', render: (v) => v ? '启动' : '未启动' },
    { key: 'sie', label: '接地电流启动', type: 'boolean', render: (v) => v ? '启动' : '未启动' },
    { key: 'srd', label: '反向启动', type: 'boolean', render: (v) => v ? '启动' : '未启动' },
    { key: 'res1', label: '保留位1', type: 'boolean', render: (v) => v ? '置位' : '未置位' },
    { key: 'res2', label: '保留位2', type: 'boolean', render: (v) => v ? '置位' : '未置位' },
    { key: 'qdp', label: '保护品质字', type: 'number' },
    { key: 'qdpDesc', label: '保护品质描述', type: 'string' },
    { key: 'ei', label: '时间无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'msec', label: '经过时间(ms)', jsonKey: 'msec', type: 'number' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.PACKED_OUTPUT_CIRCUIT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'oci', label: '输出电路信息', jsonKey: 'oci', type: 'number', className: 'cell-bits', render: (v) => `0x${v.toString(16).padStart(4, '0')}` },
    { key: 'gc', label: '总命令', type: 'boolean', render: (v) => v ? '输出' : '未输出' },
    { key: 'cl1', label: 'A相命令', type: 'boolean', render: (v) => v ? '输出' : '未输出' },
    { key: 'cl2', label: 'B相命令', type: 'boolean', render: (v) => v ? '输出' : '未输出' },
    { key: 'cl3', label: 'C相命令', type: 'boolean', render: (v) => v ? '输出' : '未输出' },
    { key: 'res1', label: '保留位1', type: 'boolean', render: (v) => v ? '置位' : '未置位' },
    { key: 'res2', label: '保留位2', type: 'boolean', render: (v) => v ? '置位' : '未置位' },
    { key: 'res3', label: '保留位3', type: 'boolean', render: (v) => v ? '置位' : '未置位' },
    { key: 'res4', label: '保留位4', type: 'boolean', render: (v) => v ? '置位' : '未置位' },
    { key: 'qdp', label: '保护品质字', type: 'number' },
    { key: 'qdpDesc', label: '保护品质描述', type: 'string' },
    { key: 'ei', label: '时间无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'msec', label: '经过时间(ms)', jsonKey: 'msec', type: 'number' },
    { key: 'time', label: '时标', jsonKey: 'time', type: 'string' },
  ],
  [PointType.PACKED_SINGLE_POINT]: [
    { key: 'ioa', label: '信息对象地址', jsonKey: 'ioa', type: 'number' },
    { key: 'scd', label: '状态变位检出', jsonKey: 'scd', type: 'number', className: 'cell-bits', render: (v) => `0x${v.toString(16).padStart(8, '0')}` },
    { key: 'st', label: '状态串', jsonKey: 'st', type: 'string', width: 165, className: 'cell-bits', render: (v) => formatBitGroups(String(v ?? '')) },
    { key: 'cd', label: '变位串', jsonKey: 'cd', type: 'string', width: 165, className: 'cell-bits', render: (v) => formatBitGroups(String(v ?? '')) },
    { key: 'qds', label: '品质字', type: 'number' },
    { key: 'qdsDesc', label: '品质描述', type: 'string' },
    { key: 'ov', label: '溢出', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'bl', label: '闭锁', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'sb', label: '取代', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'nt', label: '非当前值', type: 'boolean', render: (v) => v ? '是' : '否' },
    { key: 'iv', label: '无效', type: 'boolean', render: (v) => v ? '是' : '否' },
  ],
  [PointType.UNKNOWN]: [],
}

// 获取信息体的 JSON 键名（oneof 分支键）
export function getBodyKey(pointType: PointType): string | undefined {
  const keyMap: Record<PointType, string | undefined> = {
    [PointType.SINGLE_POINT]: 'singlePoint',
    [PointType.DOUBLE_POINT]: 'doublePoint',
    [PointType.MEASURED_SCALED]: 'measuredScaled',
    [PointType.MEASURED_NORMAL]: 'measuredNormal',
    [PointType.STEP_POSITION]: 'stepPosition',
    [PointType.BIT_STRING32]: 'bitString32',
    [PointType.MEASURED_FLOAT]: 'measuredFloat',
    [PointType.COUNTER]: 'counter',
    [PointType.PROTECTION_EVENT]: 'protectionEvent',
    [PointType.PACKED_START_EVENT]: 'packedStartEvent',
    [PointType.PACKED_OUTPUT_CIRCUIT]: 'packedOutputCircuit',
    [PointType.PACKED_SINGLE_POINT]: 'packedSinglePoint',
    [PointType.UNKNOWN]: undefined,
  }
  return keyMap[pointType]
}
