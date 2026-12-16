# IEC 104 从站模拟指令清单

32 个监视方向 `asduTypeId` 对应的从站模拟指令。`app/iecagent/internal/iec/iechandler.go` 已按本表实现，其他从站模拟器按同样的 `typeId + IOA + 值` 配置即可。

- 统一 `coa=1`；下表省略 `conn`、`cot`、`coa` 参数。
- 数值以整数或布尔为主；短浮点 `13/14/36` 使用 `123.456`（落库列是 `FLOAT`）。
- 带时标类型用 CP24/CP56；`_NA_1`、`M_ME_ND_1`、`M_PS_NA_1` 不带时标。
- 控制方向（`C_*`，45~64、100~107）和 `M_EI_NA_1`(70) 不落库，不需要配置。

## 指令表

| 序号 | typeId | ASDU | 中文说明 | 指令 | IOA | 值（中文说明） | 时标 | 落表 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 1 | M_SP_NA_1 | 单点遥信，不带时标 | `asdu.Single` | 100 | `true`（合） | 无 | `iec_single_point` |
| 2 | 2 | M_SP_TA_1 | 单点遥信，CP24 时标 | `asdu.SingleCP24Time2a` | 101 | `true`（合） | CP24 | `iec_single_point` |
| 3 | 30 | M_SP_TB_1 | 单点遥信，CP56 时标 | `asdu.SingleCP56Time2a` | 102 | `true`（合） | CP56 | `iec_single_point` |
| 4 | 3 | M_DP_NA_1 | 双点遥信，不带时标 | `asdu.Double` | 200 | `DPIDeterminedOn`（2，合） | 无 | `iec_double_point` |
| 5 | 4 | M_DP_TA_1 | 双点遥信，CP24 时标 | `asdu.DoubleCP24Time2a` | 201 | `DPIDeterminedOn`（2，合） | CP24 | `iec_double_point` |
| 6 | 31 | M_DP_TB_1 | 双点遥信，CP56 时标 | `asdu.DoubleCP56Time2a` | 202 | `DPIDeterminedOn`（2，合） | CP56 | `iec_double_point` |
| 7 | 5 | M_ST_NA_1 | 步位置，不带时标 | `asdu.Step` | 300 | `Val=10`（步位置 10），`HasTransient=false`（非瞬变） | 无 | `iec_step_position` |
| 8 | 6 | M_ST_TA_1 | 步位置，CP24 时标 | `asdu.StepCP24Time2a` | 301 | `Val=10`（步位置 10），`HasTransient=false`（非瞬变） | CP24 | `iec_step_position` |
| 9 | 32 | M_ST_TB_1 | 步位置，CP56 时标 | `asdu.StepCP56Time2a` | 302 | `Val=10`（步位置 10），`HasTransient=false`（非瞬变） | CP56 | `iec_step_position` |
| 10 | 7 | M_BO_NA_1 | 32 位比特串，不带时标 | `asdu.BitString32` | 400 | `0x12345678`（32 位状态掩码） | 无 | `iec_bit_string32` |
| 11 | 8 | M_BO_TA_1 | 32 位比特串，CP24 时标 | `asdu.BitString32CP24Time2a` | 401 | `0x12345678`（32 位状态掩码） | CP24 | `iec_bit_string32` |
| 12 | 33 | M_BO_TB_1 | 32 位比特串，CP56 时标 | `asdu.BitString32CP56Time2a` | 402 | `0x12345678`（32 位状态掩码） | CP56 | `iec_bit_string32` |
| 13 | 9 | M_ME_NA_1 | 归一化遥测，不带时标 | `asdu.MeasuredValueNormal` | 500 | `16384`（原始值，换算后 0.5） | 无 | `iec_measured_value_normal` |
| 14 | 10 | M_ME_TA_1 | 归一化遥测，CP24 时标 | `asdu.MeasuredValueNormalCP24Time2a` | 501 | `16384`（原始值，换算后 0.5） | CP24 | `iec_measured_value_normal` |
| 15 | 34 | M_ME_TD_1 | 归一化遥测，CP56 时标 | `asdu.MeasuredValueNormalCP56Time2a` | 502 | `16384`（原始值，换算后 0.5） | CP56 | `iec_measured_value_normal` |
| 16 | 21 | M_ME_ND_1 | 归一化遥测，无品质描述 | `asdu.MeasuredValueNormalNoQuality` | 503 | `16384`（原始值，换算后 0.5） | 无 | `iec_measured_value_normal` |
| 17 | 11 | M_ME_NB_1 | 标度化遥测，不带时标 | `asdu.MeasuredValueScaled` | 600 | `100`（标度值） | 无 | `iec_measured_value_scaled` |
| 18 | 12 | M_ME_TB_1 | 标度化遥测，CP24 时标 | `asdu.MeasuredValueScaledCP24Time2a` | 601 | `100`（标度值） | CP24 | `iec_measured_value_scaled` |
| 19 | 35 | M_ME_TE_1 | 标度化遥测，CP56 时标 | `asdu.MeasuredValueScaledCP56Time2a` | 602 | `100`（标度值） | CP56 | `iec_measured_value_scaled` |
| 20 | 13 | M_ME_NC_1 | 短浮点遥测，不带时标 | `asdu.MeasuredValueFloat` | 700 | `123.456`（工程值） | 无 | `iec_measured_value_float` |
| 21 | 14 | M_ME_TC_1 | 短浮点遥测，CP24 时标 | `asdu.MeasuredValueFloatCP24Time2a` | 701 | `123.456`（工程值） | CP24 | `iec_measured_value_float` |
| 22 | 36 | M_ME_TF_1 | 短浮点遥测，CP56 时标 | `asdu.MeasuredValueFloatCP56Time2a` | 702 | `123.456`（工程值） | CP56 | `iec_measured_value_float` |
| 23 | 15 | M_IT_NA_1 | 累计量，不带时标 | `asdu.IntegratedTotals` | 800 | `CounterReading=999`（计数器读数），`SeqNumber=1`（顺序号） | 无 | `iec_integrated_totals` |
| 24 | 16 | M_IT_TA_1 | 累计量，CP24 时标 | `asdu.IntegratedTotalsCP24Time2a` | 801 | `CounterReading=999`（计数器读数），`SeqNumber=1`（顺序号） | CP24 | `iec_integrated_totals` |
| 25 | 37 | M_IT_TB_1 | 累计量，CP56 时标 | `asdu.IntegratedTotalsCP56Time2a` | 802 | `CounterReading=999`（计数器读数），`SeqNumber=1`（顺序号） | CP56 | `iec_integrated_totals` |
| 26 | 20 | M_PS_NA_1 | 带变位检出的成组单点 | `asdu.PackedSinglePointWithSCD` | 900 | `Scd=0x01`（状态+变位掩码），`Qds=QDSGood`（品质良好） | 无 | `iec_packed_single_point_with_scd` |
| 27 | 17 | M_EP_TA_1 | 保护事件，CP24 时标 | `asdu.EventOfProtectionEquipmentCP24Time2a` | 1000 | `Event=SEDeterminedOff`（确定分闸），`Msec=500`（动作相对时间 500ms），`Qdp=QDPGood`（品质良好） | CP24 | `iec_event_of_protection_equipment` |
| 28 | 38 | M_EP_TD_1 | 保护事件，CP56 时标 | `asdu.EventOfProtectionEquipmentCP56Time2a` | 1001 | `Event=SEDeterminedOff`（确定分闸），`Msec=500`（动作相对时间 500ms），`Qdp=QDPGood`（品质良好） | CP56 | `iec_event_of_protection_equipment` |
| 29 | 18 | M_EP_TB_1 | 保护成组启动，CP24 时标 | `asdu.PackedStartEventsOfProtectionEquipmentCP24Time2a` | 1100 | `Event=SEPGeneralStart`（总启动），`Msec=100`（100ms），`Qdp=QDPGood`（品质良好） | CP24 | `iec_packed_start_events_of_protection_equipment` |
| 30 | 39 | M_EP_TE_1 | 保护成组启动，CP56 时标 | `asdu.PackedStartEventsOfProtectionEquipmentCP56Time2a` | 1101 | `Event=SEPGeneralStart`（总启动），`Msec=100`（100ms），`Qdp=QDPGood`（品质良好） | CP56 | `iec_packed_start_events_of_protection_equipment` |
| 31 | 19 | M_EP_TC_1 | 保护输出电路，CP24 时标 | `asdu.PackedOutputCircuitInfoCP24Time2a` | 1200 | `Oci=OCIGeneralCommand`（总命令），`Msec=200`（200ms），`Qdp=QDPGood`（品质良好） | CP24 | `iec_packed_output_circuit_info` |
| 32 | 40 | M_EP_TF_1 | 保护输出电路，CP56 时标 | `asdu.PackedOutputCircuitInfoCP56Time2a` | 1201 | `Oci=OCIGeneralCommand`（总命令），`Msec=200`（200ms），`Qdp=QDPGood`（品质良好） | CP56 | `iec_packed_output_circuit_info` |

