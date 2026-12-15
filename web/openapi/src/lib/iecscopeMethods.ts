import type { MethodDefinition, MethodField } from '../types'

type Group = 'iecscope-directory' | 'iecscope-data' | 'iecscope-stats' | 'iecscope-meta' | 'iecscope-ops'

const field = (name: string, type: string, note: string, required = false): MethodField => ({ name, type, required, note })

function json(value: unknown): string {
  return JSON.stringify(value, null, 2)
}

function method(
  category: Group,
  rpc: string,
  label: string,
  description: string,
  example: unknown,
  fields: MethodField[],
  responseFields: MethodField[],
  tips: string[] = [],
  write = false,
  risk = '',
): MethodDefinition {
  return {
    category,
    rpc: `iecscope.IecScope/${rpc}`,
    key: `iecscope.${rpc[0].toLowerCase()}${rpc.slice(1)}`,
    label,
    description,
    example: json(example),
    fields,
    responseFields,
    tips,
    write,
    risk: risk || undefined,
  }
}

const POINT_TYPE_NOTE = 'PointType 枚举：SINGLE_POINT(0) 单点遥信、DOUBLE_POINT(1) 双点遥信、MEASURED_SCALED(2) 标度化遥测、MEASURED_NORMAL(3) 归一化遥测、STEP_POSITION(4) 步位置、BIT_STRING32(5) 32 位状态、MEASURED_FLOAT(6) 短浮点遥测、COUNTER(7) 累计量、PROTECTION_EVENT(8) 保护事件、PACKED_START_EVENT(9) 成组启动事件、PACKED_OUTPUT_CIRCUIT(10) 成组输出电路、PACKED_SINGLE_POINT(11) 带变位的成组单点、UNKNOWN(20)；省略时按 0（单点遥信）处理'

const SCOPE_FIELDS: MethodField[] = [
  field('scope', 'Scope', '业务过滤范围；省略表示不按范围过滤'),
  field('scope.stationId', 'string', '业务站点标识'),
  field('scope.linkIds', 'string[]', '装置（链路）技术标识多选；ListPoints 最多 200 个'),
  field('scope.pointIds', 'string[]', '点位 ID 多选；最多 200 个，各统计接口的必填规则不同'),
  field('scope.deviceIds', 'string[]', '业务设备标识多选；最多 100 个'),
  field('scope.businessTypes', 'string[]', '业务类型编码多选；最多 50 个'),
]

const PAGE_TOKEN_FIELDS: MethodField[] = [
  field('pageSize', 'int64', '每页条数，默认值与上限随接口而定'),
  field('pageToken', 'string', '上一页返回的 nextPageToken；首页留空'),
]

const WINDOW_FIELDS: MethodField[] = [
  field('startTime', 'string', '统计窗口起点，yyyy-MM-dd HH:mm:ss；是否必填随接口而定', true),
  field('endTime', 'string', '统计窗口终点，yyyy-MM-dd HH:mm:ss；是否必填随接口而定', true),
  field('interval', 'string', '统计粒度，Go duration 文本，1m–24h；24h 按本地零点对齐'),
]

const GROUP_BY_NOTE = 'EnergyGroup 枚举：ENERGY_GROUP_NONE(1) 不分组、ENERGY_GROUP_STATION(2) 按站点、ENERGY_GROUP_LINK(3) 按装置、ENERGY_GROUP_DEVICE(5) 按设备；聚合接口不支持 ENERGY_GROUP_POINT(4)'

/**
 * IECScope 动环查询方法，与 app/openapi/internal/dispatch/iecscope.go 同步。
 */
