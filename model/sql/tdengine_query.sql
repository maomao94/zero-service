-- IEC 104 TDengine 业务查询参考
-- 与同目录 tdengine.sql（建表 DDL）配套；点位/数据量统计、健康检查等运维 SQL 见
-- model/sql/tdengine_ops.sql。本文件只包含只读查询，不修改表结构或数据。
-- 验证环境：TDengine 3.4.4.2 社区版，库名 iec104。
--
-- 使用约定：
--   1. 点位维度 = 子表（TBNAME），一个点位一张子表；tag_point_id 是点位全局唯一标识
--      （<linkId>_<coa>_<ioa>，明文十进制）。
--   2. 尖括号 <...> 为占位符，执行前替换为实际值。
--   3. TDengine 会话默认 UTC：裸时间字面量按 UTC 解释，而客户端/页面常按 +08:00 展示，
--      两者容易差 8 小时。推荐用相对时间 NOW - 1h；写绝对时间时带偏移，
--      例如 '2026-12-03 00:00:00+08:00'。
--   4. COUNT(*) 统计的是时间戳条数：相同 ts 覆盖写，不代表写入次数。
--   5. 各超表的值列不同：ioa_value / counter_reading / event / oci / scd；
--      iec_unknown 没有值列，只能看 body_raw。
--      位串解析列已落库可直接 SELECT：iec_bit_string32.bsi；iec_packed_single_point_with_scd.st/cd；
--      iec_packed_start_events_of_protection_equipment.gs/sl1/sl2/sl3/sie/srd/res1/res2；
--      iec_packed_output_circuit_info.gc/cl1/cl2/cl3/res1/res2/res3/res4。
--   6. 类型中文名见 tdengine_ops.sql 第 0 节“超表字典”。
--   7. 时序库不再存储设备名称：device_id 是 TAG，设备名称只在关系库 iec_device，
--      查询侧按 (station, device_id) 批量回填；直接 SQL 如需展示名称，另行查关系库。

-- ---------------------------------------------------------------------------
-- 1. 点位定位
-- ---------------------------------------------------------------------------

-- 1.1 按站点 + ioa 定位子表名与全局 point_id（先定位再查历史/最新）
SELECT DISTINCT TBNAME AS table_name,
       tag_station, tag_link_id, tag_coa, tag_ioa, tag_point_id
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND tag_ioa = <ioa>;

-- 1.2 只知道 point_id 时，按超表逐个反查（没有跨超表统一视图，按点位类型选一张表）
SELECT DISTINCT TBNAME AS table_name,
       tag_station, tag_link_id, tag_coa, tag_ioa, tag_point_id
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>';

-- ---------------------------------------------------------------------------
-- 2. 单个点位的历史数据
-- ---------------------------------------------------------------------------

-- 2.1 按 point_id + 绝对时间范围查明细（注意时间带 +08:00 偏移）
SELECT ts, ioa_value, qds, ov, bl, sb, nt, iv, asdu, asdu_type_id, body_time
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts >= '2026-12-03 00:00:00+08:00'
  AND ts <  '2026-12-04 00:00:00+08:00'
ORDER BY ts ASC
LIMIT 1000;

-- 2.2 不知道 point_id 时，用 站点 + coa + ioa 查询（相对时间）
SELECT ts, ioa_value, qds, nt, iv
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND tag_coa = <coa>
  AND tag_ioa = <ioa>
  AND ts >= NOW - 1h
ORDER BY ts DESC
LIMIT 200;

-- 2.3 某个点位最新 N 条
SELECT ts, ioa_value, qds, nt, iv
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
ORDER BY ts DESC
LIMIT 100;

-- 2.4 分页（游标方式）：把上一页最后一条的 ts 填到 <last_ts>
SELECT ts, ioa_value, qds, nt, iv
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts < '<last_ts>'
ORDER BY ts DESC
LIMIT 100;

-- 2.5 时间窗口统计：条数、最值、均值（数值型点位）
SELECT COUNT(*) AS data_cnt,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 1d;

