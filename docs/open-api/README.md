# 开放 API 网关

`opengtw` 面向第三方应用提供统一的 HTTP/JSON 入口，负责 Basic 鉴权、按应用验签、统一响应和请求日志。`app/openapi` 按 `method` 转发到 Podman、Modbus、GIS、IECScope 或 IECCaller，并按下游契约转换 protojson。

专题参考见 [凭据与请求签名协议](./signature.md)、[Modbus 方法与示例](./modbus.md)、[GIS 方法与示例](./gis.md)、[iecscope 查询与数据分析指南](../iec104/iecscope-guide.md)、[IEC 104 控制指令](../iec104/iec104-command.md) 和 [Nacos 注册与发现](./nacos.md)。

## 架构与端口

<div align="center">
  <img src="../images/diagrams/flow-openapi.png" alt="开放 API 架构：opengtw 鉴权后调用 app/openapi，再路由到 podengine 与 bridgemodbus" style="max-width: 88%; height: auto;" />
</div>

上图以 Podman 和 Modbus 为例，GIS、IECScope、IECCaller 走同一条转发链路。

| 服务 | 目录 | 端口 | 说明 |
| --- | --- | --- | --- |
| `opengtw` | `app/opengtw` | 11005 | HTTP 网关，`/v1/*` 与 `/open-admin/v1/*` |
| `openapi` | `app/openapi` | 21018 | gRPC 转发服务，`OpenApiRpc.Invoke` |
| `podengine` | `app/podengine` | 21010 | 下游容器管理服务 |
| `bridgemodbus` | `app/bridgemodbus` | 25004 | 下游 Modbus TCP 读写服务 |
| `gis` | `app/gis` | 25006 | 下游地理信息服务 |
| `iecscope` | `app/iecscope` | 21019 | 下游动环时序查询服务 |
| `ieccaller` | `app/ieccaller` | 21004 | 下游 IEC 104 控制与关系库维护服务 |

## 测试控制台

`web/openapi` 是配套的浏览器调试台：

- 开发端口 `5181`，生产挂在 `/openapi/`。
- 接口测试目录收录 140 个方法（Podman 15、Modbus 23、GIS 24、IECScope 47、IECCaller 31），支持跨服务搜索、JSON 编辑、写操作确认及响应详情；内部运维方法带独立风险提示。实际可调用的方法以转发服务注册结果为准。
- 应用管理：JWT 鉴权，创建、启停、重置密钥，secret 只展示一次。
- 请求历史：最近 50 条，支持过滤与回填；不保存 secret。
- 错误码速查：BC=30 与常用 extproto 错误码。

开发态 Vite 会把 `/v1` 和 `/open-admin` 代理到 `127.0.0.1:11005`；生产态由 nginx 反代 `/v1/`，默认不转发 `/open-admin/`。详见 [`web/openapi/README.md`](../../web/openapi/README.md)。

## 鉴权

```http
Authorization: Basic base64(appId:secret)
```

- `appId` 为 `app_` 加 32 个十六进制字符。创建或重置凭据时返回 `secret`，开启签名的应用同时返回 `signKey`。`secret` 丢失后需重置，当前生效的 `signKey` 可在管理面按配置查看。
- 服务端只保存 `sha256(secret)` 的十六进制摘要，并使用常数时间比较。
- 应用不存在或已停用返回 `130001`；密钥缺失或不匹配返回 `130002`。HTTP 状态统一为 200，业务结果以响应体 `code` 为准。
- 凭据缓存在内存中，每 60s 从凭据库刷新；管理面变更后立即刷新。本地默认使用金仓 `zero` 库，生产建议独立 `resource` 库。
- 每个应用每分钟最多更新一次 `last_used_at`，不会逐请求查库。

## 统一转发

```http
POST /v1/gateway
Content-Type: application/json
Authorization: Basic ...
```

请求：

```json
{
  "method": "pod.list",
  "data": {"node": "local", "pageSize": 100, "pageNum": 1},
  "tid": "req-20261022-0001"
}
```

应用的 `signRequired` 为 `true` 时，请求必须携带 `X-Sign: v1:<hex>`，并把 `timestamp`、`nonce` 放进 body：

```http
POST /v1/gateway
Authorization: Basic ...
X-Sign: v1:3b46bece13aa3475901f3391c645437925caa382db17dbc9ec30b1813c0d4e1e
Content-Type: application/json

{"method":"pod.list","data":{"pageSize":100,"pageNum":1},"tid":"req-001","timestamp":1761120000000,"nonce":"nonce-001"}
```

签名 canonical string 固定为 4 行（换行分隔）：

