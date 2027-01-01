# iecscope 查询与数据分析指南

本文面向需要消费 IEC 104 时序数据的后端、前端和运维人员，说明每个接口解决什么问题、能查到什么、请求/返回怎么用，以及实际执行的 TDengine / 关系库 SQL。

接口字段以 `app/iecscope/iecscope.proto` 为准；能效专项细节见 [能效统计详解](./iecscope-queryenergy.md)。

## 1. 数据模型

```text
站点 Station（tag_station）
  └── 链路 Link（tag_link_id，由 link_key 标识的采集链路）
        └── 点位 Point（tag_point_id，104 的 coa + ioa）
              └── 绑定版本 BindingVersion（tag_binding_hash，点位 + 设备 + 业务类型派生；一张子表对应一个版本）
                    ├── 业务设备 Device（tag_device_id，点位映射维护，未配置为 __unassigned__）
                    └── 业务类型 BusinessType（tag_business_type，点位映射维护，未配置为 __unassigned__）
```

| 概念 | 字段 | 是否必有 | 说明 |
| --- | --- | --- | --- |
| 站点 | `station_id` | 是 | 业务站点，例如 `330KV` |
| 链路 | `link_id` | 是 | 采集链路，一条链路对应一台从站/规约设备 |
| 点位 | `point_id` | 是 | 全局唯一，格式 `<linkId>_<coa>_<ioa>`（明文十进制） |
| 绑定指纹 | `binding_hash` | 是（TAG） | `b + 50 位 base36(sha256(point_id \x1f device_id \x1f business_type))`，关系库映射 `binding_hash` 与子表 `tag_binding_hash` 同源 |
| 业务设备 | `device_id` | 是（TAG） | 点位映射维护；未配置时为 `__unassigned__` |
| 业务类型 | `business_type` | 是（TAG） | 业务类型编码；未配置时为 `__unassigned__` |

所有统计以**点位**为最小单位，链路维度固定用 `link_id`，不要用 `device_id` 当链路数口径。时序库按**绑定指纹版本子表**存储：`binding_hash` 在子表创建时写入 TAG 且不再修改；同一 `point_id` 因设备或业务类型变化会生成新的绑定指纹子表，旧版本子表及历史数据保留。按子表（`TBNAME`）统计得到的是版本数，按 `tag_point_id` 去重才是点位数。

## 2. 通用约定

### 2.1 时间

| 场景 | 格式 |
| --- | --- |
| 请求时间 | `yyyy-MM-dd HH:mm:ss`，例如 `2026-12-03 00:00:00` |
| 数据点时间 `ts` | `yyyy-MM-dd HH:mm:ss.SSSSSS`，微秒精度 |
| 统计/展示时间 `first_ts`、`last_ts` | `yyyy-MM-dd HH:mm:ss` |
| 时长 | Go duration，例如 `5m`、`1h`、`24h` |

- 时区固定 **Asia/Shanghai**，请求里不传时区；
- 请求时间为空字符串表示不限；
- **时间范围按整秒闭区间解释**：`start_time` 从该秒 `.000000` 起（含）；`end_time` 覆盖到该秒 `.999999`（含该秒内全部微秒记录）。例如 `end_time=2026-12-31 23:59:59` 会包含 `2026-12-31 23:59:59.123456`，避免秒级入参漏掉亚秒数据；分页游标边界仍按微秒精确比较；
- 数据点保留微秒，避免同一秒多条记录无法区分。

### 2.2 分页与整体返回

- **目录与规模统计整体返回**：`ListStations`、`ListLinks`、`QueryTypeStats` 是整体聚合结果，一次性返回全部条目，不做分页——聚合维度规模由部署决定（几十到几百），每页重新全量聚合反而导致跨页数据不一致；
- **计数统计整体返回**：`QueryCountStats` 返回按 `[start_time, end_time]` 补零铺满的完整时间轴，行集由服务端构造，不分页；
- **关系库常规分页**：`ListPoints`、`ListDevices` 走关系库，使用 `page_num` / `page_size`，响应返回 `total` / `page_num` / `page_size`；`page_num` 从 1 开始；
- **关系库游标分页**：`ListPointsByCursor`、`ListDevicesByCursor` 筛选口径分别与 `ListPoints`、`ListDevices` 一致，使用 `page_size + page_token + next_page_token`，无全表 COUNT 与深 OFFSET，避免百万级点位/设备表翻页抖动，适合下拉滚动加载；
- **时序数据游标分页**：`QueryLatest`、`QuerySeries`、`QueryRecords` 使用 `page_size + page_token + next_page_token`，`page_token` 是不透明游标，调用方只负责原样回传，空表示没有更多数据；
- **点位统计 keyset**：`QueryPointStats` 使用 `page_token`，游标与排序方式绑定，切换排序必须从首页开始；
- **能效统计有限 offset**：`QueryConsumption` / `QueryAnalogStats` / `QueryPointConsumption` / `QueryPointAnalogStats` 使用有限 offset 游标，排序与分页均下推 TDengine（窗口聚合查询带 ORDER BY 时 LIMIT/OFFSET 全局生效，TDengine 3.3.8.8 实测），Go 侧不做内存排序与切片。

### 2.3 空值与单位

- `device_id` / `business_type` 未配置时统一为 `__unassigned__`（关系库映射与 TDengine 标签同一口径），不是脏数据；
- 主值单位由业务点位映射维护，接口只返回原始数值；
- 累计量的主值是累计量信息体的 `value.counterReading`（推送报文为 `body.value.counterReading`，查询记录为 `counter.value.counterReading`），是计数器读数，不是已经换算的 kWh。

### 2.4 TDengine SQL 通用写法

- 库名 `iec104`，稳定表 `iec_*`，一次数据查询只查一张表；
- 点位对应子表：`TBNAME` 是绑定指纹版本子表名，格式 `<前缀>_<point_id>_<binding_hash>`；`tag_point_id` / `tag_binding_hash` / `tag_station` / `tag_link_id` / `tag_device_id` / `tag_business_type` 是标签；`tag_point_id` 不是子表唯一键，同一点位可能存在多张历史版本子表；
- 常用语法：
  - `GROUP BY TBNAME`：按绑定指纹版本聚合（不叠加 INTERVAL）；需要点位数时按 `tag_point_id` 去重；
  - `PARTITION BY TBNAME`：按绑定指纹版本分区；
  - `PARTITION BY tag_*`：按标签分区做窗口聚合；
  - `LAST_ROW(col)`：每个分区最后一行；
  - `INTERVAL(nu)`：按微秒窗口聚合；
  - `_wstart`：窗口起点；
- **窗口聚合不能用 `GROUP BY`**：TDengine 3.x 的窗口子句（`INTERVAL`）不允许与 `GROUP BY`
  一起使用，所有需要分组的窗口聚合只能用 `PARTITION BY tag`（或 `PARTITION BY TBNAME`）；
- 禁止 `SELECT DISTINCT ... ORDER BY tag_*`，TDengine 3.x 会报 `Executor internal error`。

### 2.5 记录结构：公共头 + 类型信息体

`QueryLatest`、`QueryRecords` 返回的 `PointRecord` 分两段：

- **公共头**：所有点位类型都有——`ts`、`point_id`、`station_id`、`link_id`、`device_id`、`coa`、`ioa`、`cot`、`asdu`、`asdu_type_id`、`body_time`、`body_raw`、`point_type`、`device_name`、`business_type`、`point_name`、`relation_binding_hash`、`tsdb_binding_hash`；`relation_binding_hash` 来自关系库映射当前值（缺失为空），`tsdb_binding_hash` 来自时序记录所属 `tag_binding_hash`，两者不同表示该记录属于历史绑定版本；`PointChange`、`PointStat`、`ConsumptionSample`、`AnalogSample`、`AlarmEvent` 同样返回这两个字段；
- **`body`**：按 `point_type` 命中 12 个信息体之一，字段名、编号与 `facade/streamevent/streamevent.proto` 的同名 message **完全一致**（结构对等，便于一套代码解析推送报文与查询记录）。

数据来源与派生口径：

- **原始字段**（`ioa`、`value`、`qds`/`qdp`、品质位、`msec`、时标等）直接取自时序库落库列；
- **地址字段 `coa` / `ioa` 以关系库映射行为准**（`QueryRecords` / `QueryChanges` / `QueryLatest` 按 `point_id` 批量回填）；映射缺失时回退解析 `point_id`（`<linkId>_<coa>_<ioa>`），时序库不再单独落 `tag_coa` / `tag_ioa`；
- **设备名称**（`device_name`）不落时序库，按 `(station, device_id)` 从关系库 `iec_device` 批量回填；
- **点位名称**（`point_name`）不落时序库，按 `point_id` 从关系库映射表 `iec_device_point_mapping` 批量回填；未配置时为空字符串；
- **纯展示派生字段**（`qdsDesc`、`qdpDesc`、`nva`）不落时序库，从 `body_raw` 解析取用——ieccaller 推送时已经算好，查询层不重算，口径与推送报文天然一致；
- **位串派生字段**（`bsi`、`st`/`cd`、成组启动事件 `gs/sl1/sl2/sl3/sie/srd/res1/res2`、输出电路 `gc/cl1/cl2/cl3/res1/res2/res3/res4`）时序库有同名落库列，查询层优先读列，列值为 `NULL` 时回退到 `body_raw` 解析；两者口径均来自 ieccaller。

因此记录类接口始终查询并返回 `body_raw`（原始报文本身只有几百字节，列宽 8KB 是上限而不是实际长度）；历史数据若 `body_raw` 为空，派生字段为空，其余字段不受影响。

```json
// 单点遥信（point_type=1）
{
  "ts": "2026-12-10 10:30:00.123456",
  "pointId": "h1h52i5nxbw9yhfa3m90_1_2001",
  "pointType": 1,
  "singlePoint": { "ioa": 2001, "value": true, "qds": 0, "qdsDesc": "QDS(00000000)[QDSGood]", "ov": false, "bl": false, "sb": false, "nt": false, "iv": false, "time": "" }
}

// 累计量（point_type=8）
{
  "pointType": 8,
  "counter": { "ioa": 5001, "value": { "counterReading": 1000, "seqNumber": 5, "hasCarry": false, "isAdjusted": false, "isInvalid": false }, "time": "" }
}

// 继电保护成组启动事件（point_type=10，event 逐位展开，含保留位）
{
  "pointType": 10,
  "packedStartEvent": {
    "ioa": 6002, "event": 5,
    "gs": true, "sl1": false, "sl2": true, "sl3": false, "sie": false, "srd": false,
    "res1": false, "res2": false,
    "qdp": 0, "qdpDesc": "QDP(00000000)[QDPGood]",
    "ei": false, "bl": false, "sb": false, "nt": false, "iv": false,
    "msec": 120, "time": "2026-06-05 14:30:00.000000"
  }
}

// 继电保护成组输出电路（point_type=11，oci 逐位展开，含保留位）
{
  "pointType": 11,
  "packedOutputCircuit": {
    "ioa": 6003, "oci": 10,
    "gc": false, "cl1": true, "cl2": false, "cl3": true,
    "res1": false, "res2": false, "res3": false, "res4": false,
    "qdp": 0, "qdpDesc": "QDP(00000000)[QDPGood]",
    "ei": false, "bl": false, "sb": false, "nt": false, "iv": false,
    "msec": 120, "time": "2026-06-05 14:30:00.000000"
  }
}
```

> **`body` 只是 proto 里 oneof 的名字，不会出现在 JSON 中**：序列化后信息体直接以分支键（`singlePoint`、`counter`…）挂在记录对象顶层，没有 `"body": {...}` 这一层。前端可以按 `point_type` 取对应键，也可以遍历这 12 个已知键取唯一的非空项，不必依赖字段顺序。

品质字的口径随信息体变化，**不要跨类型统一判断**：

| point_type | JSON 键（oneof 分支） | 品质字段 |
| --- | --- | --- |
| 1、2、3、4、5、6、7、12 | `singlePoint` … `packedSinglePoint` | `qds` + `ov/bl/sb/nt/iv` |
| 8 | `counter` | 品质在 `value` 内：`hasCarry` / `isAdjusted` / `isInvalid`，没有 `qds` |
| 9、10、11 | `protectionEvent` / `packedStartEvent` / `packedOutputCircuit` | `qdp` + `ei/bl/sb/nt/iv`，没有 `qds`，动作时间无效看 `ei` |
| 21 | 空 | 只能看 `body_raw` |

## 3. 接口总览

