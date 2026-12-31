-- IEC 104 TDengine TSMA 预聚合参考（可选，不随 tdengine.sql 自动执行）
-- 配套文件：
--   tdengine.sql          原始 12 张 IEC 104 超表 DDL
--   tdengine_query.sql    业务只读查询
--   tdengine_ops.sql      运维只读查询
--   tdengine_stream.sql   流计算生成的小时级结果超表
-- 验证环境：TDengine 3.4.4.2 社区版，库名 iec104。
-- 命名约定：原始超表 iec_*；结果超表 iec_stat_*；流 iec_stream_*；TSMA iec_tsma_*。
--
-- 使用前必读：
--   1. 本文件的 TSMA 全部建在流自动生成的预聚合结果超表上；原始超表不做 TSMA。
--      结果表标签包含不可变维度 tag_station、tag_link_id、tag_point_id、tag_binding_hash。
--   2. 执行前需先执行 tdengine_stream.sql 创建对应结果超表，并等待 FILL_HISTORY_FIRST
--      回填完成后再创建 TSMA；结果超表不存在时 CREATE TSMA 会失败。
--   3. TSMA 查询会透明改写为读取预计算结果，需确保连接开启 querySmaOptimize=1：
--        ALTER LOCAL 'querySmaOptimize' '1';
--      开启后可用 EXPLAIN 确认是否扫描 tsma_*_tsma_res_stb_ 隐藏结果超表。
--   4. 默认每集群最多 10 个 TSMA，且每条 TSMA 会占用一条后台流；按需选择窗口和函数。
--   5. 递归 TSMA 必须基于已有 TSMA，且窗口为基窗口整数倍；删除时先删除子 TSMA。
--
-- 清理参考（按需执行，DROP TSMA 会同时删除隐藏结果超表）：
--   DROP TSMA iec_tsma_stat_measured_float_1d;
--   DROP TSMA iec_tsma_stat_integrated_totals_1d;
--   DROP TSMA iec_tsma_stat_single_point_1d;
--   DROP TSMA iec_tsma_stat_double_point_1d;
-- 说明：删除 TSMA 后再执行 tdengine_stream.sql 中的 DROP STREAM / DROP STABLE。

USE iec104;

-- ===========================================================================
-- 1. 短浮点遥测值结果表：日级 TSMA
--    月/年查询可继续基于日 TSMA 建递归 TSMA：
--      CREATE RECURSIVE TSMA iec_tsma_stat_measured_float_1n
--      ON iec_tsma_stat_measured_float_1d INTERVAL(1n);
-- ===========================================================================
CREATE TSMA iec_tsma_stat_measured_float_1d
  ON iec_stat_measured_float_hourly
  FUNCTION(SUM(sample_count), SUM(sum_value), MIN(min_value), MAX(max_value), FIRST(first_value), LAST(last_value))
  INTERVAL(1d);

-- ===========================================================================
-- 2. 累计量计数结果表：日级 TSMA
-- ===========================================================================
CREATE TSMA iec_tsma_stat_integrated_totals_1d
  ON iec_stat_integrated_totals_count_hourly
  FUNCTION(SUM(cnt))
  INTERVAL(1d);

-- ===========================================================================
-- 3. 单点遥信计数结果表：日级 TSMA
-- ===========================================================================
CREATE TSMA iec_tsma_stat_single_point_1d
  ON iec_stat_single_point_hourly
  FUNCTION(SUM(cnt))
  INTERVAL(1d);

-- ===========================================================================
-- 4. 双点遥信计数结果表：日级 TSMA
-- ===========================================================================
CREATE TSMA iec_tsma_stat_double_point_1d
  ON iec_stat_double_point_hourly
  FUNCTION(SUM(cnt))
  INTERVAL(1d);

-- ===========================================================================
-- 5. 查询前检查（只读 / 会话参数）
-- ===========================================================================
-- 5.1 查看 TSMA 定义与后台流状态
-- SELECT tsma_name, table_name, target_stb, stream_name, interval, func_list
-- FROM information_schema.ins_tsmas
-- ORDER BY tsma_name;

-- 5.2 开启 TSMA 查询优化并确认执行计划命中隐藏结果超表：
-- ALTER LOCAL 'querySmaOptimize' '1';
-- EXPLAIN SELECT COUNT(*), SUM(sample_count), MIN(min_value), MAX(max_value)
-- FROM iec_stat_measured_float_hourly
-- INTERVAL(1d);

-- 5.3 强制绕过 TSMA 做对照：
-- SELECT /*+ skip_tsma() */ COUNT(*), SUM(sample_count), MIN(min_value), MAX(max_value)
-- FROM iec_stat_measured_float_hourly
-- INTERVAL(1d);
