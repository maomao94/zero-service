# iecscope 查询与数据分析指南

本文面向需要消费 IEC 104 时序数据的后端、前端和运维人员，说明每个接口解决什么问题、能查到什么、请求/返回怎么用，以及实际执行的 TDengine SQL。

接口字段以 `app/iecscope/iecscope.proto` 为准；能效专项细节见 [能效统计详解](./iecscope-queryenergy.md)。

## 1. 数据模型

```text
站点 Station（tag_station）
  └── 装置 Link（tag_link_id，一条 host + port 采集链路）
        └── 点位 Point（tag_point_id，104 的 coa + ioa）
              └── 业务设备 Device（device_id，点位映射人工配置，可空）
```

| 概念 | 字段 | 是否必有 | 说明 |
| --- | --- | --- | --- |
| 站点 | `station_id` | 是 | 业务站点，例如 `330KV` |
| 装置 | `link_id` | 是 | 采集链路，一条链路对应一台动环装置/规约设备 |
| 点位 | `point_id` | 是 | 全局唯一，格式 `<linkId>_<base36(coa + 0x00 + ioa)>` |
| 业务设备 | `device_id` | 否 | 业务侧手工配置，为空表示该点位未配置设备 |

所有统计以**点位**为最小单位，装置维度固定用 `link_id`，不要用 `device_id` 当装置数口径。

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
- 数据点保留微秒，避免同一秒多条记录无法区分。

### 2.2 分页与整体返回

- **目录与规模统计整体返回**：`ListStations`、`ListLinks`、`QueryTypeStats` 是整体聚合结果，一次性返回全部条目，不做分页——聚合维度规模由部署决定（几十到几百），每页重新全量聚合反而导致跨页数据不一致；
- 数据/列表类接口（`ListPoints`、`QueryLatest`、`QuerySeries`、`QueryRecords`、`QueryPointStats`、`QueryConsumption`、`QueryAnalogStats`）使用 `page_size + page_token + next_page_token`；
- `page_token` 是不透明游标，调用方只负责原样回传；`next_page_token` 为空表示没有更多数据；
- 点位/时间类接口使用 keyset 游标，`QueryPointStats` 使用有限 offset。

### 2.3 空值与单位

- `device_id` 为空表示未配置业务设备，不是脏数据；
- 主值单位由业务点位映射维护，接口只返回原始数值；
- 累计量的 `value` 是 `counter_reading`，不是已经换算的 kWh。

### 2.4 TDengine SQL 通用写法

- 库名 `iec104`，稳定表 `iec_*`，一次数据查询只查一张表；
- 点位对应子表：`TBNAME` 是子表名，`tag_point_id` / `tag_station` / `tag_link_id` 是标签；
- 常用语法：
  - `GROUP BY TBNAME`：按点位聚合；
  - `PARTITION BY TBNAME`：按点位分区；
  - `LAST_ROW(col)`：每个分区最后一行；
  - `INTERVAL(nu)`：按微秒窗口聚合；
  - `_wstart`：窗口起点；
- 禁止 `SELECT DISTINCT ... ORDER BY tag_*`，TDengine 3.x 会报 `Executor internal error`。

## 3. 接口总览

| 接口 | 解决的问题 | 典型使用者 |
| --- | --- | --- |
| `ListStations` | 有哪些站、每站装置数/点位数/活跃点位/数据量 | 首页、站点选择器 |
| `ListLinks` | 某个站有哪些装置、每台装置点位数与最后上报 | 装置列表、装置详情 |
| `ListPoints` | 某个站/装置/类型下有哪些点位 | 点位选择、组态 |
| `QueryLatest` | 一批点位或一个装置当前最新值 | 实时监视、装置快照 |
| `QuerySeries` | 单个点位的历史曲线/降采样曲线 | 趋势图、报表 |
| `QueryRecords` | 单个点位的原始记录明细 | 排查、审计、回放 |
| `QueryTypeStats` | 每种类型多少点位、多少数据、多少活跃 | 运维总览 |
| `QueryPointStats` | 每个点位多少数据、首末时间、最新值、断流 | 点表体检、TopN |
| `QueryConsumption` | 累计量窗口差值（用电量），按站/装置/点位汇总 | 能效分析、用电日报 |
| `QueryAnalogStats` | 模拟量窗口均值/极值/条数，按站/装置/点位汇总 | 能效分析、趋势报表 |
| `QueryRaw` | 自定义只读 SQL（仅内部） | 运维排查、临时分析 |
| `GetDataDictionary` | 点位类型/ASDU/品质/状态/命令等固定枚举 | 前端下拉、指令展示、枚举翻译 |