```text
v1
{appId}
{path}
{bodyHash}
```

签名使用 `HMAC-SHA256`，`bodyHash` 是整个原始请求体的 SHA-256 小写十六进制摘要。`data` 以 JSON 对象传入，缺省时按 `{}` 处理。`timestamp` 允许与服务端相差 5 分钟，`nonce` 由 Redis 占用 10 分钟。未开启签名的应用只需 Basic 鉴权。

密钥格式、`secret`/`signKey` 的密码学处理、canonical string 详解和完整示例见 [`signature.md`](./signature.md)。

响应：

```json
{"code": 0, "msg": "ok", "data": {}, "tid": "req-20261022-0001", "timestamp": 1761120000000}
```

- 网关业务响应使用 HTTP 200，以 `code=0` 判断成功。响应含 `code`、`msg`、网关生成的 Unix 毫秒时间戳 `timestamp`，以及回显请求体中的业务请求号 `tid`（请求未传时省略）。成功时 `data` 为下游 protojson 对象，失败时省略 `data`。
- HTTP 中间件优先复用合法的请求头 `X-Request-Id`，缺失或无效时生成，并写入响应头和访问日志。它只描述单次 HTTP 请求，与 body 中的 `tid` 无关，不会被 `tid` 覆盖。`tid` 是调用方提供的业务请求号，原样转发给 `Invoke`、写入响应体回显并单独记录日志，不写入任何响应头。
- 链路追踪 ID 由追踪系统维护。当前开放 API 没有定义 `X-Trace-Id` 响应头。
- HTTP 网关保留 `data` 的 JSON 内容，转发服务按对应 RPC 的请求和响应消息进行 protojson 编解码。

### 可用 method

#### Podman

| method | 下游 RPC | `data` 请求字段 |
| --- | --- | --- |
| `pod.create` | `podengine.PodEngine/CreatePod` | `node`、`name`、`spec`（必填） |
| `pod.list` | `podengine.PodEngine/ListPods` | `node`、`pageSize`、`pageNum`、`names`、`ids`、`labels`、`keyword`、`states`、`includeStats` |
| `pod.get` | `podengine.PodEngine/GetPod` | `node`、`id`（必填） |
| `pod.stats` | `podengine.PodEngine/GetPodStats` | `node`、`id`（必填） |
| `pod.logs` | `podengine.PodEngine/GetPodLogs` | `node`、`id`（必填）、`tail`、`stream`、`cursor` |
| `pod.start` | `podengine.PodEngine/StartPod` | `node`、`id`（必填） |
| `pod.stop` | `podengine.PodEngine/StopPod` | `node`、`id`（必填）、`force`、`timeoutSeconds` |
| `pod.restart` | `podengine.PodEngine/RestartPod` | `node`、`id`（必填）、`timeoutSeconds` |
| `pod.pause` | `podengine.PodEngine/PausePod` | `node`、`id`（必填） |
| `pod.unpause` | `podengine.PodEngine/UnpausePod` | `node`、`id`（必填） |
| `pod.delete` | `podengine.PodEngine/DeletePod` | `node`、`id`（必填）、`force`、`removeVolumes` |
| `pod.listNodes` | `podengine.PodEngine/ListNodes` | `includeStats` |
| `image.list` | `podengine.PodEngine/ListImages` | `node`、`pageSize`、`pageNum`、`references`、`keyword` |
| `image.pull` | `podengine.PodEngine/PullImage` | `node`、`reference`（必填）、`platform` |
| `image.remove` | `podengine.PodEngine/RemoveImage` | `node`、`id`（必填）、`force`、`pruneChildren` |

`node` 默认 `local`。`pod.create` 的 `spec.containers` 当前必须且只能有 1 项；`spec.restartPolicy`、`spec.networkMode` 可留空使用默认值。请求和响应字段以 [podengine.proto](../../app/podengine/podengine.proto) 为准。

Podman 的写操作（`pod.create`、`pod.start/stop/restart/pause/unpause/delete`、`image.pull/remove`）目前只受应用级 Basic/签名鉴权保护，没有方法级白名单；前端二次确认只是 UI 约束，直接调用开放接口可以绕过。`pod.get` 返回的容器环境变量会对 `PASSWORD`、`SECRET`、`TOKEN`、`API_KEY` 等敏感键值脱敏为 `***`。

#### Modbus

共 23 个方法，包括 15 个 I/O、3 个寄存器换算和 5 个链路配置管理方法。完整清单和示例见 [Modbus 开放接口](./modbus.md)。

#### GIS