export const IECSCOPE_METHODS: MethodDefinition[] = [
  // ---------------- 目录 ----------------
  method(
    'iecscope-directory',
    'ListStations',
    '站点目录',
    '查询全部站点及其链路数、点位数，数据来自关系库点位映射表，不分页。',
    { stationId: '' },
    [field('stationId', 'string', '可选，精确过滤单个站点；留空返回全部')],
    [
      field('items', 'StationItem[]', '站点列表'),
      field('items[].stationId', 'string', '业务站点标识'),
      field('items[].linkCount', 'int64', '装置（链路）数量'),
      field('items[].pointCount', 'int64', '点位数量'),
    ],
    ['站点规模通常几十到几百，接口坚持一次返回全部，避免跨页数据不一致。'],
  ),
  method(
    'iecscope-directory',
    'ListLinks',
    '装置目录',
    '按站点或链路键查询装置（链路）目录，含点位数与最近一次映射的从站地址。',
    { stationId: '330KV' },
    [
      field('stationId', 'string', '业务站点标识，可选'),
      field('linkKey', 'string', '装置（链路）业务键，可选'),
    ],
    [
      field('items', 'LinkItem[]', '装置列表'),
      field('items[].linkKey', 'string', '链路业务键，用户维护的稳定身份锚点'),
      field('items[].linkId', 'string', '链路技术标识，用于按链路查询时序数据'),
      field('items[].stationId', 'string', '业务站点标识'),
      field('items[].pointCount', 'int64', '点位数量'),
      field('items[].host', 'string', '从站 IP 或域名，仅取自最近一次映射记录'),
      field('items[].port', 'int32', '从站端口，仅用于展示'),
    ],
    ['链路身份以 linkKey / linkId 为准，不随 host 变更。'],
  ),
  method(
    'iecscope-directory',
    'ListPoints',
    '点位映射分页',
    '从关系库分页查询点位映射，返回映射关系、业务归属与点位类型，不含时序最新值。',
    { stationId: '330KV', pageSize: 20, pageNum: 1 },
    [
      field('stationId', 'string', '业务站点过滤，可选'),
      field('linkIds', 'string[]', '装置技术标识多选，最多 200 个'),
      field('deviceIds', 'string[]', '业务设备标识多选，最多 100 个；优先级高于 deviceId'),
      field('pointIds', 'string[]', '点位 ID 多选，最多 200 个；优先级高于 keyword'),
      field('deviceId', 'string', '单个业务设备过滤，优先级低于 deviceIds'),
      field('businessType', 'string', '业务类型编码过滤'),
      field('keyword', 'string', '点位 ID / 设备 ID / 设备名称模糊匹配，优先级低于 pointIds'),
      field('pageSize', 'int64', '每页条数，默认 50，最大 200'),
      field('pageNum', 'int64', '页码，从 1 开始'),
    ],
    [
      field('items', 'PointMappingItem[]', '当前页映射行'),
      field('total', 'int64', '满足条件的总条数'),
      field('pageNum', 'int64', '当前页码'),
      field('pageSize', 'int64', '每页条数'),
    ],
    ['点位映射写入走 ieccaller.createPointMapping / updatePointMapping，本接口只读。'],
  ),

  // ---------------- 数据查询 ----------------
  method(
    'iecscope-data',
    'QueryLatest',
    '实时快照',
    '按点位集合或站点 / 装置 / 设备范围查询某一类型点位的最新记录。',
    { scope: { stationId: '330KV' }, pointType: 'POINT_TYPE_SINGLE_POINT', pageSize: 200 },
    [field('pointType', 'PointType', POINT_TYPE_NOTE), ...SCOPE_FIELDS, ...PAGE_TOKEN_FIELDS],
    [
      field('items', 'LatestItem[]', '当前页点位快照'),
      field('items[].point', 'PointItem', '点位元数据'),
      field('items[].record', 'PointRecord', '最新一条原始记录'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['一次只查一种点位类型；scope.pointIds 非空时实际返回条数不超过 min(pageSize, len(pointIds))。'],
  ),
  method(
    'iecscope-data',
    'QuerySeries',
    '单点位曲线',
    '查询单个点位的原始曲线，或按窗口降采样后返回聚合曲线。',
    { pointId: 'h1_1_9001', startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 12:00:00', pageSize: 2000 },
    [
      field('pointId', 'string', '点位全局唯一标识', true),
      field('startTime', 'string', '起始时间，yyyy-MM-dd HH:mm:ss；空表示不限'),
      field('endTime', 'string', '结束时间，yyyy-MM-dd HH:mm:ss；空表示到当前时间'),
      field('pageSize', 'int64', '每页点数，默认 2000，最大 10000'),
      field('pageToken', 'string', '上一页返回的游标，首页留空'),
      field('desc', 'bool', '是否按时间倒序'),
      field('downsample', 'Downsample', '窗口降采样参数；不传返回原始点'),
      field('downsample.interval', 'string', '窗口宽度，Go duration 文本，如 "5m"、"1h"'),
      field('downsample.func', 'AggregateFunc', 'AGG_FUNC_AVG / AGG_FUNC_MAX / AGG_FUNC_MIN / AGG_FUNC_FIRST / AGG_FUNC_LAST / AGG_FUNC_SUM / AGG_FUNC_COUNT'),
    ],
    [
      field('pointId', 'string', '点位 ID 回显'),
      field('points', 'SeriesPoint[]', '当前页数据点'),
      field('points[].ts', 'string', '时间，微秒精度；降采样时为窗口起点'),
      field('points[].value', 'double', '主值'),
      field('points[].valueType', 'PointValueType', 'POINT_VALUE_TYPE_BOOL / INT / FLOAT'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['降采样只影响展示精度，不改变原始数据。'],
  ),
  method(
    'iecscope-data',
    'QueryRecords',
    '原始记录',
    '查询单个点位的原始 ASDU 记录，用于排查、审计与回放。',
    { pointId: 'h1_1_9001', startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 01:00:00', desc: true },
    [
      field('pointId', 'string', '点位全局唯一标识', true),
      field('startTime', 'string', '起始时间，yyyy-MM-dd HH:mm:ss；空表示不限'),
      field('endTime', 'string', '结束时间，yyyy-MM-dd HH:mm:ss；空表示到当前时间'),
      field('pageSize', 'int64', '每页条数，默认 100，最大 1000'),
      field('pageToken', 'string', '上一页返回的游标，首页留空'),
      field('desc', 'bool', '是否按时间倒序'),
    ],
    [
      field('records', 'PointRecord[]', '当前页原始记录，含 bodyRaw 与类型专属信息体'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['PointRecord 用 body oneof 承载类型专属信息体，按 pointType 判断实际分支。'],
  ),
  method(
    'iecscope-data',
    'QueryCountStats',
    '计数统计',
    '按时间粒度统计窗口内记录条数，用于告警、事件、报文数量等场景。',
    { scope: { stationId: '330KV' }, pointType: 'POINT_TYPE_PROTECTION_EVENT', startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 23:59:59', granularity: 'TIME_GRANULARITY_HOUR' },
    [
      field('pointType', 'PointType', POINT_TYPE_NOTE),
      ...SCOPE_FIELDS,
      field('startTime', 'string', '统计窗口起点，yyyy-MM-dd HH:mm:ss', true),
      field('endTime', 'string', '统计窗口终点，yyyy-MM-dd HH:mm:ss', true),
      field('granularity', 'TimeGranularity', 'TIME_GRANULARITY_HOUR / DAY / MONTH / YEAR，按 Asia/Shanghai 对齐'),
      field('groupBy', 'EnergyGroup', GROUP_BY_NOTE),
    ],
    [
      field('samples', 'CountSample[]', '时间桶结果，无数据桶 count=0，按时间升序'),
      field('samples[].bucket', 'string', '时间桶标签'),
      field('samples[].count', 'int64', '记录条数'),
    ],
    ['groupBy=POINT 时 scope.pointIds 必填且最多 200 个。'],
  ),

  // ---------------- 统计 ----------------
  method(
    'iecscope-stats',
    'QueryTypeStats',
    '类型统计',
    '按点位类型统计点位数、活跃点位数、数据量与首末时间，可跨类型查看类型分布。',
    { scope: { stationId: '330KV' }, pointTypes: ['POINT_TYPE_SINGLE_POINT'], activeWindow: '5m' },
    [
      ...SCOPE_FIELDS,
      field('pointTypes', 'PointType[]', '点位类型过滤；为空表示全部类型'),
      field('startTime', 'string', '数据量统计窗口起点，yyyy-MM-dd HH:mm:ss；空表示不限'),
      field('endTime', 'string', '数据量统计窗口终点，yyyy-MM-dd HH:mm:ss；空表示到当前时间'),
      field('activeWindow', 'string', '活跃判定窗口，Go duration 文本，默认 5m'),
    ],
    [
      field('items', 'TypeStat[]', '各类型统计结果'),
      field('items[].pointType', 'PointType', '点位类型'),
      field('items[].pointCount', 'int64', '点位数'),
      field('items[].activePointCount', 'int64', '活跃点位数'),
    ],
  ),
  method(
    'iecscope-stats',
    'QueryPointStats',
    '点位统计',
    '按点位统计窗口内数据量、首末时间、最新值与断流情况，使用游标分页。',
    { scope: { stationId: '330KV' }, pointType: 'POINT_TYPE_MEASURED_FLOAT', startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 23:59:59', pageSize: 200 },
    [
      field('pointType', 'PointType', POINT_TYPE_NOTE),
      ...SCOPE_FIELDS,
      field('startTime', 'string', '数据量统计窗口起点，yyyy-MM-dd HH:mm:ss；空表示不限'),
      field('endTime', 'string', '数据量统计窗口终点，yyyy-MM-dd HH:mm:ss；空表示到当前时间'),
      field('lastTsBefore', 'string', '断流过滤：最后上报早于该时间；空表示不过滤'),
      field('order', 'PointStatsOrder', 'POINT_STATS_ORDER_DATA_COUNT_DESC / LAST_TS_ASC / LAST_TS_DESC；游标与排序绑定'),
      ...PAGE_TOKEN_FIELDS,
    ],
    [
      field('items', 'PointStat[]', '当前页点位统计'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['切换 order 必须从首页开始，否则返回 PAGINATION_INVALID。'],
  ),
  method(
    'iecscope-stats',
    'QueryConsumption',
    '累计量统计',
    '按站点 / 装置 / 设备聚合窗口内累计量差值（用电量等）；不支持按点位分组。',
    { scope: { stationId: '330KV' }, startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 23:59:59', interval: '1h', groupBy: 'ENERGY_GROUP_STATION' },
    [
      ...SCOPE_FIELDS,
      ...WINDOW_FIELDS,
      field('groupBy', 'EnergyGroup', GROUP_BY_NOTE),
      ...PAGE_TOKEN_FIELDS,
    ],
    [
      field('samples', 'ConsumptionSample[]', '当前页统计结果'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    [
      'scope 不允许携带 pointIds；点位粒度请用 queryPointConsumption。',
      '差值为负、进位或人工调整的窗口会被丢弃，并置 counterReset 标记。',
    ],
  ),
  method(
    'iecscope-stats',
    'QueryPointConsumption',
    '点位累计量统计',
    '按指定点位集合统计窗口内累计量差值，每个点位每个窗口一行。',
    { scope: { pointIds: ['h1_1_9001'] }, startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 23:59:59', interval: '1h' },
    [...SCOPE_FIELDS, ...WINDOW_FIELDS, ...PAGE_TOKEN_FIELDS],
    [
      field('samples', 'ConsumptionSample[]', '当前页统计结果'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['scope.pointIds 必填且最多 200 个。'],
  ),
  method(
    'iecscope-stats',
    'QueryAnalogStats',
    '模拟量统计',
    '按站点 / 装置 / 设备聚合窗口内模拟量均值、极值与条数；不支持按点位分组。',
    { scope: { stationId: '330KV' }, pointType: 'POINT_TYPE_MEASURED_FLOAT', startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 23:59:59', interval: '1h', groupBy: 'ENERGY_GROUP_DEVICE' },
    [
      field('pointType', 'PointType', '仅允许 POINT_TYPE_MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT'),
      ...SCOPE_FIELDS,
      ...WINDOW_FIELDS,
      field('groupBy', 'EnergyGroup', GROUP_BY_NOTE),
      ...PAGE_TOKEN_FIELDS,
    ],
    [
      field('samples', 'AnalogSample[]', '当前页统计结果'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['scope 不允许携带 pointIds；点位粒度请用 queryPointAnalogStats。'],
  ),
  method(
    'iecscope-stats',
    'QueryPointAnalogStats',
    '点位模拟量统计',
    '按指定点位集合统计窗口内模拟量均值、极值与条数，每个点位每个窗口一行。',
    { scope: { pointIds: ['h1_1_9001'] }, pointType: 'POINT_TYPE_MEASURED_FLOAT', startTime: '2026-12-14 00:00:00', endTime: '2026-12-14 23:59:59', interval: '1h' },
    [
      field('pointType', 'PointType', '仅允许 POINT_TYPE_MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT'),
      ...SCOPE_FIELDS,
      ...WINDOW_FIELDS,
      ...PAGE_TOKEN_FIELDS,
    ],
    [
      field('samples', 'AnalogSample[]', '当前页统计结果'),
      field('nextPageToken', 'string', '下一页游标，空表示没有更多'),
    ],
    ['scope.pointIds 必填且最多 200 个。'],
  ),

  // ---------------- 字典与下拉 ----------------
  method(
    'iecscope-meta',
    'GetDataDictionary',
    '业务数据字典',
    '获取点位类型、ASDU 类型、品质、状态、命令等固定枚举，供前端渲染。',
    {},
    [field('categoryCodes', 'string[]', '字典分类过滤；为空表示全部，如 point_type、asdu_type、quality_qds')],
    [
      field('categories', 'DictionaryCategory[]', '字典分类集合'),
      field('categories[].code', 'string', '分类编码'),
      field('categories[].items', 'DictionaryItem[]', '分类下的字典项'),
    ],
    ['字典为固定枚举，前端启动时拉取一次缓存即可。'],
  ),
  method(
    'iecscope-meta',
    'ListBusinessTypes',
    '业务类型字典',
    '查询业务类型下拉数据，数据来自关系库 iec_business_type。',
    {},
    [field('includeDisabled', 'bool', '是否包含停用项，默认 false')],
    [
      field('items', 'BusinessTypeItem[]', '业务类型集合'),
      field('items[].code', 'string', '业务类型编码'),
      field('items[].name', 'string', '业务类型名称'),
      field('items[].enabled', 'bool', '是否启用'),
    ],
    ['业务类型维护走 ieccaller.createBusinessType / updateBusinessTypeStatus。'],
  ),
  method(
    'iecscope-meta',
    'ListDevices',
    '设备下拉',
    '按点位映射聚合设备 ID、设备名称与点位数，供设备下拉与过滤使用。',
    { stationId: '330KV', pageSize: 20, pageNum: 1 },
    [
      field('deptCode', 'string', '组织编码过滤，可选'),
      field('stationId', 'string', '业务站点过滤，可选'),
      field('linkIds', 'string[]', '装置过滤，可选，支持多选'),
      field('keyword', 'string', '设备 ID / 名称关键字'),
      field('pageSize', 'int64', '每页条数，默认 50，最大 200'),
      field('pageNum', 'int64', '页码，从 1 开始'),
      field('pointIds', 'string[]', '只返回包含这些点位的设备'),
    ],
    [
      field('items', 'DeviceItem[]', '设备项集合'),
      field('items[].deviceId', 'string', '设备标识'),
      field('items[].deviceName', 'string', '设备名称'),
      field('items[].pointCount', 'int64', '关联点位数'),
      field('total', 'int64', '满足条件的总条数'),
      field('pageNum', 'int64', '当前页码'),
      field('pageSize', 'int64', '每页条数'),
    ],
  ),

  // ---------------- 存储运维（内部专用） ----------------
  method(
    'iecscope-ops',
    'ListTables',
    '超表目录',
    '返回 TDengine 超表名、业务注释与列数，供 SQL 管理器对象树首屏使用。',
    {},
    [field('keyword', 'string', '模糊匹配超表名、列名、标签名与业务注释；空表示全部')],
    [
      field('database', 'string', '实际所在库名'),
      field('tables', 'TableSummary[]', '超表摘要列表'),
      field('tables[].stable', 'string', '超表名，如 iec_measured_value_float'),
      field('tables[].comment', 'string', '超表业务说明'),
    ],
    ['内部运维能力，建议仅在测试环境暴露给受控应用。'],
    false,
    '内部运维方法：DDL / 存储结构信息，建议仅在测试环境向受控应用开放，第三方应用不应持有该能力。',
  ),
  method(
    'iecscope-ops',
    'DescribeTable',
    '超表详情',
    '查询单张超表的列、标签、主值列与 CREATE STABLE 语句。',
    { stable: 'iec_single_point' },
    [field('stable', 'string', '超表名，必须存在于内置超表目录', true)],
    [
      field('database', 'string', '实际所在库名'),
      field('summary', 'TableSummary', '超表摘要'),
      field('columns', 'TableColumn[]', '普通列，首列为时间戳'),
      field('tags', 'TableColumn[]', '标签列'),
      field('ddl', 'string', 'TDengine 返回的 CREATE STABLE 语句'),
    ],
    ['内部运维能力，建议仅在测试环境暴露给受控应用。'],
    false,
    '内部运维方法：DDL / 存储结构信息，建议仅在测试环境向受控应用开放，第三方应用不应持有该能力。',
  ),
  method(
    'iecscope-ops',
    'GetStorageStats',
    '存储运维总览',
    '查询数据库容量、超表 / 子表数量、数据量与节点状态。',
    {},
    [
      field('stable', 'string', '可选精确超表过滤'),
      field('includeDataMetrics', 'bool', '是否统计数据指标；仅单张超表时允许开启'),
      field('metricsTimeoutMs', 'int32', '数据指标查询超时，超时不影响整体响应'),
    ],
    [
      field('database', 'StorageDatabase', '数据库概览与磁盘占用'),
      field('stables', 'StableStats[]', '超表统计，按名称升序'),
      field('partial', 'bool', '是否存在数据指标超时或失败的超表'),
      field('elapsedMs', 'int64', '本次请求总耗时（毫秒）'),
    ],
    ['内部运维能力，建议仅在测试环境暴露给受控应用。'],
    false,
    '内部运维方法：容量与节点状态属于内部信息，建议仅在测试环境向受控应用开放。',
  ),
  method(
    'iecscope-ops',
    'DeletePointSubtable',
    '删除点位子表',
    '按超表名 + point_id 删除单个子表及其数据，删除后不可恢复。',
    { stable: 'iec_single_point', pointId: 'h1_1_9001' },
    [
      field('stable', 'string', '超表名，如 iec_single_point', true),
      field('pointId', 'string', '点位全局唯一标识，如 h1_1_9001', true),
    ],
    [
      field('stable', 'string', '超表名'),
      field('pointId', 'string', '点位 ID'),
      field('table', 'string', '实际删除的子表名'),
      field('existed', 'bool', '删除前子表是否存在；false 表示幂等空删除'),
    ],
    ['危险操作：proto 标注仅限内部运维、禁止通过开放网关对外暴露。子表可由后续上报自动重建，但历史数据不可恢复。'],
    true,
    '危险操作：proto 明确禁止通过开放网关对外暴露。删除后历史数据不可恢复，请确认目标环境与点位后再执行。',
  ),
  method(
    'iecscope-ops',
    'ClearPointSubtable',
    '清空点位子表数据',
    '按超表名 + point_id 执行 DELETE，清空该点位子表数据，保留子表结构与标签。',
    { stable: 'iec_single_point', pointId: 'h1_1_9001' },
    [
      field('stable', 'string', '超表名，如 iec_single_point', true),
      field('pointId', 'string', '点位全局唯一标识，如 h1_1_9001', true),
    ],
    [
      field('stable', 'string', '超表名'),
      field('pointId', 'string', '点位 ID'),
      field('table', 'string', '实际清理的子表名'),
      field('existed', 'bool', '清理前子表是否存在；false 表示幂等空操作'),
      field('deletedRows', 'int64', '实际删除的数据行数'),
    ],
    ['危险操作：proto 标注仅限内部运维、禁止通过开放网关对外暴露。仅删除该点位子表内数据，子表结构与标签保留。'],
    true,
    '危险操作：proto 明确禁止通过开放网关对外暴露。会删除该点位子表内的全部数据，且不可恢复。',
  ),
  method(
    'iecscope-ops',
    'ClearStableData',
    '清空超表数据',
    '按超表名执行 DELETE，删除该超表下全部数据，保留超表与子表结构、标签。',
    { stable: 'iec_single_point' },
    [field('stable', 'string', '超表名，必须是内置超表目录中的超表', true)],
    [
      field('stable', 'string', '超表名'),
      field('deletedRows', 'int64', '实际删除的数据行数'),
    ],
    ['危险操作：proto 标注仅限内部运维、禁止通过开放网关对外暴露，删除不可恢复。'],
    true,
    '危险操作：proto 明确禁止通过开放网关对外暴露。会删除整张超表下的全部数据，且不可恢复，请确认目标环境后再执行。',
  ),
  method(
    'iecscope-ops',
    'QueryRaw',
    '只读 SQL 查询',
    '执行单条 SELECT，用于内部运维与业务自助查询；服务端可通过 RawQueryEnabled 关闭。',
    { sql: 'SELECT tbname, COUNT(*) AS cnt FROM iec_single_point GROUP BY tbname LIMIT 10', maxRows: 100 },
    [
      field('sql', 'string', '单条 SELECT，最大 8KB；禁止分号、写操作和系统库', true),
      field('maxRows', 'int32', '最大返回行数：0 取默认 500，超过上限按 5000 执行'),
      field('timeoutMs', 'int32', '查询超时毫秒：0 取默认 5000，超过上限按 30000 执行'),
      field('cellMaxChars', 'int32', '超长单元格裁剪阈值，裁剪后置 RawCell.truncated'),
    ],
    [
      field('queryId', 'string', '查询审计 ID，与慢查询日志关联'),
      field('database', 'string', '实际执行库名'),
      field('columns', 'RawColumn[]', '结果列元数据'),
      field('rows', 'RawRow[]', '结果行'),
      field('rowCount', 'int32', '实际返回行数'),
      field('rowLimit', 'int32', '本次生效的行数上限'),
      field('truncated', 'bool', '是否按行数上限截断'),
      field('elapsedMs', 'int64', '服务端执行耗时（毫秒）'),
      field('executedAt', 'string', '执行完成时间'),
      field('warnings', 'string[]', '截断、裁剪等非致命提示'),
    ],
    ['危险操作：proto 标注严禁通过开放网关对外暴露；生产环境必须保持 RawQueryEnabled=false。'],
    true,
    '危险操作：proto 明确严禁通过开放网关对外暴露。只读 SQL 仍可能触达敏感数据，生产环境必须保持 RawQueryEnabled=false。',
  ),
]
