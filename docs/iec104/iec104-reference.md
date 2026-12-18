# IEC 104 附录与数据消费参考

本文件补充 [IEC 104 消息对接文档](./iec104-message.md) 未展开的参考内容：品质描述、状态值、地址规则、业务单位枚举，以及 Kafka / MQTT / gRPC 三种通道的消费建议。

## 附录

### 附录 A：品质描述

#### QDS

| 字段 | 位 | 说明 |
| --- | --- | --- |
| `ov` | bit 0 | Overflow，`true` 表示溢出。 |
| `bl` | bit 4 | Blocked，`true` 表示闭锁。 |
| `sb` | bit 5 | Substituted，`true` 表示取代。 |
| `nt` | bit 6 | NotTopical，`true` 表示非当前值。 |
| `iv` | bit 7 | Invalid，`true` 表示无效。 |

#### QDP

| 字段 | 位 | 说明 |
| --- | --- | --- |
| `ei` | bit 3 | ElapsedTimeInvalid，`true` 表示动作时间无效。 |
| `bl` | bit 4 | Blocked，`true` 表示闭锁。 |
| `sb` | bit 5 | Substituted，`true` 表示取代。 |
| `nt` | bit 6 | NotTopical，`true` 表示非当前值。 |
| `iv` | bit 7 | Invalid，`true` 表示无效。 |

### 附录 B：单点和双点状态值

| 值 | 单点含义 | 双点含义 |
| --- | --- | --- |
| 0 | 分或未动作 | 中间或不确定状态。 |
| 1 | 合或动作 | 开。 |
| 2 | 不适用 | 合。 |
| 3 | 不适用 | 不确定状态。 |

### 附录 C：状态变位检出

`scd` 是 32 位比特掩码：

| 位域 | 说明 |
| --- | --- |
| bit 0 至 bit 15 | 当前状态，16 个单点状态。 |
| bit 16 至 bit 31 | 变位检出，对应位为 1 表示发生变化。 |

示例：`scd = 0x0000FF0F`。

```go
scd := uint32(0x0000FF0F)
currentStatus := scd & 0xFFFF
statusChange := (scd >> 16) & 0xFFFF
```

解析结果：低 16 位为 `1111111100001111`，位 0 至 3 和位 8 至 15 为闭合状态；高 16 位为 0，无变位检出。消息体的 `st` / `cd` 已直接给出这两个字符串视图，`scd` 保留原始掩码。

### 附录 D：输出电路信息

`oci` 是 8 位比特掩码。ieccaller 会按以下位掩码展开为 `gc`、`cl1`、`cl2`、`cl3`、`res1`、`res2`、`res3`、`res4`。

| 掩码值 | 字段 | 说明 |
| --- | --- | --- |
| 1 | `gc` | 总命令输出至输出电路（BS1[1]）。 |
| 2 | `cl1` | A 相保护命令输出至输出电路（BS1[2]）。 |
| 4 | `cl2` | B 相保护命令输出至输出电路（BS1[3]）。 |
| 8 | `cl3` | C 相保护命令输出至输出电路（BS1[4]）。 |
| 16 | `res1` | 保留位 BS4[5]。 |
| 32 | `res2` | 保留位 BS4[6]。 |
| 64 | `res3` | 保留位 BS4[7]。 |
| 128 | `res4` | 保留位 BS4[8]。 |

示例：`oci = 10`（二进制 `00001010`）对应 `gc=false`、`cl1=true`、`cl2=false`、`cl3=true`、`res1` 至 `res4` 均为 `false`。
TDengine `iec_packed_output_circuit_info` 表同时落 `oci` 与以上 8 个布尔派生列。

### 附录 E：公共地址规则

- 有效范围：`1` 至 `65535`；`0` 为无效公共地址，会被服务端拒绝。
- 全局地址：`65535` 通常用作全局地址。
- 用途：标识 RTU、子站或子系统。

### 附录 F：业务单位枚举参考

以下枚举用于业务建模和点表配置，不属于 IEC 104 原始 ASDU 字段。

#### 遥测单位 `YcUnit`