共 24 个方法，覆盖 GeoHash、H3、围栏计算与管理、距离、坐标转换和路径优化。完整清单和示例见 [GIS 开放接口](./gis.md)。

#### IECScope

覆盖大屏概览、动环目录、站点/链路详情、点位映射维护、绑定指纹子表与历史版本、时序查询、告警事件、统计聚合、字典、存储运维、导入中心与下载中心。字段语义、SQL 与分页规则见 [iecscope 查询与数据分析指南](../iec104/iecscope-guide.md)。

| 分组 | method |
| --- | --- |
| 概览与详情 | `iecscope.getDashboardOverview`、`iecscope.getStationDetail`、`iecscope.getLinkDetail` |
| 目录 | `iecscope.listStations`、`iecscope.listLinks`、`iecscope.listPoints`、`iecscope.listPointsByCursor` |
| 数据查询 | `iecscope.queryLatest`、`iecscope.querySeries`、`iecscope.queryRecords`、`iecscope.queryCountStats` |
| 告警事件 | `iecscope.queryAlarmEvents`、`iecscope.queryAlarmCountStats` |
| 统计聚合 | `iecscope.queryTypeStats`、`iecscope.queryPointStats`、`iecscope.queryConsumption`、`iecscope.queryPointConsumption`、`iecscope.queryAnalogStats`、`iecscope.queryPointAnalogStats` |
| 字典与下拉 | `iecscope.getDataDictionary`、`iecscope.listBusinessTypes`、`iecscope.listDevices`、`iecscope.listDevicesByCursor` |
| 存储运维 | `iecscope.listTables`、`iecscope.describeTable`、`iecscope.getStorageStats`、`iecscope.listStableStats`、`iecscope.getStableDataMetrics`、`iecscope.getClusterStats`、`iecscope.getWriteStats`、`iecscope.getQueryStats`、`iecscope.listRunningQueries`、`iecscope.listStorageApps`、`iecscope.deletePointSubtable`、`iecscope.clearPointSubtable`、`iecscope.clearStableData`、`iecscope.queryRaw` |
| 绑定指纹子表 | `iecscope.describePointSubtable`、`iecscope.listPointSubtables` |
| 点位映射维护 | `iecscope.createPointMapping`、`iecscope.updatePointMapping`、`iecscope.bindDevicePoints`、`iecscope.unbindDevicePoints`、`iecscope.bindBusinessTypePoints`、`iecscope.unbindBusinessTypePoints` |
| 导入中心 | `iecscope.createImportTask`、`iecscope.listImportTasks`、`iecscope.stopImportTask` |
| 下载中心 | `iecscope.createExportTask`、`iecscope.listExportTasks`、`iecscope.stopExportTask` |

`iecscope.queryRaw`、`iecscope.deletePointSubtable`、`iecscope.clearPointSubtable`、`iecscope.clearStableData` 在 proto 注释中标注为仅限内部运维、禁止通过开放网关对外暴露。当前网关仍注册这些方法供内部数据台使用，生产环境必须保持 `RawQueryEnabled=false`，并通过网关访问控制限制可调用应用。

#### IECCaller

共 31 个方法，覆盖 IEC 104 控制指令（`sendTestCmd`、`sendReadCmd`、总召唤、累积量召唤及各类遥控/设点命令）、点位映射维护、设备维护和字典查询。指令格式与 ACK 规则见 [IEC 104 控制指令](../iec104/iec104-command.md)。

这些方法会直接操作 104 链路或关系库配置，全部按写操作处理；控制指令以 ieccaller 已建立的客户端连接为准，`host`/`port` 不存在的链路会返回第三方错误。

未注册的 `method` 返回 `130004`。

### 请求示例

```bash
curl -sS -X POST http://127.0.0.1:11005/v1/gateway \
  -H 'Content-Type: application/json' \
  -u 'app_0123456789ab:sec_0123456789abcdef0123456789abcdef' \
  -d '{
    "method": "pod.list",
    "data": {"node": "local", "pageSize": 20, "pageNum": 1},
    "tid": "demo-1"
  }'
```

### 文件上传与下载

用于上传点表、设备表台账等文件，上传后返回带临时票据的下载地址，供后续业务服务下载解析。

```http
POST /v1/file/upload
Authorization: Basic ...
Content-Type: multipart/form-data
# form/query 字段：file（必填）、bizType（可选，默认 file）、ticketTTL（可选，自定义票据有效期秒数）
```

响应 `data` 包含：`name`（原始文件名）、`path`（相对存储路径 `<appId>/<bizType>/<yyyymmdd>/<uuid><ext>`）、`bizType`、`size`、`contentType`、`url`（带临时票据的下载地址）和 `expiresAt`（票据过期时间，`yyyy-MM-dd HH:mm:ss`）。未传 `ticketTTL` 时使用 `File.TicketTTL`，传入正整数秒可签发更长有效期的临时下载地址，供异步任务排队后继续下载。