| 接口 | 解决的问题 | 典型使用者 |
| --- | --- | --- |
| `ListStations` | 有哪些站、每站链路数/点位数/设备数 | 首页、站点选择器 |
| `GetDashboardOverview` | 大屏概览：场站/链路/点位/设备总数与 Top N 场站排行 | 状态概览首页 |
| `ListLinks` | 某个站有哪些链路、每台链路点位数 | 链路列表 |
| `GetStationDetail` | 单站点点位/设备/业务类型绑定计数 | 站点详情 |
| `GetLinkDetail` | 单链路点位/设备/业务类型绑定计数 | 链路详情 |
| `ListPoints` | 某个站/链路/设备下的点位映射（关系库口径，页码分页） | 点位管理、导出筛选 |
| `ListPointsByCursor` | 同上筛选口径，按 `(station, link_key, coa, ioa, business_type, id)` 游标分页 | 点位下拉、滚动加载 |
| `CreatePointMapping` / `UpdatePointMapping` | 创建 / 编辑点位映射（代理 ieccaller，设备或业务类型变化时重算 `binding_hash`） | 点位管理、点位新增/编辑 |
| `BindDevicePoints` / `UnbindDevicePoints` | 批量绑定 / 解绑点位所属设备（重算 `binding_hash`） | 设备管理、批量绑定 |
| `BindBusinessTypePoints` / `UnbindBusinessTypePoints` | 批量绑定 / 解绑点位所属业务类型（重算 `binding_hash`） | 业务类型管理、批量绑定 |
| `DescribePointSubtable` / `ListPointSubtables` | 查看当前绑定指纹子表结构与标签 / 查询点位全部历史指纹子表 | 点位管理、标签与历史版本排查 |
| `QueryLatest` | 一批点位或一个链路当前最新值 | 实时监视、链路快照 |
| `QuerySeries` | 单个点位的历史曲线/降采样曲线 | 趋势图、报表 |
| `QueryRecords` | 按点位类型查询单/多点位原始记录明细 | 排查、审计、回放 |
| `QueryChanges` | 按离散状态点位类型查询时间窗内主值变化记录（旧值→新值） | 遥信变位、事件回溯 |
| `QueryAlarmEvents` | 按 `(ts, binding_hash, rule_code)` 游标分页查询告警发生记录 | 告警事件回溯 |
| `QueryAlarmCountStats` | 按年/月/日/时统计告警事件超表记录条数，支持场站/链路/设备/点位分组与告警类型过滤 | 状态概览近一年告警趋势、告警统计 |
| `QueryTypeStats` | 每种类型多少点位、多少数据、多少活跃 | 运维总览 |
| `QueryPointStats` | 每个点位多少数据、首末时间、最新值、断流 | 点表体检、TopN |
| `QueryConsumption` | 累计量窗口差值（用电量），按站/链路/设备汇总 | 能效分析、用电日报 |
| `QueryPointConsumption` | 指定点位集合的累计量窗口差值，每个绑定指纹版本每窗口一行 | 分项计量、重点回路 |
| `QueryAnalogStats` | 模拟量窗口均值/极值/条数，按站/链路/设备汇总 | 能效分析、趋势报表 |
| `QueryPointAnalogStats` | 按指定点位集合或站点/链路/设备/业务类型范围统计模拟量窗口均值/极值/条数 | 分项趋势、重点回路、整站/整设备点位级统计 |
| `QueryCountStats` | 按年/月/日/时统计窗口内记录条数（告警/事件计数） | 告警统计、事件报表 |
| `QueryRaw` | 自定义只读 SQL（仅内部） | 运维排查、临时分析 |
| `GetDataDictionary` | 点位类型/ASDU/品质/状态/命令等固定枚举 | 前端下拉、指令展示、枚举翻译 |
| `ListBusinessTypes` | 业务类型字典（来自关系库） | 业务类型下拉 |
| `ListDevices` | 设备下拉与设备管理分页（页码分页），按设备表分页并回填关联点位数 | 设备管理、导出筛选 |
| `ListDevicesByCursor` | 同上筛选口径，按 `(station, device_id)` 游标分页 | 设备下拉、滚动加载 |
| `CreateImportTask` | 创建设备表/点表台账异步导入任务（下载地址支持网关与 OSS） | 导入中心 |
| `ListImportTasks` | 分页查询导入任务状态、统计与失败原因 | 导入中心 |
| `StopImportTask` | 停止正在执行的导入任务（跨实例 MQTT 广播按 taskId 路由） | 导入中心 |
| `CreateExportTask` | 创建设备表/点表台账异步导出任务（XLSX/CSV，默认 CSV，流式写共享卷文件） | 下载中心 |
| `ListExportTasks` | 分页查询导出任务状态、进度与导出文件信息 | 下载中心 |
| `StopExportTask` | 停止正在执行的导出任务（跨实例 MQTT 广播按 taskId 路由） | 下载中心 |
| `ListTables` | 超表与列/标签结构 | 自定义 SQL 对象树 |
| `DescribeTable` | 单张超表的列/标签、业务注释与 CREATE STABLE | SQL 管理器表详情 |
| `GetStorageStats` | 数据库配置、磁盘占用、超表/子表总数 | 存储容量与配置概览 |
| `ListStableStats` | 每张超表的列/标签数、子表数量、结构更新时间与数据块占用/压缩统计 | 超表明细 |
| `GetStableDataMetrics` | 按需统计超表数据行数与首末时间（扫描数据块） | 超表数据行数对比 |
| `GetClusterStats` | 集群、DNode/MNode 与当前库 VGroup 状态 | 集群节点拓扑 |
| `GetWriteStats` | 全部应用汇总的原始写入累计值、耗时 | 写入吞吐 |
| `GetQueryStats` | 连接数、请求量、慢查询与当前正在执行的 SQL/操作汇总 | 查询吞吐 |
| `ListRunningQueries` | 当前正在执行的 SQL/操作与执行信息（游标分页，按执行时长从长到短；`perf_queries` 含写入、查询、删除等） | 慢 SQL/卡执行排查 |
| `ListStorageApps` | perf_apps 每个接入应用的写入/查询明细（常规分页） | 接入应用排查 |
| `DeletePointSubtable` | 按超表 + 点位 + 绑定指纹删除单个版本子表及其数据 | 点位映射页「删除点表」 |
| `ClearPointSubtable` | 按超表 + 点位 + 绑定指纹清空单个版本子表数据，保留子表结构与标签 | 点位映射页「清空数据」 |
| `ClearStableData` | 清空单张超表下全部子表数据，保留结构 | 存储运维页「清空数据」 |
| `ListTsmas` | 查询当前库 TSMA 物化聚合定义、目标超表、关联流状态 | 存储运维页「物化聚合 TSMA」 |
| `DropTsma` | 删除指定 TSMA（同时删除隐藏结果超表与预聚合结果） | 存储运维页「删除 TSMA」 |
| `ListStreams` | 查询当前库流式计算定义、状态、延迟与吞吐 | 存储运维页「流式计算」 |
| `StopStream` | 停止指定流，保留定义、进度与结果 | 存储运维页「停止流」 |
| `StartStream` | 启动指定流，从保存进度继续消费 | 存储运维页「启动流」 |
| `DropStream` | 删除指定流定义与任务，输出表和历史保留 | 存储运维页「删除流」 |

> **单类型规则**：`QueryLatest`、`QuerySeries`、`QueryRecords`、`QueryChanges`、`QueryPointStats`、`QueryAnalogStats`、`QueryPointAnalogStats`、`QueryCountStats` 必须指定单个 `point_type`，一次只查一种业务模型；`QuerySeries` 用 `point_id` 查单点位，`QueryRecords` 用 `point_ids` 查单/多点位（为空表示该类型全部点位，必须带起止时间）；`QueryConsumption` / `QueryPointConsumption` 只查累计量，同样无需 `point_type`；`ListPoints` 走关系库元数据口径，支持 `point_types` 多选过滤；`ListStations`、`ListLinks` 为聚合目录接口，不接受点位类型过滤。
>
> **device_ids / link_ids 规则**：`Scope` 使用 `link_ids`（最多 100 个）与 `device_ids`（最多 100 个）做多选过滤，均为数组；`ListPoints` 顶层为 `link_ids`（最多 200 个）与 `device_ids`（最多 100 个）；`ListDevices` 顶层为 `link_ids`（最多 200 个）、`point_ids`（最多 200 个）与 `device_ids`（最多 100 个）。
>
> **point_ids 规则**：`ListPoints`、`ListDevices`、`QueryRecords` 使用顶层 `point_ids`（最多 200 个）；`QueryLatest`、`QueryPointConsumption`、`QueryPointAnalogStats` 以及 `QueryCountStats` 的 `group_by=POINT` 使用 `scope.point_ids`（`QueryPointAnalogStats` 的 point_ids 为可选，为空时按 scope 范围过滤且需至少一个站点/链路/设备/业务类型/绑定指纹条件）；全部统计接口（含聚合级 `QueryConsumption`、`QueryAnalogStats`）也支持可选携带 `scope.point_ids` 作为点位子集过滤。
>
> **binding_hashes 规则**：`Scope.binding_hashes`（供 `QueryLatest`、`QueryChanges`、`QueryAlarmEvents` 与全部统计接口使用）、`QueryRecords.binding_hashes` 和 `QuerySeries.binding_hashes` 均支持多选绑定指纹（最多 100 个，51 位规范绑定指纹），按 `tag_binding_hash` 精确过滤，用于只查看某个当前或历史指纹版本的数据；不传表示不按指纹限制。`QueryLatest` 在关系库点位目录上按 `binding_hash` 过滤，其余时序查询在 TDengine 查询条件中追加 `tag_binding_hash IN (...)`。
>
> **point_type 编号**：与消息体 `pointType`（业务汇总分类）是**同一套编号**——0 为未指定（`UNSPECIFIED`），有效类型从 1 开始：单点 1 … 成组单点 12、未知 21。前端从推送消息、`ListTypeCh` 或数据字典拿到的数值可直接回传本服务查询参数。数据类接口的 `pointType` 为必填 int32 编号；省略或显式传 0 都会被服务端拒绝，不再按单点遥信兜底。

## 4. 目录类接口

> 目录类接口已改为**关系库元数据口径**，只返回站点/链路的点位数与链路数，不再查询 TDengine，也不再返回活跃点位/数据量/首末时间（这些指标依赖时序库全表扫描，在大量子表场景下开销不可控）。

### 4.0 GetDashboardOverview：大屏概览

**能做什么**

- 状态概览首页一次拿到场站/链路/点位/设备总数与 Top N 场站排行（按点位数倒序、同值按 `station_id` 升序）；
- 前端按 Top N 场站点位数与总点位数差值计算「其他」并绘制分布图。

**请求参数**

| 参数 | 说明 |
| --- | --- |
| `top_n` | 返回的场站排行数量，默认 10，最大 20 |

**返回**

`GetDashboardOverviewRes`：`station_count`（链路表去重场站数）、`link_count`（链路表链路总数）、`point_count`（点位映射总点数）、`device_count`（设备表设备总数）、`top_stations`（`StationItem` 排行列表）。

**SQL（关系库）**

```sql
SELECT COUNT(DISTINCT station) AS station_count, COUNT(*) AS link_count FROM iec_link;
SELECT COUNT(*) AS point_count FROM iec_device_point_mapping WHERE is_deleted = 0;
SELECT COUNT(*) AS device_count FROM iec_device WHERE is_deleted = 0;

SELECT m.station AS station_id,
       COALESCE(l.link_count, 0) AS link_count,
       COUNT(*) AS point_count,
       COALESCE(d.device_count, 0) AS device_count
FROM iec_device_point_mapping m
LEFT JOIN (SELECT station, COUNT(*) AS link_count FROM iec_link WHERE is_deleted = 0 GROUP BY station) l ON l.station = m.station
LEFT JOIN (SELECT station, COUNT(*) AS device_count FROM iec_device WHERE is_deleted = 0 GROUP BY station) d ON d.station = m.station
WHERE m.is_deleted = 0
GROUP BY m.station, l.link_count, d.device_count
ORDER BY point_count DESC, station_id ASC
LIMIT <top_n>;
```

### 4.1 ListStations：站点目录

**能做什么**

- 站点下拉框；
- 每站链路数、点位数；
- 快速了解站点规模。

**请求参数**

| 参数 | 说明 |
| --- | --- |
| `station_id` | 可选，精确过滤某个站 |
| `page_num` | 页码，从 1 开始，默认 1 |
| `page_size` | 每页条数，默认 50，最大 200 |

**返回**

`ListStationsRes`：`items`（`StationItem`：`station_id`、`link_count`、`point_count`、`device_count`）与 `total`。

**SQL（关系库）**

```sql
-- 站点清单与链路数来自链路表 iec_link
SELECT station AS station_id, COUNT(*) AS link_count
FROM iec_link
WHERE is_deleted = 0 AND station = '<station_id>' -- 可选
GROUP BY station
ORDER BY station
LIMIT <page_size> OFFSET (<page_num - 1) * <page_size>;

-- 点位数实时聚合点位映射表
SELECT station, COUNT(*) AS point_count
FROM iec_device_point_mapping
WHERE is_deleted = 0 AND station IN (...)
GROUP BY station;

-- 设备数按站点从设备表汇总后合并
SELECT station, COUNT(*) AS cnt
FROM iec_device
WHERE is_deleted = 0 AND station IN (...)
GROUP BY station;
```

### 4.2 ListLinks：链路目录

**能做什么**

- 某个站下的链路列表；
- 每台链路的点位数。

**请求参数**

| 参数 | 说明 |
| --- | --- |
| `station_id` | 可选，精确过滤某个站 |
| `link_key` | 可选，精确过滤某条链路业务键 |
| `page_num` | 页码，从 1 开始，默认 1 |
| `page_size` | 每页条数，默认 50，最大 200 |

**关键字段**

`link_key`、`link_id`、`station_id`、`host`、`port`、`point_count`。链路清单与 `host` / `port` 来自链路表 `iec_link`（由 `ieccaller` 启动时按 `IecServerConfig` 自动同步），点位数实时聚合点位映射表；链路身份以 `link_key` / `link_id` 为准。

**SQL（关系库）**

```sql
-- 链路清单来自链路表 iec_link，点位数实时聚合点位映射表
SELECT l.station AS station_id,
       l.link_key,
       l.link_id,
       l.host,
       l.port,
       COUNT(m.id) AS point_count
FROM iec_link l
LEFT JOIN iec_device_point_mapping m
       ON m.link_id = l.link_id AND m.is_deleted = 0
WHERE l.is_deleted = 0
  AND l.station = '<station_id>'  -- 可选
  AND l.link_key = '<link_key>'   -- 可选
GROUP BY l.station, l.link_key, l.link_id, l.host, l.port
ORDER BY l.station, l.link_key
LIMIT <page_size> OFFSET (<page_num - 1) * <page_size>;
```


### 4.2.1 GetStationDetail / GetLinkDetail：站点 / 链路详情

**能做什么**

- 站点详情/链路详情页展示点位、设备、业务类型的绑定情况，以及未绑定数量；
- `station_id` 必填，链路详情还要求 `link_key` / `link_id` 至少传一个，统计始终收敛在单站点或单链路内，避免大站全表聚合。

**计数口径**

