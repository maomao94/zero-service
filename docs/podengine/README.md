# PodEngine 容器编排服务

`podengine.rpc` 是容器编排服务（默认端口 21010），提供容器生命周期管理能力。当前仅适配 Docker 运行时，一个 Pod 对应一个容器，可管理本地与远程多节点 Docker。

## 服务职责

- **Pod 生命周期管理**：创建、启动、停止、重启、暂停、恢复、删除容器，抽象为 Pod 的期望状态（Spec）与观测状态（Phase）。
- **查询与统计**：容器详情/列表（支持按名称、ID、标签过滤与分页）、容器资源统计（CPU/内存/网络/存储）、容器日志快照、镜像列表。
- **多节点管理**：请求携带 `node` 参数指定 Docker 运行节点（默认 `local`）。远程节点存放在关系库 `pod_node` 表，按 30s 间隔热加载，增删改无需重启服务。
- **镜像管理**：按节点分页列出镜像标签、大小、摘要与使用容器数，支持拉取和删除镜像。

## 能力边界

交互式容器运维（`docker exec` / Web 终端）**不在本服务范围内**。原因是它需要全双工字节流、会话生命周期、高危操作的资源级授权与审计，属于运维工具的职责，不适合放进面向业务平台的 gRPC 管理服务。

- 需要进入容器排查时，统一使用 Portainer、1Panel 等现成运维工具，不要在本服务上扩展终端能力。
- 这类工具会挂载 Docker socket，权限等价于宿主机 root，必须部署在内网 / 运维网，并由 nginx 限制来源 IP、启用 HTTPS；不要与业务网关同域暴露，也不要复用业务平台的账号体系。
- 如果后续需要在业务平台内提供入口，优先跳转运维工具对应容器的页面（Portainer 支持 URL / API），不要自行实现 exec 终端。

## 配置

配置文件：`app/podengine/etc/podengine.yaml`。关键项：

| 配置项 | 说明 | 默认值 |
| --- | --- | --- |
| `ListenOn` | gRPC 监听地址 | `0.0.0.0:21010` |
| `Timeout` | 单次调用上限（毫秒） | `120000` |
| `DB` | 关系库连接，用于 `pod_node` 节点表；未配置时仅支持 `local` | 空 |
| `NacosConfig.IsRegister` | 是否注册到 Nacos（可选） | `false` |

`local` 节点始终由运行环境提供，不要写入 `pod_node` 表。`pod_node` 表由 `model.PodNode` 使用 GORM AutoMigrate 管理，开发 / 测试环境启动时自动建表。节点没有独立的 gRPC 管理接口，新增 / 修改 / 禁用远程节点直接维护该表。

`PullImage` 会在当前 RPC 内完成拉取，受 gRPC 超时限制。拉取大镜像时需同时调大 `podengine.Timeout` 与网关侧 `PodEngineConf.Timeout`。

## 关键接口

完整 RPC 定义见 [`app/podengine/podengine.proto`](../../app/podengine/podengine.proto)（`service PodEngine`），字段与校验以 proto 为权威。

| RPC | 说明 |
| --- | --- |
| `CreatePod` | 创建容器：镜像、入口命令/参数、环境变量、结构化端口映射、结构化卷挂载、资源限制、重启策略、工作目录/用户/主机名 |
| `StartPod` | 启动容器 |
| `StopPod` | 停止容器（支持 `force`、`timeoutSeconds`） |
| `RestartPod` | 重启容器（支持 `timeoutSeconds`） |
| `PausePod` / `UnpausePod` | 暂停 / 恢复容器 |
| `GetPod` | 容器 inspect 详情 |
| `ListPods` | 容器列表，支持名称/ID/标签/状态过滤、关键字搜索与 pageNum/pageSize 分页（默认每页 100，最大 1000） |
| `DeletePod` | 删除容器（支持 `force`、`removeVolumes`） |
| `GetPodStats` | 容器资源统计（CPU、内存、网络、存储） |
| `GetPodLogs` | 容器日志快照：首次按 `tail`，后续用 `nextCursor` 作为 `cursor` 增量拉取；增量仅读取末尾窗口，单次最多 4 MiB |
| `ListImages` | Docker 镜像列表，支持分页、引用过滤、关键字搜索 |
| `PullImage` | 拉取镜像，返回镜像 ID 与摘要 |
| `RemoveImage` | 删除镜像（支持 `force`、`pruneChildren`） |
| `ListNodes` | 已配置 Docker 节点列表（`includeStats` 控制是否统计容器数量） |