```http
GET /v1/file/download?path=<path>&ticket=<ticket>
```

下载接口不校验 Basic，只校验临时票据的 AES-256-GCM 解密认证、有效期及与 `path` 的绑定关系；成功时直接返回文件流，失败返回统一信封。可通过 `File.DownloadUrl` 配置返回的地址前缀（相对路径或完整外网 URL）。下载接口支持可选查询参数 `filename` 覆盖响应头 `Content-Disposition` 中的下载文件名，会清理路径与控制字符，为空或超过 255 字节时回退存储文件名；导入中心源文件下载使用任务接口返回的 `fileName`。

需要临时下载地址时，调用 `POST /v1/file/download-url`（Basic 鉴权；应用开启 `signRequired` 时按 v1 协议校验 `X-Sign`，body 需带 `timestamp`、`nonce`，canonical path 为 `/v1/file/download-url`），网关校验 `path` 位于当前应用目录（`<appId>/`）下或配置的公共共享目录前缀（`File.SharedDownloadPrefixes`，默认 `iecscope/tmp/exports`、`iecscope/tmp/imports`）下且文件存在，返回 `{path, url, expiresAt}`；随后前端直接访问返回的 `url` 下载文件。

列表等一次需要多个文件下载地址的场景，调用 `POST /v1/file/download-url/batch`（Basic 鉴权；应用开启 `signRequired` 时同样校验 `X-Sign`，canonical path 为 `/v1/file/download-url/batch`），请求体为 `{"paths":["<appId>/...", ...],"timestamp":...,"nonce":"..."}`，单次最多 100 条：

```json
{
  "paths": [
    "app_0123456789ab/monitor/20261222/a.jpg",
    "app_0123456789ab/monitor/20261222/missing.jpg"
  ],
  "timestamp": 1761120000000,
  "nonce": "nonce-batch-001"
}
```

成功时外层 `code=0`，`data.items` 与入参 `paths` 顺序一一对应，每项 `path` 原样回显，成功项带 `url`、`expiresAt` 且 `code=0`，失败项带非 0 的 `code` 与 `msg`；单项失败不影响同批其他项，同一批次各成功项的 `expiresAt` 相同，便于上游按过期时间缓存。外层错误码只用于整批参数问题：`paths` 为空返回 `100021`，超过 100 条返回 `100022`，缺少/非法应用凭据仍由 Basic 鉴权返回 `130002`/`130001`，签名缺失或无效返回 `130006`。

```json
{
  "items": [
    {"path": "app_0123456789ab/monitor/20261222/a.jpg", "url": "/v1/file/download?path=...&ticket=...", "expiresAt": "2026-12-22 11:00:00", "code": 0},
    {"path": "app_0123456789ab/monitor/20261222/missing.jpg", "code": 100270, "msg": "文件不存在"}
  ]
}
```

### 台账异步导入（导入中心）

用于把设备表台账、点表台账异步解析并刷新关系库，`iecscope` 提供任务持久化、异步执行与状态查询：

1. 调用 `POST /v1/file/upload` 上传台账文件，取得返回的 `url`；若 `url` 为相对路径，前端按当前网关访问地址拼成 `http/https` 绝对地址（也支持 OSS 等任意外部绝对地址）。
2. 调用 `POST /v1/gateway`，`method=iecscope.createImportTask`，`data` 传 `url`、`fileName`（可选，为空时尝试从 `url` 解析文件名）、`ledgerType`（`device` / `point`）。任务在接收请求的 `iecscope` 实例内直接异步执行，不依赖节点标识；`url` 必须为 `http/https` 绝对下载地址，`iecscope` 不区分地址来源，统一流式下载到共享卷后再解析，无需配置网关下载地址。
3. 通过 `iecscope.listImportTasks` 分页查询任务状态（`pending` / `running` / `succeeded` / `failed` / `stopped`）、`total`（已处理行数）、`created`、`updated`、`skipped`（重复跳过）、`ignored`（校验忽略）、`durationMs`（处理耗时毫秒）、`errorFilePath`、`sourceFilePath` 与 `errorMessage`；导入全程单遍流式处理不预统计总行数，`running` 任务每完成一批处理即刷新已处理统计。