> **单类型规则**：`ListPoints`、`QueryLatest`、`QueryPointStats`、`QueryAnalogStats` 必须指定单个 `point_type`，一次只查一种业务模型；`QueryConsumption` 只查累计量，无需传 `point_type`；`ListStations`、`ListLinks`、`QueryTypeStats` 属于概览/分布接口，允许跨类型聚合。
>
> **point_type 编号**：与消息体 `pointType`（业务汇总分类）是**同一套编号**——单点 0 … 成组单点 11、未知 20。前端从推送消息、`ListTypeCh` 或数据字典拿到的数值可直接回传本服务查询参数。数据类接口的 `point_type` 为 optional，漏传返回参数缺失错误，不会静默按单点查询。

## 4. 目录类接口

### 4.1 ListStations：站点目录

**能做什么**

- 站点下拉框；
- 首页卡片：每站装置数、点位数、活跃点位数、统计窗口内数据条数、最后上报时间；
- 快速判断某个站是否整体断流。

**请求参数**

| 参数 | 说明 |
| --- | --- |
| `station_id` | 可选，精确过滤某个站 |
| `point_types` | 可选；为空表示全部类型（概览接口允许跨类型聚合），可多选 |
| `start_time` / `end_time` | 数据量统计窗口 |
| `active_window` | 活跃判定窗口，默认 `5m` |

**返回**

`StationItem`：`station_id`、`link_count`、`point_count`、`active_point_count`、`data_count`、`first_ts`、`last_ts`。

> 站点目录是整体聚合结果，一次性返回全部站点，不分页。

**SQL**

每个点位类型执行同样三组 SQL，服务层按站点累加。

```sql
-- 装置数 + 点位数
SELECT tag_station AS station_id,
       tag_link_id  AS link_id,
       COUNT(*)     AS point_count
FROM (
  SELECT DISTINCT TBNAME, tag_station, tag_link_id
  FROM iec104.iec_measured_float
  WHERE tag_station = '<station>'          -- 可选
) t
GROUP BY tag_station, tag_link_id;

-- 数据量 + 首末时间
SELECT tag_station AS station_id,
       COUNT(*)    AS data_count,
       FIRST(ts)   AS first_ts,
       LAST(ts)    AS last_ts
FROM iec104.iec_measured_float
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
GROUP BY tag_station;

-- 活跃点位数
SELECT tag_station AS station_id,
       COUNT(*)    AS active_point_count
FROM (
  SELECT DISTINCT TBNAME, tag_station
  FROM iec104.iec_measured_float
  WHERE ts >= '<now - active_window>'
) t
GROUP BY tag_station;
```

服务层：`link_count = count(distinct link_id)`，`point_count = sum(point_count)`，再按 `station_id` 排序后整体返回。

### 4.2 ListLinks：装置目录

**能做什么**

- 某个站下的装置列表；
- 每台装置的点位数、活跃点位、数据量、最后上报时间；
- 定位“哪个装置断了”。

**关键字段**

`link_id`、`station_id`、`point_count`、`active_point_count`、`data_count`、`first_ts`、`last_ts`。

**SQL**

与 `ListStations` 同构，分组键改为 `tag_station + tag_link_id`；同为整体返回，不分页。

```sql
SELECT tag_station AS station_id,
       tag_link_id  AS link_id,
       COUNT(*)     AS point_count
FROM (
  SELECT DISTINCT TBNAME, tag_station, tag_link_id
  FROM iec104.iec_measured_float
) t
GROUP BY tag_station, tag_link_id;
```