| 枚举值 | 中文名称 | 符号 | 示例用途 |
| --- | --- | --- | --- |
| `VOLT` | 交流电压 | V | 电网电压。 |
| `VOLTAGE_DC` | 直流电压 | Vdc | 电池电压。 |
| `KILOVOLT` | 千伏 | kV | 高压线路。 |
| `AMPERE` | 电流 | A | 负载电流。 |
| `WATT` | 有功功率 | W | 瞬时功率。 |
| `VOLT_AMP_REACTIVE` | 无功功率 | var | 无功功率。 |
| `KILOWATT` | 千瓦 | kW | 有功功率。 |
| `KILOVOLT_AMP` | 千伏安 | kVA | 视在功率。 |
| `HERTZ` | 频率 | Hz | 电网频率。 |
| `DEGREE_CELSIUS` | 摄氏温度 | ℃ | 设备温度。 |
| `PERCENT` | 百分比 | % | 负载率或 SOC。 |
| `POWER_FACTOR` | 功率因数 | λ | 功率因数。 |
| `SECOND` | 秒 | s | 状态持续时长。 |
| `DIGITAL_STATUS` | 状态映射值 | 0/1 | 兼容旧系统。 |
| `NONE` | 无单位 | 空 | 自定义量。 |

#### 遥脉单位 `YmUnit`

| 枚举值 | 中文名称 | 符号 | 示例用途 |
| --- | --- | --- | --- |
| `KWH` | 有功电能 | kWh | 正向有功电度。 |
| `KVARH` | 无功电能 | kvarh | 无功电度。 |
| `MWH` | 兆瓦时 | MWh | 发电量统计。 |
| `M3` | 累计体积 | m³ | 燃气表或水表。 |
| `LITER` | 液体体积 | L | 液体流量。 |
| `COUNTER` | 累计次数 | cnt | 动作次数。 |
| `SECOND` | 累计时间，秒 | s | 运行秒数。 |
| `MINUTE` | 累计时间，分 | min | 停机时长。 |
| `HOUR` | 累计时间，时 | h | 运行小时。 |
| `NONE` | 无单位 | 空 | 自定义量。 |

#### 遥信单位 `YxUnit`

| 枚举值 | 中文名称 | 符号或取值 | 示例用途 |
| --- | --- | --- | --- |
| `DOUBLE_POINT` | 双点状态 | 0、1、2、3 | 断路器、隔离开关。 |
| `SWITCH_STATUS` | 单点分合闸 | 0、1 | 普通开关设备。 |
| `GENERIC_BOOL` | 通用状态 | 0、1、2 | 通用设备状态。 |
| `ALARM_STATUS` | 报警状态 | 0、1 | 故障信号。 |
| `CONTROL_MODE` | 控制权限 | 0、1 | 操作模式。 |
| `FAULT_STATUS` | 故障标志 | 0、1 | 系统级故障。 |
| `DOOR_STATUS` | 门禁状态 | 0、1 | 机柜门状态。 |
| `COMMUNICATION` | 通信状态 | 0、1 | 通信链路。 |
| `NONE` | 无单位 | 空 | 预留。 |

### 附录 G：成组启动事件

`event` 是 8 位比特掩码。ieccaller 会按以下位掩码展开为 `gs`、`sl1`、`sl2`、`sl3`、`sie`、`srd`、`res1`、`res2`。

| 掩码值 | 字段 | 说明 |
| --- | --- | --- |
| 1 | `gs` | 总启动（General start of operation，BS1[1]）。 |
| 2 | `sl1` | A 相保护启动（Start of operation phase L1，BS1[2]）。 |
| 4 | `sl2` | B 相保护启动（Start of operation phase L2，BS1[3]）。 |
| 8 | `sl3` | C 相保护启动（Start of operation phase L3，BS1[4]）。 |
| 16 | `sie` | 接地电流保护启动（Start of operation IE，BS1[5]）。 |
| 32 | `srd` | 反向保护启动（Start of operation in reverse direction，BS1[6]）。 |
| 64 | `res1` | 保留位 BS2[7]。 |
| 128 | `res2` | 保留位 BS2[8]。 |

示例：`event = 5`（二进制 `00000101`）对应 `gs=true`、`sl1=false`、`sl2=true`、`sl3=false`、`sie=false`、`srd=false`、`res1=false`、`res2=false`。
TDengine `iec_packed_start_events_of_protection_equipment` 表同时落 `event` 与以上 8 个布尔派生列。

## 数据消费指南

### 唯一键生成规则

ieccaller 生成 Kafka key 时直接使用消息里的 `pointId`，格式为：

```text
{linkId}_{coa}_{ioa}
```

`linkId = h + base36(link_key)`，`link_key` 由用户手动配置（≤30 字节，ASCII 字母/数字/下划线/连字符），作为链路稳定身份锚点，host/port 变更时保持不变。

