-- IEC 104 协议原始数据超表（按信息体结构拆分）
-- 单源维护：bash deploy/tdengine/deploy.sh init model/sql/tdengine.sql
-- 建库脚本：deploy/tdengine/init.d/01-create_iec104.sql（本文件不重复建库）
-- 业务查询：model/sql/tdengine_query.sql（单点历史、最新数据）
-- 运维查询：model/sql/tdengine_ops.sql（点位数量、数据量、健康检查）
-- 库精度：PRECISION 'us'，与 ieccaller 上报的 time（微秒，6 位小数）对齐；
--   已按 ms 建库的实例不能原地修改精度，需重建库或新建库后迁移。
--
-- 设计原则：
--   1. 一张超表 = 一个信息体结构（facade/streamevent/streamevent.proto 的 12 个 message），
--      再加一张 iec_unknown 兜底，共 13 张。
--   2. 不按 asduTypeId 建表：NA/TA/TB 只是时标变体，body 结构相同，
--      同一点位必须落在同一张表，用 asdu_type_id 列区分。
--   3. 子表按点位维度生成：<prefix>_<linkId>_<coa>_<ioa>。
--      linkId = h + base36(link_key)，由用户手动配置的 link_key 派生；link_key 是链路稳定身份锚点，
--      host/port 变更不影响 linkId。station 是业务标签，不参与唯一键，同一站点可以有多条从站链路。
--      TDengine 表名是库级唯一，不同超表下不能重名，因此每张表有独立前缀。
--   4. 只落协议层字段，不做业务归类；展示型派生字段不落库：
--      qdsDesc、qdpDesc、nva 均可由原始字段派生，需要时从 qds/qdp/value 计算，
--      或从 body_raw 还原；bsi、st、cd、成组启动事件 gs/sl1/sl2/sl3/sie/srd/res1/res2、
--      输出电路 gc/cl1/cl2/cl3/res1/res2/res3/res4 因查询按位/列使用频繁，
--      作为解析后的派生列单独落库。
--   5. body_raw 保留完整原始 JSON，用于回放、审计和未知字段兜底。
--   6. ts 是推送时间（MsgBody.time），body_time 是信息体时标（body.time）原文；
--      无时标 ASDU 的 body_time 为空字符串。
--   7. 控制方向（45~64、100~107）不推送、不落库，本文件不建对应表。
--   8. 通用值列统一命名 ioa_value，不使用 value：VALUE 是 TDengine 保留字，
--      直接作为列名会报 syntax error。
--   9. 设备与业务类型是 TAG，不是列；建子表前必须确定值，未匹配写 __unassigned__。
--
-- 表与 typeId / pointType 对应关系（超表名 = iec_ + asdutype.DataType 的 snake_case）：
-- pointType 有效编号从 1 开始，0 保留为未指定值。
--   iec_single_point                                     1、2、30          pointType 1
--   iec_double_point                                     3、4、31          pointType 2
--   iec_measured_value_scaled                            11、12、35        pointType 3
--   iec_measured_value_normal                            9、10、21、34     pointType 4
--   iec_step_position                                    5、6、32          pointType 5
--   iec_bit_string32                                     7、8、33          pointType 6
--   iec_measured_value_float                             13、14、36        pointType 7
--   iec_integrated_totals                                15、16、37        pointType 8
--   iec_event_of_protection_equipment                    17、38            pointType 9
--   iec_packed_start_events_of_protection_equipment      18、39            pointType 10
--   iec_packed_output_circuit_info                       19、40            pointType 11
--   iec_packed_single_point_with_scd                     20                pointType 12
--   iec_unknown                                          其他/解析失败      pointType 21
--
-- 子表前缀：
--   sp_  dp_  ms_  mn_  stp_  bo_  mf_  ctr_  ep_  eps_  epo_  ps_  unk_
--
-- 标签：
--   tag_station  业务站点标识，来自 IecServerConfig[].Station，可重复
--   tag_link_id  链路技术标识，由 NewClient 根据 link_key 计算：h + base36(link_key)
--   tag_coa      104 公共地址
--   tag_ioa      104 信息对象地址
--   tag_point_id 点位全局唯一标识，格式：<linkId>_<coa>_<ioa>（明文十进制）
--
-- 列名与 facade/streamevent/rawpoint 包的 Schema 定义保持一致
-- （INSERT 已显式列出列名），新增或调整列时两处需同步。
-- 公共头列含 cot（104 传送原因，直接取自报文：3=突发/自发，20=响应站召唤），
-- 它是每条消息的独立属性（同一点位不同报文 cot 可能不同），故作为数据列而非 TAG。

