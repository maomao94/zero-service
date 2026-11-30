-- IEC 104 协议原始数据超表
-- 单源维护：bash deploy/tdengine/deploy.sh init model/sql/tdengine.sql
-- 建库脚本：deploy/tdengine/init.d/01-create_iec104.sql（本文件不重复建库）
--
-- 设计约束：
--   - 只落协议层原始数据，不做业务归类；业务侧按 asdu_type_id / point_type 自行处理。
--   - 子表按 raw_<stationId>_<coa>_<ioa> 自动创建，stationId/coa/ioa 只作为标签，不再重复存列。
--   - 列顺序与 facade/streamevent/internal/logic/pushchunkasdulogic.go 的 INSERT 一一对应，
--     调整列顺序时必须同步修改该 INSERT。
CREATE STABLE IF NOT EXISTS iec104.raw_point_data (
  -- 采集时间（MsgBody.time）
  ts           TIMESTAMP,
  -- 消息 ID（MsgBody.msgId）
  msg_id       VARCHAR(64),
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
  body_raw     VARCHAR(8192)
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
