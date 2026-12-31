# 累计量与模拟量统计详细说明

按业务拆成两个接口：`QueryConsumption` 算窗口用电量（累计量差值），`QueryAnalogStats` 算窗口模拟量均值/极值/条数。两者共用同一套窗口与分组机制，本文从“接口到底在算什么”开始，逐个解释请求字段、返回字段、空值场景和 SQL 实现，尽量不依赖电力业务背景也能看懂。

接口定义见 `app/iecscope/iecscope.proto`。

## 1. 一句话理解

> 给一段时间和一个范围（站点/链路/设备；指定点位集合时使用点位级接口），按固定粒度切开：
>
> - `QueryConsumption` 算出每个窗口的**用电量**（累计量差值 + 复位标记）；
> - `QueryAnalogStats` 算出每个窗口的**模拟量统计**（平均/最大/最小/条数）。

它们返回的是“基础数据”，不是最终的能效 KPI：

- 返回：每个窗口的 `consumption` / `counter_reset`（累计量），或 `avg` / `max` / `min` / `sample_count`（模拟量）；
- 不返回：峰谷平电量、负荷率、需量、分项占比、单位换算。

## 2. 用到的数据

| 数据 | 表 | 列 |
| --- | --- | --- |
| 累计量（电能等） | `iec_integrated_totals` | `counter_reading`、`has_carry`、`is_adjusted` |
| 模拟量（功率/电压/电流等） | `iec_measured_value_scaled`、`iec_measured_value_normal`、`iec_measured_value_float` | `ioa_value` |
| 点位标签 | 所有超表 | `tag_station`、`tag_link_id`、`tag_point_id`、`tag_device_id`、`tag_business_type` |

累计量和模拟量是两类不同点位，分别由两个接口覆盖：

- `QueryConsumption` 只查累计量（`iec_integrated_totals`），调用方不需要也不能传 `point_type`；
- `QueryAnalogStats` 只查模拟量，`point_type` 必须是 `MEASURED_SCALED / MEASURED_NORMAL / MEASURED_FLOAT` 之一；
- 其它类型（遥信、保护事件等）不参与统计。

## 3. 请求字段逐个说明

```proto
message QueryConsumptionReq {
  Scope scope = 1;
  string start_time = 2;
  string end_time = 3;
  string interval = 4;
  EnergyGroup group_by = 5;
  int64 page_size = 6;
  string page_token = 7;
}

message QueryAnalogStatsReq {
  Scope scope = 1;
  PointType point_type = 2;
  string start_time = 3;
  string end_time = 4;
  string interval = 5;
  EnergyGroup group_by = 6;
  int64 page_size = 7;
  string page_token = 8;
}
```

两接口除 `point_type`（仅 `QueryAnalogStats` 有）外字段语义一致。

### 3.1 scope

| 字段 | 必填 | 空值语义 | 示例 |
| --- | --- | --- | --- |
| `station_id` | 否 | 空 = 不按站点过滤 | `"330KV"` |
| `link_ids` | 否 | 空 = 不按链路过滤；数组，最多 100 个 | `["h22msa3mecrphqy0nhjmcms"]` |
| `point_ids` | 否 | 最多 200 个；聚合级 `QueryConsumption` / `QueryAnalogStats` 可选携带作为点位子集过滤；`QueryPointConsumption` 必填，`QueryPointAnalogStats` 可选（为空时需至少指定站点/链路/设备/业务类型之一） | `["h..._1001_2001"]` |
| `device_ids` | 否 | 空 = 不按业务设备过滤；数组，最多 100 个 | `["d-001"]` |
| `business_types` | 否 | 空 = 不按业务类型过滤 | `["energy"]` |
| `point_type` | 仅 `QueryAnalogStats` / `QueryPointAnalogStats` 必填 | 累计量接口没有此字段 | `7`（短浮点遥测） |

字段之间是 **AND**。例如同时给 `station_id` 和 `business_types`，表示“这个站点下指定业务类型的点位”；累计量接口固定只查累计量，不需要也不能传 `point_type`。

### 3.2 start_time / end_time

- 格式：`yyyy-MM-dd HH:mm:ss`，时区固定 Asia/Shanghai；
- **必填**，不能为空；任一为空返回参数错误；
- 统计窗口是 `[start_time, end_time]`。