| 字段 | 口径 |
| --- | --- |
| `point_count` | 点位映射总数 |
| `bound_point_count` | `device_id` 不是 `__unassigned__` 的点位数 |
| `unbound_point_count` | `device_id` 为 `__unassigned__` 的点位数 |
| `business_type_bound_point_count` | `business_type` 不是 `__unassigned__` 的点位数 |
| `business_type_unbound_point_count` | `business_type` 为 `__unassigned__` 的点位数 |
| 站点 `device_count` | `iec_device` 中该站点的设备总数 |
| 站点 `bound_device_count` / `unbound_device_count` | 设备表中至少关联 1 个点位的设备数 / 没有任何关联点位的设备数 |
| 链路 `device_count` | 该链路下点位关联的去重设备数（排除未分配设备） |

**返回**

- `GetStationDetailRes`：`station_id`、`link_count`、`point_count`、`device_count`、`bound_device_count`、`unbound_device_count`、`bound_point_count`、`unbound_point_count`、`business_type_bound_point_count`、`business_type_unbound_point_count`；
- `GetLinkDetailRes`：`station_id`、`link_key`、`link_id`、`host`、`port`、`point_count`、`bound_point_count`、`unbound_point_count`、`device_count`、`business_type_bound_point_count`、`business_type_unbound_point_count`。

> 点位映射表已增加联合索引 `idx_iec_device_point_mapping_station_binding (station, link_key, link_id, device_id)`，单站/单链路统计走索引范围扫描；已有生产库需执行对应 `CREATE INDEX` 迁移。
>
> 点表管理列表与点表台账导出统一按业务顺序排序，并新增排序索引 `idx_iec_device_point_mapping_export_order (station, link_key, coa, ioa, business_type)`（由模型 gorm tag 自动维护），保证台账阅读顺序与分页列表一致。

### 4.3 ListPoints：点位映射目录

**能做什么**

- 组态页面选点、点位管理；
- 按站点/链路/设备/业务类型/点位类型列出点位映射；
- 拿到 `point_id` 后再查曲线或最新值。

> 该接口已从时序库切换为**关系库点位映射口径**，返回的是 `iec_device_point_mapping` 配置行，不是 TDengine 子表；因此不受“点位未落库就不会出现”的限制。

**请求参数**

| 参数 | 说明 |
| --- | --- |
| `station_id` | 业务站点过滤，可选 |
| `link_ids` | 链路技术标识多选，最多 200 个；由 `link_key` 派生 `h + base36(link_key)` |
| `device_ids` | 业务设备多选，最多 100 个；优先级高于 `device_id` |
| `point_ids` | 点位多选，最多 200 个；优先级高于 `keyword` |
| `device_id` | 单个业务设备过滤，可选；优先级低于 `device_ids` |
| `business_type` | 业务类型编码过滤，可选 |
| `point_types` | 点位类型多选过滤，可选，最多 20 个，取值为 `PointType` 枚举（与消息体 `pointType` 同一套编号）；为空表示全部类型 |
| `keyword` | 点位 ID / 点位名称 / 设备 ID / 设备名称模糊匹配，可选 |
| `page_size` | 每页条数，默认 50，最大 200 |
| `page_num` | 页码，从 1 开始 |

**返回**

`PointMappingItem`：`id`、`create_time`、`update_time`、`station_id`、`link_key`、`link_id`、`point_id`、`binding_hash`、`coa`、`ioa`、`device_id`、`device_name`、`device_type`、`point_name`、`business_type`、`point_type`、`enable_push`、`description`、`ext1`~`ext5` 等映射全量字段；`device_type` 来自 `iec_device.device_type`，设备未配置或未分类时为空；从站 `host` / `port` 属于链路表 `iec_link`，不在点位映射响应中返回。

- `device_name` 来自设备表 `iec_device`，映射表不冗余存储；
- `point_type` 来自映射表 `point_type`，0 表示未指定；首次收到该点位 ASDU 自动创建映射时写入；
- `point_name` 来自映射表 `point_name`，未维护时为空字符串；目录接口直接取映射表，记录、实时与统计接口按 `point_id` 从关系库回填，聚合行没有 `point_id` 时为空；
- `point_id` 必填非空（NOT NULL），由 `link_id + coa + ioa` 推导，格式 `<linkId>_<coa>_<ioa>`；
- `binding_hash` 由 `point_id`、`device_id`、`business_type` 派生，后两者变化时关系库映射行与 `binding_hash` 一起更新，后续写入落入新的指纹子表；`point_name`、`enable_push` 等展示/推送字段变化不影响指纹；
- 前端校验关系库 `coa` / `ioa` 与 `point_id` 编码地址是否一致（如手工改库导致漂移）：不一致时在点位管理列表、绑定点位列表、点位详情、子表结构与标签弹窗及实时快照中以橙色标签 / 告警提示标记；
- 列表按 `station ASC, link_key ASC, coa ASC, ioa ASC, business_type ASC, id ASC` 排序，与点表台账导出顺序保持一致；
- 响应同时返回 `total`、`page_num`、`page_size`，前端按常规页码分页即可。
- 点位下拉等需要连续加载的场景使用 `ListPointsByCursor`：筛选参数与 `ListPoints` 相同，去掉 `page_num`，改为 `page_token`，响应只返回 `items` 与 `next_page_token`（不返回 `total`）。排序与 `ListPoints` 一致，按 `(station, link_key, coa, ioa, business_type, id)` keyset 翻页；`QueryLatest` 复用同一套关系库点位游标与排序实现。

**SQL（关系库）**

```sql
SELECT m.id, m.create_time, m.update_time,
       m.station AS station_id, m.link_key, m.link_id,
       m.point_id, m.binding_hash, m.coa, m.ioa,
       m.device_id, d.device_name, m.point_name,
       m.business_type, m.point_type, m.enable_push, m.description,
       m.ext_1, m.ext_2, m.ext_3, m.ext_4, m.ext_5
FROM iec_device_point_mapping m
LEFT JOIN iec_device d
       ON d.station = m.station AND d.device_id = m.device_id
WHERE m.station = '<station_id>'              -- 可选
  AND m.link_id IN ('<link_id1>', '<link_id2>') -- 可选
  AND m.device_id IN ('<device1>', '<device2>') -- 可选，优先于单设备过滤
  AND m.point_id IN ('<id1>', '<id2>')        -- 可选，优先于 keyword
  AND m.business_type = '<type>'              -- 可选
  AND m.point_type IN (1, 2, 7)               -- 可选，点位类型多选
  AND (m.point_id LIKE '%<kw>%' OR m.point_name LIKE '%<kw>%'
       OR m.device_id LIKE '%<kw>%'
       OR d.device_name LIKE '%<kw>%')        -- 可选
ORDER BY m.id DESC
LIMIT <page_size> OFFSET (<page_num - 1) * <page_size>;
```

分页总数使用同一组 `WHERE` 条件执行 `COUNT(*)`。`id` 为 UUID v7，倒序等价于按创建时间倒序。

### 4.4 点位映射维护接口

点位新增/编辑、批量绑定/解绑设备、批量绑定/解绑业务类型统一由 `iecscope` 代理 `ieccaller` 落关系库；写入时按合并后的 `point_id` / `device_id` / `business_type` 重算 `binding_hash`，随后调用 `ieccaller.ClearPointMappingCache` 清理对应点位映射缓存。TDengine 子表 TAG 创建后不可变，因此写接口不再刷新已落库子表标签、也不再返回 `synced` / `skipped`；绑定关系变化后新数据自动写入新的指纹子表，旧子表与历史数据保留。

| 接口 | 请求要点 | 说明 |
| --- | --- | --- |
| `CreatePointMapping` | `deptCode`、`pointType`、`station`、`linkKey`、`coa`（1~65535）、`ioa`（0~16777215）必填；`deviceId`、`pointName`、`businessType`、`enablePush`（前端必传 0/1）、`description`、`ext1`~`ext5` 可选 | 按 `(link_id, coa, ioa)` 创建映射，`link_id` / `point_id` / `binding_hash` 自动推导；`linkKey` 必须在链路表 `iec_link` 中存在且归属同场站；`deviceId` 非 `__unassigned__` 时必须在同场站设备表中存在，`businessType` 非 `__unassigned__` 时必须已配置且启用 |
| `UpdatePointMapping` | `id`、`deptCode`、`pointType` 必填；整条表单提交 `deviceId`、`pointName`、`businessType`、`description`、`ext1`~`ext5`；`enablePush` 不传保持原值 | 留空字段清空，`deviceId` / `businessType` 留空恢复 `__unassigned__`；`deviceId` / `businessType` 非未分配时分别校验同场站设备存在、业务类型已配置且启用；停推用 `enablePush=0`；设备或业务类型变化时同步更新 `binding_hash` |
| `BindDevicePoints` | `station`、`deviceId`、`pointIds`（最多 200 个） | 仅未绑定设备的点位可绑定，点位与设备必须属于同一场站；更新 `device_id` 并重算 `binding_hash` |
| `UnbindDevicePoints` | `station`、`deviceId`、`pointIds`（最多 200 个） | 需全部当前绑定到该设备；解绑后 `device_id` 恢复 `__unassigned__` 并重算 `binding_hash` |
| `BindBusinessTypePoints` | `station`、`businessType`、`pointIds`（最多 200 个） | 仅未绑定业务类型的点位可绑定；业务类型必须已配置且启用，重算 `binding_hash` |
| `UnbindBusinessTypePoints` | `station`、`businessType`、`pointIds`（最多 200 个） | 需全部当前绑定到该业务类型；解绑后 `business_type` 恢复 `__unassigned__` 并重算 `binding_hash` |

```json
// CreatePointMapping / UpdatePointMapping 响应
{"pointId": "h1jaznsxoz9hrdxfpc8h_1_2000"}
```

批量绑定/解绑成功响应无业务字段，失败通过 gRPC 错误返回。

## 5. 实时数据

### 5.1 QueryLatest：最新快照

**能做什么**

- 链路详情页一次性拿一个类型的全部点位最新值；
- 首页/大屏实时数据；
- 判断点位是否有落库记录（`record` 是否为空）。

**用法**

```json
// 指定一批点位
{"scope": {"pointIds": ["h..._1001_2001", "h..._1001_2002"]}, "pointType": 7}

// 按链路取一个类型的全部点位
{"scope": {"stationId": "330KV", "linkIds": ["h22msa3mecrphqy0nhjmcms"]}, "pointType": 7}
```

**取数流程与 SQL**

`QueryLatest` 分两段执行：

1. 先从关系库 `iec_device_point_mapping` 按 `(station, link_key, coa, ioa, business_type, id)` 自然顺序游标分页定位当页点位（过滤条件与 `ListPoints` 同口径，额外限定 `point_type`），避免在 TDengine 超表上按子表 tag 枚举全量点位；该排序与游标实现与 `ListPointsByCursor` 复用同一套代码；
2. 再用当页点位在关系库中的 `binding_hash` 一次批量查询 TDengine 最新记录（按 `tag_binding_hash IN (...)` 限定当前绑定版本子表），点位/设备名称直接取映射行与预加载设备，无需额外名称查询。

关系库目录分页 SQL：

```sql
SELECT *
FROM iec_device_point_mapping
WHERE is_deleted = 0
  AND point_type = 7
  AND station = '330KV'
  AND (station, link_key, coa, ioa, business_type, id) > (?, ?, ?, ?, ?, ?)
ORDER BY station ASC, link_key ASC, coa ASC, ioa ASC, business_type ASC, id ASC
LIMIT 51;                       -- page_size + 1，用于判断是否有下一页
```

游标为上一页最后一条记录的 `(station, link_key, coa, ioa, business_type, id)` 六列元组；首页省略元组比较条件。`id` 为主键，作为最后兜底键保证多列排序翻页不重复、不遗漏。

时序库按点位集合取每个点位最新一行：

```sql
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_binding_hash  AS binding_hash,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       LAST_ROW(ts)           AS ts,
       LAST_ROW(asdu)         AS asdu,
       LAST_ROW(asdu_type_id) AS asdu_type_id,
       LAST_ROW(cot)          AS cot,
       LAST_ROW(ioa_value)    AS ioa_value,   -- 值列按超表不同
       LAST_ROW(qds)          AS qds,
       LAST_ROW(ov)           AS ov,
       LAST_ROW(bl)           AS bl,
       LAST_ROW(sb)           AS sb,
       LAST_ROW(nt)           AS nt,
       LAST_ROW(iv)           AS iv,
       LAST_ROW(ext_1)        AS ext_1
       -- 其余普通列按超表 schema 逐个 LAST_ROW(col)
FROM iec104.iec_measured_value_float
WHERE tag_binding_hash IN ('<binding_hash1>', '<binding_hash2>')
PARTITION BY TBNAME;
```

`body_raw` 与其他普通列一样始终选择：它既是原始报文，也是 `qdsDesc`/`qdpDesc`/`nva` 等展示型派生字段的来源。普通列按超表 schema 全部走 `LAST_ROW(col)`；
`LAST_ROW + PARTITION BY TBNAME` 是 TDengine 按子表取最新行的标准写法，不要用逐点 `ORDER BY ts DESC LIMIT 1`。位串解析列（`bsi`、`st`/`cd`、`gs/sl1/sl2/sl3/sie/srd/res1/res2`、`gc/cl1/cl2/cl3/res1/res2/res3/res4`）也随普通列一并返回，列值为空时查询层回退 `body_raw`。

> 点位目录以关系库映射表为准：只查询关系库 `point_id` 对应的当前 `binding_hash` 子表，当前绑定版本尚无数据/子表时 `record` 为空（历史版本子表数据不会混入当前最新快照）；只在时序库存在 tag 但关系库没有映射的点位不再出现在结果中。`point_type` 按映射表字段过滤，导入台账与首个 ASDU 初始化映射时写入，`0` 表示未指定。

响应中 `items[].point` 带 `binding_hash`，`items[].point` 与 `items[].record` 都带 `point_name`，由服务按 `point_id` 从关系库映射表回填；`record` 另带 `relation_binding_hash` / `tsdb_binding_hash`。

## 6. 历史数据

### 6.1 QuerySeries：曲线

