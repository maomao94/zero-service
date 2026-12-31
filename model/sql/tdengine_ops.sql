-- IEC 104 TDengine 运维查询参考
-- 与同目录 tdengine.sql（建表 DDL）配套；单点历史、最新数据等业务查询见
-- model/sql/tdengine_query.sql（计数统计月/年自然窗口 SQL 见该文件 5.4 节）。
-- 本文件只包含只读查询，不修改表结构或数据。
-- 验证环境：TDengine 3.4.4.2 社区版，库名 iec104。
--
-- 使用约定：
--   1. 时序序列维度 = 绑定指纹版本子表（TBNAME），一个 binding_hash 对应一张子表；
--      同一 point_id 可能因设备/业务类型变化对应多张版本子表，tag_point_id 不是子表唯一键。
--      子表数 = 指纹版本数；点位数需按 tag_point_id 去重。
--   2. 尖括号 <...> 为占位符，执行前替换为实际值。
--   3. TDengine 会话默认 UTC：裸时间字面量按 UTC 解释，而客户端/页面常按 +08:00 展示，
--      两者容易差 8 小时。推荐用相对时间 NOW - 1h；写绝对时间时带偏移，
--      例如 '2026-12-03 00:00:00+08:00'。
--   4. GROUP BY TBNAME / PARTITION BY TBNAME 下 LIMIT 默认对每个子表生效；
--      需要全局 TopN 时必须配合 ORDER BY，例如 ORDER BY data_cnt DESC LIMIT 20。
--   5. COUNT(*) 统计的是时间戳条数：相同 ts 覆盖写，不代表写入次数。
--   6. 全表 COUNT、逐点 GROUP BY 都是扫描；数据量大时先加时间窗口。
--   7. information_schema.ins_tables / ins_tags 只包含已创建子表的点位；子表在点位
--      首次写入时才创建，配置了但从未上报的点位不在其中。

-- ---------------------------------------------------------------------------
-- 0. 超表字典：类型中文名、子表前缀、值列
--    point_type 取值见 tdengine.sql 头部注释；asdu_type_ids 为 104 类型标识符。
-- ---------------------------------------------------------------------------
SELECT 'iec_single_point'                                      AS stable_name, '单点遥信'               AS type_name, 'sp_'  AS table_prefix, 'ioa_value'       AS value_column, '1,2,30'      AS asdu_type_ids, 1  AS point_type
UNION ALL SELECT 'iec_double_point',                                      '双点遥信',               'dp_',  'ioa_value',       '3,4,31',    2
UNION ALL SELECT 'iec_step_position',                                     '步位置信息',             'stp_', 'ioa_value',       '5,6,32',    5
UNION ALL SELECT 'iec_bit_string32',                                      '32 位比特串',            'bo_',  'ioa_value',       '7,8,33',    6
UNION ALL SELECT 'iec_measured_value_normal',                             '归一化遥测值',           'mn_',  'ioa_value',       '9,10,21,34', 4
UNION ALL SELECT 'iec_measured_value_scaled',                             '标度化遥测值',           'ms_',  'ioa_value',       '11,12,35',  3
UNION ALL SELECT 'iec_measured_value_float',                              '短浮点遥测值',           'mf_',  'ioa_value',       '13,14,36',  7
UNION ALL SELECT 'iec_integrated_totals',                                 '累计量',                 'ctr_', 'counter_reading', '15,16,37',  8
UNION ALL SELECT 'iec_event_of_protection_equipment',                     '继电保护事件',           'ep_',  'event',           '17,38',     9
UNION ALL SELECT 'iec_packed_start_events_of_protection_equipment',       '继电保护成组启动事件',   'eps_', 'event',           '18,39',     10
UNION ALL SELECT 'iec_packed_output_circuit_info',                        '继电保护成组输出电路信息', 'epo_', 'oci',           '19,40',     11
UNION ALL SELECT 'iec_packed_single_point_with_scd',                      '带变位检出的成组单点信息', 'ps_',  'scd',           '20',        12;

-- 派生列补充：以下列均由写入侧根据原始报文计算后落库，可直接 SELECT：
--   iec_bit_string32：bsi（32 位二进制串）；
--   iec_packed_single_point_with_scd：st/cd（scd 低/高 16 位状态串）；
--   iec_packed_start_events_of_protection_equipment：gs/sl1/sl2/sl3/sie/srd/res1/res2（event 逐位展开）；
--   iec_packed_output_circuit_info：gc/cl1/cl2/cl3/res1/res2/res3/res4（oci 逐位展开）。

