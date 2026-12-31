# IEC 104 测试环境预设设备与点位初始化

本文档说明 330KV 测试环境预设设备、点位映射和 TDengine 子表 TAG 的初始化/刷新方式。当前测试环境只有 `330KV` 一个业务场站，脚本和流程均按单站单车链路（`330kv-link-1`）维护。

> **提交约束**：真实 IP、账号、密码、数据库名等连接信息只放在本地配置或环境变量中，禁止写入仓库文件、SQL 文件或 PR。

## 1. 文件职责

| 文件 | 用途 |
| --- | --- |
| `model/sql/iec_init.sql` | 仅初始化/补齐基础业务类型字典（`__unassigned__`、`telesignal`、`telemetry`、`alarm`、`normal`），MySQL / PostgreSQL 通用，不包含设备与点位数据，幂等可重复执行 |
| `scripts/iec_preset_seed.py` | 330KV 设备/点位目录生成器，按当前关系库表结构生成包含 `point_id`、`binding_hash` 的幂等 SQL |
| `scripts/iec_preset_refresh.py` | 一键刷新 CLI：生成 SQL、写入关系库、校验映射与 `binding_hash`，并按需清理过期 TDengine 子表 |
| `scripts/iec_preset_config.example.json` | 本地配置模板（仅占位符，无真实连接信息）；复制为本地忽略文件后填写 |
| `model/sql/init_104_point*.sql` | 由脚本按本地配置生成的产物，已加入 `.gitignore`，不入库、不提交 PR |

表结构由 GORM 模型 AutoMigrate 管理，SQL 不包含建表语句。

## 2. 本地配置

复制模板并按本地环境填写：

```bash
cp scripts/iec_preset_config.example.json scripts/iec_preset.local.json
```

`scripts/iec_preset*.local.json` 已被 `.gitignore` 忽略。字段说明：

| 字段 | 说明 |
| --- | --- |
| `station` | 业务站点标识，当前测试环境固定为 `330KV` |
| `dept_code` | 机构编码 |
| `link_key` | 从站链路稳定业务键，`link_id = "h" + base36(link_key)` |
| `link_host` / `link_port` | 从站地址，写入链路表 `iec_link`（点位映射表不再保存 host/port） |
| `coa` | 公共地址，范围 1~65535 |
| `voltages` | 电压等级数组，从高到低，如 `[330, 110, 35, 10]` |
| `line_counts` | 各电压等级出线数量，与 `voltages` 一一对应 |
| `transformers` | 主变数量，1~17 |
| `capacitors` | 电容器组数量 |
| `reactors` | 电抗器数量 |
| `station_transformers` | 站用变数量 |
| `db_type` | 关系库类型及 SQL 方言：`mysql`、`postgres` 或 `opengauss`（默认 `mysql`，兼容 `pgsql`/`postgresql` 与 `gaussdb`/`open_gauss` 别名） |
| `db_host` / `db_port` / `db_user` / `db_password` / `db_name` | 关系库连接信息（MySQL / PostgreSQL / openGauss 均可），仅本地配置/环境变量提供 |
| `tdengine_targets` | 业务侧实际使用的 TDengine REST 目标数组，每项 `user:password@host:port` |
| `tdengine_db` | 业务侧实际使用的 TDengine 数据库名（不是本机测试 TDengine） |

也可使用环境变量：`IEC_PRESET_CONFIG`、`IEC_PRESET_LINK_HOST`、`DB_TYPE`、`DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME`（兼容 `MYSQL_*`、`PG*`）、`TDENGINE_TARGETS`、`TDENGINE_DB`。命令行参数优先级高于配置文件和本地环境变量；`--db-*` 兼容旧参数 `--mysql-*`。

## 3. 数据约定

- **业务类型**：仅使用基础业务类型，当前点位均为监视方向 ASDU，不包含 `control`（控制类点表由用户侧维护）。
  - `__unassigned__` 未分配（TDengine TAG 默认值）
  - `telesignal` 遥信
  - `telemetry` 遥测
  - `alarm` 告警
  - `normal` 普通