### 4.3 ListPoints：点位目录

**能做什么**

- 组态页面选点；
- 按装置/类型列出点位；
- 拿到 `point_id` 后再查曲线或最新值。

**请求参数**

`Scope`：`station_id`、`link_id`、`point_ids`；`point_type` 必填；`page_size` / `page_token`。

**返回**

`PointItem`：`point_id`、`station_id`、`link_id`、`point_type`、`value_type`。

**SQL**

单类型、单表、`point_id` keyset 分页：

```sql
SELECT TBNAME,
       tag_point_id,
       tag_station,
       tag_link_id
FROM iec104.iec_measured_float
WHERE tag_station = '<station>'           -- 可选
  AND tag_link_id = '<link_id>'           -- 可选
  AND tag_point_id > '<cursor>'           -- 首页为空
GROUP BY TBNAME
ORDER BY tag_point_id ASC
LIMIT <page_size + 1>;
```

多取一条用于判断 `next_page_token`。

## 5. 实时数据

### 5.1 QueryLatest：最新快照

**能做什么**

- 装置详情页一次性拿一个类型的全部点位最新值；
- 首页/大屏实时数据；
- 判断点位是否 `found`。

**用法**

```json
// 指定一批点位
{"scope": {"pointIds": ["h..._1z146ax", "h..._1z146ay"]}, "pointType": "POINT_TYPE_MEASURED_FLOAT"}

// 按装置取一个类型的全部点位
{"scope": {"stationId": "330KV", "linkId": "h22msa3mecrphqy0nhjmcms"}, "pointType": "POINT_TYPE_MEASURED_FLOAT"}
```

**SQL**

先按 `ListPoints` 的 keyset 取一页点位，再取最新一行：

```sql
SELECT TBNAME,
       tag_point_id,
       tag_station,
       tag_link_id,
       LAST_ROW(ts)           AS ts,
       LAST_ROW(ioa_value)    AS ioa_value,
       LAST_ROW(qds)          AS qds,
       LAST_ROW(ov)           AS ov,
       LAST_ROW(bl)           AS bl,
       LAST_ROW(sb)           AS sb,
       LAST_ROW(nt)           AS nt,
       LAST_ROW(iv)           AS iv,
       LAST_ROW(asdu)         AS asdu,
       LAST_ROW(asdu_type_id) AS asdu_type_id,
       LAST_ROW(device_id)    AS device_id
FROM iec104.iec_measured_float
WHERE tag_point_id IN ('<id1>', '<id2>')
PARTITION BY TBNAME;
```

`include_body_raw=false` 时不选择 `body_raw`。`LAST_ROW + PARTITION BY TBNAME` 是 TDengine 按子表取最新行的标准写法，不要用逐点 `ORDER BY ts DESC LIMIT 1`。

## 6. 历史数据

### 6.1 QuerySeries：曲线

**原始点**

```sql
SELECT ts, ioa_value
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
ORDER BY ts ASC
LIMIT <page_size + 1>;
```

**降采样**

```sql
SELECT _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS agg_value
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
INTERVAL(3600000000u)          -- 1h，单位微秒
ORDER BY _wstart ASC
LIMIT <page_size + 1>;
```

- `COUNT` 不做 CAST，其余函数统一 `CAST(... AS DOUBLE)`，兼容 BOOL/整型/浮点；
- 24h 窗口使用 `INTERVAL(1d, 16h)`，按 Asia/Shanghai 本地零点对齐；
- 倒序时 `ORDER BY ts DESC`，游标按 `ts` 推进。

### 6.2 QueryRecords：原始记录

```sql
SELECT TBNAME,
       tag_point_id,
       tag_station,
       tag_link_id,
       ts,
       ioa_value,
       qds,
       ov, bl, sb, nt, iv,
       asdu,
       asdu_type_id,
       body_time,
       device_id,
       body_raw
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
ORDER BY ts DESC
LIMIT <page_size + 1>;
```

`body_raw` 只在 `include_body_raw=true` 时选择，避免每页 1000 条 × 8KB 的报文。