## 日志增量拉取

`GetPodLogs` 是 unary RPC，但通过游标支持增量追加，前端可在不引入 WebSocket/SSE 的情况下实现类似 `tail -f` 的滚动效果：

1. 首次拉取：`{"node":"local","id":"<容器ID>","tail":200}`，取最近 200 行。
2. 响应返回 `entries` 和 `nextCursor`。
3. 之后每 1–3 秒调用一次：`{"node":"local","id":"<容器ID>","cursor":"<上一步 nextCursor>"}`。增量请求只读取最近 2000 行再按游标过滤，避免 Docker 因 `tail=all` 从头扫描日志文件导致秒级延迟。
4. 把新返回的 `entries` 追加到列表末尾；`truncated=true` 时提示单次 4 MiB 上限裁剪。

`cursor` 由服务端生成且对客户端不透明，不要自行拼接。`stream` 默认 `LOG_STREAM_ALL`，也可只看 stdout 或 stderr。

## 关键约定

- 容器命名格式 `{podName}-{containerName}`（容器名部分转小写）；创建后返回的 Pod 处于 `PENDING` 阶段。
- Pod 阶段：`PENDING` → `RUNNING` → `STOPPED`；退出码 0 / 137 / 143 视为正常停止，其他非零退出或容器失联为 `FAILED`，暂停为 `PAUSED`。OOM 由详情中的 `oomKilled` 单独标记，退出码通过容器状态详情与列表项的 `exitCode` 展示。
- 重启策略支持 `no` / `onFailure` / `always`；网络模式支持 `bridge` / `host` / `none`。两个字段留空时分别按 `no`、`bridge` 处理，未知值返回参数错误。
- 端口使用结构化 `PortBindingPb`（`hostIp` / `hostPort` / `containerPort` / `protocol`），卷使用结构化 `MountPb`（`type` / `source` / `target` / `readOnly`），不再使用字符串拼接。
- 资源限制以 `map[string]string` 传入，memory 值带单位（K/M/G/T），在 podengine 中解析。
- 终止宽限期默认 60 秒，范围 0–300 秒。
- 创建容器不会自动拉取镜像；目标镜像不存在时先调用 `PullImage`。
- 返回的容器环境变量中，名称匹配 `PASSWORD` / `SECRET` / `TOKEN` / `API_KEY` 等敏感标记的值会被脱敏为 `***`。
- `ListPods`、`ListImages` 的 `total` 是过滤后的总数；分页在服务端内存完成，页码从 1 开始，`pageSize` 默认 100、最大 1000。

## 部署

- 需要可达的 Docker daemon：本地节点使用默认 unix socket；远程节点写入 `pod_node` 表（`host` 如 `tcp://host:2375`）。
- 标准 go-zero zRPC 服务，启动方式：

```bash
./podengine -f etc/podengine.yaml
```
- 公共库：`common/dockerx`（Docker 客户端与解析辅助）、`common/executorx`（分块消息推送）。

## 权威契约

- RPC 契约：[`app/podengine/podengine.proto`](../../app/podengine/podengine.proto)
- 服务配置：`app/podengine/etc/podengine.yaml`
- 公共库：[`common/dockerx`](../../common/dockerx/dockerx.go)