-- ---------------------------------------------------------------------------
-- 1. 点位数量统计
-- ---------------------------------------------------------------------------

-- 1.1 全库总指纹版本子表数（不等同于唯一点位数；同一点位多绑定版本对应多张子表）
SELECT COUNT(*) AS binding_version_count
FROM information_schema.ins_tables
WHERE db_name = 'iec104'
  AND stable_name IS NOT NULL;

-- 1.1b 唯一点位数示例（以短浮点表为例，跨超表请按类型汇总或查关系库）
SELECT COUNT(*) AS point_count
FROM (SELECT DISTINCT tag_point_id FROM iec104.iec_measured_value_float);

-- 1.2 每个超表的指纹版本子表数
SELECT stable_name,
       CASE stable_name
           WHEN 'iec_single_point'                                THEN '单点遥信'
           WHEN 'iec_double_point'                                THEN '双点遥信'
           WHEN 'iec_step_position'                               THEN '步位置信息'
           WHEN 'iec_bit_string32'                                THEN '32 位比特串'
           WHEN 'iec_measured_value_normal'                       THEN '归一化遥测值'
           WHEN 'iec_measured_value_scaled'                       THEN '标度化遥测值'
           WHEN 'iec_measured_value_float'                        THEN '短浮点遥测值'
           WHEN 'iec_integrated_totals'                           THEN '累计量'
           WHEN 'iec_event_of_protection_equipment'               THEN '继电保护事件'
           WHEN 'iec_packed_start_events_of_protection_equipment' THEN '继电保护成组启动事件'
           WHEN 'iec_packed_output_circuit_info'                  THEN '继电保护成组输出电路信息'
           WHEN 'iec_packed_single_point_with_scd'                THEN '带变位检出的成组单点信息'
           ELSE '未知超表'
       END AS type_name,
       COUNT(*) AS binding_version_count
FROM information_schema.ins_tables
WHERE db_name = 'iec104'
  AND stable_name IS NOT NULL
GROUP BY stable_name
ORDER BY binding_version_count DESC;

-- 1.3 基于站点：每个站点的指纹版本子表数
SELECT tag_value AS station, COUNT(*) AS binding_version_count
FROM information_schema.ins_tags
WHERE db_name = 'iec104'
  AND tag_name = 'tag_station'
GROUP BY tag_value
ORDER BY binding_version_count DESC;

-- 1.4 基于站点 + 类型：每个站点每种超表的指纹版本子表数
SELECT stable_name, tag_value AS station, COUNT(*) AS binding_version_count
FROM information_schema.ins_tags
WHERE db_name = 'iec104'
  AND tag_name = 'tag_station'
GROUP BY stable_name, tag_value
ORDER BY stable_name, binding_version_count DESC;

-- 1.5 基于链路：每条从站链路的指纹版本子表数
SELECT tag_value AS link_id, COUNT(*) AS binding_version_count
FROM information_schema.ins_tags
WHERE db_name = 'iec104'
  AND tag_name = 'tag_link_id'
GROUP BY tag_value
ORDER BY binding_version_count DESC;

-- 1.6 不依赖元数据表：按点位去重统计（以单点表为例；多绑定版本仍算一个点位）
SELECT tag_station, COUNT(*) AS point_count
FROM (SELECT DISTINCT tag_point_id, tag_station FROM iec104.iec_single_point)
GROUP BY tag_station
ORDER BY point_count DESC;

-- 1.7 近期活跃点位数：最近 N 时间内有上报的点位（按 tag_point_id 去重，不按指纹版本）
SELECT COUNT(*) AS active_point_count
FROM (SELECT DISTINCT tag_point_id FROM iec104.iec_measured_value_float WHERE ts >= NOW - 5m);

-- 1.8 基于站点：各站点近期活跃点位数
SELECT tag_station, COUNT(*) AS active_point_count
FROM (SELECT DISTINCT tag_point_id, tag_station FROM iec104.iec_measured_value_float WHERE ts >= NOW - 5m)
GROUP BY tag_station
ORDER BY active_point_count DESC;

-- ---------------------------------------------------------------------------
-- 2. 数据量统计
-- ---------------------------------------------------------------------------

-- 2.1 每个指纹版本子表的数据条数（结果行数 = 版本数；不要用 LIMIT 截断，见 2.5）
SELECT TBNAME AS table_name,
       tag_station, tag_link_id, tag_point_id, tag_binding_hash,
       COUNT(*)  AS data_cnt,
       FIRST(ts) AS first_ts,
       LAST(ts)  AS last_ts
FROM iec104.iec_measured_value_float
GROUP BY TBNAME
ORDER BY data_cnt DESC;

