-- IEC 104 TDengine 流计算预聚合参考（可选，不随 tdengine.sql 自动执行）
-- 配套文件：
--   tdengine.sql          原始 12 张 IEC 104 超表 DDL
--   tdengine_query.sql    业务只读查询
--   tdengine_ops.sql      运维只读查询
--   tdengine_tsma.sql     结果超表上的 TSMA 二级预聚合
-- 验证环境：TDengine 3.4.4.2 社区版，库名 iec104。
-- 命名约定：原始超表 iec_*；结果超表 iec_stat_*；流 iec_stream_*；TSMA iec_tsma_*。
--
-- 使用前必读：
--   1. 常规统计流只允许按不可变标签分组/过滤：tag_station、tag_link_id、tag_point_id、tbname。
--      常规流禁止引用 tag_device_id / tag_business_type，
--      这两个标签会被 tagsync 通过 ALTER TABLE ... SET TAG 修改，
--      引用后会阻止标签同步（Col/Tag referenced by stream）。
--      第 5 节告警流按需求引用了这两个可变 TAG，会阻断标签同步，仅测试或映射冻结时使用。
--   2. 流定义不支持 ALTER STREAM；修改窗口、分组或聚合 SQL 必须 DROP STREAM 后重建。
--      DROP STREAM 只删除流定义与任务，输出表和历史结果保留，需要重新生成时需同步清理输出表。
--   3. 建议由 CREATE STREAM ... INTO <输出超表> 自动创建输出超表，本文件不预先建结果表；
--      TDengine 3.4.4.2 实测预建同名结果表时可能报 Out table cols type mismatch。
--   4. STREAM_OPTIONS(FILL_HISTORY_FIRST) 会把创建前的历史数据回填进结果表；
--      3.4.4.2 未提供 ARCHIVE SELECT / RECALCULATE STREAM，修改定义后需重新回填或按需重建。
--   5. 设备维度、业务类型筛选请在查询侧通过关系库 iec_device_point_mapping 汇总，
--      不要写进流定义或结果表 TAG。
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
-- 说明：DROP STREAM 不删除输出表；若结果超表上已建 TSMA，需先按 tdengine_tsma.sql
--       删除对应 TSMA，再删除结果超表。

USE iec104;

-- ===========================================================================
-- 1. 短浮点遥测值：按点位/小时预聚合（计数 + 模拟量统计）
--    输出超表由流自动创建，结构等价于：
--      ts TIMESTAMP,
--      sample_count BIGINT, sum_value DOUBLE, avg_value DOUBLE,
--      min_value DOUBLE, max_value DOUBLE, first_value DOUBLE, last_value DOUBLE
--    TAGS (tag_station VARCHAR(64), tag_link_id VARCHAR(64), tag_point_id VARCHAR(80))
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_measured_float_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_measured_value_float
  PARTITION BY tag_station, tag_link_id, tag_point_id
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
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 2. 累计量：按点位/小时计数
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_integrated_totals_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_integrated_totals
  PARTITION BY tag_station, tag_link_id, tag_point_id
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_integrated_totals_count_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS cnt
    FROM iec_integrated_totals
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 3. 单点遥信：按点位/小时计数
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_single_point_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_single_point
  PARTITION BY tag_station, tag_link_id, tag_point_id
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_single_point_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS cnt
    FROM iec_single_point
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 4. 双点遥信：按点位/小时计数
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_double_point_1h
  INTERVAL(1h) SLIDING(1h)
  FROM iec_double_point
  PARTITION BY tag_station, tag_link_id, tag_point_id
  STREAM_OPTIONS(FILL_HISTORY_FIRST)
  INTO iec_stat_double_point_hourly
  AS
    SELECT _twstart AS ts,
           COUNT(*) AS cnt
    FROM iec_double_point
    WHERE tag_station = %%1
      AND tag_link_id = %%2
      AND tag_point_id = %%3
      AND ts >= _twstart
      AND ts < _twend;

-- ===========================================================================
-- 5. 单点告警事件：告警点位 + 突发/自发（cot=3），单点 0/1 两个值都入库
-- ---------------------------------------------------------------------------
-- 注意：该流按需求引用了 tag_business_type 与 tag_device_id（并过滤
-- tag_business_type='alarm'），这两个是可被 tagsync 通过 ALTER TABLE ... SET TAG
-- 修改的 TAG；流存在期间改变这两个标签会报 Col/Tag referenced by stream。
-- 仅建议在测试环境验证，或确认点位映射冻结后再使用；验证完成后按清理章节删除。
-- 生产更稳妥方案：消费侧按关系库 iec_device_point_mapping 过滤告警点位。
-- cot=3 表示突发/自发（Spontaneous），不是总召唤 20，也不是 cot<>20。
-- 单点两个值都写入告警事件表，消费侧根据 ioa_value 区分动作/复归：
--   ioa_value=true（1）表示告警动作/合，false（0）表示告警复归/分。
-- ===========================================================================
CREATE STREAM IF NOT EXISTS iec_stream_alarm_event_single_point
  COUNT_WINDOW(1)
  FROM iec_single_point
  PARTITION BY tbname, tag_station, tag_link_id, tag_point_id, tag_device_id, tag_business_type
  STREAM_OPTIONS(PRE_FILTER(cot = 3 AND tag_business_type = 'alarm'))
  INTO iec_alarm_event_single_point
  OUTPUT_SUBTABLE(CONCAT('alarm_event_', tbname))
  (ts, msg_id, trace_id, ioa_value, qds, cot)
  TAGS (
    tag_station VARCHAR(64) AS tag_station,
    tag_link_id VARCHAR(64) AS tag_link_id,
    tag_point_id VARCHAR(80) AS tag_point_id,
    tag_device_id VARCHAR(64) AS tag_device_id,
    tag_business_type VARCHAR(64) AS tag_business_type
  )
  AS
    SELECT ts, msg_id, trace_id, ioa_value, qds, cot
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
--        tag_station, tag_link_id, tag_point_id
-- FROM iec_stat_measured_float_hourly
-- ORDER BY ts DESC
-- LIMIT 20;

-- 6.3 其他结果表计数检查
-- SELECT COUNT(*) AS cnt FROM iec_stat_integrated_totals_count_hourly;
-- SELECT COUNT(*) AS cnt FROM iec_stat_single_point_hourly;
-- SELECT COUNT(*) AS cnt FROM iec_stat_double_point_hourly;
--
-- 6.4 单点告警事件超表检查
-- SELECT ts, msg_id, trace_id, ioa_value, qds, cot, tag_station, tag_link_id, tag_point_id, tag_device_id, tag_business_type
-- FROM iec_alarm_event_single_point
-- ORDER BY ts DESC
-- LIMIT 20;