## 7. 运维统计

### 7.1 QueryTypeStats：类型统计

每种类型固定执行三组 SQL，输出最多 13 行，不分页：

```sql
-- 点位数
SELECT COUNT(*) AS point_count
FROM (
  SELECT DISTINCT TBNAME FROM iec104.iec_single_point
) t;

-- 活跃点位数
SELECT COUNT(*) AS active_point_count
FROM (
  SELECT DISTINCT TBNAME FROM iec104.iec_single_point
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

- 每个点位的数据条数、首末时间；
- 无效记录数（`iv=true`）；
- 最新值；
- TopN 数据量点位；
- 断流点位排查。

**请求示例**

```json
{
  "scope": {"stationId": "330KV"},
  "pointType": "POINT_TYPE_MEASURED_FLOAT",
  "lastTsBefore": "2026-12-03 13:00:00",
  "order": "POINT_STATS_ORDER_LAST_TS_ASC",
  "pageSize": 50
}
```

**SQL**

单类型、单表，SQL 直接分页：

```sql
SELECT TBNAME,
       tag_point_id,
       tag_station,
       tag_link_id,
       COUNT(*) AS data_count,
       SUM(CASE WHEN iv THEN 1 ELSE 0 END) AS invalid_count,
       FIRST(ts) AS first_ts,
       LAST(ts)  AS last_ts
FROM iec104.iec_measured_float
WHERE tag_station = '<station>'
  AND ts >= '<start_time>'
  AND ts <= '<end_time>'
GROUP BY TBNAME
HAVING LAST(ts) < '<last_ts_before>'      -- 断流过滤，可省略
ORDER BY data_count DESC, tag_point_id ASC
LIMIT <offset + page_size + 1>;
```

服务层取回 `offset + page_size + 1` 行后在内存里按同样排序规则切片出当前页；
`HAVING` 写法与上文的实现一致。

> **断流排查不要传 start_time / end_time**：带时间窗查询时，窗口内没有数据的子表
> 会产出 `COUNT=0、LAST=NULL` 的组，`NULL < last_ts_before` 恒为假，这些组会被
> HAVING 直接剔除——**断流时间早于窗口起点的点位恰恰是最需要排查的对象，却不会
> 出现在结果里**。断流排查请使用全历史 `LAST(ts)` 口径（不传时间窗），或用
> `ListLinks` 的 `last_ts` 先粗筛后再单独查点位明细。

排序规则：

- 数据量倒序：`ORDER BY data_count DESC, tag_point_id ASC`
- 最后上报升序：`ORDER BY last_ts ASC, tag_point_id ASC`
- 最后上报倒序：`ORDER BY last_ts DESC, tag_point_id ASC`
- 默认：`ORDER BY tag_point_id ASC`

`tag_point_id` 是确定性 tie-break，避免同值点位在分页边界重复或遗漏；offset 最大 10000。

当前页最新值：

```sql
SELECT TBNAME,
       tag_point_id,
       tag_station,
       tag_link_id,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(device_id) AS device_id,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_float
