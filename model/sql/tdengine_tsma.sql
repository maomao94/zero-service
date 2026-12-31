-- IEC 104 TDengine TSMA 物化聚合（直接建在原始超表上，服务当前统计查询）
-- 配套文件：
--   tdengine.sql          原始 12 张 IEC 104 超表 DDL
--   tdengine_query.sql    业务只读查询
--   tdengine_ops.sql      运维只读查询
--   tdengine_stream.sql   可选流计算小时结果超表（与本节 TSMA 无依赖关系）
-- 验证环境：TDengine 3.4.4.2 社区版，库名 iec104。
-- 命名约定：原始超表 iec_*；结果超表 iec_stat_*；流 iec_stream_*；TSMA iec_tsma_*。
--
-- 设计前提（2026-12 起）：
--   1. 原始超表 TAG 全部不可变（设备/业务类型变化通过新 binding_hash 生成新子表），
--      因此所有 TAG 都已被建表后不再修改，可以直接在原始超表上创建 TSMA，
--      不再需要先建流结果表再借结果表间接建 TSMA。
--   2. 当前业务统计 SQL 直接查询原始超表，聚合表达式必须与 TSMA 定义严格匹配
--      才能透明命中：聚合列不加 CAST、函数名和列名一致（见各应用查询代码）。
--      - AVG/MAX/MIN/FIRST/LAST/COUNT(ioa_value)/SUM 均直接作用在 ioa_value；
--      - QueryCountStats 的 COUNT(*) 可匹配 TSMA 中的 COUNT(ts)（ts 非空主键）；
--      - QueryConsumption 的 has_carry / is_adjusted 直接 MAX(布尔列)，不做 CAST。
--   3. TSMA 统一使用 INTERVAL(1h)。TDengine 3.4.4.2 实测可被 1h/2h/6h(带上海时区
--      偏移)/1d/7d/30d/1n/1y 窗口查询及 PARTITION BY tag / PARTITION BY TBNAME
--      透明复用（按 TSMA 预聚合结果再汇总），因此无需为天/月/年重复建 TSMA；
--      AVG 汇总按样本数加权，结果与直查原始表一致。
--   4. 本文件默认创建 7 个 TSMA（maxTsmaNum 默认 10）。优先覆盖主流量类型：
--      - 三张模拟量原始表：QueryAnalogStats / QueryPointAnalogStats / QuerySeries 降采样
--        及 QueryCountStats；
--      - 累计量原始表：QueryConsumption / QueryPointConsumption 及 QueryCountStats；
--      - 单点、双点遥信原始表：QueryCountStats；
--      - 单点告警事件超表：QuerySinglePointAlarmCountStats（该表由 tdengine_stream.sql 的
--        告警流自动创建，需先创建告警流再执行本文件对应 TSMA）。
--      其余 6 张低频/事件类原始表的计数统计仍走原始表查询；如后续实测有需要，
--      可按同样 COUNT(ts) 模板在剩余 3 个配额内按需追加。
--   5. TSMA 为后台流增量物化，创建后会异步回填历史数据。上线切查询前必须确认
--      关联流回填完成且实时延迟稳定；否则新建 TSMA 或历史数据回填期间可能查不到
--      尚未进入物化结果的数据（EXPLAIN 也可能暂不选择 TSMA）。
--   6. TSMA 透明优化依赖会话参数 querySmaOptimize=1（TDengine 默认值为 0）：
--      - 服务端/Adapter 侧可在 taos.cfg 配置 querySmaOptimize 1，使新会话默认开启；
--      - 应用侧每条新连接创建后执行 ALTER LOCAL 'querySmaOptimize' '1'；
--      - 手工验证时在当前会话执行：
--          ALTER LOCAL 'querySmaOptimize' '1';
--      会话参数为 LOCAL 级别，重连或新连接后需重新设置，勿只设置一次就假定永久生效。
--   7. TSMA 不支持 ALTER，调整窗口、聚合函数或删除重建原表 TSMA 后需重建；
--      递归 TSMA 非必要，当前统一 1h 单层即可覆盖所有自然窗口查询。
--
-- 清理 / 迁移参考（按需执行，DROP TSMA 会同时删除隐藏结果超表及预聚合结果）：
--   -- 旧版建在小时结果表上的 TSMA（升级到本文件前先删除，释放 TSMA 配额）：
--   DROP TSMA IF EXISTS iec_tsma_stat_measured_float_1d;
--   DROP TSMA IF EXISTS iec_tsma_stat_integrated_totals_1d;
--   DROP TSMA IF EXISTS iec_tsma_stat_single_point_1d;
--   DROP TSMA IF EXISTS iec_tsma_stat_double_point_1d;
--   -- 本文件新建 TSMA 的删除（回滚时使用）：
--   DROP TSMA IF EXISTS iec_tsma_measured_float_1h;
--   DROP TSMA IF EXISTS iec_tsma_measured_scaled_1h;
--   DROP TSMA IF EXISTS iec_tsma_measured_normal_1h;
--   DROP TSMA IF EXISTS iec_tsma_integrated_totals_1h;
--   DROP TSMA IF EXISTS iec_tsma_single_point_1h;
--   DROP TSMA IF EXISTS iec_tsma_double_point_1h;
--   DROP TSMA IF EXISTS iec_tsma_alarm_event_single_point_1h;

USE iec104;

