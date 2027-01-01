-- IEC 104 TDengine 流计算预聚合参考（可选，不随 tdengine.sql 自动执行）
-- 配套文件：
--   tdengine.sql          原始 12 张 IEC 104 超表 DDL
--   tdengine_query.sql    业务只读查询
--   tdengine_ops.sql      运维只读查询
--   tdengine_tsma.sql     原始超表与告警事件超表上的 TSMA 物化聚合
-- 验证环境：TDengine 3.4.5.0 社区版，库名 iec104。
-- 命名约定：原始超表 iec_*；结果超表 iec_stat_*；流 iec_stream_*；TSMA iec_tsma_*。
--
-- 使用前必读：
--   1. 所有原始超表 TAG 均不可变（设备/业务类型变化通过新 binding_hash 生成新子表），
--      流可以安全引用 tag_station、tag_link_id、tag_point_id、tag_binding_hash、
--      tag_device_id、tag_business_type、tbname，不再有 ALTER TABLE ... SET TAG 阻断问题。
--   2. 时序序列维度 = 指纹版本子表，统计流按
--      tag_station, tag_link_id, tag_point_id, tag_binding_hash 分区，
--      结果超表 TAG 同步携带 tag_binding_hash。
--      全部告警规则共写 iec_alarm_event，要求 TDengine 3.4.5.0。
--   3. 流定义不支持 ALTER STREAM；修改窗口、分组或聚合 SQL 必须 DROP STREAM 后重建。
--      DROP STREAM 只删除流定义与任务，输出表和历史结果保留，需要重新生成时需同步清理输出表。
--   4. 建议由 CREATE STREAM ... INTO <输出超表> 自动创建输出超表，本文件不预先建结果表；
--      告警流输出列顺序、类型及复合主键须保持一致。
--   5. STREAM_OPTIONS(FILL_HISTORY_FIRST) 用于统计流回填，告警流只处理实时写入。
--   6. 遥信、遥测的告警条件与传送原因见第 5 节。
--
-- 清理 / 修改参考（按需执行，均为会停流或丢历史结果的运维操作）：
--   DROP STREAM IF EXISTS iec_stream_measured_float_1h;
--   DROP STREAM IF EXISTS iec_stream_integrated_totals_1h;
--   DROP STREAM IF EXISTS iec_stream_single_point_1h;
--   DROP STREAM IF EXISTS iec_stream_double_point_1h;
--   DROP STREAM IF EXISTS iec_stream_alarm_event_single_point;
--   DROP STREAM IF EXISTS iec_stream_alarm_event_double_point_indeterminate;
--   DROP STREAM IF EXISTS iec_stream_alarm_event_humidity_high;
--   DROP STREAM IF EXISTS iec_stream_alarm_event_humidity_low;
--   DROP STABLE IF EXISTS iec_stat_measured_float_hourly;
--   DROP STABLE IF EXISTS iec_stat_integrated_totals_count_hourly;
--   DROP STABLE IF EXISTS iec_stat_single_point_hourly;
--   DROP STABLE IF EXISTS iec_stat_double_point_hourly;
--   DROP STABLE IF EXISTS iec_alarm_event;
-- 说明：DROP STREAM 不删除输出表；TSMA 直接建在原始超表上（见 tdengine_tsma.sql），
--       与流结果超表无依赖关系。

USE iec104;

-- ===========================================================================
-- 1. 短浮点遥测值：按点位/小时预聚合（计数 + 模拟量统计）
--    输出超表由流自动创建，结构等价于：
--      ts TIMESTAMP,
--      sample_count BIGINT, sum_value DOUBLE, avg_value DOUBLE,
--      min_value DOUBLE, max_value DOUBLE, first_value DOUBLE, last_value DOUBLE
--    TAGS (tag_station VARCHAR(64), tag_link_id VARCHAR(64), tag_point_id VARCHAR(80), tag_binding_hash VARCHAR(64))
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_measured_float_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_measured_value_float
  PARTITION BY tag_station, tag_link_id, tag_point_id, tag_binding_hash
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_measured_float_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS sample_count,
           SUM(CAST(ioa_value AS DOUBLE)) AS sum_value,
           AVG(CAST(ioa_value AS DOUBLE)) AS avg_value,
           MIN(CAST(ioa_value AS DOUBLE)) AS min_value,
           MAX(CAST(ioa_value AS DOUBLE)) AS max_value,
           FIRST(CAST(ioa_value AS DOUBLE)) AS first_value,
           LAST(CAST(ioa_value AS DOUBLE)) AS last_value
    FROM iec_measured_value_float
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND tag_binding_hash = %%4
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 2. 累计量：按点位/小时计数
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_integrated_totals_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_integrated_totals
  PARTITION BY tag_station, tag_link_id, tag_point_id, tag_binding_hash
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_integrated_totals_count_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS cnt
    FROM iec_integrated_totals
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND tag_binding_hash = %%4
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 3. 单点遥信：按点位/小时计数
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_single_point_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_single_point
  PARTITION BY tag_station, tag_link_id, tag_point_id, tag_binding_hash
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_single_point_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS cnt
    FROM iec_single_point
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND tag_binding_hash = %%4
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 4. 双点遥信：按点位/小时计数
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_double_point_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_double_point
  PARTITION BY tag_station, tag_link_id, tag_point_id, tag_binding_hash
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_double_point_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS cnt
    FROM iec_double_point
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND tag_binding_hash = %%4
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 5. 通用告警事件：同一绑定、同一规则每次开窗仅写一行。无效/非当前值不改变窗口。
-- 同一子表按 (ts, rule_code) 唯一，ts 直接取原始记录的微秒时间。
-- 创建本节全部告警流后，执行 tdengine_tsma.sql 第 7 节创建小时计数 TSMA。
-- 遥信只允许突发开窗，总召正常值可关窗。双点 0 过渡态不改变窗口。
-- humidity 按百分数绑定，首次总召越限按发现时间告警。不同限值需限定互斥点位范围。