`point_type` 必填，服务端按类型直接定位超表与主值列，不再反查 `information_schema`；`UNSPECIFIED`（0）与 `UNKNOWN` 类型显式拒绝，点位未落库或类型不匹配时按空结果返回。`point_id` 为单个点位；查询按 `tag_point_id` 过滤，会包含该点位所有绑定版本子表的历史数据。

**原始点**

```sql
SELECT ts, ioa_value
FROM iec104.iec_measured_value_float   -- 按 point_type 定位对应超表与主值列
WHERE tag_point_id = '<point_id>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
ORDER BY ts ASC
LIMIT <page_size + 1>;
```

**降采样**

```sql
SELECT _wstart AS ts,
       AVG(ioa_value) AS point_value
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
INTERVAL(3600000000u)          -- 1h，单位微秒
ORDER BY _wstart ASC
LIMIT <page_size + 1>;
```

- `COUNT` 不做 CAST；三类模拟量（`MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT`）其余聚合函数也不做 CAST，直接作用在 `ioa_value` 上以命中原始超表 TSMA，非模拟量仍统一 `CAST(... AS DOUBLE)` 兼容 BOOL 等类型；
- 24h 及整天窗口使用自然日 `INTERVAL(Nd)`，按连接时区（Asia/Shanghai）本地零点对齐；非整天固定窗口通过 `interval_offset` 对齐上海本地零点网格；固定时长 `INTERVAL(24h)` 仍按 UTC 对齐，不能替代自然日单位；
- 原始点正序游标为 `ts + 1µs`，倒序为 `ts - 1µs`；
- 降采样正序游标为 `窗口起点 + interval`，倒序为 `窗口起点 - 1µs`（先排除已返回窗口，再由 INTERVAL 重新对齐），避免跳过或截断紧邻窗口。

### 6.2 QueryRecords：原始记录

```sql
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_binding_hash  AS binding_hash,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       ts,
       msg_id, trace_id, host_v, port_v,
       asdu, asdu_type_id, point_type, cot, body_time,
       ioa_value, qds, ov, bl, sb, nt, iv,
       body_raw
-- 其余 ext_1 ~ ext_5 等普通列按超表 schema 一并选择
FROM iec104.iec_measured_value_float
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
  AND tag_station = '<station_id>'                       -- 可选
  AND tag_link_id IN ('<link_id_1>')                      -- 可选
  AND tag_business_type IN ('<business_type>')            -- 可选
  AND tag_point_id IN ('<point_id_1>', '<point_id_2>')   -- point_ids 为空时省略
  AND cot IN (3, 20)                                      -- 传送原因多选，可选
  AND ioa_value > 0                                       -- 数值区间，可选
ORDER BY ts DESC, tag_binding_hash DESC
LIMIT <page_size + 1>;
```

`point_type` 必填：类型直接决定超表与主值列，服务不再反查 `information_schema.ins_tags`。
`point_ids` 最多 200 个，为空表示查询该类型下全部点位，此时必须同时指定起止时间，避免整表无界扫描。
`station_id` 可选，按 `tag_station` 过滤；`link_ids` 可选，多选链路（最多 100 个）；`business_types` 可选，多选业务类型（最多 50 个）；三者在不指定点位时同样生效，把整类查询限定在指定范围内，避免跨站扫描。
`cots` 可选，多选传送原因数值列表（取值 0~47，最多 64 个），空表示全部；选项与文案由前端字典自行定义。

分页游标是 `(ts, binding_hash)` 复合键：同一采集周期或多绑定版本的记录 `ts` 可能相同，
只用 `ts` 做 keyset 会跳过同时间的其他记录。正序按 `ts ASC, tag_binding_hash ASC` 翻页，
倒序按 `ts DESC, tag_binding_hash DESC`，`page_token` 仍是不透明游标，调用方原样回传即可。
返回记录的 `relation_binding_hash` 是关系库当前映射指纹，`tsdb_binding_hash` 是记录所属子表指纹；两者不同表示历史绑定版本数据。

主值过滤 `value_filter`：

- `range`：数值开闭区间，只对数值型点位生效（标度化/归一化/短浮点遥测、累计量、步位置）；
  `min_value` / `max_value` 用 `optional` 表达"是否限制该侧"，`0` 是合法边界；
  标度化/归一化是协议原始整数，区间按落库原始值比较，不含工程量系数；
  整型主值与浮点边界由 TDengine 直接按数值提升比较，不需要 CAST；
- `bool_value`：单点遥信三态，不传表示全部，`true` 表示合/动作，`false` 表示分/未动作；
- `double_point_values`：双点遥信双点状态多选，空表示全部，取值 `0` 中间/不确定、`1` 开、`2` 合、`3` 不确定。

`range`、`bool_value`、`double_point_values` 三者互斥，同时传多个返回参数错误；类型与过滤字段不匹配、双点状态越界也返回参数错误。

`body_raw` 与其他普通列一样始终返回；它是原始报文，也是 `qdsDesc`/`qdpDesc`/`nva` 等展示型派生字段的来源。
值列与品质列按超表不同：`iec_integrated_totals` 使用 `counter_reading`、`is_invalid` 与内部品质位，
保护事件类使用 `event`/`oci`/`scd` 与 QDP 列，普通遥测/遥信使用 `ioa_value` 与 QDS 列。
保护事件类的位串解析列可直接从时序库读取：成组启动事件用 `gs/sl1/sl2/sl3/sie/srd/res1/res2`，
输出电路用 `gc/cl1/cl2/cl3/res1/res2/res3/res4`，成组单点用 `st/cd`；记录接口会把这些列映射为
`pointType=10/11/12` 信息体中的对应布尔字段或字符串字段。
返回的每条 `PointRecord` 都带 `point_name`，服务按本次结果行里的 `point_id` 从关系库批量回填。

### 6.3 QueryChanges：变位查询

仅支持离散状态类点位类型：单点遥信(1)、双点遥信(2)、步位置(5)、32位状态(6)、带变位检出的成组单点(12)；遥测/累计量等类型直接返回参数错误。`start_time`、`end_time` 必填，`scope` 支持站点/链路/设备/业务类型/点位过滤（point_ids 最多 200 个）。

服务端按绑定指纹版本子表（`PARTITION BY TBNAME`）用 TDengine 窗口函数 `LAG` 取上一条记录，外层只保留 `prev_value IS NOT NULL AND prev_value <> point_value` 的行；窗口内每个版本子表的第一条记录只作基线不返回，变位以相邻两条记录的主值变化判定。

```sql
SELECT ts, prev_ts, point_id, binding_hash, station_id, link_id,
       device_id, business_type, point_value, prev_value
FROM (
  SELECT ts,
         tag_point_id      AS point_id,
         tag_binding_hash  AS binding_hash,
         tag_station       AS station_id,
         tag_link_id       AS link_id,
         tag_device_id     AS device_id,
         tag_business_type AS business_type,
         ioa_value         AS point_value,
         LAG(ioa_value) OVER (PARTITION BY TBNAME ORDER BY ts) AS prev_value,
         LAG(ts)        OVER (PARTITION BY TBNAME ORDER BY ts) AS prev_ts
  FROM iec104.iec_single_point
  WHERE ts >= '<start_time>' AND ts <= '<end_time>'
    AND tag_station = '<station_id>'          -- 可选
    AND tag_point_id IN ('<point_id_1>')       -- 可选
) AS changes
WHERE prev_value IS NOT NULL
  AND prev_value <> point_value
  AND (ts > '<cursor_ts>' OR (ts = '<cursor_ts>' AND binding_hash > '<cursor_binding_hash>'))
ORDER BY ts DESC, binding_hash DESC
LIMIT <page_size + 1>;
```

返回的 `PointChange` 包含变位时刻 `ts`、上一次时间 `prev_ts`、旧值 `prev_value`、新值 `value`（单点遥信为 0/1，双点为 0~3，其余为整数原始值）、`value_type`、`relation_binding_hash` / `tsdb_binding_hash` 以及点位/设备/站点/链路/业务类型元数据；`point_name` 与 `device_name` 从关系库回填。分页游标为 `(ts, binding_hash)` 复合键，支持 `desc` 倒序，`page_token` 原样回传即可。

### 6.4 QueryAlarmEvents：告警事件查询

仅返回首次告警，恢复值只关闭窗口。单点、双点仅对业务类型 `alarm` 且 COT=3 的 1、3 开窗，COT=3/20 分别以 0、1 或 2 关窗。双点过渡态 0 保持窗口状态。湿度使用启用的业务编码 `humidity`，点位单位为 %，COT=1/2/3/20，超过 75 或低于 10 开窗，回到对应界限即关窗。IV 或 NT 为真的记录不参与计算。

初始化 `iec104` 库和原始超表后，执行 [tdengine_stream.sql](../../model/sql/tdengine_stream.sql) 第 5 节创建全部告警流，再执行 [tdengine_tsma.sql](../../model/sql/tdengine_tsma.sql) 第 7 节创建小时计数 TSMA。四条流共写 `iec_alarm_event`，使用 TDengine 3.4.5.0。

告警子表按 `ae_<point_id>_<binding_hash>` 命名，便于按点位定位告警，并区分同一点位的不同绑定版本。

新增规则按现有流的字段顺序和类型写入 `iec_alarm_event`。子表内使用 `ts` 与 `rule_code` 作为复合主键，直接保留源记录微秒时间。规则编码以小写字母开头，仅包含小写字母、数字和下划线，最多 64 个字符。

例如，温度点位的上下限按点表确定，可用 `tag_business_type = 'temperature' AND tag_point_id IN ('<point_id>')` 限定规则适用范围。

- `start_time` / `end_time` 必填，`yyyy-MM-dd HH:mm:ss`
- `scope` 支持 `station_id`、`link_ids`、`point_ids`、`device_ids`、`business_types`
- `page_size` 默认 100、最大 1000，`page_token` 为下一页游标，`desc` 控制倒序/正序
- `alarm_type`、`rule_code`、`point_type` 可选，分别精确匹配告警类型、规则编码和原始点位类型。
- `msg_ids` 可选：消息 ID 多选过滤，最多 200 个，按 `msg_id` 精确匹配，空集合表示不过滤
- 返回字段：`ts`、`station_id`、`link_id`、`point_id`、`point_name`、`coa`、`ioa`、`device_id`、`device_name`、`device_type`、`business_type`、`point_type`、`asdu_type_id`、`alarm_type`、`rule_code`、`threshold`（仅越限）、`ioa_value`（double）、`qds`、`ov`、`bl`、`sb`、`nt`、`iv`、`qds_desc`、`cot`、`body_raw`、`msg_id`、`trace_id`、`relation_binding_hash`、`tsdb_binding_hash`；点位/设备名称、设备类型与 coa/ioa 由关系库映射回填，设备 ID 以关系库映射优先、映射缺失回退时序 tag；映射缺失时回退解析 `point_id`

## 7. 运维统计

统计结果中的 `device_name`、`point_name` 均由服务按结果行里的 `device_id` / `point_id` 从关系库批量回填，不依赖时序库冗余列；聚合维度没有 `point_id` 时 `point_name` 为空，`group_by=DEVICE` 时 `device_name` 才有值。

### 7.1 QueryTypeStats：类型统计

每种类型固定执行三组 SQL，输出最多 13 行，不分页：

```sql
-- 点位数（按 tag_point_id 去重，不按绑定指纹版本子表计数）
SELECT COUNT(*) AS point_count
FROM (
  SELECT DISTINCT tag_point_id FROM iec104.iec_single_point
) t;

-- 活跃点位数（按 tag_point_id 去重）
SELECT COUNT(*) AS active_point_count
FROM (
  SELECT DISTINCT tag_point_id FROM iec104.iec_single_point
  WHERE ts >= '<now - active_window>'
) t;

-- 数据量 + 首末时间
SELECT COUNT(*) AS data_count,
       FIRST(ts) AS first_ts,
       LAST(ts)  AS last_ts
FROM iec104.iec_single_point
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>';
```

### 7.2 QueryPointStats：点位统计与断流

**能做什么**

- 每个绑定指纹版本子表的数据条数、首末时间（同一点位存在多个历史绑定版本时按版本分别返回）；
- 窗口内无数据的时序版本子表（`dataCount=0`、首末时间为空）；
- 最新值；
- TopN 数据量版本子表；
- 断流排查。

**请求示例**

```json
{
  "scope": {"stationId": "330KV"},
  "pointType": 7,
  "lastTsBefore": "2026-12-03 13:00:00",
  "order": 2,
  "pageSize": 50
}
```

**SQL 与合并口径**

1. TDengine 按 `GROUP BY TBNAME` 聚合当前点位类型下的绑定指纹版本子表，保留 `COUNT(*)=0` 的无数据分组（不额外用 HAVING 过滤零分组），零分组在结果中 `dataCount=0`、首末时间为空；
2. `ORDER BY` 与 `LIMIT pageSize+1` 直接下推 TDengine，游标按 `(排序键, point_id, binding_hash)` 做 keyset 过滤，允许排序键为 0：数据量倒序与最后上报时间排序均无需 OFFSET，性能不受翻页深度影响；
3. 当前页版本的关系字段（点位名称、设备名称）仅按这批 `point_id` / 时序 tag 批量 IN 查询关系库补齐，并按 `(point_id, binding_hash)` 匹配当前页版本补齐最新值；关系库中不存在该时序点位时跳过补齐，但版本本身仍返回；站点/链路/设备/业务类型以时序库 tag 为准，不用关系库映射覆盖；
4. 返回 `PointStat` 同时带 `relation_binding_hash` 与 `tsdb_binding_hash`（按 `GROUP BY TBNAME` 的版本记录为 `tsdb_binding_hash`），前端据此区分当前绑定版本与历史版本。

```sql
-- TDengine 按绑定指纹版本子表聚合（窗口内无数据的子表返回 COUNT(*)=0）
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_binding_hash  AS binding_hash,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       COUNT(*) AS data_count,
       FIRST(ts) AS first_ts,
       LAST(ts)  AS last_ts
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
GROUP BY TBNAME
ORDER BY data_count DESC, tag_point_id ASC, tag_binding_hash ASC
LIMIT <page_size + 1>;
```