- 写入按 500 行批量 upsert、每批独立事务提交；单行格式错误或点表设备/业务类型校验失败的记录会被忽略并计入 `ignored`，问题行写入问题明细 `.xlsx`，任务返回相对路径 `errorFilePath`，前端凭该路径调用 opengtw `POST /v1/file/download-url` 申请临时下载地址，不影响同文件其他有效行；数据库错误或文件结构/解析错误只回滚当前失败批次并终止任务，此前已提交批次的数据与统计保留并可通过重新导入同一文件幂等补齐；问题文件写入失败会使任务失败，但不会回滚已提交批次。设备按 `(station, device_id)`、点位按 `(link_id, coa, ioa)` 刷新，软删除记录会自动恢复；点表 `COA` 取值 `1~65535`，`链路业务键` 对应的链路必须已在链路表 `iec_link` 中存在且归属场站一致（点表台账不包含从站 IP / 端口列），业务类型编码必须已配置且启用，设备ID 必须存在于同场站设备台账。
- 单实例导入并发上限由 `Import.MaxConcurrent` 控制（默认 5），达到上限时 `createImportTask` 直接返回并发已满业务错误并保留失败任务记录及原因，不排队等待；建议前端提示用户不要并行导入超大文件、按场站拆分文件后分批导入以降低失败影响。
- 停止导入调用 `iecscope.stopImportTask`（`data.id` 为任务主键）：优先停止本实例运行中的任务，否则通过 MQTT 广播按 `id` 路由到任务所属实例并等待 ack；停止后状态为 `stopped`（用户手动停止 `errorMessage` 为 `用户手动停止任务`，服务停服收尾为 `服务停服，任务已中断`），已提交批次保留，下载临时文件与问题明细立即清理。`iecscope` 的 `MqttConfig.Broker` 为必填启动配置。
- 导入成功后，后台异步按变更设备/点位分批调用 ieccaller `ClearPointMappingCache` 清理内存缓存并广播集群（异步执行、不阻塞任务完成，单分片独立超时，失败仅记录日志）；`iecscope` 需配置 `IecCallerConf`。
- `iecscope` 周期扫描任务表（默认每 10 分钟），把超过 `Import.StaleAfter`（默认 24 小时）仍未闭环的 `pending` / `running` 任务标记为失败，避免实例异常退出后任务长期悬挂；不依赖实例/节点标识，适合分布式部署。
- 导入成功后不删除归档源文件，任务表保留 `file_url` 与 `source_file_path` 用于审计；所有台账地址统一由后台流式下载归档到共享卷 `iecscope/tmp/imports/<yyyymmdd>/<taskId>-source.<ext>`（顶层 `RootPath` 默认 `/opt/nfs`、`Import.PathPrefix` 默认 `iecscope/tmp/imports`）后解析该归档文件，前端凭 `source_file_path` 调用 opengtw `POST /v1/file/download-url` 申请源文件下载地址。下载器统一使用 `common/netx.Client` 的流式下载接口（`Download` 返回 `io.ReadCloser`），边下载边写目标文件（先写临时文件再原子重命名），不将整份文件读入内存；CSV 通过文件流读取并按 UTF-8/GB18030 流式转码，XLSX 通过 `excelize.OpenFile` 流式解析；仅允许 `http/https` 绝对地址，保留大小限制、超时与禁止重定向。导入问题明细与源文件默认保留 7 天（`Import.FileRetention`），到期由 `Import.SweepInterval` 周期任务清理并清空任务路径。
- 问题明细 `.xlsx` 写入与 `opengtw` 相同的映射卷（`iecscope/tmp/imports/<yyyymmdd>/<taskId>-error.xlsx`），`iecscope` 与 `opengtw` 需挂载同一宿主机目录；`iecscope` 只保存并返回相对路径，前端使用应用凭据（应用开启签名时按 v1 协议携带 `timestamp`、`nonce` 与 `X-Sign`）调用 `POST /v1/file/download-url` 申请带临时票据的下载地址。导入问题明细与源文件默认保留 7 天（`Import.FileRetention`），到期由周期扫描删除文件并清空任务路径。
- 模板文件直接放在前端静态目录 `web/iecscope/public/templates/`：`device-ledger-template.xlsx`、`point-ledger-template.xlsx`，页面「导入中心」可直接下载。

### 台账异步导出（下载中心）

用于把关系库中的设备表台账、点表台账异步导出为可直接回填的 XLSX/CSV 文件：

