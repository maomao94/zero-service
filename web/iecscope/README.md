# 动环数据台（web/iecscope）

IEC 104 动环数据的查询、监控与运维前端，对接 `app/iecscope` 与 `app/ieccaller`，经 `app/opengtw` + `app/openapi` 开放网关访问。

## 前端技术底座

- **UI 组件库**：Ant Design 6（`antd`）。表格、选择器、分页、Modal/Drawer、Tag、Badge、Progress、Spin、Skeleton、Alert、Segmented、Typography 等基础控件全部使用开源标准实现，三套主题通过 `ConfigProvider` 主题算法 + `styles.css` 主题变量统一适配。
- **数据请求库**：`@tanstack/react-query`。全局 `QueryClient` 统一管理请求缓存、去重、竞态、取消与加载/错误状态；接口方法封装仍在 `src/lib/api.ts`。
- **游标分页**：统一使用 `src/hooks/useCursorQueries.ts` + `src/components/CursorPagination.tsx`。多个 Tab 各自独立游标实例，仅向表格暴露当前页数据；禁止页面重复实现 `requestSeqRef`/游标栈/上一页下一页按钮与每页条数下拉。
- **图表与图标**：`echarts` / `echarts-for-react`；图标使用 `lucide-react` 与 `@ant-design/icons`。
- **时间展示口径**：关系库/管理类元数据时间在前端渲染阶段通过 `src/lib/format.ts` 的 `formatDisplayTime` 裁剪到秒级 `yyyy-MM-dd HH:mm:ss`（不改后端返回值）；时序库 `ts` 保持后端原始精度，原样用于展示/排序/图表。
- **目录约定**：`src/components/` 只保留对 Ant Design 的业务行为薄封装（联动选择、必填时间范围、二次确认弹窗等）；筛选区统一使用 `FilterField` + Ant Design `Row/Col` 栅格布局；`src/hooks/` 放通用状态/分页 hook；`src/lib/` 放请求、主题、格式化工具；`src/pages/` 放页面。基础能力能由开源库直接提供时不再自研。

## 功能