WHERE tag_point_id IN ('<id1>', '<id2>')
PARTITION BY TBNAME;
```

## 8. 统计分析（累计量与模拟量）

> 更完整的字段、空值场景和示例见 [能效统计详解](./iecscope-queryenergy.md)。

两个窗口统计接口只提供基础聚合数据，不计算峰谷平、负荷率等业务 KPI，按业务拆成两个入口：

- `QueryConsumption`：累计量窗口差值（用电量等），只查 `iec_counter`，无需传 `point_type`；
- `QueryAnalogStats`：模拟量窗口均值/极值/条数，`point_type` 必须是三种模拟量之一。

### 8.1 请求参数

两接口除 `point_type` 外参数一致：

| 参数 | QueryConsumption | QueryAnalogStats |
| --- | --- | --- |
| `scope` | 站点/装置/点位过滤 | 同左 |
| `point_type` | 无此字段（固定累计量） | 必填：`MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT` |
| `start_time` / `end_time` | 必填，统计窗口 | 必填 |
| `interval` | 必填，粒度 `1m` ~ `24h`，24h 按本地零点对齐 | 同左 |
| `group_by` | `NONE/STATION/LINK/POINT`；`POINT` 时 `scope.point_ids` 必填 | 同左 |
| `page_size` / `page_token` | 分页，按 `(窗口, 分组键)` keyset | 同左 |

**上限**：统计窗口数（`(end-start)/interval` 向上取整）不能超过 2000；`group_by=POINT` 时窗口数 × 点位数不能超过 20000，超出直接报参数越界，请缩小时间范围或调大 `interval`。

### 8.2 QueryConsumption 窗口 SQL

```sql
SELECT TBNAME,
       tag_station,
       tag_link_id,
       tag_point_id,
       _wstart AS ts,
       FIRST(counter_reading) AS first_value,
       LAST(counter_reading)  AS last_value,
       COUNT(*)               AS sample_count,
       MAX(CAST(has_carry AS INT))   AS has_carry,
       MAX(CAST(is_adjusted AS INT)) AS is_adjusted
FROM iec104.iec_counter
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
PARTITION BY TBNAME
INTERVAL(3600000000u);
```

### 8.3 QueryAnalogStats 窗口 SQL

```sql
SELECT TBNAME,
       tag_station,
       tag_link_id,
       tag_point_id,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       COUNT(*) AS sample_count
FROM iec104.iec_measured_float
WHERE ts >= '<start_time>'
  AND ts <= '<end_time>'
