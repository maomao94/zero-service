-- IEC 104 关系库初始化数据（MySQL / PostgreSQL 通用）。
-- 表结构由 GORM 模型通过 AutoMigrate 管理，本文件只负责初始化/补齐基础业务类型字典。
-- 幂等：可重复执行，不会产生重复记录。
--
-- 说明：
--   __unassigned__ 与 TDengine tag_business_type 默认值一致，表示“未分配业务类型”。
--   测试环境预设设备与点位映射由 scripts/iec_preset_seed.py 按本地配置生成（生成文件不入库）。
--   其他场站生成与刷新流程见 docs/iec104/iec104-preset-init.md。

-- 业务类型字典：主键使用 UUID v7（无连字符）；__unassigned__ 与 TDengine tag 默认值一致。
-- 基础业务类型：__unassigned__ 未分配（系统占位）、telesignal 遥信、telemetry 遥测、
-- alarm 告警、normal 普通（当前业务点位均为监视方向 ASDU，控制类点表由用户侧维护）。
INSERT INTO iec_business_type (id, code, name, sort, enabled)
SELECT v.id, v.code, v.name, v.sort, v.enabled
FROM (
  SELECT '01a24f9b94b2762aa4ce5fefe3096fcc' AS id, '__unassigned__' AS code, '未分配' AS name, 0 AS sort, 1 AS enabled
  UNION ALL SELECT '01a27d80a1b27c4e9f5d3e6a7b8c9d0e', 'telesignal', '遥信', 5, 1
  UNION ALL SELECT '01a24f9b95c77989ba9817e6d300ef6e', 'telemetry', '遥测', 10, 1
  UNION ALL SELECT '01a24f9b963b75bc89efa4c3ece92d31', 'alarm', '告警', 20, 1
  UNION ALL SELECT '01a24f9b9cca7e099fdb4aaa02859a69', 'normal', '普通', 40, 1
) AS v
WHERE NOT EXISTS (
  SELECT 1 FROM iec_business_type AS b WHERE b.code = v.code
);

UPDATE iec_business_type SET name = '未分配', sort = 0, enabled = 1 WHERE code = '__unassigned__';
UPDATE iec_business_type SET name = '遥信', sort = 5, enabled = 1 WHERE code = 'telesignal';
UPDATE iec_business_type SET name = '遥测', sort = 10, enabled = 1 WHERE code = 'telemetry';
UPDATE iec_business_type SET name = '告警', sort = 20, enabled = 1 WHERE code = 'alarm';
UPDATE iec_business_type SET name = '普通', sort = 40, enabled = 1 WHERE code = 'normal';