- **主键**：`iec_device.id`、`iec_device_point_mapping.id`、`iec_business_type.id` 全部为无连字符 32 位小写 UUID v7，格式与 `common/tool.SimpleUUID()` 一致；生成结果确定，重复生成保持稳定。
- **设备业务键**：`device_id` 保持可读格式 `<station>_<间隔编码>_<设备编码>`（如 `330KV_T1_YSP`），TDengine `tag_device_id` 引用该值而非行主键。
- **设备类型**：生成器按设备层级自动写入 `iec_device.device_type` 自由文本，与前端建议值保持统一口径：
  - `一次设备`：主变本体/套管/各侧、断路器、隔离开关、接地开关、母线、互感器、避雷器、线路、电容器组、放电线圈、串联电抗器、电抗器、站用变、有载调压装置；
  - `二次装置`：保护装置、母差保护装置、测控装置、计量/电能计量装置、合并单元、智能终端、故障录波器、重合闸装置、线路保护装置、线路保护测控装置、馈线终端 FTU、测量变送器；
  - `在线监测装置`：主变油色谱等在线监测装置；
  - `采集网关`：SF6 主机等站级采集主机；
  - `传感器`：站内温湿度；
  - `辅助设备`：冷却器、温控器、风机控制模块、火警卡；
  - `其他`：未匹配设备的兜底类型。
  默认 330KV 画像的设备类型分布为 `一次设备=2874`、`二次装置=1773`、`在线监测装置=4`、`采集网关=2`、`传感器=8`、`辅助设备=17`；设备 SQL upsert 会同步更新已有设备的 `device_name` 与 `device_type`。
- **链路**：`iec_link` 按 `link_id` 唯一维护链路（`link_key`、`station`、`host`、`port`），生成 SQL 会先幂等 upsert 链路记录再导入点位映射；`link_id = "h" + base36(link_key)`，`link_key` 长度 1~30，仅允许 ASCII 字母、数字、下划线和连字符；`point_id = <link_id>_<coa>_<ioa>`。
- **绑定指纹**：`binding_hash = b + 左补零到 50 位的 base36(sha256(point_id \x1f device_id \x1f business_type))`，与 `common/iec104/util/binding.go` 的 `BindingHash` 完全一致；`device_id`/`business_type` 为空或非法时按 `__unassigned__` 参与计算；输出固定 51 字符。设备或业务类型变化时必须同步重算 `binding_hash`。
- **点位命名**：正式变电站风格，不带站前缀；主变使用 `#1主变`、出线使用 `#10出线`，不使用“第几回”。10kV/35kV 使用过流/零序保护，不使用距离保护。
- **点位覆盖**：主设备、部件、保护/测控/计量/合并单元/智能终端等层级；包含温湿度、氧气、SF6、油色谱、风机、火警等动环点位。
- **点位类型**：按 TDengine IOA 区间分布写入 `point_type`，编号与 `iecscope.PointType` 枚举一致（单点/双点/步位置/位串/归一化/标度化/浮点/累计量/保护事件/成组事件等），刷新时同步更新已有映射。
- **默认规模**（330KV 画像）：4678 个设备，14804 个点位映射（`telemetry=12300`、`telesignal=1948`、`alarm=556`），TDengine 活跃链路重建后约 13000 张子表。
- **生成的 SQL 幂等且安全**：基础业务类型 `ON DUPLICATE KEY UPDATE`；链路按 `link_key` / `link_id` upsert `iec_link`；设备按业务唯一键 upsert（含 `device_name`、`device_type`、`dept_code`）；点位映射按 `(link_id, coa, ioa)` 先更新目标链路记录（含 `point_id`、`binding_hash`、`point_name`、`device_id`、`business_type`、`point_type`、`dept_code`，并复活软删除行），再补齐确实不存在的地址，不再写入 `host`/`port` 列。不会删除同站其他链路或其他场站数据；需要重建目标链路映射时使用刷新脚本的 `--cleanup-link`。

## 4. 生成 330KV 设备点位 SQL

使用本地配置生成，命令中不出现真实连接信息：

```bash
python3 scripts/iec_preset_seed.py \
  --config scripts/iec_preset.local.json \
  --sql-out model/sql/init_104_point_330kv.sql \
  --out-dir /tmp/iec_preset_330kv
```