## 枚举与字段说明

| 名称 | 含义 |
| --- | --- |
| `DPIDeterminedOn` = 2 | 双点状态：合 |
| `DPIDeterminedOff` = 1 | 双点状态：开 |
| `QDSGood` | 状态量/模拟量品质：良好 |
| `QDPGood` | 保护事件品质：良好 |
| `SEDeterminedOff` | 保护事件：确定分闸 |
| `SEPGeneralStart` | 保护成组启动：总启动 |
| `OCIGeneralCommand` | 输出电路：总命令 |
| `Normalize(16384)` | 归一化原始值 16384 换算为 0.5 |

## 特殊说明

| ASDU | 说明 |
| --- | --- |
| `M_ME_ND_1`(21) | 没有品质描述，不配 `qds`，落库品质列为 `NULL`。 |
| `M_PS_NA_1`(20) | body 没有 `time`，只配 `scd` 和 `qds`；`scd` 低 16 位是当前状态，高 16 位是变位检出。 |
| `M_EP_*`(17/18/19/38/39/40) | `msec` 是动作相对时间，不是绝对时间，必须配置。 |
| `M_EP_TB_1/TE_1`(18/39) | `event` 由 ieccaller 展开为 `gs/sl1/sl2/sl3/sie/srd/res1/res2` 落库，`SEPGeneralStart` 对应 `gs=true`。 |
| `M_EP_TC_1/TF_1`(19/40) | `oci` 由 ieccaller 展开为 `gc/cl1/cl2/cl3/res1/res2/res3/res4` 落库，`OCIGeneralCommand` 对应 `gc=true`。 |
| `M_ME_NC_1/TC/TF`(13/14/36) | 协议是短浮点，模拟器发送 `123.456`，落库列是 `FLOAT`。 |
| `M_IT_*`(15/16/37) | 值是一个对象，至少配 `counterReading`（计数器读数）和 `seqNumber`（顺序号）。 |
| `M_ST_*`(5/6/32) | `Val` 范围 -64~63；`HasTransient=true` 表示设备处于瞬变状态。 |