1. 调用 `POST /v1/gateway`，`method=iecscope.createExportTask`，`data` 传 `ledgerType`（`device` / `point`）、可选的 `format`（支持 `xlsx` / `csv`，未指定时默认 `csv`）与可选的 `filter`（筛选字段与 `listPoints` / `listDevices` 一致：`stationId`、`linkIds`、`deviceIds`、`pointIds`、`deviceId`、`businessType`、`pointTypes`、`keyword`、`deptCode`、`deviceType`；`deviceType` 仅用于设备表台账导出，按 `iec_device.device_type` 精确匹配）。接口立即返回 `pending` 任务，后台由当前 `iecscope` 实例按 `Export.MaxConcurrent`（默认 5）并发上限执行；达到并发上限时创建接口直接返回业务错误并保留失败任务记录及原因。
2. 通过 `iecscope.listExportTasks` 分页查询任务状态（`pending` / `running` / `succeeded` / `failed` / `expired` / `stopped`）、`total`、`exported`、`fileSize`、`filePath`、`expiresAt`、`durationMs`（处理耗时毫秒）与 `errorMessage`；`running` 时按批刷新 `exported`，前端轮询获取进度。
3. 导出完成后，前端使用应用凭据（应用开启签名时按 v1 协议携带 `timestamp`、`nonce` 与 `X-Sign`）调用 `POST /v1/file/download-url`，传入 `filePath`（相对路径 `iecscope/tmp/exports/<yyyymmdd>/<fileName>`，不绑定 `app_id`），再访问返回的临时下载地址；opengtw 通过 `File.SharedDownloadPrefixes`（默认包含 `iecscope/tmp/exports`、`iecscope/tmp/imports`）允许公共目录申请下载。

- 设备表台账导出列与导入模板一致；点表台账导出在导入列基础上额外包含设备名称、设备类型展示列。导出文件可直接回填后重新导入（点表展示列导入时忽略）；CSV 带 UTF-8 BOM，前端不传 `format` 时默认导出 CSV；XLSX 与 CSV 均使用流式写入。
- 后台按主键游标分批查询（默认每批 1000 行）并流式落盘，内存占用与总行数无关；默认上限 100 万行，XLSX 受单表 1048575 数据行限制。
- 停止导出调用 `iecscope.stopExportTask`（`data.id` 为任务主键），跨实例路由与导入一致；停止后状态为 `stopped`（用户手动停止 `errorMessage` 为 `用户手动停止任务`，服务停服收尾为 `服务停服，任务已中断`），立即删除临时导出文件且不返回文件路径。
- 导出文件默认保留 7 天（`Export.FileRetention`），到期由周期任务删除文件并把任务置为 `expired`；超时未完成的任务按 `Export.StaleAfter`（默认 24 小时）置为失败。
- 关系库新增 `iec_export_task` 表，开发/测试模式自动建表；生产部署前需按模型创建。

### 存活探针

```http
GET /v1/health
```

无需鉴权。成功时 `code=0`、`data.status="ok"`，并带响应时间戳。该端点用于检查网关存活。

## protojson 注意事项

- 字段以各下游 proto 的 JSON 名称为准，例如 `hostPort`、`modbusCode`、`h3Index`。
- `int64` / `uint64` 在输出中固定为字符串；输入时也接受数字。
- 枚举使用名称，例如 `POD_PHASE_RUNNING`；`iecscope` 点位类型、统计分组/粒度/排序、台账类型/格式/状态等字段为普通标量，分别使用数字编号或小写字符串原值（如 `pointType: 1`、`ledgerType: "device"`、`status: "running"`）。
- `bytes` 字段输出为 base64 字符串，例如 Modbus 的 `results`。
- 未知字段会被忽略（与 go-zero 网关 `AllowUnknownFields` 行为一致），不会透传给下游。字段名拼错不会报错，联调时请对照各 proto 的 JSON 名称；类型错误、非法 JSON 与非法枚举仍返回 `100020`。
- 整型字段也接受数字字符串，例如 `{"pageSize":"100"}`。响应对齐 grpc-gateway 默认行为（`EmitUnpopulated`）：零值字段与空数组一律输出，业务上 0 有意义的字段（如计数 `count`）不会被省略，客户端按实际值判断即可。

## 错误码

| code | 语义 HTTP | 含义 |
| --- | --- | --- |
| `0` | 200 | 成功 |
| `100001` | 500 | 系统内部错误 |
| `100002` | 500 | 系统繁忙（网关 `Error.Fold` 命中后的对外码） |
| `100003` | 504 | 系统超时 |
| `100004` | 408 | 请求已取消 |
| `100020` | 400 | 参数错误 / data 不是合法 protojson |
| `100021` | 400 | 缺少必要参数 |
| `100052` | 404 | 记录不存在 |
| `100110` | 401 | 未认证 |
| `100113` | 403 | 无权限访问 |
| `100141` | 409 | 业务状态不允许 |
| `100184` | 502 | 第三方接口错误（`msg` 固定模板，强制透传） |
| `100220` | 429 | 请求过于频繁 |
| `130001` | 403 | 应用不存在（不存在与已停用统一返回） |
| `130002` | 401 | 应用密钥无效 |
| `130004` | 404 | 方法未开放 |
| `130005` | 429 | 请求超过限制（本期占位） |
| `130006` | 401 | 签名无效 |