CREATE STREAM IF NOT EXISTS iec_stream_alarm_event_single_point
  EVENT_WINDOW(START WITH cot = 3 AND ioa_value = true END WITH ioa_value = false)
  FROM iec_single_point
  PARTITION BY tbname, tag_station, tag_link_id, tag_point_id, tag_binding_hash, tag_device_id, tag_business_type
  STREAM_OPTIONS(PRE_FILTER(tag_business_type = 'alarm' AND cot IN (3, 20) AND iv = false AND nt = false) | EVENT_TYPE(WINDOW_OPEN))
  INTO iec_alarm_event
  OUTPUT_SUBTABLE(CONCAT('ae_', tag_point_id, '_', tag_binding_hash))
  (ts, rule_code COMPOSITE KEY, msg_id, trace_id, point_type, asdu_type_id, cot, ioa_value, alarm_type, threshold, qds, ov, bl, sb, nt, iv, body_raw)
  TAGS (
    tag_station VARCHAR(64) AS tag_station,
    tag_link_id VARCHAR(64) AS tag_link_id,
    tag_point_id VARCHAR(80) AS tag_point_id,
    tag_binding_hash VARCHAR(64) AS tag_binding_hash,
    tag_device_id VARCHAR(64) AS tag_device_id,
    tag_business_type VARCHAR(64) AS tag_business_type
  )
  AS
    SELECT ts, CAST('single_point' AS VARCHAR(64)), msg_id, trace_id, point_type, asdu_type_id, cot, CAST(ioa_value AS DOUBLE),
           CAST('signal' AS VARCHAR(32)), CAST(NULL AS DOUBLE),
           qds, ov, bl, sb, nt, iv, body_raw
    FROM %%tbname WHERE ts = _twstart;

CREATE STREAM IF NOT EXISTS iec_stream_alarm_event_double_point_indeterminate
  EVENT_WINDOW(START WITH cot = 3 AND ioa_value = 3 END WITH ioa_value IN (1, 2))
  FROM iec_double_point
  PARTITION BY tbname, tag_station, tag_link_id, tag_point_id, tag_binding_hash, tag_device_id, tag_business_type
  STREAM_OPTIONS(PRE_FILTER(tag_business_type = 'alarm' AND cot IN (3, 20) AND iv = false AND nt = false) | EVENT_TYPE(WINDOW_OPEN))
  INTO iec_alarm_event
  OUTPUT_SUBTABLE(CONCAT('ae_', tag_point_id, '_', tag_binding_hash))
  (ts, rule_code COMPOSITE KEY, msg_id, trace_id, point_type, asdu_type_id, cot, ioa_value, alarm_type, threshold, qds, ov, bl, sb, nt, iv, body_raw)
  TAGS (
    tag_station VARCHAR(64) AS tag_station,
    tag_link_id VARCHAR(64) AS tag_link_id,
    tag_point_id VARCHAR(80) AS tag_point_id,
    tag_binding_hash VARCHAR(64) AS tag_binding_hash,
    tag_device_id VARCHAR(64) AS tag_device_id,
    tag_business_type VARCHAR(64) AS tag_business_type
  )
  AS
    SELECT ts, CAST('double_point_indeterminate' AS VARCHAR(64)), msg_id, trace_id, point_type, asdu_type_id, cot, CAST(ioa_value AS DOUBLE),
           CAST('abnormal' AS VARCHAR(32)), CAST(NULL AS DOUBLE),
           qds, ov, bl, sb, nt, iv, body_raw
    FROM %%tbname WHERE ts = _twstart;

