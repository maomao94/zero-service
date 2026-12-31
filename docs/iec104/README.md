# IEC 104 数采平台

IEC 60870-5-104 协议数采平台，覆盖多从站采集、消息分发、数据合并与时序落库。

## 文档

| 文档 | 内容 |
| --- | --- |
| [数采平台](./iec104.md) | 平台架构、服务组件、数据流和配置管理 |
| [消息对接](./iec104-message.md) | 消息格式、链路追踪、ASDU 类型映射和信息体结构；长字段表按下方章节入口阅读 |
| [附录与数据消费](./iec104-reference.md) | 品质描述、状态值、地址规则、业务单位枚举与各通道消费建议 |
| [控制命令](./iec104-command.md) | 控制命令接口、响应机制、错误码、TypeId 对照表与点位/设备/业务类型管理接口 |
| [从站模拟指令](./iec104-slave-sim-points.md) | 32 个监视 typeId 的从站模拟指令、IOA、值与落库校验 SQL |
| [查询与数据分析指南](./iecscope-guide.md) | iecscope 48 个接口的用途、典型场景与 SQL 思路 |
| [能效统计详解](./iecscope-queryenergy.md) | `QueryConsumption` / `QueryAnalogStats` 请求/返回字段、窗口、空值场景与计算过程 |
| [监控平台使用指南](./iecscope-web.md) | Web 监控平台的连接与签名配置、界面主题、页面功能、系统截图与高危操作说明 |
| [测试环境预设初始化](./iec104-preset-init.md) | 330KV 预设设备/点位生成脚本参数、binding_hash 校验、MySQL/PostgreSQL + TDengine 刷新与校验 SQL |

消息字段入口：[消息格式规范](./iec104-message.md#1-消息格式规范)、[数据模型归类](./iec104-message.md#21-数据模型归类)、[ASDU 类型映射表](./iec104-message.md#2-asdu-类型映射表)、[信息体结构详解](./iec104-message.md#3-信息体结构详解)。