下游错误优先读取 `google.rpc.ErrorInfo.reason`，取不到时按 gRPC Code 映射。已登记码默认透传。仅当 `Error.Fold.Enabled: true` 且错误码命中 `Codes` 时，才折叠到 `Target`（未设或无效时用 `100002`）。`KeepMsg` 控制是否保留原文。`100184` 始终透传厂商码与原文。

## 管理接口

与开放面同端口 `11005`，前缀 `/open-admin/v1`，使用 JWT 鉴权（`JwtAuth.AccessSecret`），并复用 `authctx` 中间件。

```http
POST /open-admin/v1/app/create        创建应用，secret 仅返回一次
GET  /open-admin/v1/app/list          列表（keyword/status/pageNum/pageSize）
POST /open-admin/v1/app/disable       启用或停用（status=1/2）
POST /open-admin/v1/app/secret/reset  重置密钥，旧密钥保留 24h
POST /open-admin/v1/app/sign-key/reveal  查看当前 signKey（受 SignKeyRevealEnabled 控制）
```

- 创建：`{"name":"示例应用","remark":"开放平台接入","signRequired":false}`，返回 `appId`、`secret`；`signRequired=true` 时还返回一次 `signKey`。
- 列表：`GET /open-admin/v1/app/list?keyword=&status=&pageNum=1&pageSize=20`。
- 停用：`{"appId":"app_xxx","status":2}`；可选 `signRequired` 同时切换是否要求签名。
- 重置：`{"appId":"app_xxx"}`；只轮换当前 `status=1` 记录，旧密钥 `status=2` 且 `expire_at=now+24h`，新密钥立即生效；当前生效记录 `expire_at` 为 `NULL`（不过期）；过期旧密钥由凭据刷新标记 `status=3`（已失效）。应用开启签名时同时返回新的 `signKey`。同一应用若异常出现多条 `status=1`，鉴权和查看均只取最新一条。
- 查看签名密钥：`{"appId":"app_xxx"}`，返回当前 `status=1` 记录的明文 `signKey`；只对 `signRequired=true` 的应用生效，需要配置 `SignKeyEncryptionKey` 且 `SignKeyRevealEnabled=true`，成功时记录 `app_id` 与操作人审计日志。
- `secret` 仍然只存 sha256 摘要，服务端无法找回，丢失只能重置；`signKey` 可通过上述管理接口查看（受开关控制），也可以通过本地 `cmd/keytool` 解密。
- 管理面同样使用 `HTTP 200 + {code,msg,data,timestamp}`：JWT 缺失/过期/签名错误返回 `200 {"code":100110,"msg":"未认证","timestamp":1761120000000}`，不再使用 HTTP 401。
- 管理面响应带 `Cache-Control: no-store`，避免凭据被浏览器或代理缓存。
- nginx 不对外转发 `/open-admin/`，该前缀应只在内网访问。

## gRPC 内网直连

Java 等内网调用方可跳过 HTTP 网关，直接调用 `app/openapi`：

- 契约：`app/openapi/openapi.proto`
- 服务：`openapi.OpenApiRpc/Invoke`
- `InvokeReq`：`app_id`、`method`、`data`（protojson string）、`tid`。HTTP 签名字段留在网关层。
- `InvokeRes`：`data`（成功时的 JSON string）；失败通过 gRPC status 返回，六位码位于 `ErrorInfo.reason`
- 直连路径不做鉴权，依赖网络隔离；`app_id` 由调用方填写，仅用于日志与后续限流扩展。
- 新增 method 不需要修改 proto，Java stub 只需生成一次。

## 启动与配置

```bash
# 转发服务（请先启动待调试接口的下游服务）
cd app/openapi && go run . -f etc/openapi.yaml

# HTTP 网关
cd app/opengtw && go run . -f etc/opengtw.yaml
```

`app/openapi/etc/openapi.yaml`：

- `PodEngineConf`：podengine 地址与超时（默认 120s）。
- `BridgeModbusConf`：bridgemodbus 地址与超时（默认 120s）。
- `GisConf`：GIS gRPC 地址，仓库配置默认使用 `127.0.0.1:25006`。省略该配置时不注册 GIS 方法。
- `IecScopeConf`：iecscope gRPC 地址，仓库配置默认使用 `127.0.0.1:21019`。省略该配置时不注册 IECScope 方法。
- `IecCallerConf`：ieccaller gRPC 地址，仓库示例使用 `10.10.1.213:21004`（按部署环境替换为实际地址/Nacos）。省略该配置时不注册 IECCaller 方法。