生成文件的 `host` 来自本地配置的 `link_host` 或 `--link-host`/`IEC_PRESET_LINK_HOST`。参数说明：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--config` | 空 | 本地 JSON 配置文件路径，也可用 `IEC_PRESET_CONFIG` |
| `--station` | 配置/`330KV` | 业务站点标识，当前测试环境为 `330KV` |
| `--dept-code` | 配置/`dept-330kv` | 机构编码，写入设备与点位映射 |
| `--link-key` | 配置/`330kv-link-1` | 从站链路稳定业务键，`link_id` 默认由它推导 |
| `--link-id` | 空 | 可选，显式指定 `link_id` |
| `--link-host` | 取自配置/环境变量 | 从站 host，写 SQL 时必填 |
| `--link-port` | `12404` | 从站 port |
| `--coa` | `1` | 公共地址，范围 1~65535 |
| `--voltages` | `330,110,35,10` | 电压等级列表（从高到低，逗号分隔），决定命名及保护配置档位 |
| `--line-counts` | `30,54,60,96` | 各电压等级出线数量，与 `--voltages` 对应 |
| `--transformers` | `4` | 主变数量，1~17 |
| `--capacitors` | `12` | 电容器组数量 |
| `--reactors` | `4` | 电抗器数量 |
| `--station-transformers` | `4` | 站用变数量 |
| `--db-type` | `mysql` | 关系库 SQL 方言：`mysql`、`postgres` 或 `opengauss`（也可由配置/环境变量指定） |
| `--sql-out` | 空 | 输出初始化 SQL 文件路径（生成文件已被 gitignore） |
| `--out-dir` | 空 | 可选，输出 `devices.tsv`（`device_id`、`device_name`、`device_type`、`dept_code`）/ `points.tsv` 目录 |

说明：
- 330KV 默认画像固定生成 14804 个点位；如调整电压等级/出线等参数导致设备信号组合不足，脚本按实际组合生成，不补造重复点位。
- 点位类型严格对应测试 TDengine IOA 区间分布（单点/双点/步位置/位串/归一化/标度化/浮点/累计量/保护事件等）。
- 生成 SQL 支持以下方言：
  - MySQL：使用 `ON DUPLICATE KEY UPDATE`、`UPDATE ... JOIN` 等 MySQL 语法；
  - PostgreSQL：配置 `"db_type": "postgres"` 或传 `--db-type postgres`，生成 `ON CONFLICT ... DO UPDATE`、`UPDATE ... FROM` 等 PostgreSQL 语法；
  - openGauss A 模式：配置 `"db_type": "opengauss"` 或传 `--db-type opengauss`，驱动复用 `psycopg`/`psycopg2`，生成 `ON DUPLICATE KEY UPDATE ... EXCLUDED`、`UPDATE ... FROM` 等 openGauss 兼容语法（设备 upsert 不更新主键字段）。

## 5. 一键刷新关系库与 TDengine 子表

`scripts/iec_preset_refresh.py` 调用同一个生成器，先应用关系库 SQL 并校验 `binding_hash`，再按参数处理 TDengine 子表。

依赖（仅写关系库时需要）：
- MySQL：`pip install pymysql`
- PostgreSQL / openGauss：`pip install psycopg` 或 `pip install psycopg2`

先干跑确认生成结果：

```bash
python3 scripts/iec_preset_refresh.py \
  --config scripts/iec_preset.local.json \
  --sql-out /tmp/init_104_point.sql --dry-run
```

刷新已有测试环境（推荐顺序）：

1. 备份关系库点位映射/设备数据与异常 TDengine 子表数据。
2. 执行关系库刷新（默认只更新关系库并只读校验 TDengine，不主动删除子表）：

```bash
python3 scripts/iec_preset_refresh.py \
  --config scripts/iec_preset.local.json
```

3. 如存在绑定关系变更或历史遗留的旧 `binding_hash` 子表，且确认旧版本数据可清理/已备份，使用定向清理（只删除目标点位中 TAG 与当前关系库不一致的 TDengine 子表，不影响其他链路）：

```bash
python3 scripts/iec_preset_refresh.py \
  --config scripts/iec_preset.local.json \
  --prune-stale-subtables
```

4. 彻底清空目标 TDengine 库全部子表（危险，仅在明确需要重建时使用，原行为）：

```bash
python3 scripts/iec_preset_refresh.py \
  --config scripts/iec_preset.local.json \
  --reset-subtables