排序规则（无数据版本 `dataCount=0`、`lastTs=0`）：

- 数据量倒序：`ORDER BY data_count DESC, tag_point_id ASC, tag_binding_hash ASC`
- 最后上报升序：`ORDER BY last_ts ASC, tag_point_id ASC, tag_binding_hash ASC`
- 最后上报倒序：`ORDER BY last_ts DESC, tag_point_id ASC, tag_binding_hash ASC`
- 默认：`ORDER BY tag_point_id ASC, tag_binding_hash ASC`

`tag_point_id` + `tag_binding_hash` 是确定性 tie-break，避免同值版本在分页边界重复或遗漏；游标是 base64(JSON) 不透明串，不能跨排序方式复用，切换排序必须从首页开始。

当前页最新值：

```sql
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_binding_hash  AS binding_hash,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       LAST_ROW(ts)          AS last_ts,
       LAST_ROW(ioa_value)   AS last_value   -- 值列按超表不同
FROM iec104.iec_measured_value_float
WHERE tag_binding_hash IN ('<binding_hash1>', '<binding_hash2>')
PARTITION BY TBNAME;
```

## 8. 统计分析（累计量与模拟量）

> 更完整的字段、空值场景和示例见 [能效统计详解](./iecscope-queryenergy.md)。

窗口统计按业务拆成四个入口：

- `QueryConsumption`：累计量窗口差值（用电量等）聚合级统计，只查 `iec_integrated_totals`，无需传 `point_type`；
- `QueryAnalogStats`：模拟量窗口均值/极值/首末值/条数聚合级统计，`point_type` 必须是三种模拟量之一；
- `QueryPointConsumption`：累计量点位级统计，`scope.point_ids` 必填，每个绑定指纹版本子表每窗口一行；
- `QueryPointAnalogStats`：模拟量点位级统计，`scope.point_ids` 可选（最多 200 个）；为空时必须至少指定站点/链路/设备/业务类型/绑定指纹之一，按范围查询所有匹配点位，每个绑定指纹版本子表每窗口一行；与聚合级一样返回 `avg/max/min/first_value/last_value/delta/sample_count`，并带 `relation_binding_hash` / `tsdb_binding_hash` 区分当前与历史版本。

聚合级接口支持可选携带 `scope.point_ids`（最多 200 个）作为点位子集过滤，分组维度只支持 `NONE/STATION/LINK/DEVICE`；
需要按点位粒度逐点位输出时使用对应的点位级接口。

### 8.1 请求参数

聚合级两接口除 `point_type` 外参数一致：

| 参数 | QueryConsumption | QueryAnalogStats |
| --- | --- | --- |
| `scope` | 站点/链路/设备/业务类型/点位 ID（可选，最多 200 个）过滤 | 同左 |
| `point_type` | 无此字段（固定累计量） | 必填：`MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT` |
| `start_time` / `end_time` | 必填，统计窗口 | 必填 |
| `interval` | 必填，粒度最小 `1m`（档位与曲线降采样一致，支持 7 天/30 天），整天窗口按本地零点对齐 | 同左 |
| `group_by` | `NONE/STATION/LINK/DEVICE` | 同左 |
| `page_size` / `page_token` | 分页，有限 offset（排序下推 TDengine，`ORDER BY _wstart, 分组列 + LIMIT pageSize+1 OFFSET offset`） | 同左 |

**参数约束**：
- `interval` 最小 `1m`，不限制窗口数与时间跨度。
- 点位级接口 `scope.point_ids` 最多 200 个（自动去重）。
- 单页 `page_size` 最大 2000，通过 `page_token` 按 offset 分页拉取完整结果。

### 8.2 QueryConsumption 窗口 SQL

累计量差值（`consumption = LAST - FIRST`）与复位检测通过**两层查询**整体下推 TDengine
（3.3.8.8 真库验证）：内层 `PARTITION BY TBNAME` 取每个绑定指纹版本每窗口的首末值并计算差值与
复位标记；外层按 `group_by` 分组维度汇总——复位序列差值不计入（`delta * (1 - is_reset)`）、
任意序列复位则整组标记 `counter_reset`（`MAX(is_reset)`）、`point_count` 由 `COUNT(*)`
直接得出（内层每版本每窗口恰一行，统计的是参与聚合的指纹序列数，不是去重点位数）。外层排序与分页用 `ORDER BY + LIMIT pageSize+1
OFFSET offset` 下推，Go 侧只拿当前页数据，不做内存聚合、排序与切片。

内层仍按绑定指纹版本物化中间行（行数 = 版本数 × 窗口数），大站长周期细粒度请求会在
数据库侧产生大量中间行，调用方应按需缩小范围或调大 `interval`。

```sql
-- 内层：每个绑定指纹版本每窗口的差值与复位标记
SELECT tag_point_id  AS point_id,
       tag_station   AS station_id,
       _wstart       AS ts,
       LAST(counter_reading) - FIRST(counter_reading) AS delta,
       COUNT(*)      AS cnt,
       CASE WHEN LAST(counter_reading) - FIRST(counter_reading) < 0
              OR MAX(has_carry) > 0
              OR MAX(is_adjusted) > 0 THEN 1 ELSE 0 END AS is_reset
FROM iec104.iec_integrated_totals
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
PARTITION BY TBNAME
INTERVAL(1h);  -- 整天窗口用 INTERVAL(Nd)，非整天用 INTERVAL(<微秒>u)
```

```sql
-- 外层：按分组维度汇总 + 排序分页下推（group_by=STATION 示例）
SELECT tag_station  AS station_id,
       ts           AS ts,
       SUM(delta * (1 - is_reset)) AS consumption,
       MAX(is_reset)               AS has_reset,
       SUM(cnt)                    AS sample_count,
       COUNT(*)                    AS point_count
FROM (
  -- 内层 SQL 同上
)
GROUP BY tag_station, ts
ORDER BY ts, tag_station
LIMIT 501 OFFSET 0;
```

### 8.3 QueryAnalogStats 窗口 SQL

NONE/STATION/LINK/DEVICE 分组已下推为 `PARTITION BY tag + INTERVAL`，数据库侧直接完成聚合，
返回行数 = 分组数 × 窗口数；点位级 `QueryPointAnalogStats` 使用 `PARTITION BY TBNAME`，
行数 = 绑定指纹版本数 × 窗口数：

```sql
-- group_by=STATION 示例
SELECT tag_station AS station_id,
       _wstart AS ts,
       AVG(ioa_value) AS avg_value,
       MAX(ioa_value) AS max_value,
       MIN(ioa_value) AS min_value,
       COUNT(ioa_value) AS sample_count
FROM iec104.iec_measured_value_float
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
PARTITION BY tag_station
INTERVAL(1h);
```

> **为什么是 `PARTITION BY` 而不是 `GROUP BY`**：TDengine 3.x 的窗口子句（`INTERVAL`）
> 不允许与 `GROUP BY` 一起使用（报 `GROUP BY and WINDOW-clause can't be used together`），
> 所有需要分组的窗口聚合只能使用 `PARTITION BY tag`。

`avg` 为数据库原生窗口均值（等价于按样本数加权）。`point_count` 因 TDengine 3.3
不支持 `COUNT(DISTINCT ...)`（TBNAME 与 tag 列均报错），由服务端单独用两层查询计算：
内层 `PARTITION BY TBNAME INTERVAL` 取每个绑定指纹版本每窗口一行，外层按分组维度
`GROUP BY + COUNT(*)` 统计参与聚合的指纹序列数（同一点位多绑定版本各计一条，不是去重点位数），中间行不出库。
三种模拟量类型（`MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT`）的值列均为
`ioa_value`，仅稳定表不同（`iec_measured_value_scaled / iec_measured_value_normal / iec_measured_value_float`）。

点位级接口 `QueryPointAnalogStats` 固定按绑定指纹版本子表分区（`PARTITION BY TBNAME`），每版本每窗口一行，`point_count` 恒为 1，返回 `relation_binding_hash` / `tsdb_binding_hash`：

```sql
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_binding_hash  AS binding_hash,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       _wstart           AS ts,
       AVG(ioa_value) AS avg_value,
       MAX(ioa_value) AS max_value,
       MIN(ioa_value) AS min_value,
       COUNT(ioa_value)                AS sample_count,
       1                               AS point_count
FROM iec104.iec_measured_value_float
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
PARTITION BY TBNAME
INTERVAL(1h);
```

### 8.4 计算规则

- 累计量：`consumption = last - first`；`last < first`、`has_carry` 或 `is_adjusted` 时丢弃该窗口差值并标记 `counter_reset`；`QueryConsumption` 受点位数上限 500 保护，先查点位数再执行；
- 模拟量：聚合级 NONE/STATION/LINK/DEVICE 分组在数据库侧聚合（`PARTITION BY tag + INTERVAL`）；点位级 `QueryPointAnalogStats` 使用 `PARTITION BY TBNAME` 按绑定指纹版本输出（同一点位多版本分别成行）；`avg` 为窗口原生均值，`max/min` 取极值；
- 24h 使用 `INTERVAL(1d)`、其它整天窗口使用 `INTERVAL(Nd)`，按连接时区（Asia/Shanghai）本地零点对齐。

### 8.5 QueryCountStats：计数统计

按时间粒度统计窗口内记录条数，用于告警、事件、报文数量等场景。与累计量/模拟量不同，
计数是纯 `COUNT(*)`，跨维度分组直接下推 TDengine（`PARTITION BY tag + INTERVAL`），
设备/站点/链路/点位分组都在数据库侧完成，无内存聚合、无点×窗口物化。各时间粒度均由
单层窗口 SQL 直接产出最终时间桶。

| 参数 | 说明 |
| --- | --- |
| `scope` | 站点/链路/点位/设备/业务类型过滤；`group_by=POINT` 时 `scope.point_ids` 必填 |
| `point_type` | 必填，单种业务模型 |
| `start_time` / `end_time` | 必填，统计窗口 |
| `granularity` | `HOUR` / `DAY` / `MONTH` / `YEAR` |
| `group_by` | `NONE` / `STATION` / `LINK` / `POINT` / `DEVICE` |
| 返回范围 | 整表返回，不分页：结果 = 分组数 × 完整时间桶数 |

**时间桶补零**：返回结果按 `[start_time, end_time]` 完整铺满时间桶——无数据的桶也返回
`count=0`，前端可直接画连续折线，无需自行补齐空桶。`group_by=NONE/POINT` 全量填充；
`group_by=STATION/LINK/DEVICE` 分组由数据驱动，仅填充有数据的分组。

**桶标签**：`CountSample.bucket` 按粒度预格式化，前端可直接用于坐标轴——
`YEAR → "2021"`、`MONTH → "2021-01"`、`DAY → "2021-01-01"`、`HOUR → "2021-01-01 14:00:00"`；
`ts` 仍为完整时间戳 `yyyy-MM-dd HH:mm:ss`（机器可读，用于排序/区间）。

**典型场景**：告警统计——`scope.business_types = ["alarm"]` + `granularity=DAY` + `group_by=STATION`
返回每站每天的告警条数；`group_by=NONE` + `scope.station_id` 返回单站随时间变化的告警曲线；
`scope.device_id` + `granularity=MONTH` 返回该设备告警的月分布。

计数 SQL 按 `group_by` 选择分组列，窗口子句与粒度对应：

```sql
-- group_by=NONE
SELECT _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '<start_time>' AND ts <= '<end_time>'
INTERVAL(1h);

-- group_by=STATION
SELECT tag_station AS station_id, _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '<start_time>' AND ts <= '<end_time>'
PARTITION BY tag_station
INTERVAL(1h);

-- group_by=LINK
SELECT tag_station AS station_id, tag_link_id AS link_id,
       _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '<start_time>' AND ts <= '<end_time>'
PARTITION BY tag_station, tag_link_id
INTERVAL(1h);

-- group_by=POINT（scope.point_ids 必填）
SELECT tag_point_id AS point_id, tag_station AS station_id, tag_link_id AS link_id,
       _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE tag_point_id IN ('<id1>', '<id2>') AND ts >= '<start_time>' AND ts <= '<end_time>'
PARTITION BY tag_point_id, tag_station, tag_link_id
INTERVAL(1h);

-- group_by=DEVICE
SELECT tag_device_id AS device_id,
       _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '<start_time>' AND ts <= '<end_time>'
PARTITION BY tag_device_id
INTERVAL(1h);
```

时间粒度对应窗口子句：`HOUR` → `INTERVAL(1h)`（固定窗口，与上海整点一致），
`DAY` → `INTERVAL(1d)`、`MONTH` → `INTERVAL(1n)`、`YEAR` → `INTERVAL(1y)`。
TDengine 3.4.2+ 的自然时间单位窗口按连接时区对齐本地自然边界，项目 DSN 固定携带
`timezone=Asia%2FShanghai`，因此直接返回上海本地日/月/年桶起点，无需手工 offset 或外层归并。
注意固定时长 `INTERVAL(24h)` 仍按 UTC 对齐，不能替代 `INTERVAL(1d)`。
无数据桶仍由 Go 侧补零，名称回填与最终排序也在 Go 侧完成。

```sql
-- MONTH：自然月窗口，按连接时区（Asia/Shanghai）对齐月初零点
SELECT tag_station AS station_id,
       _wstart AS ts,
       COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2026-11-01 00:00:00+08:00'
  AND ts <= '2026-12-31 23:59:59+08:00'
PARTITION BY tag_station
INTERVAL(1n);
```

### 8.6 QueryAlarmCountStats：告警计数统计

在 `iec_alarm_event` 上统计告警发生次数。