### 3.3 interval

- 格式：Go duration 文本，例如 `1m`、`5m`、`1h`、`24h`、`168h`、`720h`；
- **必填**，最小 `1m`，无上限（常用档位与曲线降采样一致，含 7 天/30 天）；
- 整天窗口（24h 的整数倍）按自然日 `INTERVAL(Nd)` 在本地零点对齐；其它固定时长窗口通过 `interval_offset` 平移到上海本地零点网格（1m/5m/1h 等偏移量为 0，6h/12h 偏移量为 4h）；
- 窗口数量按 `⌊(end_time - start_time) / interval⌋ + 1` 计算（含起止两端窗口）。

### 3.4 参数约束

没有 `metrics` 字段：接口按业务拆开后，累计量接口固定返回 `consumption/sample_count/counter_reset`，模拟量接口固定返回 `avg/max/min/sample_count`，调用方不再需要声明要算哪些指标。

服务端仅保留基础参数约束，不再按窗口数、点位数或时间跨度做规模预判拦截：

- `interval` 最小 `1m`；
- 点位级接口 `scope.point_ids` 最多 200 个；
- 单页 `page_size` 最大 2000，通过 `page_token` 继续分页拉取完整结果。

### 3.5 group_by

| 值 | 含义 | 返回粒度 |
| --- | --- | --- |
| `1`（NONE） | 整个 scope 汇总 | 每个窗口 1 条 |
| `2`（STATION） | 按站点分组 | 每窗口 × 每站点 1 条 |
| `3`（LINK） | 按链路分组 | 每窗口 × 每链路 1 条 |
| `5`（DEVICE） | 按业务设备分组 | 每窗口 × 每设备 1 条 |

空值或 0 等价于 `1`（NONE）。`QueryConsumption` / `QueryAnalogStats` 不支持 `4`（POINT）；
点位粒度请使用 `QueryPointConsumption` / `QueryPointAnalogStats`，固定每个绑定指纹版本子表每窗口一行（同一点位多绑定版本分别成行）。
`4`（POINT）仅在 `QueryCountStats` 中有效。

### 3.6 page_size / page_token

- `page_size` 默认 500，最大 2000；
- `page_token` 是上一页返回的不透明游标（编码后的偏移量），首页为空；
- 排序与分页完全下推 TDengine：`ORDER BY _wstart, 分组列 + LIMIT page_size+1 OFFSET offset`，
  多取的 1 条仅用于判断是否还有下一页，Go 侧不做内存排序与切片；
- 结果按 `ts` 升序、分组维度升序排列。

### 3.7 QueryCountStats 不分页

`QueryCountStats` 无 `page_size` / `page_token` 字段：返回结果按 `[start_time, end_time]`
补零铺满完整时间轴（行集由服务端构造），整体返回。

## 4. 返回字段逐个说明

两接口各自只有一组业务字段，不存在“没请求的字段返回 0”的歧义。

```proto
message ConsumptionSample {
  string ts = 1;
  string station_id = 2;
  string link_id = 3;
  string point_id = 4;
  string point_name = 5;
  double consumption = 6;
  int64 sample_count = 7;
  int64 point_count = 8;
  bool counter_reset = 9;
  string device_id = 10;
  string device_name = 11;
  string business_type = 12;
}

message AnalogSample {
  string ts = 1;
  string station_id = 2;
  string link_id = 3;
  string point_id = 4;
  string point_name = 5;
  string device_id = 6;
  string device_name = 7;
  string business_type = 8;
  double avg = 9;
  double max = 10;
  double min = 11;
  int64 sample_count = 12;
  int64 point_count = 13;
  double first_value = 14;
  double last_value = 15;
  double delta = 16;
}
```