-- 2.6 按分钟聚合（数值型点位）
SELECT _wstart AS ts,
       COUNT(*) AS data_cnt,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 1h
INTERVAL(1m);

-- 2.7 相邻数据变化量（数值型点位，必须 PARTITION BY TBNAME）
SELECT TBNAME, ts, ioa_value, DIFF(CAST(ioa_value AS DOUBLE)) AS delta
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 1h
PARTITION BY TBNAME;

-- 2.8 开关量变位历史（单点表直接按时间取，客户端比较相邻值即可）
SELECT ts, ioa_value, qds, nt, iv, asdu, asdu_type_id
FROM iec104.iec_single_point
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 1h
ORDER BY ts ASC
LIMIT 1000;

-- ---------------------------------------------------------------------------
-- 3. 最新数据
-- ---------------------------------------------------------------------------

-- 3.1 单个点位最新一行（整行字段）
SELECT LAST_ROW(*)
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>';

-- 3.2 单个点位最新值（按需取列）
SELECT LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value,
       LAST_ROW(qds)       AS qds,
       LAST_ROW(nt)        AS nt,
       LAST_ROW(iv)        AS iv
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>';

-- 3.3 一组点位的最新数据（同类型，按 ioa 列举）
SELECT TBNAME AS table_name, tag_point_id, tag_station, tag_link_id, tag_coa, tag_ioa,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND tag_ioa IN (<ioa1>, <ioa2>, <ioa3>)
PARTITION BY TBNAME
ORDER BY last_ts DESC;

-- 3.4 某个站点下所有点位的最新数据（按点位最新时间倒序）
SELECT TBNAME AS table_name, tag_point_id, tag_station, tag_link_id, tag_coa, tag_ioa,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
PARTITION BY TBNAME
ORDER BY last_ts DESC;

-- 3.5 某种类型全部点位的最新数据（结果行数 = 点位数，慎用于大表）
SELECT TBNAME AS table_name, tag_point_id, tag_station, tag_link_id, tag_coa, tag_ioa,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_value_float
PARTITION BY TBNAME
ORDER BY last_ts DESC;

-- 3.6 跨类型一组点位的最新数据：统一列用 CAST 成 VARCHAR，并补中文类型名
--     各分支的 WHERE 按实际点位替换；值列不同（counter_reading / event / oci / scd）。
SELECT '单点信息' AS type_name, TBNAME AS table_name,
       tag_point_id, tag_station, tag_coa, tag_ioa,
       LAST_ROW(ts) AS last_ts,
       CAST(LAST_ROW(ioa_value) AS VARCHAR(64)) AS last_value
FROM iec104.iec_single_point
WHERE tag_station = '<station>' AND tag_ioa IN (<ioa1>, <ioa2>)
PARTITION BY TBNAME
UNION ALL
SELECT '短浮点遥测值', TBNAME,
       tag_point_id, tag_station, tag_coa, tag_ioa,
       LAST_ROW(ts),
       CAST(LAST_ROW(ioa_value) AS VARCHAR(64))
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>' AND tag_ioa IN (<ioa3>, <ioa4>)
PARTITION BY TBNAME
UNION ALL
SELECT '累计量', TBNAME,
       tag_point_id, tag_station, tag_coa, tag_ioa,
       LAST_ROW(ts),
       CAST(LAST_ROW(counter_reading) AS VARCHAR(64))
FROM iec104.iec_integrated_totals
WHERE tag_station = '<station>' AND tag_ioa IN (<ioa5>)
PARTITION BY TBNAME
ORDER BY last_ts DESC;