CREATE STREAM IF NOT EXISTS iec_stream_alarm_event_humidity_high
  EVENT_WINDOW(START WITH ioa_value > 75 END WITH ioa_value <= 75)
  FROM iec_measured_value_float
  PARTITION BY tbname, tag_station, tag_link_id, tag_point_id, tag_binding_hash, tag_device_id, tag_business_type
  STREAM_OPTIONS(PRE_FILTER(tag_business_type = 'humidity' AND cot IN (1, 2, 3, 20) AND iv = false AND nt = false) | EVENT_TYPE(WINDOW_OPEN))
  INTO iec_alarm_event
  OUTPUT_SUBTABLE(CONCAT('ae_', tag_point_id, '_', tag_binding_hash))
  (ts, rule_code COMPOSITE KEY, msg_id, trace_id, point_type, asdu_type_id, cot, ioa_value, alarm_type, threshold, qds, ov, bl, sb, nt, iv, body_raw)
  TAGS (
    tag_station VARCHAR(64) AS tag_station,
    tag_link_id VARCHAR(64) AS tag_link_id,
    tag_point_id VARCHAR(80) AS tag_point_id,
    tag_binding_hash VARCHAR(64) AS tag_binding_hash,
    tag_device_id VARCHAR(64) AS tag_device_id,
    tag_business_type VARCHAR(64) AS tag_business_type
  )
  AS
    SELECT ts, CAST('humidity_high' AS VARCHAR(64)), msg_id, trace_id, point_type, asdu_type_id, cot, CAST(ioa_value AS DOUBLE),
           CAST('high' AS VARCHAR(32)), CAST(75 AS DOUBLE),
           qds, ov, bl, sb, nt, iv, body_raw
    FROM %%tbname WHERE ts = _twstart;

CREATE STREAM IF NOT EXISTS iec_stream_alarm_event_humidity_low
  EVENT_WINDOW(START WITH ioa_value < 10 END WITH ioa_value >= 10)
  FROM iec_measured_value_float
  PARTITION BY tbname, tag_station, tag_link_id, tag_point_id, tag_binding_hash, tag_device_id, tag_business_type
  STREAM_OPTIONS(PRE_FILTER(tag_business_type = 'humidity' AND cot IN (1, 2, 3, 20) AND iv = false AND nt = false) | EVENT_TYPE(WINDOW_OPEN))
  INTO iec_alarm_event
  OUTPUT_SUBTABLE(CONCAT('ae_', tag_point_id, '_', tag_binding_hash))
  (ts, rule_code COMPOSITE KEY, msg_id, trace_id, point_type, asdu_type_id, cot, ioa_value, alarm_type, threshold, qds, ov, bl, sb, nt, iv, body_raw)
  TAGS (
    tag_station VARCHAR(64) AS tag_station,
    tag_link_id VARCHAR(64) AS tag_link_id,
    tag_point_id VARCHAR(80) AS tag_point_id,
    tag_binding_hash VARCHAR(64) AS tag_binding_hash,
    tag_device_id VARCHAR(64) AS tag_device_id,
    tag_business_type VARCHAR(64) AS tag_business_type
  )
  AS
    SELECT ts, CAST('humidity_low' AS VARCHAR(64)), msg_id, trace_id, point_type, asdu_type_id, cot, CAST(ioa_value AS DOUBLE),
           CAST('low' AS VARCHAR(32)), CAST(10 AS DOUBLE),
           qds, ov, bl, sb, nt, iv, body_raw
    FROM %%tbname WHERE ts = _twstart;

-- ===========================================================================
-- 6. 查询前检查（只读）
-- ===========================================================================
-- 6.1 查看流状态与回填进度
-- SELECT stream_name, status, message, history_progress_pct, realtime_lag_ms,
--        input_rows_per_sec_1m, output_rows_per_sec_1m
-- FROM information_schema.ins_streams
-- ORDER BY stream_name;

-- 6.2 查看小时结果表（先等 FILL_HISTORY_FIRST 完成）
-- SELECT ts, sample_count, sum_value, avg_value, min_value, max_value, first_value, last_value,
--        tag_station, tag_link_id, tag_point_id, tag_binding_hash
-- FROM iec_stat_measured_float_hourly
-- ORDER BY ts DESC
-- LIMIT 20;

-- 6.3 其他结果表计数检查
-- SELECT COUNT(*) AS cnt FROM iec_stat_integrated_totals_count_hourly;
-- SELECT COUNT(*) AS cnt FROM iec_stat_single_point_hourly;
-- SELECT COUNT(*) AS cnt FROM iec_stat_double_point_hourly;
--
-- 6.4 告警事件超表检查
-- SELECT ts, msg_id, trace_id, ioa_value, qds, cot, tag_station, tag_link_id, tag_point_id,
--        tag_binding_hash, tag_device_id, tag_business_type
-- FROM iec_alarm_event
-- ORDER BY ts DESC
-- LIMIT 20;
