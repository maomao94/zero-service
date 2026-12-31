# TDengine TSDB 3.4 Docker 部署

TDengine 时序数据库本机 Docker 单机部署（社区版），用于时序数据存储与查询。

## 文件说明

| 文件 | 作用 |
| --- | --- |
| `deploy.sh` | 部署与运维脚本（单脚本子命令模式） |
| `docker-compose.yaml` | 容器编排配置（含逐行注释） |
| `init.d/` | 业务库初始化 SQL 目录（`deploy.sh init` 按文件名顺序执行，每个业务一个文件） |
| `data/` | 数据库持久化目录（gitignore，不入库） |
| `log/` | 日志持久化目录（gitignore，不入库） |

## 快速开始

```bash
# 1. 部署（自动拉取最新镜像 tdengine/tsdb:latest）
bash deploy/tdengine/deploy.sh
# 端口冲突时只修改宿主机映射端口（容器内端口不变）
TDENGINE_HOST_PORT=16030 TDENGINE_REST_PORT=16041 bash deploy/tdengine/deploy.sh

# 2. 验证
docker exec -it tdengine taos
# taos> show databases;

# 3. REST 接口验证
curl -u root:taosdata -d "show databases" localhost:6041/rest/sql

# 4. Web 管理界面（taosExplorer）
#    浏览器打开 http://localhost:6060

# 5. 业务库初始化（init.d/ 建库 + 追加业务超表 DDL，见下节）
bash deploy/tdengine/deploy.sh init model/sql/tdengine.sql
```

## deploy.sh 命令

```bash
bash deploy/tdengine/deploy.sh            # 部署（默认，幂等可重跑）
bash deploy/tdengine/deploy.sh init       # 业务库初始化（init.d/ 建库，可追加 DDL 参数，幂等）
bash deploy/tdengine/deploy.sh stop       # 移除容器，保留数据
bash deploy/tdengine/deploy.sh restart    # 重启容器
bash deploy/tdengine/deploy.sh status     # 容器状态
bash deploy/tdengine/deploy.sh logs       # 最近 100 行容器日志
bash deploy/tdengine/deploy.sh taos       # 进入 taos CLI 交互
```

**重新初始化**（危险操作，脚本不提供一键清空命令）：`stop` 后手动 `rm -rf data log`，再执行 `deploy.sh`。

## 业务库初始化

`deploy.sh init` 通用初始化入口（幂等，可重跑）：

1. **按文件名顺序执行 `init.d/*.sql`**——每个业务一个建库脚本（`01-create_iec104.sql` 建采集库，
   新业务按 `02-xxx.sql`、`03-xxx.sql` 递增命名加入）
2. **执行命令行追加的 SQL 文件**——业务超表 DDL 等不落本目录的脚本，直接传路径

```bash
# 仅执行 init.d/ 下的建库脚本
bash deploy/tdengine/deploy.sh init

# 建库 + 追加执行业务超表 DDL（可传多个文件）
bash deploy/tdengine/deploy.sh init model/sql/tdengine.sql

# 验证
docker exec tdengine taos -s "use iec104; show stables;"
```

> `deploy.sh init` 执行前会剥离 SQL 中的 `--` 注释：`taos -s` 按分号切分语句，
> 注释里的分号（如 `-- DROP ...;`）会产生纯注释残片并报 `Incomplete SQL statement`。
> 手动执行或图形化粘贴时，请先去掉注释中的分号或整段注释。

### IEC 104 采集（当前已接入业务）

streamevent 服务的 IEC 104 协议采集数据写入 TDengine 超表（DDL 单源维护在 `model/sql/tdengine.sql`）：

协议数据按信息体结构拆为 12 张超表：

| 超表 | 用途 |
| --- | --- |
| `iec104.iec_single_point` | 单点遥信（1、2、30） |
| `iec104.iec_double_point` | 双点遥信（3、4、31） |
| `iec104.iec_measured_value_scaled` | 标度化遥测值（11、12、35） |
| `iec104.iec_measured_value_normal` | 归一化遥测值（9、10、21、34） |
| `iec104.iec_step_position` | 步位置信息（5、6、32） |
| `iec104.iec_bit_string32` | 32 位比特串（7、8、33） |
| `iec104.iec_measured_value_float` | 短浮点遥测值（13、14、36） |
| `iec104.iec_integrated_totals` | 累计量（15、16、37） |
| `iec104.iec_event_of_protection_equipment` | 继电保护事件（17、38） |
| `iec104.iec_packed_start_events_of_protection_equipment` | 继电保护成组启动事件（18、39） |
| `iec104.iec_packed_output_circuit_info` | 继电保护成组输出电路信息（19、40） |
| `iec104.iec_packed_single_point_with_scd` | 带变位检出的成组单点信息（20） |

