# 开放平台控制台

`web/openapi` 是 `app/opengtw` 的配套调试控制台，用于验证开放 API、管理应用凭据和查阅错误码。仅限开发/测试环境使用。

## 功能

调试 IEC 104 设备、点位台账的新增或更新接口时，须将示例中的 `deptCode` 替换为目标机构编码。更新已有记录时也要传入该字段。

- **连接设置**：Base URL 支持当前站点同源、本地直连和自定义环境；实时验证 `/v1/health`。
- **网关状态**：顶栏实时显示网关可达性与耗时，点击可重新检测。
- **接口测试**：按服务选择接口，展开能力分组，或直接跨服务搜索。选中接口后可查看请求与响应契约、编辑 JSON，并用 Ctrl/⌘ + Enter 执行请求。修改类接口与内部运维方法保留二次确认；内部运维方法额外展示「内部」标记与风险横幅。
- **响应面板**：HTTP 状态、业务错误码、耗时、大小、`X-Request-Id`；数据/原始响应/错误说明/请求回显四个视图，JSON 语法高亮。
- **请求历史**：最近 50 条，支持搜索、method 与状态过滤、回填重放；只存 method、data、状态等，不存 secret。
- **应用管理**：JWT 鉴权，创建应用、启停、重置密钥、分页查询；secret 仅在创建/重置后展示一次，开启签名的应用在服务端 `SignKeyRevealEnabled=true` 时可审计查看当前 signKey。
- **错误码速查**：BC=30 开放平台与常用 extproto 错误码、语义 HTTP 映射、处理建议和基础设施折叠规则。

目录收录 141 个接口，包括 Podman 15 个、Modbus 23 个、GIS 24 个、IECScope 48 个和 IECCaller 31 个。统一通过 `POST /v1/gateway` 执行。实际可调用的方法由当前环境配置决定。

- Modbus 支持 15 个 I/O 方法、3 个寄存器换算方法和 5 个链路配置管理方法。
- GIS 的 24 个方法通过 `GisConf` 接入 GIS 服务。
- IECScope 覆盖动环目录、时序查询、统计聚合、字典、导入中心与存储运维；`queryRaw`、`deletePointSubtable`、`clearPointSubtable`、`clearStableData` 等内部运维方法在目录中带「内部」标记和风险横幅。
- IECCaller 覆盖 IEC 104 控制指令、点位映射、设备维护与字典查询。

## 技术栈与端口

- React 18 + TypeScript + Vite 6
- 开发端口：`5181`
- 生产路径：`/openapi/`

## 本地开发

```bash
cd web/openapi
npm install
npm run dev
```

打开 http://127.0.0.1:5181 。

开发态 Vite 已代理：

| 前缀 | 目标 |
| --- | --- |
| `/v1` | `http://127.0.0.1:11005` |
| `/open-admin` | `http://127.0.0.1:11005` |

只要 opengtw 已启动，Base URL 保持「当前站点」即可，不需要处理浏览器跨域。

### 本地依赖

启动待调试接口对应的下游服务，并核对 `app/openapi/etc/openapi.yaml` 中的 gRPC 地址。

```bash
# 终端 1：gRPC 转发服务
cd app/openapi && go run . -f etc/openapi.yaml

# 终端 2：HTTP 网关（本地默认金仓 zero 库；dev/test 自动建表）
cd app/opengtw && go run . -f etc/opengtw.yaml
```

管理面 JWT 需使用与 `etc/opengtw.yaml` 中 `JwtAuth.AccessSecret` 相同的密钥签发。

## 构建与部署

```bash
cd web/openapi
npm run build

# 或在仓库根目录统一构建所有前端
bash deploy/nginx/build-web.sh openapi
```

构建时 Vite `base` 固定为 `/openapi/`，产物复制到 `deploy/nginx/dist/openapi`，由 nginx 静态托管：

- 控制台：`/openapi/`
- 健康检查：`/health/openapi` → opengtw `/v1/health`
- 开放 API：`/v1/` → opengtw `11005`
- 管理面：`/open-admin/` 默认返回 404，不对外转发

## 安全约束

- App ID / Secret / 管理 JWT 只保存在当前浏览器 `localStorage`，不会发送到其他存储。
- 页面明确标记「仅限测试环境」，**不要部署到生产环境**。
- 请求历史不保存 secret，也不保存完整响应体。
- 管理面能力依赖同源 nginx 代理；如果生产不转发 `/open-admin/`，控制台的应用管理页不可用。

## 开发约束

1. method 清单分文件维护：Podman / Modbus 在 `src/lib/methods.ts`，GIS 在 `src/lib/gisMethods.ts`，IECScope 在 `src/lib/iecscopeMethods.ts`，IECCaller 在 `src/lib/ieccallerMethods.ts`，均需与 `app/openapi/internal/dispatch` 人工同步。
2. `src/lib/errors.ts` 必须与 `third_party/extproto.proto`、`common/errx/codec.go` 同步。
3. 路径型站点不能按端口推导地址，生产访问必须使用 `/openapi/`；工作台通过 `VITE_OPENAPI_URL` 覆盖开发地址。
4. 跨域直连需要 opengtw 开启 CORS；本地开发优先使用 Vite 同源代理。
5. proto 注释标注「仅限内部运维 / 禁止通过开放网关对外暴露」的方法，目录保留调试入口但必须设置 `risk` 文案，页面会展示「内部运维」标记、风险横幅和独立确认弹窗。

## 目录

```text
web/openapi/
├── package.json
├── vite.config.ts          # 5181、/v1 与 /open-admin 代理、构建 base
├── index.html
└── src/
    ├── App.tsx             # 三个页签与调试主流程
    ├── components/         # 连接、方法、请求、响应、历史、弹窗等
    ├── pages/              # 应用管理、错误码速查
    ├── lib/
    │   ├── http.ts         # Basic/Bearer 请求、信封解析、健康检查
    │   ├── methods.ts      # Podman / Modbus method 清单与示例（需与后端同步）
    │   ├── gisMethods.ts   # GIS 24 个方法
    │   ├── iecscopeMethods.ts  # IECScope 48 个方法
    │   ├── ieccallerMethods.ts # IECCaller 31 个方法
    │   ├── errors.ts       # 错误码表
    │   ├── storage.ts      # localStorage 设置与历史
    │   └── format.ts       # 时间/大小/JSON 辅助
    ├── types.ts
    └── styles.css
```
