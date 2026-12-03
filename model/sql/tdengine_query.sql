-- IEC 104 TDengine 业务查询参考
-- 与同目录 tdengine.sql（建表 DDL）配套；点位/数据量统计、健康检查等运维 SQL 见
-- model/sql/tdengine_ops.sql。本文件只包含只读查询，不修改表结构或数据。
-- 验证环境：TDengine 3.3.8.8 社区版，库名 iec104。
--
-- 使用约定：
--   1. 点位维度 = 子表（TBNAME），一个点位一张子表；tag_point_id 是点位全局唯一标识
--      （<linkId>_<base36(coa + 0x00 + ioa)>）。
--   2. 尖括号 <...> 为占位符，执行前替换为实际值。
--   3. TDengine 会话默认 UTC：裸时间字面量按 UTC 解释，而客户端/页面常按 +08:00 展示，
--      两者容易差 8 小时。推荐用相对时间 NOW - 1h；写绝对时间时带偏移，
--      例如 '2026-12-03 00:00:00+08:00'。
--   4. COUNT(*) 统计的是时间戳条数：相同 ts 覆盖写，不代表写入次数。
--   5. 各超表的值列不同：ioa_value / counter_reading / event / oci / scd；
--      iec_unknown 没有值列，只能看 body_raw。
--   6. 类型中文名见 tdengine_ops.sql 第 0 节“超表字典”。

-- ---------------------------------------------------------------------------
-- 1. 点位定位
-- ---------------------------------------------------------------------------

-- 1.1 按站点 + ioa 定位子表名与全局 point_id（先定位再查历史/最新）
SELECT DISTINCT TBNAME AS table_name,
       tag_station, tag_link_id, tag_coa, tag_ioa, tag_point_id
FROM iec104.iec_measured_float
WHERE tag_station = '<station>'
  AND tag_ioa = <ioa>;

-- 1.2 只知道 point_id 时，按超表逐个反查（没有跨超表统一视图，按点位类型选一张表）
SELECT DISTINCT TBNAME AS table_name,
       tag_station, tag_link_id, tag_coa, tag_ioa, tag_point_id
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>';

-- ---------------------------------------------------------------------------
-- 2. 单个点位的历史数据
-- ---------------------------------------------------------------------------

-- 2.1 按 point_id + 绝对时间范围查明细（注意时间带 +08:00 偏移）
SELECT ts, ioa_value, qds, ov, bl, sb, nt, iv, asdu, asdu_type_id, body_time
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts >= '2026-12-03 00:00:00+08:00'
  AND ts <  '2026-12-04 00:00:00+08:00'
ORDER BY ts ASC
LIMIT 1000;

-- 2.2 不知道 point_id 时，用 站点 + coa + ioa 查询（相对时间）
SELECT ts, ioa_value, qds, nt, iv
FROM iec104.iec_measured_float
WHERE tag_station = '<station>'
  AND tag_coa = <coa>
  AND tag_ioa = <ioa>
  AND ts >= NOW - 1h
ORDER BY ts DESC
LIMIT 200;

-- 2.3 某个点位最新 N 条
SELECT ts, ioa_value, qds, nt, iv
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
ORDER BY ts DESC
LIMIT 100;

-- 2.4 分页（游标方式）：把上一页最后一条的 ts 填到 <last_ts>
SELECT ts, ioa_value, qds, nt, iv
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts < '<last_ts>'
ORDER BY ts DESC
LIMIT 100;

-- 2.5 时间窗口统计：条数、最值、均值（数值型点位）
SELECT COUNT(*) AS data_cnt,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 1d;

-- 2.6 按分钟聚合（数值型点位）
SELECT _wstart AS window_start,
       COUNT(*) AS data_cnt,
       AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
       MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
       MAX(CAST(ioa_value AS DOUBLE)) AS max_value
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 1h
INTERVAL(1m);

-- 2.7 相邻数据变化量（数值型点位，必须 PARTITION BY TBNAME）
SELECT TBNAME, ts, ioa_value, DIFF(CAST(ioa_value AS DOUBLE)) AS delta
FROM iec104.iec_measured_float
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
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>';

-- 3.2 单个点位最新值（按需取列）
SELECT LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value,
       LAST_ROW(qds)       AS qds,
       LAST_ROW(nt)        AS nt,
       LAST_ROW(iv)        AS iv
FROM iec104.iec_measured_float
WHERE tag_point_id = '<point_id>';

-- 3.3 一组点位的最新数据（同类型，按 ioa 列举）
SELECT TBNAME AS table_name, tag_point_id, tag_station, tag_link_id, tag_coa, tag_ioa,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_float
WHERE tag_station = '<station>'
  AND tag_ioa IN (<ioa1>, <ioa2>, <ioa3>)
PARTITION BY TBNAME
ORDER BY last_ts DESC;

-- 3.4 某个站点下所有点位的最新数据（按点位最新时间倒序）
SELECT TBNAME AS table_name, tag_point_id, tag_station, tag_link_id, tag_coa, tag_ioa,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_float
WHERE tag_station = '<station>'
PARTITION BY TBNAME
ORDER BY last_ts DESC;

-- 3.5 某种类型全部点位的最新数据（结果行数 = 点位数，慎用于大表）
SELECT TBNAME AS table_name, tag_point_id, tag_station, tag_link_id, tag_coa, tag_ioa,
       LAST_ROW(ts)        AS last_ts,
       LAST_ROW(ioa_value) AS last_value
FROM iec104.iec_measured_float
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
FROM iec104.iec_measured_float
WHERE tag_station = '<station>' AND tag_ioa IN (<ioa3>, <ioa4>)
PARTITION BY TBNAME
UNION ALL
SELECT '累计量', TBNAME,
       tag_point_id, tag_station, tag_coa, tag_ioa,
       LAST_ROW(ts),
       CAST(LAST_ROW(counter_reading) AS VARCHAR(64))
FROM iec104.iec_counter
WHERE tag_station = '<station>' AND tag_ioa IN (<ioa5>)
PARTITION BY TBNAME
ORDER BY last_ts DESC;