| 字段 | 含义 | 什么时候为空/0 |
| --- | --- | --- |
| `ts` | 窗口起点，`yyyy-MM-dd HH:mm:ss` | 不会为空 |
| `station_id` | 站点 | `group_by=NONE` 时为空 |
| `link_id` | 链路 | `group_by=NONE/STATION` 时为空 |
| `point_id` | 点位 | 聚合级接口为空；`QueryPointConsumption` / `QueryPointAnalogStats` 有值 |
| `point_name` | 点位名称，按 `point_id` 从关系库 `iec_device_point_mapping` 回填 | 聚合级接口或点位未配置名称时为空 |
| `device_id` | 业务设备 | 仅 `group_by=DEVICE` 时有值 |
| `device_name` | 业务设备名称，按 `(station_id, device_id)` 从关系库 `iec_device` 回填 | 未分组到设备或设备未配置时为空 |
| `business_type` | 业务类型编码 | 数据行没有业务类型标签时为空 |
| `consumption` | 窗口用电量（累计量差值，仅 `QueryConsumption`） | 窗口内发生复位时该点位差值丢弃 |
| `avg` | 窗口平均值（仅 `QueryAnalogStats`，按样本数加权） | 没有数据时为 0 |
| `max` / `min` | 窗口最大/最小值（仅 `QueryAnalogStats`） | 没有数据时为 0 |
| `first_value` / `last_value` | 窗口内第一条/最后一条非空记录的主值（FIRST/LAST，两个模拟量接口都返回） | 没有数据时为 0 |
| `delta` | 窗口首尾差 `last_value - first_value`（两个模拟量接口都返回） | 没有数据时为 0 |
| `sample_count` | 参与统计的记录条数 | 没有数据时为 0（但通常不会返回该窗口） |
| `point_count` | 参与统计的绑定指纹版本序列数（同一点位多绑定版本各计一条） | 没有数据时为 0 |
| `counter_reset` | 窗口内累计量是否复位/溢出（仅 `QueryConsumption`） | 没有累计量数据时为 false |

> `avg/max/min` 为 0 有两种可能：真实值就是 0，或者窗口内没有模拟量数据。需要区分时看 `sample_count` 是否为 0，或结合 `point_count`。

## 5. 计算过程（按顺序）

### 第 1 步：确定点位集合

根据 `scope` 过滤出参与统计的点位。只有累计量（`8`）参与 `consumption`，只有模拟量类型参与 `avg/max/min`。

### 第 2 步：按窗口取数

每个点位按 `interval` 切窗口，取窗口内的：

- 累计量：`FIRST(counter_reading)`、`LAST(counter_reading)`、`COUNT(*)`、`has_carry`、`is_adjusted`；
- 模拟量：`AVG`、`MAX`、`MIN`、`COUNT(*)`。

### 第 3 步：单点位单窗口计算

累计量：

```text
delta = last - first
if delta < 0 or has_carry or is_adjusted:
    consumption = 0
    counter_reset = true
else:
    consumption = delta
```

模拟量：

```text
avg   = AVG(value)
max   = MAX(value)
min   = MIN(value)
first = FIRST(value)   -- 窗口内第一条非空记录
last  = LAST(value)    -- 窗口内最后一条非空记录
delta = last - first   -- 窗口首尾差
```

### 第 4 步：按 group_by 汇总

| 字段 | 汇总方式 |
| --- | --- |
| `consumption` | 组内未复位点位的 `consumption` 求和（`SUM(delta * (1 - is_reset))`） |
| `avg` | `Σ(avg × sample_count) / Σ sample_count`（按样本数加权） |
| `max` | 组内 `max` 的最大值 |
| `min` | 组内 `min` 的最小值 |
| `sample_count` | 组内样本数求和 |
| `point_count` | 组内参与聚合的绑定指纹版本序列数（内层每版本每窗口一行） |
| `counter_reset` | 组内任一复位即为 true（`MAX(is_reset)`） |

聚合级 `QueryConsumption` 的汇总在 TDengine 外层 SQL 完成；聚合级 `QueryAnalogStats` 的均值/极值/条数由数据库窗口直接计算。点位级接口每个绑定指纹版本每窗口一行，其中累计量差值与复位标记在 Go 侧按当前页行计算，返回 `relation_binding_hash` / `tsdb_binding_hash` 区分当前与历史版本。

## 6. 分组维度与点位级返回示例

假设站点 `PS-01` 下有两台链路、三个点位，查询 2 个窗口。

### NONE

```json
[
  {"ts": "2026-12-01 00:00:00", "consumption": 100.5, "pointCount": 3},
  {"ts": "2026-12-02 00:00:00", "consumption": 98.2, "pointCount": 3}
]
```