- `scope` 支持场站/链路/设备/业务类型/点位/绑定指纹过滤；`group_by=POINT` 时 `scope.point_ids` 必填且最多 200 个
- `start_time` / `end_time` 必填；`granularity` 支持 `HOUR` / `DAY` / `MONTH` / `YEAR`
- `group_by` 支持 `NONE` / `STATION`（场站）/ `LINK`（装置）/ `DEVICE`（设备）/ `POINT`（点表点位）
- `alarm_type`、`rule_code`、`point_type` 可选，分别精确匹配告警类型、规则编码和原始点位类型。
- 返回复用 `CountSample`，按 `[start_time, end_time]` 补零铺满时间桶，不分页；点位名称/设备名称由关系库回填

按分组下推 `PARTITION BY` 和 `INTERVAL`，所有规则共用小时计数 TSMA。

## 9. 自定义 SQL（仅内部）

> `QueryRaw` 默认关闭（`RawQueryEnabled=false`），只允许内部运维/数据开发使用；生产环境必须保持关闭，并通过网关访问控制限制可调用应用。

**为什么不使用 Scope**：过滤条件直接写在 SQL 里，SQL 本身就是 scope；如果服务端再接收 `Scope` 并改写任意 SQL，既容易注入，也容易改变原语义。

| 字段 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- |
| `sql` | 是 | - | 单条 `SELECT`，最大 8KB |
| `max_rows` | 否 | 500 | 最大 5000；越界按上限执行，不报错 |
| `timeout_ms` | 否 | 5000 | 最大 30000；越界按上限执行，不报错 |
| `cell_max_chars` | 否 | 0（不裁剪） | 单个单元格最大字符数，最大 8000；超长单元格裁剪并标记 `RawCell.truncated` |

安全限制：

- 只允许 `SELECT` 开头；
- 不允许分号、注释、多语句；
- 禁止 `INSERT/UPDATE/DELETE/DROP/ALTER/CREATE/TRUNCATE/REPLACE/GRANT/REVOKE/CALL/EXEC/ATTACH/DETACH/SHOW/DESCRIBE/USE/SET/INTO` 等写操作或管理关键字；
- 只允许配置库（默认 `iec104`）的 `iec_*` 表；
- 禁止系统库；
- 限制行数、超时与单元格长度，并记录审计日志；
- **必须使用只读数据库账号**，这是最后一道防线。

示例：

```json
{"sql": "SELECT COUNT(*) AS c FROM iec104.iec_single_point", "maxRows": 10, "timeoutMs": 5000}
```

```json
{
  "queryId": "raw-...",
  "database": "iec104",
  "columns": [{"name": "c", "type": 5, "typeName": "BIGINT"}],
  "rows": [{"cells": [{"value": "100", "isNull": false, "truncated": false}]}],
  "rowCount": 1,
  "rowLimit": 10,
  "truncated": false,
  "elapsedMs": 3,
  "executedAt": "2026-12-15 12:00:00",
  "warnings": []
}
```

## 10. 业务数据字典

`GetDataDictionary` 不访问数据库，返回 `common/iec104/dictionary` 中的固定枚举：

- 点位类型（单点、双点、标度化、归一化、累计量等）；
- 命令类型（单点命令、双点命令、设点命令等）；
- ASDU 类型（typeId、中英文名、所属点位类型）；
- 传送原因（COT，cause 编码与中英文名）；
- QDS/QDP 品质位；
- 单点/双点/步位置状态；
- OCI 位、SCD 位。

请求可按 `category_codes` 过滤。字典是固定常量，不提供版本号；前端无需为“字典更新”做额外缓存失效设计。

**value 编号**：`point_type` 与 `command_type` 分类的 `value` 是业务汇总分类编号（1 基，0 表示未指定），与消息体 `pointType`、`ListTypeCh` 的 `point_type` 是**同一套编号**，可直接作为本服务查询参数；`asdu_type` 分类的 `value` 是 104 类型标识符（`asdu_type_id`），`cot` 分类的 `value` 是 104 传送原因编码（cause）。

**与 ieccaller 的对应关系**：`ListTypeCh` / `ListPointTypeCh` / `ListCotCh` 与本字典的 `asdu_type` / `point_type` / `cot` 分类同源于 `common/iec104/dictionary`，前端按需选用即可；ieccaller 侧额外提供 `monitoring` 可查标记与 ASDU 覆盖数，本服务各查询接口的 `point_type` / `point_types` 接受同一套编号。

### 10.1 业务类型与设备下拉

- `ListBusinessTypes`：默认返回 `iec_business_type` 启用项，`include_disabled=true` 时包含停用项（`code` / `name` / `sort` / `enabled`），数据量小，不分页。
- `ListDevices`：设备管理与筛选下拉的常规页码分页，设备数量可能达到百万级，必须分页。使用 `page_size`（默认 50，最大 200）+ `page_num`（从 1 开始）常规分页，响应返回 `total`；`keyword` 支持按设备 ID / 名称模糊搜索，`station_id` / `link_ids` / `dept_code` / `point_ids` / `device_ids`（最多 100 个）可选过滤。
- `ListDevicesByCursor`：筛选口径与 `ListDevices` 一致，按 `(station, device_id)` keyset 游标分页，使用 `page_size`（默认 50，最大 200）+ `page_token`（首页为空）+ `next_page_token`（为空表示没有更多）。执行时不跑全表 COUNT、不做深 OFFSET；设备下拉组件统一使用该游标接口滚动加载，`ListDevices` 保留给设备管理页常规分页。
- 设备数据来自独立设备表 `iec_device` 分页查询，不返回全量设备；`device_ids` 按设备 ID 多选过滤；`link_ids` / `point_ids` 通过 `EXISTS` 子查询关联点位映射表过滤，关联点位数再从映射表聚合回填。

### 10.2 存储容量与运维指标接口

- `ListTables`：只返回超表名、业务注释、主值列、列数/标签数，供 SQL 管理器对象树首屏使用；`keyword` 可模糊匹配超表名、列名、标签名与业务注释。数据来自代码内置超表定义（`rawpoint.Schemas`），**不查询数据库**，不代表库内实时表清单。
- `DescribeTable`：按 `stable` 返回列/标签定义、业务注释、主值列与 TDengine `CREATE STABLE` 原文；用于表详情与字段说明。结构与 `ListTables` 同源（代码内置定义），仅 `CREATE STABLE` 从 TDengine 元数据读取。
- `GetStorageStats`：只返回数据库配置概览（状态、版本、保留周期、副本数、VGroup 数等）、超表总数、子表总数（直接取 `ins_databases.ntables`）与磁盘占用（data/wal/table_meta/cache/ss/raw）；不枚举超表明细、不扫描子表数据。`ins_disk_usage` 各占用列原始单位为 KB，接口统一乘以 1024 转为字节：`data1+data2+data3` 为数据文件，`wal_size` 为 WAL，`table_meta` 为元数据，`cache_rdb` 为 last/last_row 缓存，`ss` 为共享存储，`raw_data` 为 TDengine 预估的压缩前原始数据大小（不含 memtable）；`total_bytes` 为 data+wal+table_meta+cache+ss 合计，不叠加 `raw_data`。
- `ListStableStats`：返回每张超表的列/标签数、子表数量、结构更新时间与数据块占用/压缩统计，按超表名升序；`stables` 可选精确过滤（超表名数组，空表示全部），`stable_count` 始终是数据库真实超表总数。超表数量受 schema 约束（当前约十余张），接口不提供分页。元数据来自 `ins_stables` + `ins_tables`，包含未在代码内置超表定义中注册的遗留表（`comment` 为空）；列/标签数取自数据库实际定义，可与 `ListTables` 的代码定义做漂移对照。数据块占用与压缩统计来自 `ins_table_fixed_distributed`（按 `db_name` + `table_name` 逐张超表查询 `SELECT *` 汇总，仅含压缩后 data 文件数据块，不含 WAL、元数据、缓存与 STT）；其中 `compression_ratio` 为百分比数值（0~100，例如 0.4915 表示压缩后占未压缩估算值的 0.4915%，前端直接展示为百分比），`raw_data_size_bytes` 按 `data_size_bytes × 100 ÷ compression_ratio` 反推未压缩估算大小（含 `body_raw VARCHAR(8192)` 等声明列宽的估算口径），与整库 `ins_disk_usage.raw_data` 基本对应。包括 `data_size_bytes`、`raw_data_size_bytes`、`compression_ratio`、`total_blocks`、`average_block_size_bytes`、`block_rows`、`avg_rows_per_block`、`in_mem_rows`、`stt_rows`、`total_filesets`、`total_vgroups`。接口与 `ListTables`（静态代码定义目录）业务不同，不应互相替代。
  - **子表数量来源**：TDengine 3.4.4.2 的 `ins_stables` 没有按超表缓存的子表数字段，`ins_databases.ntables` 只有整库子表总数，因此每张超表的子表数只能对 `information_schema.ins_tables` 按 `db_name + stable_name` 聚合 `COUNT(*)` 获取；接口用一次 `GROUP BY` 查询取全部超表计数，避免逐表重复扫描，也不通过 `SHOW TABLES` 枚举明细。
- `GetStableDataMetrics`：按需统计超表数据行数、首末时间（`COUNT(*)` / `FIRST(ts)` / `LAST(ts)`，会逐子表扫描数据块），`stables` 可选精确过滤（超表名数组，空表示全部超表）。
  - 单表超时固定为服务端默认值 25000ms，小于服务端 `Timeout`（当前配置 `Timeout: 30000`）；超时的超表返回 `metrics_status=TIMEOUT`，不影响其他超表；接口不再接收 `metrics_timeout_ms`。
  - 任一超表数据指标超时或失败时 `partial=true`；前端在超表统计表格点击「查询数据量」时传入当前页超表集合，或点击行内「统计」传入单张超表触发。

运行态指标按场景拆分为以下独立接口，全部基于 TDengine 内置 `performance_schema` / `information_schema`，不依赖 taosKeeper 或 `log` 监控库；前端按页面场景选择调用，避免把拓扑、吞吐和明细数据耦合成一个大接口：

| 接口 | 数据源 | 返回内容与要点 |
| --- | --- | --- |
| `GetClusterStats` | `information_schema.ins_cluster` / `ins_dnodes` / `ins_mnodes` / `ins_vgroups` | 集群名称/ID/版本类型/运行时长/授权到期、DNode 列表、MNode 列表与 master、当前业务库 VGroup 状态；变化慢，页面进入或手动刷新即可 |
| `GetWriteStats` | `performance_schema.perf_apps` 写入字段汇总 | 接入应用数、原始累计 INSERT 请求/行数/字节/耗时；不计算平均延迟/批量/速率 |
| `GetQueryStats` | `perf_apps` 查询字段 + `perf_connections` + `perf_queries` | 当前连接数、原始累计请求/查询请求（非 INSERT 估算）、返回字节、查询耗时、慢查询数（TDengine 定义 ≥3s）、当前处理中请求、当前正在执行的 SQL/操作数与最长执行时长；不计算平均延迟/速率 |
| `ListRunningQueries` | `performance_schema.perf_queries` | 当前正在执行的 SQL/操作明细（SQL、应用、用户、已执行毫秒、阶段状态等），游标分页 `page_size` 默认 100、最大 500，返回 `next_page_token`；按 `(create_time ASC, query_id ASC)` 翻页（同一时刻等价于已执行时长从长到短，且排序键不可变）；按需在排查慢 SQL/卡执行时调用 |
| `ListStorageApps` | `performance_schema.perf_apps` 全字段 | 每个接入应用的原始累计写入/查询统计；常规分页 `page_num`（从 1 开始）+ `page_size` 默认 100、最大 500，按主键 `app_id` 升序并返回 `total` 总数；按需查看应用明细时调用 |

**口径说明（重要）**：

- `perf_apps` 只提供自客户端应用启动以来的**累计值**，应用重启后清零；TDengine 没有「最近每秒写入多少行」的直接列。服务端保持**无状态**，只返回原始累计计数与耗时，不计算自启动以来的累计平均速率/延迟/批量行数，也不把上次采样保存到进程内存中，避免多实例部署负载均衡时各实例基线不一致；响应只带 `sampled_at` 与累计值。
- 前端需要最近速率时，按最近 1 分钟滑动窗口对累计值做差：`(本次累计 - 1 分钟前累计) / (对应 sampled_at 时间差秒数)`，与 go-zero `stat.Metrics` 默认 1 分钟 QPS 统计周期一致；每秒采样但不对单秒做瞬时差分，避免 `perf_apps` 批量刷新导致曲线出现 0 与尖峰交替。启动阶段及累计值回退（应用重启）后累计满 5 秒采样才开始显示，不足 1 分钟时按实际可用窗口计算；累计值回退时丢弃旧快照并重建基线。
- `query_request_count` 是对 `total_req - insert_req` 的估算（主要为 SELECT），可能包含 DELETE 等其他非 INSERT 请求；`insert_time`/`query_time` 原始单位为微秒，接口统一换算为毫秒。
- `sampled_at` 在本接口所有指标查询完成后记录，并作为调用方计算窗口速率的采样时间基准；`GetClusterStats`、`GetQueryStats`、`ListRunningQueries`、`ListStorageApps` 的多条指标查询并行执行。
- `ListRunningQueries` 的 `total` 与 `ListStorageApps` 的 `total` 来自独立的 `COUNT(*)` 查询，与当前页 `items` 不是同一快照，并发变化时两者可能略有差异。
- `running_query_count` / `ListRunningQueries` 来自集群级 `perf_queries`，包含集群内其他库的操作；`perf_queries` 对应 TDengine `SHOW QUERIES`，收录当前正在进行的写入（INSERT/UPDATE）、查询、删除等操作，因内部 API 命名统称 `QUERIES`，并非仅 SELECT；当前连接数同样来自集群级 `perf_connections`。
- 通用系统表查询已下沉到 `common/tsdbx`（`DatabaseStorageStats`、`ServerVersion`、`StableNames`、`ListStableMetadata`、`StableDataMetrics`、`ClusterStatus`、`VGroups`、`AppStats`/`AppStatsPage`、`ConnectionCount`、`RunningQuerySummary`、`RunningQueriesAfter`），iecscope 只做协议映射与分页处理；`ListRunningQueries` 使用 `page_size` + `page_token` / `next_page_token` 游标分页，非法或跨接口混用的 token 返回分页参数非法错误；`ListStorageApps` 使用 `page_num` + `page_size` 常规分页。
- 单个接口各自查询对应系统表，查询失败直接返回错误码，不再用一个总接口吞掉多类指标错误。