-- ===========================================================================
-- 1. 短浮点遥测值：模拟量统计 + 曲线降采样 + 计数统计
--    覆盖 QueryAnalogStats / QueryPointAnalogStats / QuerySeries(downsample) /
--    QueryCountStats。
-- ===========================================================================
CREATE TSMA iec_tsma_measured_float_1h
  ON iec_measured_value_float
  FUNCTION(SUM(ioa_value), AVG(ioa_value), MAX(ioa_value), MIN(ioa_value),
           FIRST(ioa_value), LAST(ioa_value), COUNT(ioa_value), COUNT(ts))
  INTERVAL(1h);

-- ===========================================================================
-- 2. 标度化遥测值：模拟量统计 + 曲线降采样 + 计数统计
-- ===========================================================================
CREATE TSMA iec_tsma_measured_scaled_1h
  ON iec_measured_value_scaled
  FUNCTION(SUM(ioa_value), AVG(ioa_value), MAX(ioa_value), MIN(ioa_value),
           FIRST(ioa_value), LAST(ioa_value), COUNT(ioa_value), COUNT(ts))
  INTERVAL(1h);

-- ===========================================================================
-- 3. 归一化遥测值：模拟量统计 + 曲线降采样 + 计数统计
-- ===========================================================================
CREATE TSMA iec_tsma_measured_normal_1h
  ON iec_measured_value_normal
  FUNCTION(SUM(ioa_value), AVG(ioa_value), MAX(ioa_value), MIN(ioa_value),
           FIRST(ioa_value), LAST(ioa_value), COUNT(ioa_value), COUNT(ts))
  INTERVAL(1h);

-- ===========================================================================
-- 4. 累计量：累计量差值统计 + 计数统计
--    覆盖 QueryConsumption / QueryPointConsumption 的 FIRST/LAST/COUNT(*)
--    与进位/人工调整布尔标记聚合，以及 QueryCountStats。
-- ===========================================================================
CREATE TSMA iec_tsma_integrated_totals_1h
  ON iec_integrated_totals
  FUNCTION(FIRST(counter_reading), LAST(counter_reading), COUNT(ts),
           MAX(has_carry), MAX(is_adjusted))
  INTERVAL(1h);

-- ===========================================================================
-- 5. 单点遥信：计数统计（COUNT(*) 复用 COUNT(ts)）
-- ===========================================================================
CREATE TSMA iec_tsma_single_point_1h
  ON iec_single_point
  FUNCTION(COUNT(ts))
  INTERVAL(1h);

-- ===========================================================================
-- 6. 双点遥信：计数统计（COUNT(*) 复用 COUNT(ts)）
-- ===========================================================================
CREATE TSMA iec_tsma_double_point_1h
  ON iec_double_point
  FUNCTION(COUNT(ts))
  INTERVAL(1h);

-- ===========================================================================
-- 7. 单点告警事件超表：告警计数统计（COUNT(*) 复用 COUNT(ts)）
--    前提：iec_alarm_event_single_point 已由 tdengine_stream.sql 告警流创建。
-- ===========================================================================
CREATE TSMA iec_tsma_alarm_event_single_point_1h
  ON iec_alarm_event_single_point
  FUNCTION(COUNT(ts))
  INTERVAL(1h);

-- ===========================================================================
-- 8. 查询前检查（只读 / 会话参数）
-- ===========================================================================
-- 8.1 查看 TSMA 定义与后台流状态
-- SELECT tsma_name, table_name, target_stb, stream_name, interval, func_list
-- FROM information_schema.ins_tsmas
-- ORDER BY tsma_name;
--
-- 8.2 等待 TSMA 历史回填完成并追平实时写入（status 正常、延迟稳定后再切流量）
-- SELECT stream_name, status, message, history_progress_pct, realtime_lag_ms
-- FROM information_schema.ins_streams
-- WHERE stream_name IN (
--   'iec_tsma_measured_float_1h',
--   'iec_tsma_measured_scaled_1h',
--   'iec_tsma_measured_normal_1h',
--   'iec_tsma_integrated_totals_1h',
--   'iec_tsma_single_point_1h',
--   'iec_tsma_double_point_1h',
--   'iec_tsma_alarm_event_single_point_1h'
-- )
-- ORDER BY stream_name;
--
-- 8.3 开启 TSMA 查询优化并确认执行计划命中隐藏结果超表（应出现
--     Table Scan on tsma_*_tsma_res_stb_，而不是原始超表）：
-- ALTER LOCAL 'querySmaOptimize' '1';
-- EXPLAIN SELECT tag_station AS station_id, _wstart AS ts,
--        AVG(ioa_value) AS avg_value, MAX(ioa_value) AS max_value,
--        MIN(ioa_value) AS min_value, COUNT(ioa_value) AS sample_count
-- FROM iec_measured_value_float
-- WHERE tag_station = '<station>'
--   AND ts >= '2026-12-01 00:00:00+08:00'
--   AND ts <  '2026-12-08 00:00:00+08:00'
-- PARTITION BY tag_station
-- INTERVAL(1d);
--
-- 8.4 关闭 TSMA 优化做直查对照（确认预聚合结果与原始表一致）：
-- ALTER LOCAL 'querySmaOptimize' '0';
-- 再执行与 7.3 相同的 SELECT（去掉 EXPLAIN），对比结果后恢复为 '1'。