### STATION

```json
[
  {"ts": "2026-12-01 00:00:00", "stationId": "PS-01", "consumption": 100.5},
  {"ts": "2026-12-02 00:00:00", "stationId": "PS-01", "consumption": 98.2}
]
```

### LINK

```json
[
  {"ts": "2026-12-01 00:00:00", "stationId": "PS-01", "linkId": "hA", "consumption": 60.0},
  {"ts": "2026-12-01 00:00:00", "stationId": "PS-01", "linkId": "hB", "consumption": 40.5}
]
```

### 点位级接口（QueryPointConsumption / QueryPointAnalogStats）

```json
[
  {"ts": "2026-12-01 00:00:00", "stationId": "PS-01", "linkId": "hA", "pointId": "hA_...", "consumption": 60.0, "pointCount": 1},
  {"ts": "2026-12-01 00:00:00", "stationId": "PS-01", "linkId": "hB", "pointId": "hB_...", "consumption": 40.5, "pointCount": 1}
]
```

## 7. 什么情况下返回为空 / 为 0

这是最容易困惑的地方，按场景列清楚：

### 7.1 返回 `samples: []`

| 场景 | 原因 |
| --- | --- |
| scope 内没有点位 | 站点/链路/类型过滤后没有匹配点位 |
| 点位从未落库 | 目录和统计都不会包含它 |
| 时间范围内没有数据 | 所有窗口都没有记录 |
| 用 `QueryConsumption` 查了只有模拟量的范围 | 换用 `QueryAnalogStats` |
| 点位级接口的 point_ids 全是不存在的点位 | 没有可统计数据 |

### 7.2 `consumption = 0`

| 场景 | 说明 |
| --- | --- |
| 累计量窗口内复位 | `counter_reset=true`，该窗口差值刻意丢弃，避免负值 |
| 窗口内只有一个点 | `last - first = 0` |
| 真实用电量为 0 | 正常情况 |

### 7.3 `avg / max / min = 0`

| 场景 | 说明 |
| --- | --- |
| 没有模拟量点位 | 只查累计量时这三个值恒为 0 |
| 窗口内没有模拟量数据 | 看 `sample_count` 是否为 0 |
| 真实值就是 0 | 正常情况 |

### 7.4 `counter_reset = true`

| 场景 | 说明 |
| --- | --- |
| `last < first` | 累计量回绕或表计复位 |
| `has_carry = true` | 计数器进位/溢出 |
| `is_adjusted = true` | 累计量被人工调整 |

### 7.5 窗口首尾不完整

查询范围首尾可能不足一个完整窗口，`sample_count` 会小于正常窗口。例如 `1h` 窗口正常 3600 条，首窗口可能只有 1200 条。业务侧可以据此判断是否参与结算。

## 8. 完整请求示例

### 8.1 各站日用电量（QueryConsumption）

```json
{
  "startTime": "2026-12-01 00:00:00",
  "endTime": "2026-12-04 00:00:00",
  "interval": "24h",
  "groupBy": 2,
  "pageSize": 100
}
```

按 24h 自然日窗口返回各站点的用电量（起止边界与数据覆盖决定实际窗口数）。

### 8.2 某链路 1 小时用电量（QueryConsumption）

```json
{
  "scope": {"linkIds": ["h22msa3mecrphqy0nhjmcms"]},
  "startTime": "2026-12-03 00:00:00",
  "endTime": "2026-12-04 00:00:00",
  "interval": "1h",
  "groupBy": 3
}
```

### 8.3 指定点位按小时均值/极值（QueryPointAnalogStats）

```json
{
  "scope": {"pointIds": ["h22msa3mecrphqy0nhjmcms_1001_2001"]},
  "pointType": 7,
  "startTime": "2026-12-03 00:00:00",
  "endTime": "2026-12-04 00:00:00",
  "interval": "1h"
}
```

## 9. SQL 实现参考

### 9.1 累计量（QueryConsumption / QueryPointConsumption）

聚合级 `QueryConsumption` 使用**两层查询**整体下推（TDengine 3.3.8.8 真库验证）：
内层每个绑定指纹版本每窗口算差值与复位标记，外层按分组维度汇总并下推排序分页：