-- ---------------------------------------------------------------------------
-- 4. 聚合级统计（PARTITION BY tag + INTERVAL）
-- ---------------------------------------------------------------------------
-- 场景：站点/线路/设备维度的周期性能耗/电量统计，点位数可能很多，需要汇总。
-- 特点：
--   1. 使用 PARTITION BY tag_station / tag_link_id / tag_device_id + INTERVAL。
--   2. 一个分组（站点/线路/设备）每窗口一行，聚合跨多个点位。
--   3. TDengine 3.x 的窗口子句（INTERVAL）不允许与 GROUP BY 一起使用，
--      分组窗口聚合只能用 PARTITION BY tag（不能用 GROUP BY）。
--   4. 累计量差值分两层下推：内层 PARTITION BY TBNAME + INTERVAL 取每点位每窗口
--      首末值并计算差值与复位标记；外层按分组维度 GROUP BY 汇总（SUM/MAX），
--      Go 侧只做结果映射与分页。
-- 使用限制：
--   - 统计窗口数不超过 2000（maxEnergyWindows）。
--   - QueryConsumption 点位数不超过 500（maxConsumptionPoints），且
--     窗口数 * 点位数不超过 20000（maxEnergySamples）。
--   - QueryAnalogStats 的分组窗口聚合在 DB 侧完成；point_count 另查两层
--     （PARTITION BY TBNAME INTERVAL + GROUP BY COUNT），Go 侧只做映射。

-- 4.1 站点维度：某个站点每小时平均模拟量（电流/电压等）
SELECT tag_station AS station_id,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       COUNT(ioa_value) AS sample_count
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-01 00:00:00+08:00'
  AND ts <  '2026-12-02 00:00:00+08:00'
PARTITION BY tag_station
INTERVAL(1h);

-- 4.2 累计量：每个点位每天 FIRST/LAST（QueryConsumption 的内层子查询）
-- 注意：差值不能直接 GROUP BY，内层必须 PARTITION BY TBNAME 取每点位每窗口首末值；
--       外层再按 (分组, 窗口) GROUP BY 汇总 SUM(LAST - FIRST)，并检查复位/进位/调整。
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_coa           AS coa,
       tag_ioa           AS ioa,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       _wstart AS ts,
       FIRST(counter_reading)        AS first_value,
       LAST(counter_reading)         AS last_value,
       COUNT(*)                      AS sample_count,
       MAX(CAST(has_carry AS INT))   AS has_carry,
       MAX(CAST(is_adjusted AS INT)) AS is_adjusted
FROM iec104.iec_integrated_totals
WHERE tag_station = '<station>'
  AND ts >= '2026-12-01 00:00:00+08:00'
  AND ts <  '2026-12-08 00:00:00+08:00'
PARTITION BY TBNAME
INTERVAL(1d);  -- 自然日按连接时区（Asia/Shanghai）本地零点对齐

-- 4.3 设备维度：每个设备每天平均功率
SELECT tag_device_id AS device_id,
       MAX(tag_business_type) AS business_type,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_power,
       COUNT(ioa_value) AS sample_count
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-01 00:00:00+08:00'
  AND ts <  '2026-12-08 00:00:00+08:00'
PARTITION BY tag_device_id
INTERVAL(1d);

-- 4.3b point_count 补充查询（DEVICE 分组）：TDengine 3.3 不支持
-- COUNT(DISTINCT TBNAME)，内层按 TBNAME 取每点位每窗口一行，外层 GROUP BY 去重计数。
SELECT tag_device_id AS device_id,
       _wstart AS ts,
       COUNT(*) AS cnt
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-01 00:00:00+08:00'
  AND ts <  '2026-12-08 00:00:00+08:00'
PARTITION BY TBNAME
INTERVAL(1d);

-- 4.4 多级聚合：先按站点聚合再按时间窗口
-- 多站点对比可分批请求，或在 WHERE 中用 IN 条件一次查询多个站点。
SELECT tag_station AS station_id,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value
FROM iec104.iec_measured_value_float
WHERE tag_station IN ('<station1>', '<station2>')
  AND ts >= NOW - 7d
PARTITION BY tag_station
INTERVAL(1d)
ORDER BY ts, station_id;