### 10.3 点位子表与超表清理接口

三个接口都是**不可恢复**的运维写操作，监控平台要求逐字输入目标名称二次确认后才允许提交。
单个点位子表按「清空数据」与「删除子表」成对提供：

| 范围 | 清空数据、保留结构 | 删除子表结构 |
| --- | --- | --- |
| 单个点位子表 | `ClearPointSubtable` | `DeletePointSubtable` |
| 整张超表 | `ClearStableData`（保留超表与子表结构） | - |

**DeletePointSubtable：删除单个绑定指纹版本子表**

```json
{"stable": "iec_single_point", "pointId": "h1jaznsxoz9hrdxfpc8i_1_18999", "bindingHash": "<binding_hash>"}
```

```json
{"stable": "iec_single_point", "pointId": "h1jaznsxoz9hrdxfpc8i_1_18999", "table": "sp_h1jaznsxoz9hrdxfpc8i_1_18999_<binding_hash>", "existed": true}
```

- `stable` 必须属于内置超表目录；`pointId` 按 `<linkId>_<coa>_<ioa>` 校验；`bindingHash` 必填且须为合法绑定指纹，用于定位具体版本子表；
- 子表名由服务端按 `<超表前缀>_<point_id>_<binding_hash>` 生成，响应返回实际 `table`；
- 只删除指定版本时序子表和其中的数据，不删除 `iec_device_point_mapping` 映射记录，也不影响同一点位其他绑定版本子表；
- 子表不存在时按幂等成功返回 `existed=false`；后续采集继续按同一绑定指纹上报时，TDengine 会按 `INSERT ... USING ... TAGS` 自动重建子表。

**ClearPointSubtable：清空单个绑定指纹版本子表数据**

```json
{"stable": "iec_single_point", "pointId": "h1_1_9001", "bindingHash": "<binding_hash>"}
```

```json
{"stable": "iec_single_point", "pointId": "h1_1_9001", "table": "sp_h1_1_9001_<binding_hash>", "existed": true, "deletedRows": 320}
```

- 执行单条 `DELETE FROM iec104.<子表>`，删除该版本子表内的全部数据；
- 保留子表结构与标签，映射配置不受影响；子表不存在时按幂等成功返回 `existed=false`、`deletedRows=0`。

**ClearStableData：清空单张超表数据**

```json
{"stable": "iec_single_point"}
```

```json
{"stable": "iec_single_point", "deletedRows": 63400}
```

- 执行单条 `DELETE FROM iec104.<stable>`，删除该超表下全部子表数据；
- 保留超表、子表结构、标签和映射配置，采集侧无需重启即可继续写入；
- `deleted_rows` 是 TDengine 返回的实际删除行数（`int64`）；
- 与「批量清空缓存」不同：后者只清 ieccaller 进程内的点位映射缓存，不删除时序数据。

**DescribePointSubtable：查看当前绑定指纹子表结构与标签**

```json
{"stable": "iec_measured_value_float", "pointId": "h1_1_9001", "bindingHash": "<binding_hash>"}
```

响应包含 `database`、`stable`、`pointId`、`table`、`existed`、`tags`（按超表标签定义顺序返回 `name` / `value` / `comment`）与 `ddl`；子表未落库时 `existed=false`、`tags` 为空、`ddl` 为空。TAG 在子表创建后不可变，弹窗展示实际标签值与 DDL，不再做关系库映射同步状态对比。

**ListPointSubtables：查询点位历史指纹子表列表**

```json
{"pointId": "h1_1_9001"}
```

请求参数：`pointId` 必填；`stable` 可选，为空时在所有内置超表中查询；`pageSize` 默认 20、最大 200；`pageNum` 从 1 开始。查询直接从 `ins_tables` 按子表名匹配点位范围并统计总数，再按 `create_time DESC, uid DESC, stable_name ASC, table_name ASC` 排序并通过 SQL `LIMIT/OFFSET` 分页（排序与分页均在数据库完成，禁止应用层排序切片）；分页结果再查询 `ins_tags` 补齐场站/链路/设备/业务类型等标签值，标签缺失时仍保留子表并从表名末尾兜底解析绑定指纹。响应 `items` 按子表创建时间倒序（新建子表在前）返回该点位存在的历史版本子表（`table`、`stable`、`pointId`、`bindingHash`、`stationId`、`linkId`、`deviceId`、`businessType`），`total` 为总版本数。点位管理列表点击「历史指纹子表」按钮调用该接口，可逐版本查看并进入对应版本的子表结构与标签弹窗。

### 10.4 TSMA 与流式计算运维接口

存储运维页通过以下两组只读元数据接口与受控生命周期接口管理 TDengine 物化聚合（TSMA）和流式计算；接口仅查询 `information_schema` 元数据，不扫描原始超表或流输出表：

| 接口 | 数据源 / SQL | 说明 |
| --- | --- | --- |
| `ListTsmas` | `information_schema.ins_tsmas` + `ins_streams` | 常规分页查询当前库 TSMA 定义（`page_size` 默认 10、最大 500，`page_num` 从 1 开始，返回 `total`），含源表、目标隐藏超表、聚合窗口、函数列表、创建 SQL，并按 `stream_name` 关联后台流状态与 `realtime_lag_ms`；按 `tsma_name` 升序 |
| `DropTsma` | `DROP TSMA db.name` | 删除 TSMA 并同时删除隐藏结果超表及预聚合结果；存在递归子 TSMA 时需先删除子 TSMA；不存在时幂等成功，响应为空 |
| `ListStreams` | `information_schema.ins_streams` | 常规分页查询当前库流名称、状态、SQL、SNode Leader/副本、实时延迟、近 1 分钟输入/输出行速率、历史进度与消息（`page_size` 默认 10、最大 500，`page_num` 从 1 开始，返回 `total`）；按 `stream_name` 升序 |
| `StopStream` | `STOP STREAM IF EXISTS db.name` | 暂停流处理，保留流定义、处理进度与已写入结果，可再启动继续消费；响应为空 |
| `StartStream` | `START STREAM IF EXISTS db.name` | 从保存的进度继续消费，暂停期间写入的数据按历史数据处理；响应为空 |
| `DropStream` | `DROP STREAM IF EXISTS db.name` | 仅删除流定义与处理任务，输出表及已写入历史保留；删除后不能通过 `START STREAM` 恢复，只能重建；响应为空 |

说明：

- TDengine 不支持 `ALTER STREAM` / `ALTER TSMA`，修改窗口、聚合函数或流定义需先删除再重建；
- `ins_streams` 同时包含 TSMA 后台计算创建的内部流（SQL 以 `CREATE TSMA` 开头或与 TSMA 的 `stream_name` 对应），前端标记为「TSMA 内部流」并禁用直接启停/删除，应通过删除对应 TSMA 管理；
- 参数校验失败返回 `100021`（缺少必要参数）或 `100022`（参数不合法），TDengine 查询/变更失败统一包装为 `100050`（数据库错误）；变更类接口成功无响应业务字段，失败通过 gRPC 错误返回；
- IEC104 原始超表的所有 TAG（含 `tag_device_id` / `tag_business_type` / `tag_binding_hash`）创建后均不可变，绑定变化通过新 `binding_hash` 子表落地；流与 TSMA 可引用全部标签，不再存在 `ALTER TABLE ... SET TAG` 标签同步阻断问题；
- TSMA 直接建在原始超表上（定义见 `model/sql/tdengine_tsma.sql`），统一按 `1h` 预聚合，可被当前统计查询的 `1h/1d/1n/1y` 等窗口复用；告警事件超表使用独立 TSMA `iec_tsma_alarm_event_1h`（`COUNT(ts)`），服务 `QueryAlarmCountStats`；查询聚合列不得额外包 `CAST`（模拟量 `AVG/MAX/MIN/FIRST/LAST/SUM/COUNT` 与累计量 `MAX(has_carry)/MAX(is_adjusted)` 均直接作用原始列），否则无法透明命中；`COUNT(*)` 匹配 TSMA 中的 `COUNT(ts)`；`querySmaOptimize=1` 为 LOCAL 会话参数，连接建立时自动开启，也可在 `taos.cfg` 中配置默认值。


## 11. 典型场景组合

### 11.1 站点总览页

1. `ListStations` 拿站点卡片：链路数、点位数；
2. 点击站点 → `ListLinks` 拿链路列表；
3. 点击链路 → `ListPoints` 拿点位映射，再按类型分别调用 `QueryLatest` 取实时值。

### 11.2 链路实时页

1. `ListPoints` 按站点/链路拿到点位映射；
2. `QueryLatest(point_type=...)` 按类型拿该链路最新值；
3. 定时刷新（建议 5~10 秒），不要每个点位单独请求。

### 11.3 曲线/报表页

1. `ListPoints` 选点；
2. `QuerySeries` 指定 `point_type` 与 `point_id` 拉曲线，长时间范围用 `downsample`；
3. 导出/审计用 `QueryRecords`。

### 11.4 运维巡检

1. `QueryTypeStats` 看整体规模与类型分布；
2. `QueryPointStats(order=LAST_TS_ASC, lastTsBefore=...)` 找断流点位——窗口内无数据的时序点位会以 `dataCount=0`、首末时间为空返回；如需按全历史最近上报口径排查，可不传 `start_time / end_time`，见 §7.2；
3. `QueryPointStats(order=DATA_COUNT_DESC)` 找异常高频点位；
4. `ListLinks` 定位到具体链路。

### 11.5 能效日报

1. `QueryConsumption(groupBy=STATION, interval=24h)` 拿各站日用电量；
2. 需要分项时用 `groupBy=LINK` / `groupBy=DEVICE`；指定点位集合的逐点分项用 `QueryPointConsumption`；
3. 模拟量均值/极值用 `QueryAnalogStats`，逐点分项用 `QueryPointAnalogStats`；
4. 峰谷平、负荷率、单位换算由主站业务层计算。

## 12. 性能与限制

- `QueryTypeStats` 会跨点位类型查询，默认全类型时最多 12 张表，整体返回，建议页面层做短间隔刷新（如 30 秒）而非连发请求；`ListStations` / `ListLinks` 已改为关系库元数据口径，不再查询时序库；
- `QueryLatest` 点位目录已改为关系库 `iec_device_point_mapping` 按 `(station, link_key, coa, ioa, point_id)` 多列游标分页（返回顺序与台账自然顺序一致），再按当页关系库当前 `binding_hash IN (...) + LAST_ROW + PARTITION BY TBNAME` 批量查时序库；不再对超表做全量 tag 投影扫描，单页耗时不再随 TDengine 子表数量线性增长；
- `QueryPointStats`、`QueryConsumption`、`QueryAnalogStats` 属于扫描型查询，必须带合理的时间范围；统计接口不再按窗口数、点位数或时间跨度做规模拦截，仅保留 `interval >= 1m`、单页 `pageSize` 上限等基础参数校验；
- **`group_by=NONE/STATION/LINK` 的聚合已在数据库侧完成**：主查询排序分页下推，Go 侧只拿当前页；但内层/辅助查询仍可能按绑定指纹版本物化中间行（`QueryConsumption` 内层行数 = 版本数 × 窗口数），大范围 + 细粒度（如 1m × 33 小时）仍会给数据库带来扫描压力，请按站点/链路过滤或调大 interval；
- `QuerySeries` 降采样 `interval` 最小 1s；单页 `pageSize` 上限 10000，总窗口数不设上限，由前端按 `nextPageToken` 游标分页拉取完整曲线；
- `QueryRaw` 默认返回 500 行、超时 5s；上限 5000 行、30s，单元格裁剪上限 8000 字符（默认不裁剪），越界按上限执行；`sql` 单条最大 8KB；
- 时区闭环依赖 DSN 携带 `timezone=Asia%2FShanghai`（模板已带）：漏配时驱动按进程本地时区返回时间戳，展示会整体平移 8 小时，部署清单需显式核对；
- 曲线默认每页 2000 点、原始记录默认 100 条、点位统计默认 200 条、能效统计默认 500 条；
- 点位未落库过数据时不会出现在时序库查询结果中，但会出现在 `ListPoints` 点位映射目录；点位统计 `QueryPointStats` 按绑定指纹版本子表分组返回，窗口内无数据的子表以 `dataCount=0`、首末时间为空返回，关系字段仅按当前页点位 ID 批量 IN 查询补齐，关系库中不存在时仍返回版本本身；未配置 `device_id` 的点位仍然正常返回；
- 控制方向（`C_*`）不落库，接口不提供控制数据查询。

## 13. 导入中心接口

### CreateImportTask / ListImportTasks / StopImportTask

用于把设备表台账（`iec_device`）与点表台账（`iec_device_point_mapping`）异步导入关系库：

1. 先通过 `opengtw` 的 `POST /v1/file/upload` 上传台账文件（前端按临时文件保留期传入 `ticketTTL=604800` 申请 7 天有效期的下载票据），拿到带临时票据的 `url`；若为相对路径，前端按当前网关访问地址拼成 `http/https` 绝对地址（也支持 OSS 等任意外部绝对地址）。
2. 调用 `CreateImportTask`，传 `url`、`fileName`（可选，为空时尝试从 `url` 解析文件名）、`ledgerType`（`device` / `point`）。`url` 必须为 `http/https` 绝对下载地址；接口立即返回 `ImportTaskItem`（初始 `pending`），任务在接收请求的 `iecscope` 实例内后台执行，统一流式下载到共享卷后再解析；单实例并发上限由 `Import.MaxConcurrent` 控制（默认 5），达到上限时创建接口直接返回业务错误并保留失败任务及原因，不排队等待，可稍后再创建任务。
3. 调用 `ListImportTasks` 按 `page_size` / `page_num` 分页查询状态（`pending` / `running` / `succeeded` / `failed` / `stopped`）、`total`、`created`、`updated`、`skipped`、`ignored`、`error_file_path` 与 `error_message`。导入全程单遍流式解析，不预先统计文件总行数；任务 `running` 时每批处理完成后刷新一次 `total`/`created`/`updated`/`skipped`/`ignored` 累计值，前端展示滚动进度条与已处理行数；任务结束时 `Finish` 写入最终统计，结束后的进度刷新不会覆盖终态。