- 状态概览：站点规模、点位规模、场站点位分布与快捷入口
- 场站 / 链路目录：按站点查看采集链路与点位规模；两个页面均可下发测试命令与总召唤（场站需先选链路，总召唤二次确认）
- 点位映射：关系库映射分页检索、点位 ID 模糊/精确匹配、展示点位 ID 与当前绑定指纹、新增/编辑（设备或业务类型变化时重算 `binding_hash`）、历史指纹子表列表（`listPointSubtables`）、当前子表结构与标签查看（`describePointSubtable`，点位管理列表、设备详情关联点位列表、「绑定点位」弹窗与设备/业务类型「关联点位」抽屉均支持）、按 `point_id + binding_hash` 清空点位数据/删除点表、批量清缓存、按筛选条件导出台账（需先选择场站）
- 设备管理 / 业务类型：设备与业务类型维护，设备类型为业务自定义自由文本（新增/编辑必填，支持常用建议与过滤），设备列表分页与详情、设备下拉均展示设备类型，设备管理支持跳转导入中心上传台账与按筛选条件导出
- 导入中心：设备表台账 / 点表台账模板下载、上传网关文件、异步导入任务列表（按台账类型/状态筛选、状态、顶部状态文案与右侧百分比、细长进度条及已处理行数、新增/更新/重复跳过/校验忽略统计、问题明细下载与失败原因），待处理/导入中任务因流式处理不预统计总行数而展示动态圆环、已处理行数及每秒滚动的已等待/已用时间，支持停止导入任务（跨实例 MQTT 路由），单实例并发上限默认 5，任务超过 24 小时未闭环自动标记失败
- 下载中心：设备表台账 / 点表台账异步导出（默认 CSV，接口支持 XLSX/CSV），创建导出任务时可补充筛选条件（设备表选填场站/设备/关键词；点表必须选择场站，可加链路/业务类型/点位类型/点位/关键词），任务列表展示顶部状态/行数与右侧百分比（保留 0.1% 精度）、细长圆角进度条、已导出/总行数、文件大小、过期时间与失败原因，运行中自动轮询刷新进度并每秒滚动展示已等待/已用时间，支持停止导出任务并清理临时文件，单实例并发上限默认 5，完成后可下载
- 实时快照：新增 Tab 后每个 Tab 独立维护点位类型、场站、链路、业务类型、点位与设备筛选条件，批量查看最新值与品质标志；展示主值、点位名称与全部信息体字段（成组启动事件/输出电路解析位逐列展示），支持多 Tab 对比、游标分页与拖拽表头调整列宽
- 曲线分析：先选点位类型，最多 5 个点位同图对比，原始点或窗口降采样，支持 CSV 导出
- 原始记录：排查 / 审计 / 回放，每个 Tab 独立筛选；按点位类型查单/多点位或整类记录，支持传送原因与主值三态/双点状态/开闭区间过滤、动态列集合、拖拽列宽与游标分页，始终返回协议 `bodyRaw`
- 告警：查询单点、双点和短浮点告警事件，支持范围、告警类型、时间过滤、排序与游标分页
- 统计分析：类型统计、点位统计、累计量、模拟量、计数统计
- 存储运维：TDengine 容量、超表/子表统计、超表数据块占用与压缩统计、超表数据行数对比图、按超表清空数据；运行态写入/查询吞吐（1s 自动刷新，速率按最近 1 分钟滑动窗口对累计值做差，最近 30 分钟速率曲线（支持时间轴拖拽/滚轮缩放））、集群节点/VGroup、正在执行的 SQL（`perf_queries` 含写入、查询、删除等操作）、接入应用明细、物化聚合 TSMA 列表与删除、流式计算列表/启停/删除（TSMA 内部流禁用直接操作）；进入页面自动加载除数据指标外的全部接口，数据指标通过超表统计表格「查询数据量」按当前页或行内「统计」按需触发
- 服务管理：Docker 运行节点、容器与镜像查看、容器启停/重启/日志/详情（含 CPU/内存实时曲线与 CSV 导出）/删除容器或镜像
- 密钥管理：连接页与侧边栏均可打开开放网关密钥管理（仅限内网运维），支持粘贴管理 JWT 或基于 `JwtAuth.AccessSecret` 在浏览器本地签发 HS256 管理 Token，管理当前 opengtw 应用的创建、启停、请求签名开关、密钥重置与 signKey 查看，并可将凭据一键填入连接设置
- 控制指令：11 类 IEC 104 控制命令下发与本次会话记录
- SQL 管理器：只读 SQL、对象树（`ListTables` + `DescribeTable`）、执行历史
- 数据字典：点位类型、ASDU、品质等固定枚举
- 页面标签栏：打开过的菜单以横向标签保留，关闭前切换不会丢失查询条件与结果；中键或标签上的 × 可关闭

页面操作说明与截图见 [`docs/iec104/iecscope-web.md`](../../docs/iec104/iecscope-web.md)。

## 连接配置

首次打开会进入连接页，左下角「连接设置」可重新修改：

- 网关地址：留空表示同源，由 nginx 反代 `/v1/` 到 opengtw
- App ID / App Secret：动环只读应用凭据，仅保存在当前浏览器 localStorage
- 签名密钥（Sign Key）：可选；网关应用启用 `signRequired` 时填写，用于对 `/v1/gateway` 及文件 JSON 接口（`/v1/file/download-url`、`/v1/file/download-url/batch`）请求做 HMAC-SHA256 签名；`timestamp`、`nonce` 随请求体一同签名并发送；留空时仅走 Basic 鉴权，文件上传接口始终仅走 Basic 鉴权

也可在构建时通过 `VITE_GATEWAY_URL`、`VITE_APP_ID`、`VITE_APP_SECRET`、`VITE_APP_SIGN_KEY` 预置。

### 开放网关密钥管理（仅限内网运维）

首次部署尚无应用凭据时，点击连接页的「管理开放网关密钥」即可在不部署 `web/openapi` 的情况下签发应用凭据；登录后也可在侧边栏「密钥管理」中进行日常管理。该模块直接调用当前网关的 `/open-admin/v1` 管理接口：