-- ---------------------------------------------------------------------------
-- 4.5 点位统计（QueryPointStats，GROUP BY TBNAME + keyset 游标分页）
-- ---------------------------------------------------------------------------
-- 场景：按数据量 / 最近上报时间对点位排序并翻页。
-- 注意：
--   1. data_count、last_ts 是 GROUP BY 之后的聚合结果，不能放在 WHERE，
--      只能放在 HAVING。
--   2. TDengine 的 HAVING 不支持引用 SELECT 别名（会报 Invalid column name），
--      必须直接写 COUNT(*) / LAST(ts)，不能写 data_count / last_ts。
--   3. 游标 = 上一页最后一行的 (排序值, point_id)，唯一性由整个元组保证：
--      data_count / last_ts 单字段都可能大量重复（同窗口内同 data_count 的
--      点位可达数千），point_id 在结果集中唯一，用于并列值兜底，
--      避免相同 data_count / last_ts 时重复或漏行。
--   4. LIMIT pageSize + 1，多取一行仅用于判断是否还有下一页。

-- 首页：按数据量倒序（无游标）
SELECT TBNAME AS table_name,
       tag_point_id AS point_id,
       tag_station AS station_id,
       tag_link_id AS link_id,
       tag_device_id AS device_id,
       tag_business_type AS business_type,
       COUNT(*) AS data_count,
       FIRST(ts) AS first_ts,
       LAST(ts) AS last_ts,
       SUM(CASE WHEN iv THEN 1 ELSE 0 END) AS invalid_count
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-09 12:00:00+08:00'
  AND ts <= '2026-12-10 12:00:00+08:00'
GROUP BY TBNAME
ORDER BY data_count DESC, tag_point_id ASC
LIMIT 201;  -- pageSize 200 + 1

-- 下一页：按数据量倒序（游标 = 上一页最后一行的 data_count + point_id）
SELECT TBNAME AS table_name,
       tag_point_id AS point_id,
       COUNT(*) AS data_count,
       LAST(ts) AS last_ts
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-09 12:00:00+08:00'
  AND ts <= '2026-12-10 12:00:00+08:00'
GROUP BY TBNAME
HAVING (COUNT(*) < 119)
    OR (COUNT(*) = 119 AND tag_point_id > '<last_point_id>')
ORDER BY data_count DESC, tag_point_id ASC
LIMIT 201;

-- 下一页：按最近上报升序（断流优先，游标 = 上一页最后一行的 last_ts + point_id）
SELECT TBNAME AS table_name,
       tag_point_id AS point_id,
       COUNT(*) AS data_count,
       LAST(ts) AS last_ts
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-09 12:00:00+08:00'
  AND ts <= '2026-12-10 12:00:00+08:00'
GROUP BY TBNAME
HAVING (LAST(ts) > '2026-12-10 12:02:34.134732')
    OR (LAST(ts) = '2026-12-10 12:02:34.134732' AND tag_point_id > '<last_point_id>')
ORDER BY last_ts ASC, tag_point_id ASC
LIMIT 201;

-- 下一页：按最近上报倒序（游标 = 上一页最后一行的 last_ts + point_id）
SELECT TBNAME AS table_name,
       tag_point_id AS point_id,
       COUNT(*) AS data_count,
       LAST(ts) AS last_ts
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-09 12:00:00+08:00'
  AND ts <= '2026-12-10 12:00:00+08:00'
GROUP BY TBNAME
HAVING (LAST(ts) < '2026-12-10 12:02:41.826524')
    OR (LAST(ts) = '2026-12-10 12:02:41.826524' AND tag_point_id > '<last_point_id>')
ORDER BY last_ts DESC, tag_point_id ASC
LIMIT 201;

-- 默认排序（按 point_id 升序）：排序值是 tag 列，可以直接在 WHERE 上做 keyset，
-- 不需要 HAVING（查询性能最好，同时支持断流过滤 last_ts_before 走 HAVING）。
SELECT TBNAME AS table_name, tag_point_id AS point_id, COUNT(*) AS data_count
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
  AND ts >= '2026-12-09 12:00:00+08:00'
  AND ts <= '2026-12-10 12:00:00+08:00'
  AND tag_point_id > '<last_point_id>'
GROUP BY TBNAME
ORDER BY tag_point_id ASC
LIMIT 201;