```sql
-- 内层：每个绑定指纹版本每窗口的差值与复位标记
SELECT tag_point_id AS point_id,
       tag_station  AS station_id,
       _wstart AS ts,
       LAST(counter_reading) - FIRST(counter_reading) AS delta,
       COUNT(*) AS cnt,
       CASE WHEN LAST(counter_reading) - FIRST(counter_reading) < 0
              OR MAX(CAST(has_carry AS INT)) > 0
              OR MAX(CAST(is_adjusted AS INT)) > 0 THEN 1 ELSE 0 END AS is_reset
FROM iec104.iec_integrated_totals
WHERE ts >= '2026-12-01 00:00:00'
  AND ts <= '2026-12-04 00:00:00'
PARTITION BY TBNAME
INTERVAL(1h);   -- 24h 用自然日 INTERVAL(1d)
```

```sql
-- 外层：按分组维度汇总 + 排序分页下推（group_by=STATION 示例）
SELECT tag_station AS station_id,
       ts,
       SUM(delta * (1 - is_reset)) AS consumption,
       MAX(is_reset)               AS has_reset,
       SUM(cnt)                    AS sample_count,
       COUNT(*)                    AS point_count
FROM ( /* 内层 SQL */ )
GROUP BY tag_station, ts
ORDER BY ts, tag_station
LIMIT 501 OFFSET 0;
```

- 复位序列差值不计入（`delta * (1 - is_reset)`），任意序列复位则整组 `counter_reset`（`MAX(is_reset)`）；
- `point_count` 由 `COUNT(*)` 直接得出（内层每个绑定指纹版本每窗口恰一行，统计的是参与聚合的指纹序列数，不是去重点位数）；
- `INTERVAL(Nd)`：整天窗口（含 `INTERVAL(1d)`）按连接时区（Asia/Shanghai）本地零点对齐；
- 非整天固定窗口用 `INTERVAL(<微秒>u, 偏移量)` 对齐上海本地零点网格；偏移量 = `(W - (8h mod W)) mod W`；
- 时间边界统一输出上海墙钟文本（`yyyy-MM-dd HH:mm:ss.xxxxxx`），不带时区偏移，
  由连接 DSN 的 `timezone=Asia%2FShanghai` 决定会话时区；
- `QueryPointConsumption` 保持单层：`PARTITION BY TBNAME + INTERVAL` 取每个绑定指纹版本每窗口的
  首末值，差值与复位标记在 Go 侧按当前页行计算；排序分页同样下推
  （`ORDER BY _wstart, tag_point_id, tag_binding_hash + LIMIT pageSize+1 OFFSET offset`），
  并额外追加 `tag_point_id IN (...)`；`QueryConsumption` 携带 `scope.point_ids` 时内层同样追加 `tag_point_id IN (...)` 作为点位子集过滤。

### 9.2 聚合级模拟量（QueryAnalogStats）

```sql
-- group_by=STATION；LINK 追加 tag_link_id，DEVICE 改用 tag_device_id
SELECT tag_station AS station_id,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       COUNT(ioa_value)               AS sample_count
FROM iec104.iec_measured_value_float
WHERE ts >= '2026-12-01 00:00:00'
  AND ts <= '2026-12-04 00:00:00'
PARTITION BY tag_station
INTERVAL(1h);
```

`group_by=DEVICE` 时追加 `tag_device_id AS device_id`、`MAX(tag_business_type) AS business_type`，
并 `PARTITION BY tag_device_id`；设备名称由服务按 `(station, device_id)` 从关系库回填，不在 SQL 内查询。点位级接口的点位名称同样由服务按 `point_id` 从关系库 `iec_device_point_mapping` 回填；聚合级接口没有 `point_id`，`point_name` 返回空字符串。

`point_count` 因 TDengine 3.3 不支持 `COUNT(DISTINCT ...)`，单独用两层查询计算：
内层 `PARTITION BY TBNAME INTERVAL` 取每个绑定指纹版本每窗口一行，外层按分组维度
`GROUP BY + COUNT(*)` 统计参与聚合的指纹序列数（不是去重点位数），中间行不出库：