-- 2.2 每种类型的总数据条数（全库口径；数据量大时给每条补 WHERE ts >= NOW - 1h）
SELECT '单点遥信' AS type_name, COUNT(*) AS data_cnt FROM iec104.iec_single_point
UNION ALL SELECT '双点遥信',               COUNT(*) FROM iec104.iec_double_point
UNION ALL SELECT '步位置信息',             COUNT(*) FROM iec104.iec_step_position
UNION ALL SELECT '32 位比特串',            COUNT(*) FROM iec104.iec_bit_string32
UNION ALL SELECT '归一化遥测值',           COUNT(*) FROM iec104.iec_measured_value_normal
UNION ALL SELECT '标度化遥测值',           COUNT(*) FROM iec104.iec_measured_value_scaled
UNION ALL SELECT '短浮点遥测值',           COUNT(*) FROM iec104.iec_measured_value_float
UNION ALL SELECT '累计量',                 COUNT(*) FROM iec104.iec_integrated_totals
UNION ALL SELECT '继电保护事件',           COUNT(*) FROM iec104.iec_event_of_protection_equipment
UNION ALL SELECT '继电保护成组启动事件',   COUNT(*) FROM iec104.iec_packed_start_events_of_protection_equipment
UNION ALL SELECT '继电保护成组输出电路信息', COUNT(*) FROM iec104.iec_packed_output_circuit_info
UNION ALL SELECT '带变位检出的成组单点信息', COUNT(*) FROM iec104.iec_packed_single_point_with_scd
ORDER BY data_cnt DESC;

-- 2.3 基于站点：每个站点的总数据条数（单张超表）
SELECT tag_station, COUNT(*) AS data_cnt
FROM iec104.iec_measured_value_float
GROUP BY tag_station
ORDER BY data_cnt DESC;

-- 2.4 基于站点 + 类型：每种类型的每个站点数据条数（按需补充其他超表）
SELECT '单点信息' AS type_name, tag_station, COUNT(*) AS data_cnt
FROM iec104.iec_single_point
GROUP BY tag_station
UNION ALL
SELECT '短浮点遥测值', tag_station, COUNT(*)
FROM iec104.iec_measured_value_float
GROUP BY tag_station
ORDER BY type_name, data_cnt DESC;

-- 2.5 数据量 TopN 点位（必须带 ORDER BY，LIMIT 才是全局的）
SELECT TBNAME AS table_name, tag_station, tag_link_id, tag_point_id, tag_binding_hash,
       COUNT(*) AS data_cnt
FROM iec104.iec_measured_value_float
GROUP BY TBNAME
ORDER BY data_cnt DESC
LIMIT 20;

-- 2.6 最近窗口的数据量（推荐写法，避免全表扫描）
SELECT COUNT(*) AS data_cnt
FROM iec104.iec_measured_value_float
WHERE ts >= NOW - 1h;

-- 2.7 某个点位最近 24 小时按小时分布
SELECT _wstart AS window_start, COUNT(*) AS data_cnt
FROM iec104.iec_measured_value_float
WHERE tag_point_id = '<point_id>'
  AND ts >= NOW - 24h
INTERVAL(1h);

-- ---------------------------------------------------------------------------
-- 3. 运维排查
-- ---------------------------------------------------------------------------

-- 3.1 超过 N 分钟没有新数据的点位（以短浮点表为例）
SELECT TBNAME AS table_name, tag_station, tag_link_id, tag_point_id, tag_binding_hash,
       LAST_ROW(ts) AS last_ts
FROM iec104.iec_measured_value_float
WHERE tag_station = '<station>'
PARTITION BY TBNAME
HAVING LAST_ROW(ts) < NOW - 5m
ORDER BY last_ts ASC;

-- 3.2 指纹版本唯一性检查：同一 (point_id, binding_hash) 不应落在多张子表（正常应无结果）
-- 同一点位存在多张不同 tag_binding_hash 的子表属于正常多版本。
SELECT tag_point_id, tag_binding_hash, COUNT(*) AS table_cnt
FROM (SELECT DISTINCT TBNAME, tag_point_id, tag_binding_hash FROM iec104.iec_measured_value_float)
GROUP BY tag_point_id, tag_binding_hash
HAVING COUNT(*) > 1;

-- 3.3 某个站点近 1 小时的数据规模（配合 1.3/2.3 核对点位与流量是否匹配）
SELECT tag_station,
       COUNT(*) AS data_cnt
FROM iec104.iec_measured_value_float
WHERE ts >= NOW - 1h
GROUP BY tag_station
ORDER BY data_cnt DESC;