长度约束：`link_key` 最长 30 字节，`linkId` 最大 48，`pointId` 最大 63。完整说明见 [IEC 104 数采平台 § 标识长度约束](iec104.md#标识长度约束)。

```python
msg = {"pointId": "h1h52i5nxbw9yhfa3m90_1_100"}
print(msg["pointId"])  # h1h52i5nxbw9yhfa3m90_1_100
```

### Kafka 消费建议

- `ieccaller` 生产端固定按消息 key 哈希选分区，同一 `pointId`（`<linkId>_<coa>_<ioa>`）的事件落在同一分区。
- Kafka 只保证分区内有序，消费端需保证同分区串行处理（或按 key 固定 worker），否则同一 key 的数据仍会被并发处理打乱。
- 以 `msgId` 做幂等处理，避免重试造成重复写入。
- 按 `asduTypeId` 或 `asdu` 分流，再按 `body.ioa` 更新点位状态。
- 链路追踪信息位于 Kafka message headers；JSON payload 顶层只保留 `traceId`，不再携带 `headers`。

### MQTT 消费建议

- Topic 可由 `pm`、`asdu`、`coa` 等字段模板生成。
- 消费者不能假设 `pm` 一定存在。没有点位映射时，仍可使用 `pointId` 或 `host`/`port`/`coa`/`body.ioa` 识别点位。
- 多 Topic 推送时，同一条消息的 JSON 内容一致。
- MQTT 不携带 W3C trace headers，只保留 `traceId` 用于日志关联；不要从 `metaData` 读取追踪字段。

### gRPC 流事件消费建议

- gRPC 接收方法为 `StreamEvent.ReceiveChunkAsdu`，入参 `ReceiveChunkAsduReq.msgBody` 为一批 `streamevent.MsgBody`。
- 推送内容与 Kafka/MQTT payload 同源：`MsgBody.bodyRaw`、`MsgBody.metaDataRaw` 是 JSON 文本，分别等价于 JSON payload 的 `body`、`metaData` 子对象，字段映射见[三条通道的字段映射](./iec104-message.md#15-三条通道的字段映射)。消费方可直接 `json.Unmarshal` 转 map，或按 `asduTypeId` 选择 `streamevent` 包中的信息体 message 用 `protojson.Unmarshal` 转强类型。
- 链路追踪通过 gRPC metadata 传播；消费端以消息体 `traceId` 为准。
- 批量或流式消费方应逐条解析 `bodyRaw`（JSON 通道为 `body`），不要按批次共享同一个信息体类型。

### 时区与时标处理

- `time` 为推送时间，UTC+8，微秒级字符串。
- `body.time` 为设备侧 ASDU 时标，只有带时标 ASDU 才有有效值。
- 下游排序优先使用 `body.time`。如果为空，再使用消息级 `time`。

### 异常数据处理

- 对带 QDS 的信息体，重点检查 `iv`、`ov`、`bl`、`nt`。
- 对累计量，重点检查 `value.isInvalid`、`value.hasCarry`、`value.isAdjusted`。
- 对保护事件，重点检查 QDP 展开的 `iv`、`ei`。
- 点表含义优先于通用说明。双点状态、比特串、SCD、保护事件位含义都可能因设备点表不同而变化。

### Python 解析示例

```python
import json

raw = '''{
  "msgId": "msg-001",
  "host": "127.0.0.1",
  "port": 2404,
  "asdu": "M_SP_NA_1",
  "asduTypeId": 1,
  "pointType": 1,
  "coa": 1,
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
  "time": "2026-06-05 14:30:00.000000"
}'''

msg = json.loads(raw)
body = msg["body"]
point_key = msg["pointId"]

if body.get("iv"):
    raise ValueError(f"invalid IEC104 value: {point_key}")

print(point_key, body["value"])
```

## 技术支持

- **文档版本**：v2.1.1（2026-12-16）
- **协议版本**：IEC 60870-5-104
- **联系支持**：[hehanpengyy@163.com](mailto:hehanpengyy@163.com)

注意：实际解析时需严格参照设备点表定义。部分字段，如双点信息 `value`、比特串 `value`、保护事件 `event`，具体含义可能因设备而异。

相关文档：

- [IEC 104 数采平台架构](./iec104.md)，服务组件、数据流、配置管理。
- [IEC 104 控制命令文档](./iec104-command.md)，控制指令 RPC 接口。
- [`streamevent.proto`](../../facade/streamevent/streamevent.proto)，统一流事件 gRPC 协议。
