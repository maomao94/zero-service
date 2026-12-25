# app/opengtw

`opengtw` 是开放平台的 HTTP 网关：签发应用凭据、校验 Basic 鉴权、统一响应信封，并把请求转发给 `app/openapi`。

## 服务信息

| 项 | 值 |
| --- | --- |
| HTTP 端口 | 11005 |
| 契约 | [`opengtw.api`](./opengtw.api) |
| 配置 | [`etc/opengtw.yaml`](./etc/opengtw.yaml) |
| 控制台 | `web/openapi`，生产路径 `/openapi/` |

## 对外接口

### 开放面

```http
POST /v1/gateway
GET  /v1/health
POST /v1/file/upload
POST /v1/file/download-url
POST /v1/file/download-url/batch
GET  /v1/file/download?path=...&ticket=...
```

`/v1/file/upload` 使用仅 Basic 鉴权（即使应用开启了 `signRequired` 也不要求 `X-Sign`，因为 multipart/form-data 无法按 v1 JSON 整包签名协议构造 bodyHash），`multipart/form-data` 中传 `file`，可选 `bizType`（默认 `file`）作为业务类型目录，可选 `ticketTTL`（正整数秒，自定义返回下载地址的票据有效期，不传时使用 `File.TicketTTL`；也可通过查询参数 `ticketTTL` 传入）。文件写入网关映射卷的 `<RootPath>/<appId>/<bizType>/<yyyymmdd>/<uuid><ext>`，返回相对路径 `path` 与带临时票据的下载地址 `url`（以及 `expiresAt`）。`RootPath`、单文件大小上限、票据有效期和下载地址前缀见下方 `File` 配置。

`/v1/file/download` 不校验 Basic，只校验 `ticket` 的签名、有效期及与 `path` 的绑定关系；票据过期或不匹配返回参数错误。下载成功直接返回文件流，失败仍返回统一信封；支持可选查询参数 `filename` 覆盖响应头 `Content-Disposition` 中的下载文件名（会清理路径与控制字符，为空或超过 255 字节时回退存储文件名）。

`/v1/file/download-url` 使用 Basic 鉴权；应用开启 `signRequired=true` 时复用与 gateway 相同的签名校验，请求体为 `{"path":"<appId>/...","timestamp":...,"nonce":"..."}`，`X-Sign` 的 canonical path 为 `/v1/file/download-url`。允许申请当前应用目录内的已存在文件，或 `File.SharedDownloadPrefixes`（默认 `iecscope/tmp/exports`、`iecscope/tmp/imports`）公共前缀下的已存在文件，返回相对路径、带临时票据的下载地址及过期时间。`iecscope` 台账问题明细/源文件与导出文件使用公共前缀，前端通过本接口换取临时下载地址。

`/v1/file/download-url/batch` 使用同样的 Basic + 可选签名鉴权，请求体 `{"paths":["<appId>/...", ...],"timestamp":...,"nonce":"..."}`，`X-Sign` 的 canonical path 为 `/v1/file/download-url/batch`，单次最多 100 条。成功时外层 `code=0`，`items` 与入参顺序一一对应，每项包含原样回显的 `path`、成功时的 `url`/`expiresAt`，失败时的非 0 `code`/`msg`；单项失败不影响其它项，同一批次的 `expiresAt` 相同。

```json
{
  "method": "modbus.readHoldingRegisters",
  "data": {"modbusCode": "", "address": 0, "quantity": 2},
  "tid": "demo-1"
}
```

统一响应：

```json
{"code": 0, "msg": "ok", "data": {}, "tid": "demo-1", "timestamp": 1761120000000}
```

业务错误统一 HTTP 200，结果看 `code`；所有响应带 `X-Request-Id`。响应体的 `tid` 回显请求体中的业务请求号，请求未传时省略；它不写入响应头。`X-Request-Id` 只描述单次 HTTP 请求，由中间件生成或复用请求头，与 body 中的业务请求号 `tid` 无关；`tid` 原样转发给下游，并在响应体中回显。

应用签名为按应用配置的可选能力。`signRequired=false` 时沿用 Basic 鉴权；启用后 `/v1/gateway`、`/v1/file/download-url`、`/v1/file/download-url/batch` 等 JSON 接口需要携带 `X-Sign: v1:<hex>` 头，`timestamp`/`nonce` 放在 body 中，签名覆盖原始 body 字节；multipart 上传 `/v1/file/upload` 仍仅校验 Basic。规则与示例见 [`docs/open-api/signature.md`](../../docs/open-api/signature.md)。

### 管理面

```text
POST /open-admin/v1/app/create        创建应用，secret 仅返回一次
GET  /open-admin/v1/app/list          应用列表
POST /open-admin/v1/app/disable       启用/停用
POST /open-admin/v1/app/secret/reset  重置密钥，旧密钥保留 24h
POST /open-admin/v1/app/sign-key/reveal  查看当前 signKey（受配置开关控制，记录审计日志）
```

管理面使用 JWT，默认密钥与 `gtw` / `livegtw` 一致。JWT 失败同样返回 `HTTP 200 + {"code":100110,"msg":"未认证"}`。nginx 默认不转发 `/open-admin/`。