- 设备和点位新增、更新、台账导入均须填写机构编码（去除首尾空白后 1~64 个字符）。更新时必须传入 `deptCode`，即使机构未变也须传原值。导入缺少机构编码列或单元格为空时，对应行不写库，行号、原始值和原因写入问题明细文件。
- 设备台账必填列：`场站`、`设备ID`、`设备名称`、`设备类型`、`机构编码`。`设备类型` 为业务自定义自由文本（如一次设备、二次装置、在线监测装置、采集网关、传感器等，最长 64 字符），不限制具体枚举值。按 `(station, device_id)` upsert，软删除设备自动恢复。
- 点表台账必填列：`场站`、`链路业务键`、`COA`、`IOA`、`点位类型`、`机构编码`；可选列：`点位名称`、`设备ID`、`业务类型编码`、`允许推送`、`备注`、`扩展1`~`扩展5`。按 `(link_id, coa, ioa)` upsert；`链路业务键` 对应的链路必须已在链路表 `iec_link` 中存在且归属同一场站（从站 IP/端口由链路表维护，点表台账不再包含这两列）；`设备ID` 非未分配时必须在同场站设备表中存在；`点位类型` 必填（1~12 或中文别名），`允许推送` 留空保留已有值（新增默认 1）；`COA` 有效范围为 `1~65535`。点表导入模板不包含设备名称、设备类型列，设备信息以 `设备ID` 关联设备台账为准。
- 点表台账的业务类型编码（除 `__unassigned__` 外）必须在 `iec_business_type` 中已配置且启用；设备ID 非未分配时必须在同场站设备表中存在。
- 支持 `.xlsx` 与 `.csv`（UTF-8 / GB18030），XLSX 使用 excelize 流式读取第一个工作表；下载后按行流式解析、每 500 行批量 upsert，不一次性载入整表行数据；同文件内重复业务键按最后一行覆盖并计入 `skipped`。
- 单行解析失败或点表设备/业务类型校验失败会跳过该行并计入 `ignored`，问题行按模板列 + `行号` + `错误原因` 写入问题明细 `.xlsx`；任务成功后 `error_file_path` 为相对路径（如 `iecscope/tmp/imports/<yyyymmdd>/<taskId>-error.xlsx`，无忽略行时为空），前端凭该路径调用 opengtw `POST /v1/file/download-url` 申请带临时票据的下载地址，再访问返回的 `url` 下载。问题文件写入与 `opengtw` 相同的映射卷（顶层 `RootPath` 默认 `/opt/nfs`、`Import.PathPrefix` 默认 `iecscope/tmp/imports`），部署时需给 `iecscope` 容器挂载与 `opengtw` `File.RootPath` 相同的宿主机目录。
- 有效行写入按 500 行批量 upsert、每批独立事务提交；数据库错误或文件结构/解析错误只回滚当前失败批次，此前已提交批次的数据与统计保留，任务标记失败并在 `error_message` 给出原因；问题文件写入失败同样不会回滚已提交批次。
- 导入/导出任务列表返回 `duration_ms`（开始处理到完成时间，毫秒；未完成为 0），前端任务列表展示「耗时」列；运行中任务的秒数不计入该字段，待任务完成或失败后固定。
- 导入成功后不删除归档源文件，任务表保留 `file_url` 与 `source_file_path` 用于审计；所有 `http/https` 台账地址均由后台统一流式下载归档到共享卷 `iecscope/tmp/imports/<yyyymmdd>/<taskId>-source.<ext>`（`Import.PathPrefix` 默认 `iecscope/tmp/imports`、顶层 `RootPath` 默认 `/opt/nfs`）后回写 `source_file_path` 并解析该归档文件，前端凭该路径调用 opengtw `POST /v1/file/download-url` 申请源文件下载地址（应用开启签名时携带 `timestamp`、`nonce` 与 `X-Sign`）。下载器统一使用 `common/netx.Client` 流式下载（`Download` 返回 `io.ReadCloser`），边下载边写入目标文件（先写临时文件再原子重命名），不将整份文件读入内存；CSV 通过文件流读取并按 UTF-8/GB18030 流式转码，XLSX 通过 `excelize.OpenFile` 流式解析；仅允许 `http/https` 绝对地址，保留大小限制、超时与禁止重定向。问题明细与源文件默认保留 7 天（`Import.FileRetention`），到期由周期扫描删除并清空任务路径。
- 导入成功后，后台异步按更新设备清理 `ieccaller` 设备关联点位缓存、按更新点位清理点位缓存（单分片独立超时，失败仅记录日志，不阻塞任务完成）；`ieccaller` 在集群模式下会继续广播各实例，清理能力依赖 `IecCallerConf` 配置。
- 停止导入：调用 `StopImportTask`（`id` 为任务主键），优先停止本实例运行中的任务；任务不在本实例（从未命中本地任务表）时通过 MQTT 广播 `iecscope.StopImportTask` 按 `id` 路由到任务所属实例并等待 ack。停止后任务状态置为 `stopped`，用户手动停止时 `error_message` 为 `用户手动停止任务`，服务停服收尾时为 `服务停服，任务已中断`；已提交批次和统计保留；未落盘的下载临时文件与问题明细文件立即清理，已归档源文件继续按 `Import.FileRetention` 到期清理。`MqttConfig`（至少配置 `Broker`）为必填启动配置，缺失时服务拒绝启动。
- 导入建议：同一实例不拦截并行导入，前端导入超大文件时应提示用户谨慎并行导入，建议按场站拆分文件后分批导入，降低失败影响。
- `Import.StaleAfter` 默认 24 小时、`Import.SweepInterval` 默认 10 分钟：后台只扫描任务表，把超过阈值仍未闭环的 `pending`/`running` 任务标记失败，不依赖节点标识；`file_url` 与 `source_file_path` 保留用于审计下载。`Import.FileRetention` 默认 7 天，超过保留期的问题明细文件与导入源文件由同一周期扫描任务删除，并清空任务表的 `error_file_path`、`source_file_path`。
- 关系库表 `iec_import_task` 在开发/测试模式启动时由 GORM 自动建表；生产部署前需先按模型创建该表。

### 问题明细文件生成条件

`error_file_path` 对应的 `.xlsx`（工作表名「错误数据」，列顺序为 `行号` + 当前台账模板列 + `错误原因`）仅在任务存在校验忽略行（`ignored > 0`）时生成；无忽略行时不生成文件，`error_file_path` 为空。以下单行校验失败场景只跳过当前行并继续处理其他有效行，同时写入问题明细：

**设备表台账（`device`）**

| 字段 | 进入问题明细的条件 |
| --- | --- |
| 场站 | 为空；超过 64 字节；非合法 UTF-8；包含空白、控制字符或 `/` `+` `#` `{` `}`（MQTT topic 非法字符） |
| 设备ID | 为空；等于保留值 `__unassigned__`；超过 64 字节或包含上述非法字符 |
| 设备名称 | 为空；超过 128 字符；非合法 UTF-8 |
| 设备类型 | 为空；超过 64 字符；非合法 UTF-8；包含控制字符 |
| 机构编码 | 空白；超过 64 字符；非合法 UTF-8 |

**点表台账（`point`）**

| 字段 | 进入问题明细的条件 |
| --- | --- |
| 场站 | 同设备表 |
| 链路业务键 | 为空；不满足 `[A-Za-z0-9_-]{1,30}`；或无法生成合法 `link_id` / `point_id`；或链路在 `iec_link` 中不存在、归属场站与导入行不一致 |
| COA | 为空；非整数；超出 `[1, 65535]`（0 无效） |
| IOA | 为空；非整数；超出 `[0, 16777215]` |
| 设备ID | 非空且非 `__unassigned__` 时不合法（超过 64 字节或含非法字符）；或填写的设备在 `iec_device` 同场站下不存在 |
| 业务类型编码 | 非空且非 `__unassigned__` 时超过 64 字符或非合法 UTF-8；或编码在 `iec_business_type` 中未配置、未启用 |
| 点位名称 | 超过 128 字符；非合法 UTF-8 |
| 备注 | 超过 256 字符；非合法 UTF-8 |
| 机构编码 / 扩展1~5 | 机构编码为空；超过 64 字符；非合法 UTF-8 |
| 点位类型 | 为空、非 `1~12` 的整数且无法识别别名 |
| 允许推送 | 非 `1/0`、`true/false`、`是/否`、`允许/不允许`、`开启/关闭` 等受支持取值（留空保留已有值/默认 1） |

说明：

- 全空行直接跳过，不计入 `ignored` 也不写入问题明细；全部数据行都校验失败时任务仍可标记成功，仅 `ignored` 计数并输出问题明细文件。
- 同文件内重复业务键（设备表 `场站 + 设备ID`、点表 `link_id + COA + IOA`）保留最后一行，其余行计入 `skipped`，不写入问题明细。
- 文件结构错误（非 `.xlsx`/`.csv`、XLSX 损坏、前 10 个非空行内找不到有效表头或缺少机构编码以外的必填列、没有有效数据行、超过 `Import.MaxRows`、CSV 格式或编码无法识别）、问题明细文件写入/保存失败或数据库写入失败会使任务失败，不生成问题明细文件；无论数据库错误还是文件结构/解析错误，都只回滚当前失败批次，此前已提交批次的数据与统计保留，可通过重新导入同一文件幂等补齐。

## 14. 下载中心接口

### CreateExportTask / ListExportTasks / StopExportTask

用于把关系库中的设备表台账（`iec_device`）与点表台账（`iec_device_point_mapping`）异步导出为可直接回填的台账文件：

1. 调用 `CreateExportTask`，传 `ledgerType`（`device` / `point`）、可选的 `format`（支持 `xlsx` / `csv`，未指定默认 `csv`）与可选的 `filter`（筛选字段与 `ListPoints` / `ListDevices` 一致，省略时导出全部数据）。接口立即返回 `ExportTaskItem`（初始 `pending`），任务在接收请求的 `iecscope` 实例内后台执行；单实例并发上限由 `Export.MaxConcurrent` 控制（默认 5），达到上限时创建接口直接返回业务错误并保留失败任务及原因，不排队等待，可稍后再创建任务。
2. 调用 `ListExportTasks` 按 `page_size` / `page_num` 分页查询状态（`pending` / `running` / `succeeded` / `failed` / `expired` / `stopped`）、`total`、`exported`、`file_size`、`file_path`、`expires_at`、`duration_ms`（处理耗时毫秒）与 `error_message`。`running` 时按批刷新 `exported`，轮询即可获取实时进度。
3. 导出完成后 `file_path` 为相对路径（`iecscope/tmp/exports/<yyyymmdd>/<fileName>`，不绑定 `app_id`），前端使用应用凭据调用 opengtw `POST /v1/file/download-url` 申请带临时票据的下载地址再下载（应用开启签名时按 v1 协议携带 `timestamp`、`nonce` 与 `X-Sign`）；opengtw `File.SharedDownloadPrefixes` 默认放行公共前缀 `iecscope/tmp/exports`、`iecscope/tmp/imports`。顶层 `RootPath` 与 `File.RootPath` 默认均为 `/opt/nfs`，需挂载同一宿主机卷。

- 设备表台账导出列与导入模板一致：5 列（场站、设备ID、设备名称、设备类型、机构编码）；点表台账导出列 18 列（在导入列基础上增加设备名称、设备类型展示列，二者仅在设备ID已分配且设备存在时回填，未分配或设备缺失留空；点位类型导出为可识别的中文名称，允许推送导出为 `是`/`否`）。设备表台账与设备列表分页统一按 `station ASC, device_id ASC` 排序，导出按 `(station, device_id)` 复合游标分批查询。设备点位映射只导出未软删除数据；支持按当前页面筛选条件导出（含 `filter.deviceType`），筛选条件持久化到任务表 `filter_json`，由后台分批查询时应用。
- 导出采用主键游标分批查询（`Export.BatchSize` 默认 1000）并流式写文件，内存占用与总行数无关；CSV 带 UTF-8 BOM，XLSX 使用 excelize StreamWriter。行数上限 `Export.MaxRows` 默认 1000000，XLSX 另受单表 1048575 数据行限制（超出请改用 CSV）。
- 停止导出：调用 `StopExportTask`（`id` 为任务主键），优先停止本实例任务；任务不在本实例时通过 MQTT 广播 `iecscope.StopExportTask` 按 `id` 路由到所属实例并等待 ack。停止后任务状态置为 `stopped`，用户手动停止时 `error_message` 为 `用户手动停止任务`，服务停服收尾时为 `服务停服，任务已中断`；立即删除正在写入的临时导出文件，不生成可下载文件，`file_path`/`file_size`/`expires_at` 置空。
- `Export.StaleAfter` 默认 24 小时、`Export.SweepInterval` 默认 10 分钟：周期扫描把超时未闭环任务置为失败，并清理超过 `Export.FileRetention`（默认 7 天）的导出文件，将任务置为 `expired`。
- 关系库表 `iec_export_task` 在开发/测试模式启动时由 GORM 自动建表；生产部署前需先按模型创建该表。

## 15. 与其他文档的关系

- 协议字段与消息体：见 [消息对接](./iec104-message.md)；
- 品质描述、状态值、地址规则：见 [附录与数据消费](./iec104-reference.md)；
- 能效字段与边界：见 [能效统计详解](./iecscope-queryenergy.md)；
- 服务部署与端口：见 [数采平台](./iec104.md)。
