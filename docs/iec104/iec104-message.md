# IEC 104 消息对接文档

本文档定义 ieccaller 推送的 IEC 60870-5-104 消息格式规范，供下游消费者通过 Kafka、MQTT、gRPC 对接使用。

平台架构、服务组件、配置管理、部署等内容参见：[IEC 104 数采平台](./iec104.md)。

控制命令接口参见：[IEC 104 控制命令文档](./iec104-command.md)。

## 1. 消息格式规范

### 1.1 基础协议

- **传输协议**：IEC 60870-5-104
- **传输载体**：Kafka Topic、MQTT Topic、gRPC 流式事件（`StreamEvent.ReceiveChunkAsdu`）
- **数据格式**：JSON
- **编码格式**：UTF-8
- **时间格式**：`YYYY-MM-DD HH:mm:ss.SSSSSS`，UTC+8 时区

### 1.2 消息结构

```json
{
  "msgId": "消息id",
  "station": "330KV",
  "linkKey": "330kv-link-1",
  "linkId": "h1h52i5nxbw9yhfa3m90",
  "pointId": "h1h52i5nxbw9yhfa3m90_1001_2001",
  "host": "127.0.0.1",
  "port": 2404,
  "asdu": "M_SP_NA_1",
  "asduTypeId": 1,
  "pointType": 1,
  "coa": 1001,
  "cot": 3,
  "body": {
    "ioa": 2001,
    "value": true,
    "qds": 0,
    "qdsDesc": "QDS(00000000)[QDSGood]",
    "ov": false,
    "bl": false,
    "sb": false,
    "nt": false,
    "iv": false,
    "time": ""
  },
  "time": "2026-06-05 14:30:00.000000",
  "metaData": {
    "deviceSn": "SN-2026-0001",
    "appId": "iec104"
  },
  "pm": {
    "deviceId": "device_123",
    "deviceName": "测试设备",
    "pointName": "1号主变温度",
    "businessType": "alarm",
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
| `station` | string | 业务站点标识，必填，来自 `IecServerConfig[].Station`；会渲染进 MQTT topic，须为 1~64 字节合法 UTF-8，不能包含空白、`/`、`+`、`#`、`{`、`}` 及控制字符。 |
| `linkKey` | string | 链路业务键，来自 `IecServerConfig[].LinkKey`；稳定身份锚点，host/port 变更时保持不变。 |
| `linkId` | string | 链路技术标识，`h + base36(link_key)`，由采集侧根据 link_key 计算。 |
| `pointId` | string | 点位全局唯一标识，格式 `<linkId>_<coa>_<ioa>`（明文十进制）。 |
| `host` | string | IEC 104 从站 IP 或域名。 |
| `port` | int | IEC 104 从站端口。 |
| `asdu` | string | 104 类型英文名，例如 `M_SP_NA_1`。 |
| `asduTypeId` | int | 104 类型标识符，例如 `1`。完整映射见[第 2 节](#2-asdu-类型映射表)。 |
| `pointType` | int | 业务汇总分类编号（从 1 开始，0 保留为未指定），例如 `1`。 |
| `coa` | uint | 公共地址，有效范围 1 至 65535；0 为无效公共地址会被拒绝，65535 通常用作全局地址。 |
| `cot` | int | 传送原因（COT），直接取自 ASDU 报文，不做名称映射；`3`=突发/自发（真实变化），`20`=响应站召唤（总召唤快照）。 |
| `body` | object | 信息体对象，结构随 `asduTypeId` 变化。完整结构见[第 3 节](#3-信息体结构详解)。 |
| `time` | string | ieccaller 推送时间，由服务端写入。 |
| `metaData` | object | 应用级元数据，键名由 `IecServerConfig[].MetaData` 自定义（示例 `deptCode`）；仅透传，不参与点位唯一键。 |
| `pm` | object | 点位映射信息，包含 `deviceId`、`deviceName`、`pointName`、`businessType`、`ext1`~`ext5`；未配置映射或映射禁用时可能缺省。 |

> 业务侧如需中文类型名，调用 `IecCaller.ListTypeCh` 一次拉取全量 `asduTypeId/asdu/asduTypeCh/pointType/pointTypeName/pointTypeCh` 并缓存；消息体本身不携带中文名，避免每条报文增加 20~40 字节。需要 pointType 维度本身的下拉/多选枚举时，调用 `IecCaller.ListPointTypeCh`，其 `pointType` 编号与消息体、iecscope 查询参数同一套，可直接回传。需要 COT 中英文名时调用 `IecCaller.ListCotCh`，按消息体 `cot` 编码翻译。

`body.time` 与 `time` 含义不同：

- `time` 是消息推送时间，所有成功推送的消息都有值。
- `body.time` 是 IEC 104 信息体携带的时标。对应不带时标的 ASDU 时，该字段为空字符串。

> **落库校验**：`iecstash` 与 `streamevent` 在写入时序库前只做类型与链路标识校验，不通过则整条丢弃并计入 `ignored`，不影响同批其它报文。`iecstash` 在 Kafka 消费入口也会先做类型字段合法性校验，非法报文直接丢弃并打印 error 日志，不再写入 gRPC / 时序库落点队列。
>
> - `asduTypeId` 必须是已建模的监视方向类型（1~21、30~41）；控制方向（45~64、100~107）与未识别类型不落库。
> - `pointType` 必须与 `asduTypeId` 的推导值一致（例如 `M_SP_NA_1` 为 1、`M_ME_NC_1` 为 7）；0 表示未指定，不能作为有效报文分类。
> - `asdu` 英文名必须与 `asduTypeId` 对应（未知类型除外），不一致整条丢弃。
> - `station` 必填，最大 64 字节；只作为 `tag_station`，不参与唯一键。
> - `cot` 直接取自报文并落 TDengine `cot` 普通列，不做名称映射；告警侧通常只处理 `cot=3`（突发/自发），忽略 `cot=20`（响应站召唤）的总召唤快照。
> - `host` 必填，最大 64 字节；`port` 必须在 1~65535。
> - `linkId` 由 `link_key` 派生；消息若同时携带 `linkKey`，会校验 `linkId == h + base36(linkKey)`，不一致时整条丢弃。
> - `pointId` 由 `linkId + coa + ioa` 重新计算校验；消息携带值与计算值不一致时整条丢弃。
>
> 闸门位于每批每条的写入热路径上，因此不做 `msgId` 格式、字段宽度、时间格式等逐字节校验；
> 这些字段由上游按约定生成，异常时由 TDengine 拒绝并按批记录错误日志。

### 1.2.1 链路追踪

每条 ASDU 消息 JSON 顶层只携带 `traceId`：

| 字段 | 类型 | 说明 |
|------|------|------|
| `traceId` | string | 消息对应的 OTel trace ID，同一帧拆分的多条消息共享，用于日志关联。 |

```json
{
  "msgId": "消息id",
  "station": "330KV",
  "linkKey": "330kv-link-1",
  "linkId": "h1h52i5nxbw9yhfa3m90",
  "pointId": "h1h52i5nxbw9yhfa3m90_1001_2001",
  "host": "127.0.0.1",
  "port": 2404,
  "asdu": "M_SP_NA_1",
  "asduTypeId": 1,
  "pointType": 1,
  "coa": 1001,
  "cot": 3,
  "body": { "ioa": 2001, "value": true },
  "time": "2026-06-05 14:30:00.000000",
  "metaData": {},
  "traceId": "4bf92f3577b34da6a3ce929d0e0e4736"
}
```

- `traceId` 只用于链路观测和日志关联，不要拿它做业务主键，也不要用它恢复 W3C 传播上下文。
- Kafka 通道在 record headers 中携带 `traceparent`（Kafka 原生 header 机制）；该 header 只在本次 broker 投递内有效，bridge 类服务转发时只透传 payload。
- gRPC 通道通过 gRPC metadata 传播 trace（`grpcx` 拦截器）；ASDU 推送只保留 `traceId`。
- MQTT 通道不携带 W3C 传播头，只保留 `traceId`；如需完整的 MQTT 链路追踪，请使用独立的 `mqttx.PublishWithTrace` 信封，不要把 trace 字段写回 ASDU 业务 JSON。
- 批量转发（`Sink.Grpc.ChunkBytes` 合并多条 ASDU）时，批级转发 span 独立，不继承任何单条消息的 trace。
- 无有效 span context 时（如手动重发），`traceId` 缺省。

> **注意**: handler 入口会把 `station`、`linkId` 写入普通 `context.Context`，仅用于日志关联；点位映射查询使用消息里的 `pointId`，不依赖 context。JSON payload 的 `metaData` 只来自 `IecServerConfig[].MetaData` 配置，键名由配置自定义（示例 `deptCode`），仅透传，不再覆盖顶层 `station`。`traceId` 只用于链路观测，不要拿它做业务主键。

### 1.3 PointMapping 结构

PointMapping 来自点位映射表 `iec_device_point_mapping`（`deviceName` 关联设备表 `iec_device`），用于设备识别、动态 MQTT Topic 生成和业务侧点位归类。`pointName` 直接取映射表的 `point_name`，不参与点位唯一键，也不落时序库；未配置映射或尚未维护时为空字符串。点位名称修改后，后续推送的 `pm.pointName` 与查询接口展示会使用最新值，历史消息和时序库数据不被改写。

```json
{
  "deviceId": "device_123",
  "deviceName": "测试设备",
  "pointName": "1号主变温度",
  "businessType": "alarm",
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
| `pointName` | string | 点位名称，来自映射表 `point_name`；未维护时为空字符串。 |
| `businessType` | string | 业务类型编码，来自 `iec_business_type.code`；未配置时为 `__unassigned__`。 |
| `ext1` 至 `ext5` | string | 扩展字段，用于 Topic 拆分和业务透传。 |

PointMapping 只描述设备身份和业务扩展，不包含任何存储引擎相关的表名或表类型；点位数据落到哪种时序库、哪张表，由消费方自行决定。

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

`iec_device_point_mapping` 是点位映射、弱校验推送和动态 Topic 生成的配置来源。ieccaller 命中映射后会把结果写入消息的 `pm` 字段；streamevent 不再读取该表，落库时直接使用消息里的 `pm`。

表结构由公共 GORM 模型 `model/iec_device_point_mapping.go` 通过 AutoMigrate 创建，不再单独维护 DDL；`id` 为去杠 UUID 字符串主键。业务类型字典见 `model/iec_business_type.go`。字段含义如下。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 去杠 UUID 字符串主键。 |
| `create_time` / `update_time` | timestamp | 创建/更新时间。 |
| `delete_time` / `is_deleted` | timestamp / int | 旧系统兼容软删除字段，查询只返回 `is_deleted=0` 的记录。 |
| `create_user` / `update_user` / `dept_code` | string | 审计与机构字段。创建/更新时 `create_user`、`update_user` 由服务端从 gRPC metadata 身份自动写入（`user-id`，开放平台经 opengtw/openapi 调用时为 `app-id`），删除时写入 `update_user`；`dept_code` 由调用方传入。 |
| `station` | string | 业务站点标识，必填非空，仅用于筛选/展示，不参与唯一键；会渲染进 MQTT topic，1~64 字节且不能包含空白、`/`、`+`、`#`、`{`、`}` 及控制字符，启动配置与维护接口均强校验。 |
| `link_key` | string | 链路业务键，必填非空，用户手动维护的稳定身份锚点；首次收到该点位 ASDU 时由采集侧从首条 ASDU 的 `linkKey` 补建映射。 |
| `link_id` | string | 链路技术标识，必填，`h + base36(link_key)`；由 `link_key` 派生，不再由 host/port 计算。 |
| `point_id` | string | 点位全局唯一标识，格式 `<linkId>_<coa>_<ioa>`；由地址自动推导，必填非空（NOT NULL）。 |
| `binding_hash` | string | 点位语义绑定指纹：`b + 50 位 base36(sha256(point_id \x1f device_id \x1f business_type))`，固定 51 字符；创建与更新映射（含批量绑定/解绑）时由 `common/iec104/util.BindingHash` 自动重算，用于绑定台账与时序库子表路由（子表名 `<前缀>_<point_id>_<binding_hash>`、TAG `tag_binding_hash` 同源）。`point_name`、`enable_push` 等变化不影响指纹。 |
| `coa` | int | IEC 104 公共地址。 |
| `ioa` | int | IEC 104 信息对象地址。 |
| `device_id` | string | 映射到 `pm.deviceId`，同时落 TDengine `tag_device_id`；未配置时统一补为 `__unassigned__`。非保留值须为 1~64 字节合法 UTF-8，不能包含空白、`/`、`+`、`#`、`{`、`}` 及控制字符；入站消费侧遇到非法 `pm.deviceId` 会回落 `__unassigned__`。 |
| `point_name` | string | 点位名称，映射到 `pm.pointName`；由点位维护接口维护，仅存关系库，不落时序库；最长 128 字符；iecscope `ListPoints` 的 `keyword` 会同时匹配该字段，记录与统计接口按 `point_id` 实时回填。未配置时为空字符串。 |
| `business_type` | string | 业务类型编码，关联 `iec_business_type.code`，映射到 `pm.businessType` 与 TDengine `tag_business_type`；未配置时统一补为 `__unassigned__`。 |
| `point_type` | int | 点位类型，与消息体 `pointType` 同一套编号；首次收到 ASDU 自动创建映射时留存当前类型；历史记录为 `0` 时推送会用当前合法类型幂等回填；已记录非 `0` 且与后续推送类型不匹配时，跳过推送并打印 error 日志。 |
| `enable_push` | int | 是否允许推送，`0` 为不推送，`1` 为推送；推送出去的数据统一由 streamevent 写入 TDengine。 |
| `description` | string | 点位描述信息。 |
| `ext_1` 至 `ext_5` | string | 映射到 `pm.ext1` 至 `pm.ext5`。 |

唯一索引为 `UNIQUE(link_id, coa, ioa)`，并保留 `UNIQUE(point_id)` 与 `UNIQUE(binding_hash)`；同一条链路、公共地址、信息对象地址只能绑定一条映射。
`device_id` 不唯一，允许多个 `point_id`（可以来自不同链路）归到同一个设备。

业务侧维护 `link_key`（或显式 `link_id`）/ `coa` / `ioa` / `device_id` / `point_name` / `business_type`，`link_id` 与 `point_id` 由应用自动推导；`station` / `link_key` / `link_id` / `point_id` 为必填非空字段。从站 `host` / `port` 已移至独立链路表 `iec_link`（由 `ieccaller` 按 `IecServerConfig` 自动同步，以 `link_id` 唯一标识、`link_key` 为业务键），点位映射表不再保存 `host`/`port`，也不参与标识计算。首次收到某点位监视方向 ASDU 且 `AutoCreatePoint=true` 时，ieccaller 会补建一条 `enable_push=1` 的映射（初始化后可直接推送，后续可人工关闭），`device_id` / `business_type` 默认补为 `__unassigned__`、`point_name` 为空，并将当前 ASDU 的 `pointType` 写入 `point_type`；已存在行不会被覆盖。关闭 `AutoCreatePoint`（默认 true）或控制/系统类 ASDU（如总召唤、对时）不会自动建点。推送前会先校验当前 ASDU 的 `pointType` 必须合法（监视方向且与 `asduTypeId` 推导值一致）；已存在点位若 `point_type=0` 会幂等回填为当前类型后继续推送，非 `0` 且与当前 `pointType` 不一致则忽略本次推送并打印 error 日志。

设备名称、设备类型与机构维护在独立表 `iec_device`，`(station, device_id)` 站点内唯一，`device_type` 为业务自定义自由文本（如一次设备、二次装置、在线监测装置、采集网关等）；映射表只保存 `device_id`，`pm.deviceName` 在读取映射时按 `(station, device_id)` 关联设备表获取，不落入时序库。点位名称维护在映射表 `point_name`，同样不落时序库：消息 `pm.pointName` 与 iecscope 查询结果都实时读取关系库当前值，改名不改写时序库历史列。业务类型维护在 `iec_business_type`，`code` 唯一，创建后不可改码或删除，只能启停。链路元数据维护在 `iec_link`，`link_id` / `link_key` 均唯一，`station` / `host` / `port` 统一在该表维护；`ieccaller` 启动时按 `IecServerConfig` 自动 upsert，点位创建与点表导入会校验链路存在且归属场站一致。

> **升级说明**：本版本不兼容旧表，`iec_device_point_mapping` 直接删除重建即可；旧表可改名为 `device_point_mapping_bak_<日期>` 留档。链路 `host`/`port` 已迁移到独立表 `iec_link`（开发/测试模式由 AutoMigrate 自动建表，`ieccaller` 启动时按 `IecServerConfig` 自动同步），点表台账与点位映射接口不再接收 `host`/`port`。若在既有映射表上直接升级，AutoMigrate 会自动补出 `point_name`、`point_type` 列，历史 `point_name` 为空字符串，`point_type` 为 `0`，旧 `host`/`port` 列不再被读写。非 Dev/Test 模式不会自动执行 AutoMigrate，需手工执行 `ALTER TABLE iec_device_point_mapping ADD COLUMN point_type INT NOT NULL DEFAULT 0`、`CREATE INDEX idx_iec_device_point_mapping_point_type ON iec_device_point_mapping (point_type)`，并按 `model/iec_link.go` 创建 `iec_link` 表。

### 1.5 三条通道的字段映射

同一条 ASDU 在 Kafka、MQTT、gRPC 三条通道上承载的是同一份 JSON，区别只在承载方式：

| 通道 | 承载方式 |
| --- | --- |
| Kafka | 整篇 JSON 作为消息 value，`body`、`metaData` 是 JSON 对象。 |
| MQTT | 整篇 JSON 作为 payload，`body`、`metaData` 是 JSON 对象。 |
| gRPC | 通过 `StreamEvent.ReceiveChunkAsdu` 接收 `repeated streamevent.MsgBody`；`body` 落入 `bodyRaw`、`metaData` 落入 `metaDataRaw`，两者均为 **JSON 文本字符串**。 |

`bodyRaw` 中的文本与第 2 节 Body 结构体一一对应，消费方按需二选一解析：

- 转通用结构：`json.Unmarshal([]byte(msg.BodyRaw), &m)`，后续按 `asduTypeId` 自行分支。
- 转强类型：按第 2 节的 `pointType` / `asduTypeId` 选择 `facade/streamevent/streamevent` 包中同名的 message，再 `protojson.Unmarshal([]byte(msg.BodyRaw), pb)`。

`metaDataRaw` 的键由 `IecServerConfig[].MetaData` 配置决定，没有固定结构，只能转 map。

整篇报文层面，Kafka/MQTT 可直接反序列化为 `common/iec104/types.MsgBody` 或任意 `map[string]any`，gRPC 已是 `streamevent.MsgBody`；两者除 `body` → `bodyRaw`、`metaData` → `metaDataRaw` 这一处形态差异外，其余字段一一对应。因此**同一份代码无法原样解析两条通道的完整报文**，只有 `body` 部分可以共用解析逻辑。

两条使用约束：

- `protojson` 默认拒绝未知字段。`body` 新增字段时必须同步更新 `facade/streamevent/streamevent.proto` 的信息体 message，否则强类型解析会直接报错；消费方如需容忍少量新增字段，需显式设置 `protojson.UnmarshalOptions{DiscardUnknown: true}`。
- `protojson.Marshal` 默认省略零值（`value=false`、`qds=0`、`time=""` 会消失），因此 PB 结构只用于解析入参，不要用它回写出与 MQTT、Kafka 等价的 `body`。

上述同步关系由 `facade/streamevent/internal/logic/msgbody_contract_test.go` 校验：`types` 的 JSON 标签、`streamevent.proto` 的 `json_name`、本文档第 2 节的结构体名单与第 3 节的字段表必须一致，任一处漏改测试都会失败。

## 2. ASDU 类型映射表

### 2.1 数据模型归类

104 点位数据有两个归类维度，消费方不要混用：

- **协议维度 `asduTypeId`**：决定 `body` 的 JSON 结构、时标形态和品质字类型，是解析分支的唯一依据。
- **业务维度 `pointType`**：把语义相同的 ASDU 合并成一个数据模型，是下游建表、告警和统计的归类依据。

`facade/streamevent/streamevent.proto` 中的 12 个信息体 message 据此归为 4 个数据模型族、6 种字段模板。

#### 2.1.1 数据模型族

| 模型族 | 值语义 | 信息体结构体 | pointType |
| --- | --- | --- | --- |
| 状态量 | 布尔或离散状态，按位表达开关、刀闸、档位 | SinglePointInfo、DoublePointInfo、StepPositionInfo、BitString32Info、PackedSinglePointWithSCDInfo | 1、2、5、6、12 |
| 模拟量 | 连续数值，带工程量纲 | MeasuredValueScaledInfo、MeasuredValueNormalInfo、MeasuredValueFloatInfo | 3、4、7 |
| 累计量 | 计数器读数，含顺序号、进位和人工调整标志 | BinaryCounterReadingInfo | 8 |
| 保护事件 | 保护动作事件码，含动作相对时间和输出电路 | EventOfProtectionEquipmentInfo、PackedStartEventsOfProtectionEquipmentInfo、PackedOutputCircuitInfo | 9、10、11 |

> 模型族只描述数据语义，不绑定存储引擎。落到哪种时序库、是否分表、表名如何生成，由消费方决定；`pointType=20`（初始化结束）和 `21`（未识别）不推送，没有信息体结构。

#### 2.1.2 字段模板

12 个结构体只有 6 种字段骨架，差异集中在值字段和品质字：

| 模板 | 字段骨架 | 信息体结构体 | 说明 |
| --- | --- | --- | --- |
| 标量 | ioa + value + qds/qdsDesc + ov/bl/sb/nt/iv + time | SinglePointInfo、DoublePointInfo、MeasuredValueScaledInfo、MeasuredValueFloatInfo、BitString32Info | value 依次为 bool、uint32、int32、float32、uint32；BitString32Info 额外给出 bsi 二进制串。 |
| 归一化 | 标量骨架 + nva | MeasuredValueNormalInfo | nva 为 value/32768 的派生值，两个字段同时给出。 |
| 嵌套值 | ioa + value{val,hasTransient} + qds 品质 + time | StepPositionInfo | value 是对象，不是标量。 |
| 计数器 | ioa + value{counterReading,seqNumber,hasCarry,isAdjusted,isInvalid} + time | BinaryCounterReadingInfo | 没有 qds，品质位在 value 内部。 |
| 事件 | ioa + event + qdp/qdpDesc + ei/bl/sb/nt/iv + msec + time | EventOfProtectionEquipmentInfo、PackedStartEventsOfProtectionEquipmentInfo | 用 QDP，没有 qds；msec 是动作相对时间。PackedStartEventsOfProtectionEquipmentInfo 额外把 event 展开为 gs/sl1/sl2/sl3/sie/srd/res1/res2。 |
| 成组 | ioa + 位掩码 + 展开位 + 品质 + time | PackedOutputCircuitInfo、PackedSinglePointWithSCDInfo | 输出电路把 oci 展开为 gc/cl1/cl2/cl3/res1/res2/res3/res4；成组单点给出 scd 与 st/cd，且没有 time。 |

#### 2.1.3 时标形态

时标只影响解析，不改变模型族。同一点位可能因上送方式不同（总召唤、突发、带时标上送）在多个 ASDU 之间切换。

| 时标 | 适用 ASDU | 信息体结构体 | time 字段 |
| --- | --- | --- | --- |
| 无时标 | 全部 `_NA_1`、`M_ME_ND_1`、`M_PS_NA_1` | 全部 | 空字符串。 |
| CP24Time2a | 全部 `_TA_1`、`M_ME_TB_1`、`M_ME_TE_1`、`M_EP_TA_1`、`M_EP_TB_1`、`M_EP_TC_1` | 对应模型族结构体 | 解码后的绝对时间。 |
| CP56Time2a | 全部 `_TB_1`、`M_ME_TD_1`、`M_ME_TF_1`、`M_EP_TD_1`、`M_EP_TE_1`、`M_EP_TF_1` | 对应模型族结构体 | 解码后的绝对时间。 |

保护事件另外携带 CP16Time2a 的 `msec`（动作相对时间），与时标 `time` 独立：`msec` 不能当绝对时间使用，也不能作为排序键。

#### 2.1.4 归类规则

1. 解析先按 `asduTypeId` 选结构体，再按 `pointType` 归类，不要用 `asdu` 字符串做分支。
2. 品质字按模型族处理：状态量和模拟量用 QDS（`ov/bl/sb/nt/iv`），保护事件用 QDP（`ei/bl/sb/nt/iv`），累计量的 `isInvalid`、`hasCarry`、`isAdjusted` 在 `value` 内部。
3. 位串类（`BitString32Info`、`PackedSinglePointWithSCDInfo`、`PackedOutputCircuitInfo`、`PackedStartEventsOfProtectionEquipmentInfo`；Body 结构体对应 `PackedOutputCircuitInfoInfo`）平台只做字段展开，不拆成多条消息；`BitString32Info` 已给出 `bsi`，`PackedSinglePointWithSCDInfo` 已给出 `st`/`cd`，`PackedOutputCircuitInfo` 已给出 `gc/cl1/cl2/cl3/res1/res2/res3/res4`，`PackedStartEventsOfProtectionEquipmentInfo` 已给出 `gs/sl1/sl2/sl3/sie/srd/res1/res2`，消费方直接读取展开字段即可，需要原始掩码时再用 `value`/`scd`/`oci`/`event`。
4. 中文名不进入消息体，业务侧调用 `ListTypeCh` 拉取全量映射后，按 `asduTypeId` 或 `pointType` 查表；类型下拉/多选直接用 `ListPointTypeCh` 的 pointType 维度枚举（含 monitoring 标记与 ASDU 覆盖数）。

### 2.2 类型明细

下表列出 ieccaller 会解析并推送给下游的监视方向 ASDU。控制方向命令和回执见[控制命令文档](./iec104-command.md)。

| PointType | AsduTypeId | ASDU | Body 结构体 | 说明 |
| --- | --- | --- | --- | --- |
| 1 | 1 | M_SP_NA_1 | `SinglePointInfo` | 单点遥信，不带时标。 |
| 1 | 2 | M_SP_TA_1 | `SinglePointInfo` | 单点遥信，带 CP24Time2a 时标。 |
| 1 | 30 | M_SP_TB_1 | `SinglePointInfo` | 单点遥信，带 CP56Time2a 时标。 |
| 2 | 3 | M_DP_NA_1 | `DoublePointInfo` | 双点遥信，不带时标。 |
| 2 | 4 | M_DP_TA_1 | `DoublePointInfo` | 双点遥信，带 CP24Time2a 时标。 |
| 2 | 31 | M_DP_TB_1 | `DoublePointInfo` | 双点遥信，带 CP56Time2a 时标。 |
| 3 | 11 | M_ME_NB_1 | `MeasuredValueScaledInfo` | 标度化遥测值，不带时标。 |
| 3 | 12 | M_ME_TB_1 | `MeasuredValueScaledInfo` | 标度化遥测值，带 CP24Time2a 时标。 |
| 3 | 35 | M_ME_TE_1 | `MeasuredValueScaledInfo` | 标度化遥测值，带 CP56Time2a 时标。 |
| 4 | 9 | M_ME_NA_1 | `MeasuredValueNormalInfo` | 归一化遥测值，不带时标。 |
| 4 | 10 | M_ME_TA_1 | `MeasuredValueNormalInfo` | 归一化遥测值，带 CP24Time2a 时标。 |
| 4 | 21 | M_ME_ND_1 | `MeasuredValueNormalInfo` | 归一化遥测值，不带品质描述。 |
| 4 | 34 | M_ME_TD_1 | `MeasuredValueNormalInfo` | 归一化遥测值，带 CP56Time2a 时标。 |
| 5 | 5 | M_ST_NA_1 | `StepPositionInfo` | 步位置信息，不带时标。 |
| 5 | 6 | M_ST_TA_1 | `StepPositionInfo` | 步位置信息，带 CP24Time2a 时标。 |
| 5 | 32 | M_ST_TB_1 | `StepPositionInfo` | 步位置信息，带 CP56Time2a 时标。 |
| 6 | 7 | M_BO_NA_1 | `BitString32Info` | 32 位比特串，不带时标。 |
| 6 | 8 | M_BO_TA_1 | `BitString32Info` | 32 位比特串，带 CP24Time2a 时标。 |
| 6 | 33 | M_BO_TB_1 | `BitString32Info` | 32 位比特串，带 CP56Time2a 时标。 |
| 7 | 13 | M_ME_NC_1 | `MeasuredValueFloatInfo` | 短浮点遥测值，不带时标。 |
| 7 | 14 | M_ME_TC_1 | `MeasuredValueFloatInfo` | 短浮点遥测值，带 CP24Time2a 时标。 |
| 7 | 36 | M_ME_TF_1 | `MeasuredValueFloatInfo` | 短浮点遥测值，带 CP56Time2a 时标。 |
| 8 | 15 | M_IT_NA_1 | `BinaryCounterReadingInfo` | 累计量，不带时标。 |
| 8 | 16 | M_IT_TA_1 | `BinaryCounterReadingInfo` | 累计量，带 CP24Time2a 时标。 |
| 8 | 37 | M_IT_TB_1 | `BinaryCounterReadingInfo` | 累计量，带 CP56Time2a 时标。 |
| 9 | 17 | M_EP_TA_1 | `EventOfProtectionEquipmentInfo` | 继电保护事件，带 CP24Time2a 时标和 CP16Time2a 动作时间。 |
| 9 | 38 | M_EP_TD_1 | `EventOfProtectionEquipmentInfo` | 继电保护事件，带 CP56Time2a 时标和 CP16Time2a 动作时间。 |
| 10 | 18 | M_EP_TB_1 | `PackedStartEventsOfProtectionEquipmentInfo` | 继电保护成组启动事件，带 CP24Time2a 时标和 CP16Time2a 动作时间。 |
| 10 | 39 | M_EP_TE_1 | `PackedStartEventsOfProtectionEquipmentInfo` | 继电保护成组启动事件，带 CP56Time2a 时标和 CP16Time2a 动作时间。 |
| 11 | 19 | M_EP_TC_1 | `PackedOutputCircuitInfoInfo` | 继电保护成组输出电路信息，带 CP24Time2a 时标和 CP16Time2a 动作时间。 |
| 11 | 40 | M_EP_TF_1 | `PackedOutputCircuitInfoInfo` | 继电保护成组输出电路信息，带 CP56Time2a 时标和 CP16Time2a 动作时间。 |
| 12 | 20 | M_PS_NA_1 | `PackedSinglePointWithSCDInfo` | 带变位检出的成组单点信息。 |
| 20 | 70 | M_EI_NA_1 | 不推送 | 初始化结束，仅记录日志。 |
| 21 | 其他 | UNKNOWN | 不推送 | 未识别 ASDU，仅记录日志。 |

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
  "qdsDesc": "QDS(00000000)[QDSGood]",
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
  "qdsDesc": "QDS(00000000)[QDSGood]",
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
  "qdsDesc": "QDS(00000000)[QDSGood]",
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
  "qdsDesc": "QDS(00000000)[QDSGood]",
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
  "bsi": "00000000000000000000000011011100",
  "qds": 0,
  "qdsDesc": "QDS(00000000)[QDSGood]",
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
| `value` | uint32 | 32 位比特串原始十进制值，每个比特位可表示一个状态。 |
| `bsi` | string | 由 `value` 派生的 32 位二进制字符串，固定 32 位、最左为 bit31，业务侧可直接按位读取。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `time` | string | 信息体时标。不带时标 ASDU 为空字符串。 |

> `value` 在报文里是十进制无符号整数，`bsi` 是同一取值的二进制视图：最左为 bit31，最右为 bit0。
> 上例 `220` 对应 `bsi` 为 `00000000000000000000000011011100`，即 bit7、bit6、bit4、bit3、bit2 为 `1`。
> `bsi` 与 `value` 表达的是同一个值，业务侧按位读取时直接用 `bsi` 即可，无需自行换算；
> 需要数值计算时继续用 `value`。每个比特位对应点表里的一个设备状态，具体含义以设备点表为准。

### 3.7 短浮点遥测值 `MeasuredValueFloatInfo`

适用 ASDU：`M_ME_NC_1`、`M_ME_TC_1`、`M_ME_TF_1`。

```json
{
  "ioa": 4004,
  "value": 220.5,
  "qds": 0,
  "qdsDesc": "QDS(00000000)[QDSGood]",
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

> `BinaryCounterReadingInfo` 对应累计量信息体，`value` 是 `BinaryCounterReading` 对象；TDengine `iec_integrated_totals` 表把 `value` 内的字段平铺为 `counter_reading`、`seq_number`、`has_carry`、`is_adjusted`、`is_invalid` 列，便于 SQL 直接查询。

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
  "gs": true,
  "sl1": false,
  "sl2": true,
  "sl3": false,
  "sie": false,
  "srd": false,
  "res1": false,
  "res2": false,
  "qdp": 0,
  "qdpDesc": "QDP(00000000)[QDPGood]",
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
| `event` | byte | 成组启动事件位串，按设备点表解释；位含义见[附录 G](./iec104-reference.md#附录-g成组启动事件)。 |
| `gs` | bool | 总启动，`event` 位 0（BS1[1]）。 |
| `sl1` | bool | A 相保护启动，`event` 位 1（BS1[2]）。 |
| `sl2` | bool | B 相保护启动，`event` 位 2（BS1[3]）。 |
| `sl3` | bool | C 相保护启动，`event` 位 3（BS1[4]）。 |
| `sie` | bool | 接地电流保护启动，`event` 位 4（BS1[5]）。 |
| `srd` | bool | 反向保护启动，`event` 位 5（BS1[6]）。 |
| `res1` | bool | 保留位 BS2[7]，`event` 位 6。 |
| `res2` | bool | 保留位 BS2[8]，`event` 位 7。 |
| `qdp`、`qdpDesc` | byte、string | 保护事件品质描述。 |
| `ei`、`bl`、`sb`、`nt`、`iv` | bool | QDP 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `msec` | uint16 | 事件经过时间，单位毫秒。 |
| `time` | string | 信息体时标。 |

> `event` 为 8 位位串，十进制 `5` 展开为 `00000101`：`gs=true`、`sl1=false`、`sl2=true`，其余展开位为 `false`。
> `gs/sl1/sl2/sl3/sie/srd/res1/res2` 是 `event` 的逐位展开结果，由 ieccaller 计算并随消息推送，消费方无需自行按位解析。
> TDengine `iec_packed_start_events_of_protection_equipment` 表同时落 `event`、`gs`、`sl1`、`sl2`、`sl3`、`sie`、`srd`、`res1`、`res2` 列，便于 SQL 直接按列查询。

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
  "res1": false,
  "res2": false,
  "res3": false,
  "res4": false,
  "qdp": 0,
  "qdpDesc": "QDP(00000000)[QDPGood]",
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
| `gc` | bool | 总命令输出至输出电路，`oci` 位 0（BS1[1]）。 |
| `cl1` | bool | A 相保护命令输出至输出电路，`oci` 位 1（BS1[2]）。 |
| `cl2` | bool | B 相保护命令输出至输出电路，`oci` 位 2（BS1[3]）。 |
| `cl3` | bool | C 相保护命令输出至输出电路，`oci` 位 3（BS1[4]）。 |
| `res1` | bool | 保留位 BS4[5]，`oci` 位 4。 |
| `res2` | bool | 保留位 BS4[6]，`oci` 位 5。 |
| `res3` | bool | 保留位 BS4[7]，`oci` 位 6。 |
| `res4` | bool | 保留位 BS4[8]，`oci` 位 7。 |
| `qdp`、`qdpDesc` | byte、string | 保护事件品质描述。 |
| `ei`、`bl`、`sb`、`nt`、`iv` | bool | QDP 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |
| `msec` | uint16 | 事件经过时间，单位毫秒。 |
| `time` | string | 信息体时标。 |

> `gc/cl1/cl2/cl3/res1/res2/res3/res4` 是 `oci` 的逐位展开结果，由 ieccaller 计算并随消息推送。
> TDengine `iec_packed_output_circuit_info` 表同时落 `oci`、`gc`、`cl1`、`cl2`、`cl3`、`res1`、`res2`、`res3`、`res4` 列，便于 SQL 直接按列查询。

### 3.12 带变位检出的成组单点信息 `PackedSinglePointWithSCDInfo`

适用 ASDU：`M_PS_NA_1`。

```json
{
  "ioa": 7001,
  "scd": 65295,
  "st": "1111111100001111",
  "cd": "0000000000000000",
  "qds": 0,
  "qdsDesc": "QDS(00000000)[QDSGood]",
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
| `st` | string | `scd` 低 16 位的二进制字符串（标准 ST），表示当前状态。 |
| `cd` | string | `scd` 高 16 位的二进制字符串（标准 CD），表示变位检出。 |
| `qds`、`qdsDesc` | byte、string | 品质描述。 |
| `ov`、`bl`、`sb`、`nt`、`iv` | bool | 品质位，见[附录 A](./iec104-reference.md#附录-a品质描述)。 |

> `st`/`cd` 已经是 `scd` 的解析结果：`st` 对应低 16 位当前状态，`cd` 对应高 16 位变位检出，业务侧直接按字符串逐位读取即可。
> 需要原始掩码时用 `scd`；TDengine `iec_packed_single_point_with_scd` 表同时落 `scd`、`st`、`cd` 三列。

## 相关文档

- 品质描述、状态值、公共地址等附录：[附录与数据消费参考](./iec104-reference.md)
- 采集侧控制命令：[控制命令](./iec104-command.md)