- 管理鉴权支持粘贴已有管理 JWT，或输入 `JwtAuth.AccessSecret` 在浏览器本地签发 HS256 短时 Token（本地签发模式默认预填与仓库 opengtw/gateway 测试配置一致的 AccessSecret，可通过 `VITE_OPENAPI_ADMIN_SECRET` 覆盖；AccessSecret 仅用于内存签名，不落盘；管理 JWT 保存在当前浏览器 localStorage）
- 支持应用列表、创建应用（可同时签发 Sign Key）、启用/停用、开启/关闭请求签名、重置密钥（旧密钥保留 24 小时）与查看当前 signKey（需服务端开启 `SignKeyRevealEnabled`）
- 创建/重置操作返回的 App ID、App Secret 与 Sign Key 仅在页面展示与复制，不写入浏览器存储；可一键填入连接设置。查看签名密钥结果只提供复制，不提供回填
- App Secret 仅存 sha256 摘要，无法查看，只能通过重置生成新密钥；Sign Key 可通过查看接口读取
- 当前生效的 App Secret 与 Sign Key 不自动过期；重置密钥后旧密钥保留 24 小时，期间新旧密钥同时可用，超时后旧密钥失效
- 管理面与开放面同端口，nginx 默认不转发 `/open-admin/`，因此管理面地址需填写 opengtw 直连地址（如 `http://<opengtw-host>:11005`）；前端直连 opengtw 本身不合规，该模块只允许在可信内网使用，不得暴露到公网

## 本地开发

```bash
cd web/iecscope
npm install
npm run dev   # http://127.0.0.1:5183
```

开发态 `/v1` 代理到 `http://10.10.1.213:11005`。

## 构建与部署

```bash
cd web/iecscope
npm run build
# 将 dist 内容放到 nginx 的独立站点根目录（例如 /usr/share/nginx/html/iecscope/）
# 本地部署目录为 deploy/nginx/dist/iecscope，由 web-gateway 容器在 8092 端口托管
```

nginx 以独立端口根路径部署（例如 8092），产物 `base` 使用默认 `/`：

```nginx
server {
    listen 8092;
    root /usr/share/nginx/html/iecscope;

    location / {
        try_files $uri $uri/ /index.html;
    }
    location = /index.html {
        add_header Cache-Control "no-cache" always;
    }
    location /assets/ {
        try_files $uri =404;
        expires 7d;
    }
}
```

页面通过「连接设置」里的网关地址访问 `${网关地址}/v1/gateway`；8091/8092 端口连接页默认回落到同主机 80 端口，该端口已配置 `/v1/` 反代时可直接连接。若希望 8092 同源访问 `/v1/`，在该 server 内补充 `/v1/` 反代到 opengtw 即可。测试环境访问地址为 `http://10.10.1.213:8092/`，本地为 `http://127.0.0.1:8092/`。

## 注意

- `iecscope.queryRaw` 仅在测试环境开启（`iecscope.yaml` 的 `RawQueryEnabled: true`），生产必须保持 `false`。
- `queryRaw` 限额：默认 500 行 / 上限 5000 行，超时默认 5s / 上限 30s，单元格超过 `cellMaxChars` 裁剪；越界按上限执行，不报错。
- `listTables` 只返回超表摘要，字段/标签与 DDL 通过 `describeTable` 按需获取。
- 清空点位数据（`clearPointSubtable`）、删除点表（`deletePointSubtable`）、清空超表（`clearStableData`）不可恢复，页面要求逐字输入目标名称确认；生产环境应通过网关访问控制限制可调用应用。
- 网关的 Basic 鉴权只校验应用有效性，不区分应用可调用的 method；SQL 查询的红线由 `RawQueryEnabled` 兜底。
- 开放网关密钥管理模块直连 opengtw 管理面 `/open-admin/v1`，仅限内网运维使用；前端直接连接 opengtw 本身不合规，不得暴露到公网。若后续需要公网或生产使用，应改为后端代理并收紧访问控制。
