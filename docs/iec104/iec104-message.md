# IEC 104 消息对接文档

本文档定义 ieccaller 推送的 IEC 60870-5-104 消息格式规范，供下游消费者通过 Kafka、MQTT、gRPC 对接使用。

平台架构、服务组件、配置管理、部署等内容参见：[IEC 104 数采平台](./iec104.md)。

控制命令接口参见：[IEC 104 控制命令文档](./iec104-command.md)。

## 1. 消息格式规范

### 1.1 基础协议

- **传输协议**：IEC 60870-5-104
- **传输载体**：Kafka Topic、MQTT Topic、gRPC 流式事件
- **数据格式**：JSON
- **编码格式**：UTF-8
- **时间格式**：`YYYY-MM-DD HH:mm:ss.SSSSSS`，UTC+8 时区

### 1.2 消息结构

```json
{
  "msgId": "消息id",
  "host": "127.0.0.1",
  "port": 2404,
  "asdu": "M_SP_NA_1",
  "typeId": 1,
  "dataType": 0,
  "coa": 1001,
  "body": {
    "ioa": 2001,
    "value": true,
    "qds": 0,
    "qdsDesc": "QDS(00000000)[]",
    "ov": false,
    "bl": false,
    "sb": false,
    "nt": false,
    "iv": false,
    "time": ""
  },
  "time": "2026-06-05 14:30:00.000000",
  "metaData": {
    "stationId": "station_001",
    "appId": "iec104"
  },
  "pm": {
    "deviceId": "device_123",
    "deviceName": "测试设备",
    "tdTableType": "yx,yc",
    "ext1": "alarm",
    "ext2": "",
    "ext3": "",
    "ext4": "",
    "ext5": ""
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `msgId` | string | 消息 ID，由 ieccaller 为每条信息体生成。 |
| `host` | string | IEC 104 从站 IP。 |
| `port` | int | IEC 104 从站端口。 |
| `asdu` | string | ASDU 类型名称，来自 IEC 104 TypeId。 |
| `typeId` | int | ASDU 类型编号。完整映射见[第 2 节](#2-asdu-类型映射表)。 |
| `dataType` | int | ieccaller 内部信息体分类编号。 |
| `coa` | uint | 公共地址，范围通常为 1 至 65534，65535 为全局地址。 |
| `body` | object | 信息体对象，结构随 `typeId` 变化。完整结构见[第 3 节](#3-信息体结构详解)。 |
| `time` | string | ieccaller 推送时间，由服务端写入。 |
| `metaData` | object | 应用级元数据，来自客户端配置。可携带 `stationId` 等业务字段，但不携带链路追踪字段。 |
| `pm` | object | 点位映射信息。未配置映射或映射禁用时可能缺省。 |

`body.time` 与 `time` 含义不同：

- `time` 是消息推送时间，所有成功推送的消息都有值。
- `body.time` 是 IEC 104 信息体携带的时标。对应不带时标的 ASDU 时，该字段为空字符串。

### 1.2.1 链路追踪

每条 ASDU 消息 JSON 顶层携带两个链路追踪字段：

| 字段 | 类型 | 说明 |
|------|------|------|
| `traceId` | string | 消息对应的 OTel trace ID，同一帧拆分的多条消息共享。 |
| `headers` | object | W3C Trace Context 传播头，包含 `traceparent` 和可选的 `tracestate`。 |

```json
{
  "msgId": "消息id",
  "host": "127.0.0.1",
  "port": 2404,
  "asdu": "M_SP_NA_1",
  "typeId": 1,
  "dataType": 0,
  "coa": 1001,
  "body": { "ioa": 2001, "value": true },
  "time": "2026-06-05 14:30:00.000000",
  "metaData": {},
  "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
  "headers": {
    "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
  }
}
```

- `traceId` 和 `headers.traceparent` 中的 trace ID 一致。
- Kafka、MQTT、gRPC 三条推送通道的 JSON payload 均包含上述字段。
- Kafka 额外在消息 headers 中携带 `traceparent`（Kafka 原生 header 机制）；该 header 只在本次 broker 投递内有效，bridge 类服务转发时只透传 payload。
- MQTT 通道的 ASDU payload 自带顶层 `headers`（由 `iec104.TraceHeaders` 写入），与 Kafka 通道结构一致；`common/mqttx` 的 `Publish` 不改写任何报文，ASDU 推送走的就是这条路径。
- 其他业务报文如需跨 MQTT 续接 trace，由发送方显式调用 `mqttx.PublishWithTrace`，报文会被包成 `{"headers":...,"otel_payload":<原始 payload>}` 信封（业务字节原样嵌套）；这是独立于 ASDU 契约的传输层封装，mqttx 消费侧会自动解封并把原始字节交给 handler。
- gRPC `PushChunkAsdu` 的 `streamevent.MsgBody` 同样包含 `traceId` 和 `headers` 字段。
- 批量转发（`PushAsduChunkBytes` 合并多条 ASDU）时，批级转发 span 独立，不继承任何单条消息的 trace；逐条链路靠每条消息自己的 `headers` 续接。
- 无有效 span context 时（如手动重发），`traceId` 和 `headers` 均缺省。
- 消费端应把 `headers` 视为传输头，不应落入业务元数据；跨服务续接请以消息体为准，不要依赖 broker header。

> **注意**: handler 入口会把业务 `stationId` 写入普通 `context.Context`，供点位映射查询使用；它不属于 trace transport 字段。JSON payload 的 `metaData` 只来自 `IecServerConfig[].MetaData` 配置，配置含 `stationId` 时才会出现在 `metaData.stationId`。`traceId` 只用于链路观测，不要拿它做业务主键。

### 1.3 PointMapping 结构

PointMapping 来自 `device_point_mapping` 表，用于设备识别、动态 MQTT Topic 生成和业务侧点位归类。

```json
{
  "deviceId": "device_123",
  "deviceName": "测试设备",
  "tdTableType": "yx,yc",
  "ext1": "alarm",
  "ext2": "",
  "ext3": "",
  "ext4": "",
  "ext5": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `deviceId` | string | 设备唯一标识。 |
| `deviceName` | string | 设备名称。 |
| `tdTableType` | string | TDengine 表类型，可用逗号分隔，如 `yx,yc`。 |
| `ext1` 至 `ext5` | string | 扩展字段，用于 Topic 拆分和业务透传。 |

扩展字段常见用途：

- 业务类型，如 `alarm`、`normal`、`control`。
- 设备类型，如 `switch`、`sensor`、`meter`。
- 区域或功能维度，如 `area1`、`power`、`communication`。

Topic 模板示例：

```text
{{.Pm.DeviceId}}/{{.Pm.Ext1}}/{{.Asdu}}
```

生成结果示例：

```text
device_123/alarm/M_SP_NA_1
```

### 1.4 设备点位映射表

`device_point_mapping` 是点位映射、弱校验推送和动态 Topic 生成的配置来源。

使用内嵌数据库（SQLite 或 PostgreSQL），`id` 为去杠 UUID 字符串主键。

```sql
CREATE TABLE IF NOT EXISTS device_point_mapping (
    id VARCHAR(64) PRIMARY KEY,
    create_time TIMESTAMP NOT NULL,
    update_time TIMESTAMP NOT NULL,
    delete_time TIMESTAMP NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0,

    create_user VARCHAR(64) DEFAULT '',
    update_user VARCHAR(64) DEFAULT '',
    dept_code VARCHAR(64) DEFAULT '',

    tag_station VARCHAR(64) NOT NULL DEFAULT '',
    coa INTEGER NOT NULL DEFAULT 0,
    ioa INTEGER NOT NULL DEFAULT 0,
    device_id VARCHAR(64) NOT NULL DEFAULT '',
    device_name VARCHAR(128) NOT NULL DEFAULT '',
    td_table_type VARCHAR(255) DEFAULT '',
    enable_push INTEGER NOT NULL DEFAULT 1,
    enable_raw_insert INTEGER NOT NULL DEFAULT 1,
    description VARCHAR(256) DEFAULT '',

    ext_1 VARCHAR(64) DEFAULT '',
    ext_2 VARCHAR(64) DEFAULT '',
    ext_3 VARCHAR(64) DEFAULT '',
    ext_4 VARCHAR(64) DEFAULT '',
    ext_5 VARCHAR(64) DEFAULT '',

    UNIQUE(tag_station, coa, ioa)
);
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 去杠 UUID 字符串主键。 |
| `create_time` / `update_time` | timestamp | 创建/更新时间。 |
| `delete_time` / `is_deleted` | timestamp / int | 旧系统兼容软删除字段，查询只返回 `is_deleted=0` 的记录。 |
| `create_user` / `update_user` / `dept_code` | string | 旧系统审计与机构字段。 |
| `tag_station` | string | 站点标识。默认由 `host` 和 `port` 生成，也可通过 `metaData.stationId` 覆盖。消息推送时按此字段匹配点位映射。 |
| `coa` | int | IEC 104 公共地址。 |
| `ioa` | int | IEC 104 信息对象地址。 |
| `device_id` | string | 映射到 `pm.deviceId`。 |
| `device_name` | string | 映射到 `pm.deviceName`。 |
| `td_table_type` | string | 映射到 `pm.tdTableType`。 |
| `enable_push` | int | 是否允许推送，`0` 为不推送，`1` 为推送。 |
| `enable_raw_insert` | int | 是否允许写入原始数据，`0` 为不写入，`1` 为写入。 |
| `description` | string | 点位描述信息。 |
| `ext_1` 至 `ext_5` | string | 映射到 `pm.ext1` 至 `pm.ext5`。 |

唯一索引为 `UNIQUE(tag_station, coa, ioa)`，同一个站点、公共地址、信息对象地址只能绑定一条映射。

### 1.5 三条通道的字段映射

同一条 ASDU 在 Kafka、MQTT、gRPC 三条通道上承载的是同一份 JSON，区别只在承载方式：

| 通道 | 承载方式 |
| --- | --- |
| Kafka | 整篇 JSON 作为消息 value，`body`、`metaData` 是 JSON 对象。 |
| MQTT | 整篇 JSON 作为 payload，`body`、`metaData` 是 JSON 对象。 |
| gRPC | `streamevent.MsgBody`；`body` 落入 `bodyRaw`、`metaData` 落入 `metaDataRaw`，两者均为 **JSON 文本字符串**。 |

`bodyRaw` 中的文本与第 2 节 Body 结构体一一对应，消费方按需二选一解析：

- 转通用结构：`json.Unmarshal([]byte(msg.BodyRaw), &m)`，后续按 `typeId` 自行分支。
- 转强类型：按第 2 节的 `dataType` / `typeId` 选择 `facade/streamevent/streamevent` 包中同名的 message，再 `protojson.Unmarshal([]byte(msg.BodyRaw), pb)`。

`metaDataRaw` 的键由 `IecServerConfig[].MetaData` 配置决定，没有固定结构，只能转 map。

整篇报文层面，Kafka/MQTT 可直接反序列化为 `common/iec104/types.MsgBody` 或任意 `map[string]any`，gRPC 已是 `streamevent.MsgBody`；两者除 `body` → `bodyRaw`、`metaData` → `metaDataRaw` 这一处形态差异外，其余字段一一对应。因此**同一份代码无法原样解析两条通道的完整报文**，只有 `body` 部分可以共用解析逻辑。

两条使用约束：

- `protojson` 默认拒绝未知字段。`body` 新增字段时必须同步更新 `facade/streamevent/streamevent.proto` 的信息体 message，否则强类型解析会直接报错；消费方如需容忍少量新增字段，需显式设置 `protojson.UnmarshalOptions{DiscardUnknown: true}`。
- `protojson.Marshal` 默认省略零值（`value=false`、`qds=0`、`time=""` 会消失），因此 PB 结构只用于解析入参，不要用它回写出与 MQTT、Kafka 等价的 `body`。

上述同步关系由 `facade/streamevent/internal/logic/msgbody_contract_test.go` 校验：`types` 的 JSON 标签、`streamevent.proto` 的 `json_name`、本文档第 2 节的结构体名单与第 3 节的字段表必须一致，任一处漏改测试都会失败。

## 2. ASDU 类型映射表

下表列出 ieccaller 会解析并推送给下游的监视方向 ASDU。控制方向命令和回执见[控制命令文档](./iec104-command.md)。

| DataType | TypeId | ASDU | Body 结构体 | 说明 |
| --- | --- | --- | --- | --- |
| 0 | 1 | M_SP_NA_1 | `SinglePointInfo` | 单点遥信，不带时标。 |
| 0 | 2 | M_SP_TA_1 | `SinglePointInfo` | 单点遥信，带 CP24Time2a 时标。 |
| 0 | 30 | M_SP_TB_1 | `SinglePointInfo` | 单点遥信，带 CP56Time2a 时标。 |
| 1 | 3 | M_DP_NA_1 | `DoublePointInfo` | 双点遥信，不带时标。 |
| 1 | 4 | M_DP_TA_1 | `DoublePointInfo` | 双点遥信，带 CP24Time2a 时标。 |
| 1 | 31 | M_DP_TB_1 | `DoublePointInfo` | 双点遥信，带 CP56Time2a 时标。 |
| 2 | 11 | M_ME_NB_1 | `MeasuredValueScaledInfo` | 标度化遥测值，不带时标。 |
| 2 | 12 | M_ME_TB_1 | `MeasuredValueScaledInfo` | 标度化遥测值，带 CP24Time2a 时标。 |
| 2 | 35 | M_ME_TE_1 | `MeasuredValueScaledInfo` | 标度化遥测值，带 CP56Time2a 时标。 |
| 3 | 9 | M_ME_NA_1 | `MeasuredValueNormalInfo` | 归一化遥测值，不带时标。 |
| 3 | 10 | M_ME_TA_1 | `MeasuredValueNormalInfo` | 归一化遥测值，带 CP24Time2a 时标。 |
| 3 | 21 | M_ME_ND_1 | `MeasuredValueNormalInfo` | 归一化遥测值，不带品质描述。 |
| 3 | 34 | M_ME_TD_1 | `MeasuredValueNormalInfo` | 归一化遥测值，带 CP56Time2a 时标。 |
| 4 | 5 | M_ST_NA_1 | `StepPositionInfo` | 步位置信息，不带时标。 |
| 4 | 6 | M_ST_TA_1 | `StepPositionInfo` | 步位置信息，带 CP24Time2a 时标。 |
| 4 | 32 | M_ST_TB_1 | `StepPositionInfo` | 步位置信息，带 CP56Time2a 时标。 |
| 5 | 7 | M_BO_NA_1 | `BitString32Info` | 32 位比特串，不带时标。 |
| 5 | 8 | M_BO_TA_1 | `BitString32Info` | 32 位比特串，带 CP24Time2a 时标。 |
| 5 | 33 | M_BO_TB_1 | `BitString32Info` | 32 位比特串，带 CP56Time2a 时标。 |
| 6 | 13 | M_ME_NC_1 | `MeasuredValueFloatInfo` | 短浮点遥测值，不带时标。 |
| 6 | 14 | M_ME_TC_1 | `MeasuredValueFloatInfo` | 短浮点遥测值，带 CP24Time2a 时标。 |
| 6 | 36 | M_ME_TF_1 | `MeasuredValueFloatInfo` | 短浮点遥测值，带 CP56Time2a 时标。 |
| 7 | 15 | M_IT_NA_1 | `BinaryCounterReadingInfo` | 累计量，不带时标。 |
| 7 | 16 | M_IT_TA_1 | `BinaryCounterReadingInfo` | 累计量，带 CP24Time2a 时标。 |
| 7 | 37 | M_IT_TB_1 | `BinaryCounterReadingInfo` | 累计量，带 CP56Time2a 时标。 |
| 8 | 17 | M_EP_TA_1 | `EventOfProtectionEquipmentInfo` | 继电保护事件，带 CP16Time2a 时标。 |
| 8 | 38 | M_EP_TD_1 | `EventOfProtectionEquipmentInfo` | 继电保护事件，带 CP56Time2a 时标。 |
| 9 | 18 | M_EP_TB_1 | `PackedStartEventsOfProtectionEquipmentInfo` | 继电保护成组启动事件，带 CP16Time2a 时标。 |
| 9 | 39 | M_EP_TE_1 | `PackedStartEventsOfProtectionEquipmentInfo` | 继电保护成组启动事件，带 CP56Time2a 时标。 |
| 10 | 19 | M_EP_TC_1 | `PackedOutputCircuitInfoInfo` | 继电保护成组输出电路信息，带 CP16Time2a 时标。 |
| 10 | 40 | M_EP_TF_1 | `PackedOutputCircuitInfoInfo` | 继电保护成组输出电路信息，带 CP56Time2a 时标。 |
| 11 | 20 | M_PS_NA_1 | `PackedSinglePointWithSCDInfo` | 带变位检出的成组单点信息。 |
| 19 | 70 | M_EI_NA_1 | 不推送 | 初始化结束，仅记录日志。 |
| 20 | 其他 | UNKNOWN | 不推送 | 未识别 ASDU，仅记录日志。 |

> Body 结构体名与 `facade/streamevent/streamevent.proto` 的同名 message 对应，可据此前置生成强类型解析代码；唯一例外是 `PackedOutputCircuitInfoInfo`，其对应的 gRPC message 为 `PackedOutputCircuitInfo`，JSON 字段一致。

## 3. 信息体结构详解

本节字段名与 `common/iec104/types/types.go` 的 JSON 标签保持一致，同时与 `facade/streamevent/streamevent.proto` 同名 message 的 `json_name` 一致。`qds`、`qdp`、`scd`、`oci` 的位含义见[附录与消费指南](./iec104-reference.md)。

### 3.1 单点信息 `SinglePointInfo`

适用 ASDU：`M_SP_NA_1`、`M_SP_TA_1`、`M_SP_TB_1`。

```json
{
  "ioa": 2001,
  "value": true,
  "qds": 160,
  "qdsDesc": "QDS(10100000)[Substituted|Invalid]",
  "ov": false,
  "bl": false,
  "sb": true,
  "nt": false,
  "iv": true,
  "time": "2026-06-05 14:30:00.000000"
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址，十进制显示。 |
| `value` | bool | `true` 表示合或动作，`false` 表示分或未动作。 |
| `qds` | byte | 品质描述字。 |
| `qdsDesc` | string | 品质描述字符串。 |
| `ov` | bool | 溢出标志。 |
| `bl` | bool | 闭锁标志。 |
| `sb` | bool | 取代标志。 |
| `nt` | bool | 非当前值标志。 |
| `iv` | bool | 无效标志。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.2 双点信息 `DoublePointInfo`

适用 ASDU：`M_DP_NA_1`、`M_DP_TA_1`、`M_DP_TB_1`。

```json
{
  "ioa": 2002,
  "value": 2,
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value` | byte | 双点状态，`0` 为中间或不确定，`1` 为开，`2` 为合，`3` 为不确定。 |
| `qds` | byte | 品质描述字。 |
| `qdsDesc` | string | 品质描述字符串。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.3 步位置信息 `StepPositionInfo`

适用 ASDU：`M_ST_NA_1`、`M_ST_TA_1`、`M_ST_TB_1`。

```json
{
  "ioa": 3001,
  "value": {
    "val": 63,
    "hasTransient": false
  },
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value.val` | int | 步位置值，范围为 `-64` 至 `63`。 |
| `value.hasTransient` | bool | `true` 表示设备处于瞬变状态。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.4 归一化遥测值 `MeasuredValueNormalInfo`

适用 ASDU：`M_ME_NA_1`、`M_ME_TA_1`、`M_ME_TD_1`、`M_ME_ND_1`。

```json
{
  "ioa": 4001,
  "value": 16384,
  "nva": 0.5,
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value` | int16 | 原始归一化值，范围为 `-32768` 至 `32767`。 |
| `nva` | float32 | 换算后的归一化浮点值，代码按 `value / 32768` 转换。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。`M_ME_ND_1` 不带品质描述时由库返回默认值。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.5 标度化遥测值 `MeasuredValueScaledInfo`

适用 ASDU：`M_ME_NB_1`、`M_ME_TB_1`、`M_ME_TE_1`。

```json
{
  "ioa": 4002,
  "value": 500,
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value` | int16 | 标度化值。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.6 比特位串信息 `BitString32Info`

适用 ASDU：`M_BO_NA_1`、`M_BO_TA_1`、`M_BO_TB_1`。

```json
{
  "ioa": 4003,
  "value": 220,
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value` | uint32 | 32 位比特串，每个比特位可表示一个状态。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.7 短浮点遥测值 `MeasuredValueFloatInfo`

适用 ASDU：`M_ME_NC_1`、`M_ME_TC_1`、`M_ME_TF_1`。

```json
{
  "ioa": 4004,
  "value": 220.5,
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value` | float32 | IEEE 754 短浮点数，通常直接表示工程值。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.8 累计量 `BinaryCounterReadingInfo`

适用 ASDU：`M_IT_NA_1`、`M_IT_TA_1`、`M_IT_TB_1`。

```json
{
  "ioa": 5001,
  "value": {
    "counterReading": 1000,
    "seqNumber": 5,
    "hasCarry": false,
    "isAdjusted": false,
    "isInvalid": false
  },
  "time": ""
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `value.counterReading` | int32 | 计数器读数。 |
| `value.seqNumber` | byte | 顺序号，通常为 0 至 31。 |
| `value.hasCarry` | bool | `true` 表示计数器进位或溢出。 |
| `value.isAdjusted` | bool | `true` 表示计数量被人工调整。 |
| `value.isInvalid` | bool | `true` 表示累计量无效。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

### 3.9 继电保护事件 `EventOfProtectionEquipmentInfo`

适用 ASDU：`M_EP_TA_1`、`M_EP_TD_1`。

```json
{
  "ioa": 6001,
  "event": 1,
  "qdp": 145,
  "qdpDesc": "QDP(10010001)[Blocked|Invalid]",
  "ei": false,
  "bl": true,
  "sb": false,
  "nt": false,
  "iv": true,
  "msec": 500,
  "time": "2026-06-05 14:30:00.000000"
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `event` | byte | 事件状态，见[附录 B](./iec104-reference.md#附录-b单点和双点状态值)。 |
| `qdp` | byte | 保护事件品质描述字。 |
| `qdpDesc` | string | 保护事件品质描述字符串。 |
| `ei`、`bl`、`sb`、`nt`、`iv` | bool | QDP 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `msec` | uint16 | 事件经过时间，单位毫秒。 |
| `time` | string | 信息体时标。 |

### 3.10 继电保护成组启动事件 `PackedStartEventsOfProtectionEquipmentInfo`

适用 ASDU：`M_EP_TB_1`、`M_EP_TE_1`。

```json
{
  "ioa": 6002,
  "event": 5,
  "qdp": 0,
  "qdpDesc": "QDP(00000000)[]",
  "ei": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "msec": 120,
  "time": "2026-06-05 14:30:00.000000"
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `event` | byte | 成组启动事件位串，按设备点表解释。 |
| `qdp`、`qdpDesc` | byte、string | 保护事件品质描述。 |
| `ei`、`bl`、`sb`、`nt`、`iv` | bool | QDP 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `msec` | uint16 | 事件经过时间，单位毫秒。 |
| `time` | string | 信息体时标。 |

### 3.11 继电保护成组输出电路信息 `PackedOutputCircuitInfoInfo`

适用 ASDU：`M_EP_TC_1`、`M_EP_TF_1`。

```json
{
  "ioa": 6003,
  "oci": 10,
  "gc": false,
  "cl1": true,
  "cl2": false,
  "cl3": true,
  "qdp": 0,
  "qdpDesc": "QDP(00000000)[]",
  "ei": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false,
  "msec": 120,
  "time": "2026-06-05 14:30:00.000000"
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `oci` | byte | 输出电路信息位串，见[附录 D](./iec104-reference.md#附录-d输出电路信息)。 |
| `gc` | bool | 总命令输出至输出电路。 |
| `cl1` | bool | A 相保护命令输出至输出电路。 |
| `cl2` | bool | B 相保护命令输出至输出电路。 |
| `cl3` | bool | C 相保护命令输出至输出电路。 |
| `qdp`、`qdpDesc` | byte、string | 保护事件品质描述。 |
| `ei`、`bl`、`sb`、`nt`、`iv` | bool | QDP 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `msec` | uint16 | 事件经过时间，单位毫秒。 |
| `time` | string | 信息体时标。 |

### 3.12 带变位检出的成组单点信息 `PackedSinglePointWithSCDInfo`

适用 ASDU：`M_PS_NA_1`。

```json
{
  "ioa": 7001,
  "scd": 65295,
  "stn": "1111111100001111",
  "cdn": "0000000000000000",
  "qds": 0,
  "qdsDesc": "QDS(00000000)[]",
  "ov": false,
  "bl": false,
  "sb": false,
  "nt": false,
  "iv": false
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ioa` | uint | 信息对象地址。 |
| `scd` | uint32 | 状态和状态变位检出，见[附录 C](./iec104-reference.md#附录-c状态变位检出)。 |
| `stn` | string | `scd` 低 16 位的二进制字符串，表示当前状态。 |
| `cdn` | string | `scd` 高 16 位的二进制字符串，表示变位检出。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |

## 相关文档

- 品质描述、状态值、公共地址等附录：[附录与数据消费参考](./iec104-reference.md)
- 采集侧控制命令：[控制命令](./iec104-command.md)
