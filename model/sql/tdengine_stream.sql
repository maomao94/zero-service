-- IEC 104 TDengine 流计算预聚合参考（可选，不随 tdengine.sql 自动执行）
-- 配套文件：
--   tdengine.sql          原始 12 张 IEC 104 超表 DDL
--   tdengine_query.sql    业务只读查询
--   tdengine_ops.sql      运维只读查询
--   tdengine_tsma.sql     原始超表上的 TSMA 物化聚合（与流结果表无依赖）
-- 验证环境：TDengine 3.4.4.2 社区版，库名 iec104。
-- 命名约定：原始超表 iec_*；结果超表 iec_stat_*；流 iec_stream_*；TSMA iec_tsma_*。
--
-- 使用前必读：
--   1. 所有原始超表 TAG 均不可变（设备/业务类型变化通过新 binding_hash 生成新子表），
--      流可以安全引用 tag_station、tag_link_id、tag_point_id、tag_binding_hash、
--      tag_device_id、tag_business_type、tbname，不再有 ALTER TABLE ... SET TAG 阻断问题。
--   2. 时序序列维度 = 指纹版本子表，统计流按
--      tag_station, tag_link_id, tag_point_id, tag_binding_hash 分区，
--      结果超表 TAG 同步携带 tag_binding_hash。
--      单点告警流从 iec_single_point 写入独立告警事件超表 iec_alarm_event_single_point。
--   3. 流定义不支持 ALTER STREAM；修改窗口、分组或聚合 SQL 必须 DROP STREAM 后重建。
--      DROP STREAM 只删除流定义与任务，输出表和历史结果保留，需要重新生成时需同步清理输出表。
--   4. 建议由 CREATE STREAM ... INTO <输出超表> 自动创建输出超表，本文件不预先建结果表；
--      TDengine 3.4.4.2 实测预建同名结果表时可能报 Out table cols type mismatch。
--   5. STREAM_OPTIONS(FILL_HISTORY_FIRST) 会把创建前的历史数据回填进结果表；
--      3.4.4.2 未提供 ARCHIVE SELECT / RECALCULATE STREAM，修改定义后需重新回填或按需重建。
--   6. 设备维度、业务类型筛选请在查询侧通过关系库 iec_device_point_mapping 汇总；
--      告警事件流按固定标签筛选 cot=3 AND tag_business_type='alarm'。
--
-- 清理 / 修改参考（按需执行，均为会停流或丢历史结果的运维操作）：
--   DROP STREAM IF EXISTS iec_stream_measured_float_1h;
--   DROP STREAM IF EXISTS iec_stream_integrated_totals_1h;
--   DROP STREAM IF EXISTS iec_stream_single_point_1h;
--   DROP STREAM IF EXISTS iec_stream_double_point_1h;
--   DROP STREAM IF EXISTS iec_stream_alarm_event_single_point;
--   DROP STABLE IF EXISTS iec_stat_measured_float_hourly;
--   DROP STABLE IF EXISTS iec_stat_integrated_totals_count_hourly;
--   DROP STABLE IF EXISTS iec_stat_single_point_hourly;
--   DROP STABLE IF EXISTS iec_stat_double_point_hourly;
--   DROP STABLE IF EXISTS iec_alarm_event_single_point;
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
-- 5. 单点告警事件：告警点位 + 突发/自发（cot=3），单点 0/1 两个值都入库
-- ---------------------------------------------------------------------------
-- 所有 TAG 不可变，流可安全引用 tag_business_type / tag_device_id / tag_binding_hash。
-- cot=3 表示突发/自发（Spontaneous），单点两个值都写入告警事件超表：
--   ioa_value=true（1）表示告警动作/合，false（0）表示告警复归/分。
-- 输出超表 iec_alarm_event_single_point 保留绑定指纹 TAG，查询按指纹版本分页。
-- 输出列同时保留品质描述字原始值 qds 与解析后的品质位 ov/bl/sb/nt/iv，
-- 以及原始 body_raw（供查询层解析 qdsDesc 等派生字段，口径与原始单点超表一致）。
-- 修改输出列需 DROP STREAM 与 DROP STABLE 后重建（ALTER STREAM 不支持改列结构）。
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_alarm_event_single_point
  COUNT_WINDOW(1)
  FROM iec_single_point
  PARTITION BY tbname, tag_station, tag_link_id, tag_point_id, tag_binding_hash, tag_device_id, tag_business_type
  STREAM_OPTIONS(PRE_FILTER(cot = 3 AND tag_business_type = 'alarm'))
  INTO iec_alarm_event_single_point
  OUTPUT_SUBTABLE(CONCAT('alarm_event_', tbname))
  (ts, msg_id, trace_id, ioa_value, qds, ov, bl, sb, nt, iv, body_raw, cot)
  TAGS (
    tag_station VARCHAR(64) AS tag_station,
    tag_link_id VARCHAR(64) AS tag_link_id,
    tag_point_id VARCHAR(80) AS tag_point_id,
    tag_binding_hash VARCHAR(64) AS tag_binding_hash,
    tag_device_id VARCHAR(64) AS tag_device_id,
    tag_business_type VARCHAR(64) AS tag_business_type
  )
  AS
    SELECT ts, msg_id, trace_id, ioa_value, qds, ov, bl, sb, nt, iv, body_raw, cot
    FROM %%trows;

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
-- 6.4 单点告警事件超表检查
-- SELECT ts, msg_id, trace_id, ioa_value, qds, cot, tag_station, tag_link_id, tag_point_id,
--        tag_binding_hash, tag_device_id, tag_business_type
-- FROM iec_alarm_event_single_point
-- ORDER BY ts DESC
-- LIMIT 20;