PARTITION BY TBNAME
INTERVAL(3600000000u);
```

### 8.4 计算规则

- 累计量：`consumption = last - first`；`last < first`、`has_carry` 或 `is_adjusted` 时丢弃该窗口差值并标记 `counter_reset`；
- 模拟量：按 `(窗口, 分组键)` 汇总，`avg` 按样本数加权，`max/min` 取极值；
- 24h 使用 `INTERVAL(1d, 16h)`，按本地零点对齐。

## 9. 自定义 SQL（仅内部）

> `QueryRaw` 默认关闭，只允许内部运维/数据开发使用，**禁止通过开放网关对外暴露**。

**为什么不使用 Scope**：过滤条件直接写在 SQL 里，SQL 本身就是 scope；如果服务端再接收 `Scope` 并改写任意 SQL，既容易注入，也容易改变原语义。

| 字段 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- |
| `sql` | 是 | - | 单条 `SELECT`，最大 8KB |
| `max_rows` | 否 | 1000 | 最大 10000 |
| `timeout_ms` | 否 | 5000 | 最大 30000 |

安全限制：

- 只允许 `SELECT` 开头；
- 不允许分号、注释、多语句；
- 禁止 `INSERT/UPDATE/DELETE/DROP/ALTER/CREATE/TRUNCATE/INTO` 等写操作；
- 只允许 `iec104` 库的 `iec_*` 表；
- 禁止系统库；
- 限制行数、超时，并记录审计日志；
- **必须使用只读数据库账号**，这是最后一道防线。

示例：

```json
{"sql": "SELECT COUNT(*) AS c FROM iec104.iec_single_point", "maxRows": 10, "timeoutMs": 5000}
```

```json
{
  "columns": [{"name": "c", "type": "RAW_COLUMN_TYPE_BIGINT", "typeName": "BIGINT"}],
  "rows": [{"values": ["100"]}],
  "truncated": false,
  "elapsedMs": 3
}
```

## 10. 业务数据字典

`GetDataDictionary` 不访问数据库，返回 `common/iec104/dictionary` 中的固定枚举：

- 点位类型（单点、双点、标度化、归一化、累计量等）；
- 命令类型（单点命令、双点命令、设点命令等）；
- ASDU 类型（typeId、中英文名、所属点位类型）；
- QDS/QDP 品质位；
- 单点/双点/步位置状态；
- OCI 位、SCD 位。

请求可按 `category_codes` 过滤。字典是固定常量，不提供版本号；前端无需为“字典更新”做额外缓存失效设计。

**value 编号**：`point_type` 与 `command_type` 分类的 `value` 是业务汇总分类编号（0 基），与消息体 `pointType`、`ListTypeCh` 的 `point_type` 是**同一套编号**，可直接作为本服务查询参数；`asdu_type` 分类的 `value` 是 104 类型标识符（`asdu_type_id`）。

**与 ieccaller 的对应关系**：ieccaller 侧的 `ListPointTypeCh` 返回同一套 pointType 维度（含 `monitoring` 可查标记与 ASDU 覆盖数），前端类型下拉/多选可直接复用；本服务各查询接口的 `point_type` / `point_types` 接受同一套编号。

## 11. 典型场景组合

### 11.1 站点总览页

1. `ListStations` 拿站点卡片：装置数、点位数、活跃点位、最后上报；
2. 点击站点 → `ListLinks` 拿装置列表；
3. 点击装置 → `ListPoints` + `QueryLatest` 拿点位与实时值（按类型分别调用）。

### 11.2 装置实时页

1. `ListPoints(point_type=...)` 按类型拿点位；
2. `QueryLatest(point_type=...)` 拿该类型最新值；
3. 定时刷新（建议 5~10 秒），不要每个点位单独请求。

### 11.3 曲线/报表页

1. `ListPoints` 选点；
2. `QuerySeries` 拉曲线，长时间范围用 `downsample`；
3. 导出/审计用 `QueryRecords`。

### 11.4 运维巡检

1. `QueryTypeStats` 看整体规模与类型分布；
2. `QueryPointStats(order=LAST_TS_ASC, lastTsBefore=...)` 找断流点位——**不要传 start_time / end_time**（时间窗内无数据的点位不会出现在结果里，见 §7.2 的说明）；
3. `QueryPointStats(order=DATA_COUNT_DESC)` 找异常高频点位；
4. `ListLinks` 定位到具体装置。

### 11.5 能效日报

1. `QueryConsumption(groupBy=STATION, interval=24h)` 拿各站日用电量；
2. 需要分项时用 `groupBy=LINK`，或带 `scope.point_ids` 后用 `groupBy=POINT`；
3. 模拟量均值/极值用 `QueryAnalogStats`；
4. 峰谷平、负荷率、单位换算由主站业务层计算。

## 12. 性能与限制

- `ListStations` / `ListLinks` / `QueryTypeStats` 会跨点位类型查询，默认全类型时最多 13 张表；三者整体返回，建议页面层做短间隔刷新（如 30 秒）而非连发请求；
- `QueryPointStats`、`QueryConsumption`、`QueryAnalogStats` 属于扫描型查询，必须带合理的时间范围；统计窗口数上限 2000（按保守口径 +1 计），`group_by=POINT` 时窗口数 × 点位数上限 20000，超出报参数越界；
- **`group_by=NONE/STATION/LINK` 的内存行数 = 窗口数 × 范围内点位数**，无参数级上限：大范围 + 细粒度（如 1m × 33 小时）配全部点位时会把海量窗口行拉回服务内存聚合，请按站点/装置过滤或调大 interval，由调用方自律；
- `QuerySeries` 降采样 `interval` 最小 1s，窗口数上限 10000，超出报参数越界；
- 时区闭环依赖 DSN 携带 `timezone=Asia%2FShanghai`（模板已带）：漏配时驱动按进程本地时区返回时间戳，展示会整体平移 8 小时，部署清单需显式核对；
- 曲线默认每页 2000 点、原始记录默认 100 条、统计默认每页 500 条；
- 点位未落库过数据时不会出现在目录/统计中，未配置 `device_id` 的点位仍然正常返回；
- 控制方向（`C_*`）不落库，接口不提供控制数据查询。

## 13. 与其他文档的关系

- 协议字段与消息体：见 [消息对接](./iec104-message.md)；
- 品质描述、状态值、地址规则：见 [附录与数据消费](./iec104-reference.md)；
- 能效字段与边界：见 [能效统计详解](./iecscope-queryenergy.md)；
- 服务部署与端口：见 [数采平台](./iec104.md)。