-- ---------------------------------------------------------------------------
-- 1. 单点信息 SinglePointInfo：M_SP_NA_1、M_SP_TA_1、M_SP_TB_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_single_point (
  -- 推送时间（MsgBody.time）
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
  cot   INT,
  -- 信息体时标原文（body.time），无时标 ASDU 为空字符串
  body_time    VARCHAR(32),
  -- 单点状态：true=合/动作，false=分/未动作
  ioa_value    BOOL,
  -- 品质描述字（body.qds），品质位的原始来源
  qds          SMALLINT,
  -- 溢出标志
  ov           BOOL,
  -- 闭锁标志
  bl           BOOL,
  -- 取代标志
  sb           BOOL,
  -- 非当前值标志
  nt           BOOL,
  -- 无效标志
  iv           BOOL,
  -- 原始 body JSON（MsgBody.body）
  body_raw     VARCHAR(8192),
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
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 2. 双点信息 DoublePointInfo：M_DP_NA_1、M_DP_TA_1、M_DP_TB_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_double_point (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 双点状态：0=中间/不确定，1=开，2=合，3=不确定
  ioa_value    TINYINT,
  qds          SMALLINT,
  ov           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 3. 步位置信息 StepPositionInfo：M_ST_NA_1、M_ST_TA_1、M_ST_TB_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_step_position (
  ts            TIMESTAMP,
  msg_id        VARCHAR(64),
  trace_id      VARCHAR(64),
  host_v        VARCHAR(64),
  port_v        INT,
  asdu          VARCHAR(32),
  asdu_type_id  INT,
  point_type    INT,
  cot    INT,

  body_time     VARCHAR(32),
  -- 步位置值，范围 -64 ~ 63（body.value.val）
  ioa_value    TINYINT,
  -- true 表示设备处于瞬变状态（body.value.hasTransient）
  has_transient BOOL,
  qds           SMALLINT,
  ov            BOOL,
  bl            BOOL,
  sb            BOOL,
  nt            BOOL,
  iv            BOOL,
  body_raw      VARCHAR(8192),
  ext_1         VARCHAR(64),
  ext_2         VARCHAR(64),
  ext_3         VARCHAR(64),
  ext_4         VARCHAR(64),
  ext_5         VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 4. 比特位串信息 BitString32Info：M_BO_NA_1、M_BO_TA_1、M_BO_TB_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_bit_string32 (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 32 位比特串，每个比特位表示一个状态；uint32 全量落入 BIGINT
  ioa_value    BIGINT,
  -- 32 位状态字的二进制串（由 ioa_value 派生，固定 32 位、最左 bit31）
  bsi          VARCHAR(32),
  qds          SMALLINT,
  ov           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 5. 归一化遥测值 MeasuredValueNormalInfo：M_ME_NA_1、M_ME_TA_1、M_ME_ND_1、M_ME_TD_1
--    body.nva 是 value/32768 的派生值，不落库。
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_measured_value_normal (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 原始归一化值，范围 -32768 ~ 32767
  ioa_value    SMALLINT,
  qds          SMALLINT,
  ov           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 6. 标度化遥测值 MeasuredValueScaledInfo：M_ME_NB_1、M_ME_TB_1、M_ME_TE_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_measured_value_scaled (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 标度化值，int16
  ioa_value    SMALLINT,
  qds          SMALLINT,
  ov           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 7. 短浮点遥测值 MeasuredValueFloatInfo：M_ME_NC_1、M_ME_TC_1、M_ME_TF_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_measured_value_float (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- IEEE 754 单精度浮点数，通常直接表示工程值
  ioa_value    FLOAT,
  qds          SMALLINT,
  ov           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 8. 累计量 BinaryCounterReadingInfo：M_IT_NA_1、M_IT_TA_1、M_IT_TB_1
--    没有 qds，品质位在 value 内部。
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_integrated_totals (
  ts               TIMESTAMP,
  msg_id           VARCHAR(64),
  trace_id         VARCHAR(64),
  host_v           VARCHAR(64),
  port_v           INT,
  asdu             VARCHAR(32),
  asdu_type_id     INT,
  point_type       INT,
  cot       INT,

  body_time        VARCHAR(32),
  -- 计数器读数（body.value.counterReading）
  counter_reading  BIGINT,
  -- 顺序号，通常 0 ~ 31（body.value.seqNumber）
  seq_number       TINYINT,
  -- true 表示计数器进位或溢出（body.value.hasCarry）
  has_carry        BOOL,
  -- true 表示计数量被人工调整（body.value.isAdjusted）
  is_adjusted      BOOL,
  -- true 表示累计量无效（body.value.isInvalid）
  is_invalid       BOOL,
  body_raw         VARCHAR(8192),
  ext_1            VARCHAR(64),
  ext_2            VARCHAR(64),
  ext_3            VARCHAR(64),
  ext_4            VARCHAR(64),
  ext_5            VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 9. 继电保护事件 EventOfProtectionEquipmentInfo：M_EP_TA_1、M_EP_TD_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_event_of_protection_equipment (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 事件状态（body.event）
  event        SMALLINT,
  -- 保护事件品质描述字（body.qdp）
  qdp          SMALLINT,
  -- 动作时间无效标志（body.ei）
  ei           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  -- 事件经过时间，单位毫秒（body.msec），不能当绝对时间使用
  msec         INT,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 10. 继电保护成组启动事件 PackedStartEventsOfProtectionEquipmentInfo：
--     M_EP_TB_1、M_EP_TE_1
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_packed_start_events_of_protection_equipment (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 成组启动事件位串（body.event），按设备点表解释
  event        SMALLINT,
  -- 成组启动事件解析位（由 body.event 展开，body 同时推送 gs/sl1/sl2/sl3/sie/srd/res1/res2）
  gs           BOOL,
  sl1          BOOL,
  sl2          BOOL,
  sl3          BOOL,
  sie          BOOL,
  srd          BOOL,
  res1         BOOL,
  res2         BOOL,
  qdp          SMALLINT,
  ei           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  msec         INT,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 11. 继电保护成组输出电路 PackedOutputCircuitInfoInfo：M_EP_TC_1、M_EP_TF_1
--     body.gc/cl1/cl2/cl3/res1/res2/res3/res4 由 oci 位展开并落派生列。
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_packed_output_circuit_info (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 输出电路信息位串（body.oci）
  oci          SMALLINT,
  -- 输出电路信息解析位（由 body.oci 展开，body 同时推送 gc/cl1/cl2/cl3/res1/res2/res3/res4）
  gc           BOOL,
  cl1          BOOL,
  cl2          BOOL,
  cl3          BOOL,
  res1         BOOL,
  res2         BOOL,
  res3         BOOL,
  res4         BOOL,
  qdp          SMALLINT,
  ei           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  msec         INT,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 12. 带变位检出的成组单点信息 PackedSinglePointWithSCDInfo：M_PS_NA_1
--     body 无 time，body_time 恒为空；body.st/cd 由 scd 拆分，落地为派生列。
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_packed_single_point_with_scd (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  -- 状态和状态变位检出（body.scd）：低 16 位当前状态，高 16 位变位检出
  scd          BIGINT,
  -- scd 低 16 位的二进制串（由 scd 派生），表示当前状态
  st           VARCHAR(16),
  -- scd 高 16 位的二进制串（由 scd 派生），表示变位检出
  cd           VARCHAR(16),
  qds          SMALLINT,
  ov           BOOL,
  bl           BOOL,
  sb           BOOL,
  nt           BOOL,
  iv           BOOL,
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- ---------------------------------------------------------------------------
-- 13. 兜底表 iec_unknown：未知 asduTypeId、解析失败、厂商私有扩展
--     只保留协议公共字段与原始 JSON，不设值列，保证数据不丢。
-- ---------------------------------------------------------------------------
CREATE STABLE IF NOT EXISTS iec104.iec_unknown (
  ts           TIMESTAMP,
  msg_id       VARCHAR(64),
  trace_id     VARCHAR(64),
  host_v       VARCHAR(64),
  port_v       INT,
  asdu         VARCHAR(32),
  asdu_type_id INT,
  point_type   INT,
  cot   INT,

  body_time    VARCHAR(32),
  body_raw     VARCHAR(8192),
  ext_1        VARCHAR(64),
  ext_2        VARCHAR(64),
  ext_3        VARCHAR(64),
  ext_4        VARCHAR(64),
  ext_5        VARCHAR(64)
 ) TAGS (
  -- 业务站点标识，来自 IecServerConfig[].Station
  tag_station  VARCHAR(64),
  -- 链路技术标识，由 link_key 派生：h + base36(link_key)
  tag_link_id  VARCHAR(64),
  -- 104 公共地址
  tag_coa      INT,

  -- 104 信息对象地址
  tag_ioa      INT,
  -- 点位全局唯一标识：<linkId>_<coa>_<ioa>（明文十进制）
  tag_point_id VARCHAR(80),
  -- 业务设备标识，来自 iec_device_point_mapping.device_id，未匹配写 __unassigned__
  tag_device_id     VARCHAR(64),
  -- 业务类型编码，来自 iec_device_point_mapping.business_type，未匹配写 __unassigned__
  tag_business_type VARCHAR(64)
);

-- 本版本不兼容旧表结构：
--   已移除全部超表的 device_name 列（设备名称只在关系库 iec_device，查询侧按
--   (station, device_id) 批量回填）；直接 DROP 13 张 iec_* 超表后重新执行本文件即可；
--   如需保留历史数据，请自行按新结构迁移。