## 落库校验

32 条全部触发后，按超表统计行数：

```sql
SELECT COUNT(*) FROM iec104.iec_single_point;          -- 3
SELECT COUNT(*) FROM iec104.iec_double_point;          -- 3
SELECT COUNT(*) FROM iec104.iec_measured_value_scaled;       -- 3
SELECT COUNT(*) FROM iec104.iec_measured_value_normal;       -- 4
SELECT COUNT(*) FROM iec104.iec_step_position;         -- 3
SELECT COUNT(*) FROM iec104.iec_bit_string32;          -- 3
SELECT COUNT(*) FROM iec104.iec_measured_value_float;        -- 3
SELECT COUNT(*) FROM iec104.iec_integrated_totals;               -- 3
SELECT COUNT(*) FROM iec104.iec_event_of_protection_equipment;      -- 2
SELECT COUNT(*) FROM iec104.iec_packed_start_events_of_protection_equipment;    -- 2
SELECT COUNT(*) FROM iec104.iec_packed_output_circuit_info; -- 2
SELECT COUNT(*) FROM iec104.iec_packed_single_point_with_scd;   -- 1
```

按点位核对：

```sql
SELECT ts, asdu_type_id, point_type, ioa_value, qds, body_time
FROM iec104.iec_single_point
WHERE tag_link_id = 'h1h52i5nxbw9yhfa3tys' AND tag_coa = 1 AND tag_ioa = 100;
```

位串解析列核对：

```sql
SELECT ts, event, gs, sl1, sl2, sl3, sie, srd, res1, res2, qdp, ei, msec
FROM iec104.iec_packed_start_events_of_protection_equipment
WHERE tag_link_id = 'h1h52i5nxbw9yhfa3tys' AND tag_ioa = 1100;

SELECT ts, oci, gc, cl1, cl2, cl3, res1, res2, res3, res4, qdp, ei, msec
FROM iec104.iec_packed_output_circuit_info
WHERE tag_link_id = 'h1h52i5nxbw9yhfa3tys' AND tag_ioa = 1200;
```