```sql
SELECT tag_station AS station_id,
       ts,
       COUNT(*) AS point_count
FROM (
  SELECT tag_point_id, tag_station, _wstart AS ts, COUNT(*) AS cnt
  FROM iec104.iec_measured_value_float
  WHERE ts >= '2026-12-01 00:00:00'
    AND ts <= '2026-12-04 00:00:00'
  PARTITION BY TBNAME
  INTERVAL(1h)
) GROUP BY tag_station, ts;
```

### 9.3 点位级模拟量（QueryPointAnalogStats）

```sql
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_binding_hash  AS binding_hash,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE))   AS avg_value,
       MAX(CAST(ioa_value AS DOUBLE))   AS max_value,
       MIN(CAST(ioa_value AS DOUBLE))   AS min_value,
       FIRST(CAST(ioa_value AS DOUBLE)) AS first_value,
       LAST(CAST(ioa_value AS DOUBLE))  AS last_value,
       COUNT(ioa_value)                 AS sample_count,
       1                              AS point_count
FROM iec104.iec_measured_value_float
WHERE tag_point_id IN ('<point_id1>', '<point_id2>')
  AND ts >= '2026-12-01 00:00:00'
  AND ts <= '2026-12-04 00:00:00'
PARTITION BY TBNAME
INTERVAL(1h);
```

### 9.4 分组汇总位置

聚合级接口的窗口聚合、分组汇总、排序与分页已整体下推 TDengine：

- `QueryConsumption`：内层 `PARTITION BY TBNAME` 算每个绑定指纹版本每窗口 `LAST - FIRST` 与 `is_reset`，外层按分组列 `GROUP BY` 汇总；
- `QueryAnalogStats`：`PARTITION BY tag + INTERVAL` 直接计算 `AVG/MAX/MIN/FIRST/LAST/COUNT`，`delta` 在 Go 侧按 `last - first` 计算；`point_count` 由独立的两层查询补齐；
- 点位级接口：`PARTITION BY TBNAME + INTERVAL` 直接返回每个绑定指纹版本每窗口一行，`QueryPointConsumption` 的差值与复位标记由服务按当前页行计算，`QueryPointAnalogStats` 的均值/极值是数据库窗口聚合结果；两者均带 `relation_binding_hash` / `tsdb_binding_hash`。

```text
-- QueryPointConsumption 当前页每行（Go 侧计算）：
delta = last - first
if delta < 0 or has_carry or is_adjusted:
    consumption = 0
    counter_reset = true
else:
    consumption = delta
    counter_reset = false
```

## 10. 常见问题

**Q：为什么我查 `QueryConsumption`，结果全是 0？**

A：scope 里没有累计量点位，或者累计量窗口内没有数据。检查点位类型和落库情况。

**Q：为什么 `avg` 是 0，但 `sample_count` 不是 0？**

A：真实值可能就是 0；也可能是模拟量点位在窗口内只有 0 值。用 `sample_count` 判断有没有数据，用原始记录接口确认值。

**Q：为什么天窗口从早上 8 点开始？**

A：这是使用固定时长 `INTERVAL(24h)` 时的现象，它按 Unix epoch（UTC）对齐，在 Asia/Shanghai 下显示为 08:00。本接口对整天窗口（24h 及其整数倍）使用自然日 `INTERVAL(Nd)`，在连接时区为 Asia/Shanghai 时从本地零点开始。

**Q：为什么分组后的 `point_count` 比带电点位少？**

A：只统计窗口内确实有数据的点位；没有数据的点位不会进入 `point_count`。

**Q：能效接口能直接算峰谷平吗？**

A：不能。接口只返回窗口用电量，峰谷平需要主站业务层按电价时段再切分。

## 11. 与主站 KPI 的边界

| 主站 KPI | 由谁计算 |
| --- | --- |
| 日/月用电量 | `consumption` 按日/月累加 |
| 峰谷平电量 | 业务层按电价时段切分 |
| 最大需量 | 业务层对功率点位做需量窗口 |
| 负荷率 | 业务层定义负荷口径后计算 |
| 分项能耗占比 | 业务层按点位/设备分组 |
| 单位换算 | 业务层按点位映射换算 |

`iecscope` 只保证“窗口、点位、数值、复位标记”准确，不固化业务口径。