`app/opengtw/etc/opengtw.yaml`：

- `DB.DataSource`：默认指向本地金仓 `zero` 库；生产建议独立 `resource` 库。仅在 dev/test 自动创建 `open_app`、`open_app_secret`。
- `OpenApiConf`：`app/openapi` 地址，超时 120s。
- `SignKeyEncryptionKey`：签名应用的签名 key 加密主密钥；仅存在 `signRequired=true` 应用时必填，使用配置文件直接配置，不提交真实密钥。
- `Redis`：签名 nonce 防重放存储；仅存在 `signRequired=true` 应用时必填。
- `JwtAuth.AccessSecret`：管理面 JWT 密钥，默认与 `gtw`/`livegtw` 一致，本地签发的 token 可直接复用。
- `File`：文件上传/下载配置；本地默认写入 `/opt/nfs`，可改为本地临时目录。生产容器必须把宿主机卷挂载到 `File.RootPath`。
- 文件上传路由通过 `@server` 独立配置 `timeout: 300s`、`maxBytes: 1073741824`（1 GiB）；其他路由仍沿用全局 `MaxBytes: 1048576`（1 MiB）。

## 数据模型

| 表 | 说明 |
| --- | --- |
| `open_app` | 应用主表：`id`（varchar(36) 主键，UUID 自动生成）、`app_id`（varchar(40) 唯一）、`name`、`remark`、`status`、`sign_required`、`last_used_at` |
| `open_app_secret` | 密钥表：`id`（varchar(36) 主键，UUID 自动生成）、`app_id`（varchar(40)，按版本保留多条密钥记录）、`secret_hash`（sha256 hex）、`sign_key_cipher`（加密后的签名密钥）、`status`、`expire_at` |

`status`：应用 `1-启用 2-停用`；密钥 `1-生效 2-待失效 3-已失效`。没有 SQL 迁移文件，表结构由 GORM 模型提供，开发/测试环境启动时自动迁移。

生产环境不会自动迁移。`open_app` / `open_app_secret` 已改为 `id`（varchar(36) UUID 主键）并给 `open_app.app_id` 增加唯一约束，属于不兼容表结构变更，升级前需要重建两张表或按以下步骤手工迁移（金仓 / PostgreSQL）：

```sql
ALTER TABLE open_app ALTER COLUMN app_id TYPE varchar(40);
ALTER TABLE open_app ADD COLUMN sign_required boolean NOT NULL DEFAULT false;
ALTER TABLE open_app_secret ALTER COLUMN app_id TYPE varchar(40);
ALTER TABLE open_app_secret ADD COLUMN sign_key_cipher text;

-- 主键改造：为已有表补充 id 主键，并把 app_id 改为唯一约束
ALTER TABLE open_app DROP CONSTRAINT open_app_pkey;
ALTER TABLE open_app ADD COLUMN id varchar(36);
UPDATE open_app SET id = replace(gen_random_uuid()::text, '-', '') WHERE id IS NULL;
ALTER TABLE open_app ALTER COLUMN id SET NOT NULL;
ALTER TABLE open_app ADD PRIMARY KEY (id);
ALTER TABLE open_app ADD CONSTRAINT uq_open_app_app_id UNIQUE (app_id);

ALTER TABLE open_app_secret DROP CONSTRAINT open_app_secret_pkey;
ALTER TABLE open_app_secret ADD COLUMN id varchar(36);
UPDATE open_app_secret SET id = replace(gen_random_uuid()::text, '-', '') WHERE id IS NULL;
ALTER TABLE open_app_secret ALTER COLUMN id SET NOT NULL;
ALTER TABLE open_app_secret ADD PRIMARY KEY (id);
```

## 风险与边界

- Podman、Modbus、GIS、IECScope 与 IECCaller 的 proto 字段及枚举都是开放契约的一部分，变更前需检查调用方兼容性。
- 管理面与开放面同端口，部署时必须确认 nginx 没有转发 `/open-admin/`。
- 仓库配置中的网关与 RPC 超时为 120 秒。部署时应协调客户端、网关与反向代理的超时设置。
- Modbus 写入和链路配置变更，以及 GIS 围栏新增、修改、删除，都会改变下游状态。开放面当前按应用验凭据，部署时应按调用方信任范围控制入口访问。