> 超表命名规则：`iec_` + `common/iec104/asdutype.DataType` 名称的 snake_case，协议类型、Go 常量与超表名保持同一口径。
> 2026-12-14 起超表名已按该规则统一（旧名 `iec_measured_scaled`、`iec_counter`、`iec_protection_event` 等不再使用）；旧库重跑本目录 `deploy.sh init` 会补建新表，旧表可在确认历史数据后手动清理。


子表按 `<前缀>_<point_id>_<binding_hash>` 自动创建，其中 `point_id = <linkId>_<coa>_<ioa>`、`linkId = h + base36(link_key)`、`binding_hash = b + 50 位 base36(sha256(point_id \x1f device_id \x1f business_type))`，前缀见 [`docs/iec104/iec104.md`](../../docs/iec104/iec104.md)。同一 `point_id` 因设备或业务类型变化会生成多张不同指纹子表，旧子表保留历史数据；子表 TAG 创建后不可变。
业务侧按 `asdu_type_id` / `point_type` 自行归类，不在时序库内做业务分表。
点位映射字段（`device_id`、`ext_1` ~ `ext_5`）与 `trace_id` 随原始数据冗余写入；设备名称与点位名称只存关系库（`iec_device` / `iec_device_point_mapping`），不落时序库，查询时按 `device_id` / `point_id` 回填。`coa`、`ioa` 不单独落 TAG，由 `tag_point_id`（`<linkId>_<coa>_<ioa>`）解析，关系库 `iec_device_point_mapping` 仍保留 `coa` / `ioa` 列。绑定指纹同时落 `tag_binding_hash`，与子表名后缀一致。
位视图派生列：`iec_bit_string32.bsi`（32 位二进制串）、`iec_packed_single_point_with_scd.st` / `cd`（scd 低/高 16 位状态串）、`iec_packed_start_events_of_protection_equipment` 的 `gs/sl1/sl2/sl3/sie/srd/res1/res2`（event 逐位展开）、`iec_packed_output_circuit_info` 的 `gc/cl1/cl2/cl3/res1/res2/res3/res4`（oci 逐位展开），便于 SQL 直接按位/按列使用。

初始化命令（等价手动方式）：

```bash
# 方式一: deploy.sh init（推荐）
bash deploy/tdengine/deploy.sh init model/sql/tdengine.sql

# 方式二: 手动逐个执行（taos -s 整文件传参；注意 taos < file 管道方式会报
#         Incomplete SQL statement，taos CLI 把管道 stdin 按交互终端逐字符解析；
#         含 -- 注释的文件先剥离注释，避免注释里的分号被当作语句分隔）
docker exec tdengine taos -s "$(cat deploy/tdengine/init.d/01-create_iec104.sql)"   # 建库 iec104
docker exec tdengine taos -s "$(cat model/sql/tdengine.sql)"                         # 建原始数据超表
```

**方式三: Web 管理界面（taosExplorer）**——图形化操作，不依赖命令行：

1. 浏览器打开 `http://localhost:6060/login`，使用 `root` / 部署密码登录
2. 进入左侧导航 **Data Browser（数据浏览器）**
3. 在 SQL 编辑器中依次粘贴执行（支持一条或多条 SQL）：
   - `deploy/tdengine/init.d/01-create_iec104.sql` 的建库语句（`CREATE DATABASE IF NOT EXISTS iec104 ...`）
   - `model/sql/tdengine.sql` 的超表 DDL（`CREATE STABLE IF NOT EXISTS ...`）
4. 左侧库表树中确认 `iec104` 库下出现 12 张 `iec_*` 超表（`iec_single_point`、`iec_integrated_totals` 等）

> Web 端与命令行方式等价，均幂等可重跑；SQL 编辑器执行的历史可收藏复用。

**服务配置对齐（重要）**：`facade/streamevent/etc/streamevent.yaml` 的 `TaosDB.DBName` 必须与库名
`iec104` 一致——示例配置默认值 `default` 不会命中本库，`INSERT ... USING` 要求超表已存在，
不一致时写入直接失败：

```yaml
TaosDB:
  # 驱动级参数优先写在 URL，driver-go taosWS 原生支持：
  #   timezone=Asia%2FShanghai  会话时区，IANA 名称需 URL 编码
  #   readTimeout=30s           读超时，驱动默认 5m
  #   writeTimeout=10s          写超时，驱动默认 10s
  #   autoReconnect=true        断线自动重连，驱动默认 false
  #   reconnectIntervalMs=2000  重连间隔（毫秒），驱动默认 2000
  #   reconnectRetryCount=3     重连次数，驱动默认 3
  DataSource: taos://root:taosdata@127.0.0.1:6041/iec104?timezone=Asia%2FShanghai&readTimeout=30s&writeTimeout=10s&autoReconnect=true&reconnectIntervalMs=2000&reconnectRetryCount=3
  DBName: iec104
  # 以下为 database/sql 连接池参数，DSN 不支持，只能走配置项：
  MaxOpenConns: 16
  MaxIdleConns: 4
  ConnMaxLifetime: 30m
  ConnMaxIdleTime: 5m
```

