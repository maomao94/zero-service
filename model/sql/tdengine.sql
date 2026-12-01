-- IEC 104 协议原始数据超表
-- 单源维护：bash deploy/tdengine/deploy.sh init model/sql/tdengine.sql
-- 建库脚本：deploy/tdengine/init.d/01-create_iec104.sql（本文件不重复建库）
--
-- 设计约束：
--   - 只落协议层原始数据，不做业务归类；业务侧按 asdu_type_id / point_type 自行处理。
--   - 子表按 raw_<stationId>_<coa>_<ioa> 自动创建，stationId/coa/ioa 只作为标签，不再重复存列。
--   - 列名与 facade/streamevent/internal/logic/pushchunkasdulogic.go 的 INSERT 保持一致
--     （INSERT 已显式列出列名），新增或调整列时两处需同步。
CREATE STABLE IF NOT EXISTS iec104.raw_point_data (
  -- 采集时间（MsgBody.time）
  ts           TIMESTAMP,
  -- 消息 ID（MsgBody.msgId）
  msg_id       VARCHAR(64),
  -- 消息追踪 ID（MsgBody.traceId）
  trace_id     VARCHAR(64),
  -- 从站地址（MsgBody.host）
  host_v       VARCHAR(64),
  -- 从站端口（MsgBody.port）
  port_v       INT,
  -- 104 类型英文名（MsgBody.asdu）
  asdu         VARCHAR(32),
  -- 104 类型标识符（MsgBody.asduTypeId）
  asdu_type_id INT,
  -- 数据模型分类（MsgBody.pointType）
  point_type   INT,
  -- 从 body.value 提取的标量值，复杂结构存 JSON
  ioa_value    VARCHAR(1024),
  -- 原始 body JSON（MsgBody.body）
  body_raw     VARCHAR(8192),
  -- 点位映射设备编号/ID（device_point_mapping.device_id）
  device_id    VARCHAR(64),
  -- 点位映射设备名称（device_point_mapping.device_name）
  device_name  VARCHAR(128),
  -- 点位映射扩展字段1，如：alarm, normal, control等
  ext_1        VARCHAR(64),
  -- 点位映射扩展字段2
  ext_2        VARCHAR(64),
  -- 点位映射扩展字段3
  ext_3        VARCHAR(64),
  -- 点位映射扩展字段4
  ext_4        VARCHAR(64),
  -- 点位映射扩展字段5
  ext_5        VARCHAR(64)
) TAGS (
  -- 站点标识，默认由 host:port 生成，可被 metaData.stationId 覆盖
  tag_station  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,
  -- 104 信息对象地址
  tag_ioa      INT
);

-- 旧表升级说明
-- TDengine 不支持列重命名，已存在旧版 raw_point_data（type_id/data_type/coa/ioa/raw_msg）时：
--   测试环境（允许丢弃历史原始数据）：
--     DROP STABLE IF EXISTS iec104.raw_point_data;
--     重新执行本文件，并同步升级 streamevent 镜像；
--   生产环境（需保留历史数据）：
--     先按新结构新建一张超表（如 raw_point_data_v2），切换写入后再迁移旧数据，
--     不要直接 DROP 旧超表。
--
-- 仅缺少点位映射 / 追踪列（trace_id、device_id、device_name、ext_1 ~ ext_5）时，
-- 可直接在已有超表上补列（TDengine 会同步作用到全部子表，历史行取 NULL）：
--   ALTER STABLE iec104.raw_point_data ADD COLUMN trace_id VARCHAR(64);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN device_id VARCHAR(64);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN device_name VARCHAR(128);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN ext_1 VARCHAR(64);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN ext_2 VARCHAR(64);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN ext_3 VARCHAR(64);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN ext_4 VARCHAR(64);
--   ALTER STABLE iec104.raw_point_data ADD COLUMN ext_5 VARCHAR(64);