-- 4.5.1 当前页点位的最新值（必须与 last_ts 同一时间窗口）
-- QueryPointStats 的 last_value 取窗口内最后一行；不能查全局 LAST_ROW，
-- 否则历史区间会出现「窗口 last_ts + 全局最新值」的错位组合。
SELECT TBNAME AS table_name,
       tag_point_id AS point_id,
       tag_station AS station_id,
       tag_link_id AS link_id,
       tag_coa AS coa,
       tag_ioa AS ioa,
       tag_device_id AS device_id,
       tag_business_type AS business_type,
       LAST_ROW(ts)          AS last_ts,
       LAST_ROW(ioa_value)   AS last_value
FROM iec104.iec_measured_value_float
WHERE tag_point_id IN ('<point_id1>', '<point_id2>')
  AND ts >= '2026-12-09 12:00:00+08:00'
  AND ts <= '2026-12-10 12:00:00+08:00'
PARTITION BY TBNAME;

-- ---------------------------------------------------------------------------
-- 5. 点位级统计（PARTITION BY TBNAME + INTERVAL）
-- ---------------------------------------------------------------------------
-- 场景：列举指定点位集合（≤200 个），每点位每窗口独立统计。
-- 特点：
--   1. 使用 PARTITION BY TBNAME + INTERVAL，每点位每窗口一行。
--   2. 聚合在数据库侧完成，Go 侧只做格式映射和分页。
--   3. 结果行数 = 点位数 * 窗口数，前端可直接展示点位级曲线。
--   4. 窗口聚合不能用 GROUP BY：TDengine 3.x 的 INTERVAL 不允许与 GROUP BY 组合。
-- 使用限制：
--   - point_ids 最多 200 个（maxPointIDs），服务端自动去重。
--   - 窗口数 * 点位数不超过 20000（maxEnergySamples）。

-- 5.1 累计量点位级统计：每点位每天累计量差值
-- 单个点位的差值 = LAST - FIRST；复位/进位/调整标记在 Go 侧检查。
SELECT TBNAME            AS table_name,
       tag_point_id      AS point_id,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_coa           AS coa,
       tag_ioa           AS ioa,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       _wstart AS ts,
       FIRST(counter_reading)        AS first_value,
       LAST(counter_reading)         AS last_value,
       COUNT(*)                      AS sample_count,
       MAX(CAST(has_carry AS INT))   AS has_carry,
       MAX(CAST(is_adjusted AS INT)) AS is_adjusted
FROM iec104.iec_integrated_totals
WHERE tag_point_id IN ('<point_id1>', '<point_id2>', '<point_id3>')
  AND ts >= '2026-12-01 00:00:00+08:00'
  AND ts <  '2026-12-08 00:00:00+08:00'
PARTITION BY TBNAME
INTERVAL(1d);

-- 5.2 模拟量点位级统计：每点位每小时平均/最大/最小值
SELECT tag_point_id      AS point_id,
       tag_station       AS station_id,
       tag_link_id       AS link_id,
       tag_device_id     AS device_id,
       tag_business_type AS business_type,
       _wstart AS ts,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       COUNT(ioa_value)               AS sample_count
FROM iec104.iec_measured_value_float
WHERE tag_point_id IN ('<point_id1>', '<point_id2>')
  AND ts >= '2026-12-03 00:00:00+08:00'
  AND ts <  '2026-12-04 00:00:00+08:00'
PARTITION BY TBNAME
INTERVAL(1h);

-- 5.3 点位级统计的分页
-- QueryPointConsumption / QueryPointAnalogStats 已把排序与分页下推到 SQL：
-- ORDER BY _wstart, <分组列> LIMIT pageSize+1 [OFFSET n]，
-- Go 侧只裁剪 LIMIT 多取的探测行，不做内存排序与切片。

-- ---------------------------------------------------------------------------
-- 5.4 计数统计（QueryCountStats，PARTITION BY tag + INTERVAL）
-- ---------------------------------------------------------------------------
-- 计数是纯 COUNT(*)，可直接下推；时间桶由 Go 侧补零（无数据桶 count=0）。
-- HOUR 使用 INTERVAL(1h)；DAY/MONTH/YEAR 使用自然时间单位窗口
--   INTERVAL(1d) / INTERVAL(1n) / INTERVAL(1y)，按连接时区（Asia/Shanghai）
--   对齐本地自然边界；单层窗口 SQL 直接产出最终桶，无需手工偏移或外层归并。