说明：
- **部署硬性要求：所有 TDengine 连接必须显式指定上海时区 `timezone=Asia%2FShanghai`**（自然时间单位窗口、`TO_CHAR` 等时区语义依赖连接时区）；部署后需确认 `SELECT TIMEZONE();` 返回 `Asia/Shanghai`
- **TSMA 查询优化开关**：`querySmaOptimize` 默认值为 0，且是 LOCAL 会话参数；应用 `common/dbx` 在每条新连接建立后自动执行 `ALTER LOCAL 'querySmaOptimize' '1'`。为覆盖连接池重连场景，建议同时在 taosAdapter 读取的 `/etc/taos/taos.cfg` 增加 `querySmaOptimize 1`，并在部署后用 `SHOW VARIABLES;` 确认会话值为 1；TSMA 定义见 `model/sql/tdengine_tsma.sql`
- **自然时间窗口要求 TDengine >= 3.4.2**：`INTERVAL(1d/1n/1y)` 按连接时区对齐本地自然日/月/年边界，不再使用 `INTERVAL(1d, 16h)` 手工偏移
- DSN 统一使用 `taos://user:pass@host:6041/db?...` 前缀，`dbx` 内部转换为 driver-go v3 `taosWS` 驱动（WebSocket 6041）
- 配置原则：**driver-go 原生支持的参数优先写在 URL；DSN 不支持的连接池参数才用配置项**
- 库名直接写进 URL（`/iec104`）——驱动重连成功后会丢失连接上的当前 DB，DSN 指定库更稳；`DBName` 保留给 `INSERT ... USING` 的库前缀
- 不再兼容旧的 `root:taosdata@ws(...)` / `@http(...)` 写法
- 修改 root 密码后 DSN 中的密码需同步更新；密码含 `@`、`/`、`:`、`?` 时需先用 `url.QueryEscape` 编码
- 建库参数（`PRECISION 'us'` / `KEEP 3650`）见 `init.d/01-create_iec104.sql`，按业务留存要求调整
- 时间戳精度为微秒，与 ieccaller 上报的 `time`（6 位小数）对齐；已按 `ms` 建库的实例不能原地改精度，需重建库或新建库后迁移

### 驱动与连接池配置

驱动级参数（写在 `DataSource` URL 中）：

| URL 参数 | 默认 | 说明 |
| --- | --- | --- |
| `timezone` | 无（部署必填） | 会话时区，部署必须配置 `Asia%2FShanghai`（IANA 名称需 URL 编码） |
| `readTimeout` | 5m | 读超时，超时会占用一个 worker |
| `writeTimeout` | 10s | 写超时 |
| `autoReconnect` | false | 驱动层断线自动重连 |
| `reconnectIntervalMs` | 2000 | 重连间隔（毫秒） |
| `reconnectRetryCount` | 3 | 重连次数 |
| `chanLength` | 1 | 消息通道长度，按需调整 |
| `enableCompression` | false | 是否启用传输压缩 |
| `adapterHa` | false | taosAdapter 高可用，多实例时按需开启 |

连接池参数（`database/sql` 层，只能通过配置项设置）：

| 配置项 | 默认 | 说明 |
| --- | --- | --- |
| `MaxOpenConns` | 16 | 与 streamevent 的 MapReduce 默认 16 worker 对齐，超过后请求在池内排队 |
| `MaxIdleConns` | 4 | 保留少量空闲连接，避免突发流量反复握手 |
| `ConnMaxLifetime` | 30m | 定时回收连接，规避网络/地址变化后的僵死连接；负数表示不回收 |
| `ConnMaxIdleTime` | 5m | 低流量时释放空闲连接；负数表示不回收 |

- 驱动重连后会丢失连接上的当前 DB，因此库名固定写在 URL 和 `DBName`，SQL 始终使用 `iec104.` 前缀，不要依赖 `USE`。

服务端（taosAdapter）：

- `[pool] maxConnect` / `maxIdle` 默认是 CPU 核数的 2 倍，官方建议保持默认；`waitTimeout` 默认 60s，获取不到连接返回 503。
- 连接池按用户名分别维护，实际连接数约为 `用户数 × maxConnect`；同时受 taosd `maxShellConns` 限制，多服务或多 adapter 实例时要预留余量。
- 可用环境变量临时调整，例如 `TAOS_ADAPTER_POOL_MAX_CONNECT=32`；本项目单机写入量下无需调大。

## 连接信息