```

5. 如刷新的是正在运行的链路，重启 `ieccaller` 或调用 `ClearPointMappingCache` 清映射缓存；随后启动/等待活跃链路按当前映射写入并重建缺失子表。
6. 刷新后脚本会自动输出关系库与 TDengine 的只读校验结果；也可按下文第 6 节 SQL 复核。

常用可选参数：

| 参数 | 说明 |
| --- | --- |
| `--config` | 本地 JSON 配置路径，也可用 `IEC_PRESET_CONFIG` |
| `--db-type` | 关系库类型及 SQL 方言：`mysql`、`postgres` 或 `opengauss` |
| `--cleanup-link` | 应用 SQL 前仅删除目标 `link_id + coa` 的既有点位映射（保留设备、不影响同站其他链路）；兼容旧参数名 `--cleanup-station` |
| `--prune-stale-subtables` | 仅删除目标点位在当前关系库绑定指纹下已过期的 TDengine 子表 |
| `--reset-subtables` | 删除目标 TDengine 库全部子表（危险） |
| `--skip-subtables` | 跳过全部 TDengine 读/写校验 |
| `--tdengine` | 可重复指定 `user:password@host:port`；覆盖配置/环境变量中的目标列表 |
| `--tdengine-db` | 目标 TDengine 数据库名，取自配置或 `TDENGINE_DB` |
| `--subtable-batch-size` | 默认 200，批量 DROP 子表 |
| `--sql-out` / `--dry-run` | 保存生成的 SQL / 只生成不写库 |

## 6. 刷新后校验

关系库（数据库名由本地配置提供）：

```sql
SELECT l.station, l.link_key, l.link_id, l.host, l.port, COUNT(m.id) AS points,
       COUNT(DISTINCT m.point_name) AS names,
       COUNT(DISTINCT m.binding_hash) AS hashes,
       SUM(CASE WHEN m.device_id = '__unassigned__' THEN 1 ELSE 0 END) AS unassigned_device,
       SUM(CASE WHEN m.business_type = '__unassigned__' THEN 1 ELSE 0 END) AS unassigned_business,
       SUM(CASE WHEN m.point_type = 0 THEN 1 ELSE 0 END) AS unset_point_type
  FROM iec_link l
  LEFT JOIN iec_device_point_mapping m
         ON m.link_id = l.link_id AND m.is_deleted = 0
 WHERE l.is_deleted = 0
   AND l.station = '330KV'
   AND l.link_key = '330kv-link-1'
 GROUP BY l.station, l.link_key, l.link_id, l.host, l.port;

SELECT COUNT(*) AS devices
  FROM iec_device
 WHERE is_deleted = 0 AND station = '330KV';

SELECT code, name FROM iec_business_type WHERE is_deleted = 0 ORDER BY sort;
```

TDengine（目标库名替换为 `<tdengine-db>`）：

```sql
-- 子表数量（默认活跃链路重建后约 13000）
SELECT COUNT(*) FROM information_schema.ins_tables
 WHERE db_name = '<tdengine-db>' AND stable_name IS NOT NULL;

-- 按 link_id 查子表 TAG 分布，确认与目标 link_id 一致
SELECT tag_value, COUNT(*) FROM information_schema.ins_tags
 WHERE tag_name = 'tag_link_id' GROUP BY tag_value ORDER BY COUNT(*) DESC;

-- 应返回 0，确认无未分配设备/业务类型 TAG
SELECT COUNT(*) FROM information_schema.ins_tags
 WHERE tag_name IN ('tag_device_id', 'tag_business_type')
   AND tag_value = '__unassigned__';

-- 同一 (point_id, binding_hash) 不应落在多张子表
SELECT tag_point_id, tag_binding_hash, COUNT(*) AS table_cnt
  FROM information_schema.ins_tags
 WHERE tag_name = 'tag_binding_hash'
 GROUP BY tag_point_id, tag_binding_hash
HAVING COUNT(*) > 1;
```

## 7. 330KV 链路初始化顺序

1. 执行 `model/sql/iec_init.sql` 初始化基础业务类型。
2. 使用第 4 节命令生成 330KV SQL 并执行（或使用第 5 节刷新脚本）。
3. 在 `ieccaller.yaml` 中为 330KV 从站配置 `Station: 330KV` 和 `LinkKey: 330kv-link-1`；`LinkKey` 必须与生成 SQL 的 `--link-key` 一致，创建后不要随意修改。
4. 启动/重启 `ieccaller`，等待数据写入后执行第 6 节校验。