-- group_by=NONE
SELECT _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2026-12-04 00:00:00+08:00'
  AND ts <= '2026-12-04 23:59:59+08:00'
INTERVAL(1h);

-- group_by=STATION
SELECT tag_station AS station_id, _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2026-12-04 00:00:00+08:00'
  AND ts <= '2026-12-04 23:59:59+08:00'
PARTITION BY tag_station
INTERVAL(1h);

-- group_by=LINK
SELECT tag_station AS station_id, tag_link_id AS link_id,
       _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2026-12-04 00:00:00+08:00'
  AND ts <= '2026-12-04 23:59:59+08:00'
PARTITION BY tag_station, tag_link_id
INTERVAL(1h);

-- group_by=POINT（scope.point_ids 必填且最多 200 个）
SELECT tag_point_id AS point_id, tag_station AS station_id, tag_link_id AS link_id,
       _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE tag_point_id IN ('<point_id1>', '<point_id2>')
  AND ts >= '2026-12-04 00:00:00+08:00'
  AND ts <= '2026-12-04 23:59:59+08:00'
PARTITION BY tag_point_id, tag_station, tag_link_id
INTERVAL(1h);

-- group_by=DEVICE
SELECT tag_device_id AS device_id,
       _wstart AS ts, COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2026-12-04 00:00:00+08:00'
  AND ts <= '2026-12-04 23:59:59+08:00'
PARTITION BY tag_device_id
INTERVAL(1h);

-- MONTH：自然月窗口，按连接时区（Asia/Shanghai）对齐月初零点
-- 其他分组把 station_id 替换为对应维度列（link_id / point_id / device_id 等）
SELECT tag_station AS station_id,
       _wstart AS ts,
       COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2026-11-01 00:00:00+08:00'
  AND ts <= '2026-12-31 23:59:59+08:00'
PARTITION BY tag_station
INTERVAL(1n);

-- YEAR：自然年窗口，按连接时区（Asia/Shanghai）对齐年初零点
SELECT tag_station AS station_id,
       _wstart AS ts,
       COUNT(*) AS cnt
FROM iec104.iec_single_point
WHERE ts >= '2025-01-01 00:00:00+08:00'
  AND ts <= '2026-12-31 23:59:59+08:00'
PARTITION BY tag_station
INTERVAL(1y);

-- ---------------------------------------------------------------------------
-- 6. 聚合级 vs 点位级选择指南
-- ---------------------------------------------------------------------------
-- | 维度       | 语法                              | 结果行数                   | 适用场景                       |
-- |------------|-----------------------------------|----------------------------|--------------------------------|
-- | 聚合级     | PARTITION BY tag + INTERVAL       | 分组数 * 窗口数            | 站点/线路/设备能耗汇总         |
-- | 点位级     | PARTITION BY TBNAME + INTERVAL    | 点位数 * 窗口数            | 指定点位集合的独立统计曲线     |
--
-- 语法说明：TDengine 3.x 的窗口子句（INTERVAL）不允许与 GROUP BY 一起使用，
--   分组窗口聚合只能用 PARTITION BY tag（聚合级）或 PARTITION BY TBNAME（点位级）。
-- 累计量差值分两层下推：内层按点位取 FIRST/LAST，外层 GROUP BY 汇总；
--   点位级接口直接返回每点位差值。
--
-- 接口映射：
--   - QueryConsumption / QueryAnalogStats：聚合级，支持 NONE/STATION/LINK/DEVICE 分组，
--     不接受 scope.point_ids。
--   - QueryPointConsumption / QueryPointAnalogStats：点位级，每点位每窗口一行，
--     scope.point_ids 必填且最多 200 个。
--   - QueryCountStats：按 HOUR/DAY/MONTH/YEAR 统计记录条数，支持
--     NONE/STATION/LINK/POINT/DEVICE 分组；各粒度均单层窗口 SQL 直接聚合，
--     Go 侧只补零、回填名称和排序。