| 项 | 值 |
| --- | --- |
| Host / Port | `127.0.0.1:6030`（native）/ `127.0.0.1:6041`（REST/WebSocket） |
| 用户 / 密码 | `root` / `taosdata`（默认，生产环境必须修改） |
| Web 管理 | `http://localhost:6060`（taosExplorer） |
| 数据卷 | `./data`（容器 `/var/lib/taos`）、`./log`（容器 `/var/log/taos`） |
| CLI | `docker exec -it tdengine taos` |
| REST | `curl -u root:taosdata -d "show databases" localhost:6041/rest/sql` |

### 端口说明（对照官方 Network Port Requirements）

| 端口 | 组件 | 用途 |
| --- | --- | --- |
| 6030 | taosd | native 协议（taosc，taos CLI / JDBC-JNI / C/C++ 客户端） |
| 6041 | taosAdapter | WebSocket + RESTful 接口（宿主机外部访问推荐入口） |
| 6043 | taosKeeper | 监控服务 |
| 6044 | taosAdapter | StatsD 格式写入（TCP/UDP） |
| 6045 | taosAdapter | collectd 格式写入（TCP/UDP） |
| 6046-6049 | taosAdapter | OpenTSDB TELNET 及其变体格式写入 |
| 6050 | taosX | REST API |
| 6055 | taosX | gRPC（Agent / Xnode 数据接入） |
| 6060 | taosExplorer | Web 管理界面 |

### 连接方式建议

官方推荐宿主机外部访问优先使用 **RESTful/WebSocket（6041）**，不依赖 taosc，服务端升级不影响客户端；
native 协议（6030）需要客户端可解析容器 FQDN（`tdengine`），宿主机直连需在 `/etc/hosts` 添加：

```bash
echo "127.0.0.1 tdengine" | sudo tee -a /etc/hosts
```

### 修改 root 密码

```bash
# 方式一：环境变量（推荐，首次部署前设置）
TDENGINE_ROOT_PASSWORD=YourStrongPassword bash deploy/tdengine/deploy.sh

# 方式二：初始化后通过 SQL 修改
docker exec -it tdengine taos
# taos> alter user root password 'YourStrongPassword';
```

**注意（官方 3.3.8.8+ 行为）**：通过 SQL 修改 root 密码后，必须同步更新部署配置中的
`TDENGINE_ROOT_PASSWORD` 环境变量再重启容器，否则重启/升级镜像会因密码不一致失败。

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TDENGINE_HOST_PORT` | `6030` | 宿主机 native 协议端口 |
| `TDENGINE_REST_PORT` | `6041` | 宿主机 REST 接口端口 |
| `TDENGINE_ROOT_PASSWORD` | `taosdata` | root 密码，生产环境必须修改 |

## 集群部署（可选）

TDengine 支持多节点集群部署。官方 docker-compose 示例：

```yaml
services:
  td1:
    image: tdengine/tsdb:latest
    environment:
      - TAOS_FQDN=td1
  td2:
    image: tdengine/tsdb:latest
    environment:
      - TAOS_FQDN=td2
      - TAOS_FIRST_EP=td1:6030
  td3:
    image: tdengine/tsdb:latest
    environment:
      - TAOS_FQDN=td3
      - TAOS_FIRST_EP=td1:6030
```

详见[官方文档](https://docs.tdengine.com/operations-and-tooling/operations/deployment/docker/)。

## 镜像说明

- 社区版镜像：`tdengine/tsdb`（3.3.7.0 起由 `tdengine/tdengine` 更名）
- 企业版镜像：`tdengine/tsdb-ee`（3.3.7.0 起由 `tdengine/tdengine-ee` 更名）
- 当前 latest 版本：3.4.4.2
- 支持架构：linux/amd64、linux/arm64

## 多实例部署（iecstash 直连 + streamevent）

IEC 104 链路支持两套 TDengine 实例，互不重复：

| 实例 | 写入方 | 说明 |
| --- | --- | --- |
| 2.199 | `iecstash`（`Sink.Tsdb`） | 消费 Kafka 后直接批量入库 |
| 1.213 | `streamevent`（`TaosDB`） | 接收 gRPC `ReceiveChunkAsdu` 后批量入库 |

两套实例都需执行相同的建库与超表 DDL：

```bash
docker exec tdengine taos -s "$(cat init.sql)"    # 建库 + 12 张 iec_* 超表
curl -u root:taosdata -d "show iec104.stables" http://127.0.0.1:6041/rest/sql
```

部署后需从写入方所在主机验证连通性（taosAdapter 默认 6041）：

```bash
curl -u root:taosdata -d "select server_version()" http://<tdengine-host>:6041/rest/sql
```


## 参考

- 官方 Docker 部署文档: https://docs.tdengine.com/operations-and-tooling/operations/deployment/docker/
- 官方快速开始: https://docs.tdengine.com/quick-start/download-and-install/docker/
- Docker Hub: https://hub.docker.com/r/tdengine/tsdb
