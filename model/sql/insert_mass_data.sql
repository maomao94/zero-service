-- 生成并插入1-10万个点位数据的SQL脚本
-- 注意：point_id 由应用按 linkId + coa + ioa 编码生成，本脚本只生成其他列；
-- 需要点位映射命中时，请由应用重新生成 point_id。

-- 方法1：使用WITH RECURSIVE生成序列（SQLite 3.8.3+支持）
WITH RECURSIVE generate_series(n) AS (
    VALUES (1)
    UNION ALL
    SELECT n + 1 FROM generate_series WHERE n < 100000
)
INSERT INTO iec_device_point_mapping (station, link_id, host, port, coa, ioa, device_id, device_name, enable_push, ext_1, ext_2, ext_3, ext_4, ext_5, description)
SELECT
    '330KV',                     -- station（业务站点）
    'h7gzcl69m2xgqadtno',     -- link_id
    '10.0.0.1',                  -- host
    2404,                        -- port
    1,                           -- coa
    n,                           -- ioa (1-100000)
    'device_' || n,              -- device_id
    '测试设备_' || n,             -- device_name
    1,                           -- enable_push
    '',                            -- ext_1（默认空）
    '',                            -- ext_2（默认空）
    '',                            -- ext_3（默认空）
    '',                            -- ext_4（默认空）
    '',                            -- ext_5（默认空）
    '测试点位_' || n              -- description
FROM generate_series;

-- 方法2：如果WITH RECURSIVE不可用，可以使用此方法
-- 注意：此方法需要手动调整循环次数，每次插入10000条，共10次
-- INSERT INTO iec_device_point_mapping (station, link_id, host, port, coa, ioa, device_id, device_name, enable_push, ext_1, ext_2, ext_3, ext_4, ext_5, description)
-- SELECT
--     'station_test',
--     'h7gzcl69m2xgqadtno',
--     '10.0.0.1',
--     2404,
--     1,
--     seq,
--     'device_' || seq,
--     '测试设备_' || seq,
--    1,
--     '',
--     '',
--     '',
--     '',
--     '',
--     '测试点位_' || seq
-- FROM (
--     SELECT (SELECT COUNT(*) FROM iec_device_point_mapping) + rowid AS seq
--     FROM sqlite_sequence LIMIT 10000
-- );

-- 验证插入结果
SELECT COUNT(*) FROM iec_device_point_mapping WHERE station = '330KV';
-- SELECT * FROM iec_device_point_mapping WHERE station = '330KV' LIMIT 10;

-- 删除测试数据（如果需要）
-- DELETE FROM iec_device_point_mapping WHERE station = '330KV';