密钥状态：`status=1` 为当前生效记录（`expire_at=NULL`，不过期）；重置后旧记录变为 `status=2` 并保留 24 小时；超过 `expire_at` 的旧记录在凭据刷新时标记为 `status=3`（已失效）。

`web/iecscope` 也提供仅限内网运维的密钥管理入口（连接页抽屉与侧边栏页面），在浏览器直连本管理面完成应用签发、启停、签名开关、密钥重置与 signKey 查看；不得将前端直连管理面暴露到公网。

## 鉴权

```http
Authorization: Basic base64(AppKey:AppSecret)
```

- 密钥只存 sha256，常数时间比较。
- 凭据缓存 60s；管理面变更后立即刷新。
- 停用应用立即返回 `130001`。

## 配置

- `DB`：应用凭据库；本地默认金仓 `zero`，dev/test 自动创建 `open_app`、`open_app_secret`。
- `NacosConfig.IsRegister`：启用后将 HTTP 实例以 `opengtw` 注册到 Nacos，供 HTTP 调用方发现。
- `OpenApiConf`：`app/openapi` 地址。使用 Nacos 时，把 `Endpoints` 换成 `Target: nacos://127.0.0.1:8848/openapi.rpc?namespaceid=public`。
- `SignKeyEncryptionKey` 和 `Redis`：仅在应用启用 `signRequired` 时配置，用于保护签名 key 和 nonce 防重放。
- `SignKeyRevealEnabled`：是否允许管理面查看当前 signKey，默认 `false`；开启后建议只在内网暴露 `/open-admin/`。
- `JwtAuth.AccessSecret`：管理面 JWT 密钥。
- `File.RootPath`：网关映射卷根目录，默认 `/opt/nfs`；文件按 `<appId>/<bizType>/<yyyymmdd>/<uuid><ext>` 分目录存放。
- `File.MaxSize`：单文件大小上限，默认 100 MiB；文件上传路由在契约中单独配置 `maxBytes: 1073741824`（1 GiB）、`timeout: 300s`，调整上限时需同步修改 `opengtw.api`。
- `File.TicketTTL`：下载临时票据有效期，单位秒，默认 3600；上传接口可通过 `ticketTTL` 参数按需申请更长有效期（为正整数秒）。
- `File.DownloadUrl`：下载地址前缀，默认 `/v1/file/download`；可配置为完整外网 URL。
- `File.TicketSecret`：票据加密密钥；留空时从 `JwtAuth.AccessSecret` 按用途派生，生产建议独立配置。
- `MaxBytes`：其余路由沿用全局 1 MiB 上限。

## 本地启动

```bash
# 1. 转发服务（先启动需要调用的下游）
cd app/openapi && go run . -f etc/openapi.yaml

# 2. HTTP 网关
cd app/opengtw && go run . -f etc/opengtw.yaml

# 3. 控制台
cd web/openapi && npm run dev
```

默认配置连接本机金仓 `zero` 库。没有金仓时，可复制一份本地配置，把 `DB.DataSource` 换成 SQLite，并按需补充签名配置：

```yaml
DB:
  DataSource: file:./opengtw-local.db?cache=shared&parseTime=true&_loc=auto
# 至少 32 字节；一旦用于创建签名应用就不要更换
SignKeyEncryptionKey: local-dev-sign-key-encryption-key-32-bytes-min
# 本地需要从管理面查看 signKey 时开启（默认 false）
SignKeyRevealEnabled: true
Redis:
  Host: 127.0.0.1:6379
  Type: node
```

dev 模式启动会自动迁移 `open_app`、`open_app_secret`。只验证 Basic 鉴权时不需要 Redis；验证 `signRequired` 签名和 nonce 防重放时必须同时启动 Redis。

## 本地 keytool

`cmd/keytool` 直接读配置和凭据库，不依赖 HTTP 管理面、Redis 或 gRPC：

```bash
# 查看应用当前生效的 signKey（key 只写 stdout）
go run ./app/opengtw/cmd/keytool reveal -app app_xxx

# 生成签名 body、canonical、X-Sign 和 curl
go run ./app/opengtw/cmd/keytool sign \
  -app app_xxx -method pod.list -data '{"pageSize":10,"pageNum":1}' \
  -secret sec_xxx

# 签名后直接调用网关，形成本地闭环
go run ./app/opengtw/cmd/keytool sign \
  -app app_xxx -method pod.list -data '{"pageSize":10}' \
  -secret sec_xxx -send
```

默认读取 `app/opengtw/etc/opengtw.yaml`；在其他目录执行时用 `-f` 指定。工具需要能读到 `SignKeyEncryptionKey`，否则只能拿到“签名密钥未配置”的错误。`signKey` 是敏感凭据，工具只把 key 写到 stdout，提示和错误写到 stderr。

> keytool 直接读配置和凭据库，不受管理面 `SignKeyRevealEnabled` 开关限制；能拿到配置和数据库访问权限的人本来就能解密。开关只用于约束 HTTP 管理面。

## 相关文档

- [开放平台文档](../../docs/open-api/README.md)
- [Modbus 开放接口](../../docs/open-api/modbus.md)
- [转发服务](../../app/openapi/README.md)
- [控制台](../../web/openapi/README.md)
