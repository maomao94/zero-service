# IecScope gRPC 接口测试指南

## 一、Proto 定义逻辑问题修复总结

### 1. 修复 ConsumptionSample.point_id 注释 ✅
**问题**：注释"group_by=POINT 时有值"会误导用户以为 QueryConsumption 支持 POINT 分组。

**修复前**：
```protobuf
// 点位全局唯一标识，group_by=POINT 时有值。
string point_id = 4 [json_name = "pointId"];
```

**修复后**：
```protobuf
// 点位全局唯一标识。QueryPointConsumption 中恒有值（每点位每窗口一行）；
// QueryConsumption 中恒为空（不支持 group_by=POINT）。
string point_id = 4 [json_name = "pointId"];
```

### 2. 修复 AnalogSample.point_id 注释 ✅
**问题**：同样的问题，该消息被 QueryAnalogStats 和 QueryPointAnalogStats 共用。

**修复前**：
```protobuf
// 点位全局唯一标识，group_by=POINT 时有值。
string point_id = 4 [json_name = "pointId"];
```

**修复后**：
```protobuf
// 点位全局唯一标识。QueryPointAnalogStats 中恒有值（每点位每窗口一行）；
// QueryAnalogStats 中恒为空（不支持 group_by=POINT）。
string point_id = 4 [json_name = "pointId"];
```

### 3. 明确 QueryConsumption scope 注释 ✅
**修复前**：
```protobuf
// 业务过滤范围，scope 缩小统计范围，不允许携带 point_ids。
Scope scope = 1 [json_name = "scope"];
```

**修复后**：
```protobuf
// 业务过滤范围，缩小统计范围。
// 注意：不允许携带 point_ids（点位级统计请用 QueryPointConsumption）。
Scope scope = 1 [json_name = "scope"];
```

### 4. 明确 QueryAnalogStats scope 注释 ✅
**修复前**：
```protobuf
// 业务过滤范围，scope 缩小统计范围，不允许携带 point_ids。
Scope scope = 1 [json_name = "scope"];
```

**修复后**：
```protobuf
// 业务过滤范围，缩小统计范围。
// 注意：不允许携带 point_ids（点位级统计请用 QueryPointAnalogStats）。
Scope scope = 1 [json_name = "scope"];
```

### 5. 添加 QueryCountStats 结果集大小警告 ✅
**修复前**：
```protobuf
// 结果集 = 分组数 × 完整时间桶数，行集由补零逻辑构造，不分页。
message QueryCountStatsReq {
```

**修复后**：
```protobuf
// 结果集 = 分组数 × 完整时间桶数，行集由补零逻辑构造，不分页。
//
// 注意：合理控制时间范围与分组数，避免结果集过大（建议 < 10000 行）。
// 示例：200 个点位（group_by=POINT）× HOUR 粒度 × 30 天 = 144000 行。
message QueryCountStatsReq {
```

### 6. 明确 QueryLatest page_size 注释 ✅
**修复前**：
```protobuf
// 每页条数，默认 200，最大 1000。
int64 page_size = 3 [json_name = "pageSize"];
```

**修复后**：
```protobuf
// 每页条数，默认 200，最大 1000。
// 注意：如果 scope.point_ids 不为空，实际返回条数 ≤ min(page_size, len(point_ids))。
int64 page_size = 3 [json_name = "pageSize"];
```

## 二、测试覆盖情况

### 新增测试文件：complete_coverage_test.go

#### 目录与字典接口（全覆盖）
1. ✅ **ListStations** - 站点目录
   - 基础查询
   - 按 station_id 精确过滤
   - 验证字段完整性

2. ✅ **ListLinks** - 链路目录
   - 按站点查询
   - 按 link_key 精确过滤
   - 验证字段完整性

3. ✅ **ListPoints** - 点位管理
   - 分页查询
   - 关键字搜索（point_id/device_id/device_name）
   - 按 device_id 过滤
   - 按 business_type 过滤
   - 按 link_key 过滤

4. ✅ **ListBusinessTypes** - 业务类型字典（新增）
   - 默认查询（只返回启用项）
   - include_disabled=true（包含停用项）
   - 验证字段完整性

5. ✅ **ListDevices** - 设备下拉（新增）
   - 按站点查询
   - 关键字搜索
   - 按 link_ids 过滤
   - 按 point_ids 过滤（只返回包含这些点位的设备）
   - 验证字段完整性

6. ✅ **ListTables** - 超表目录（新增）
   - 查询全部超表
   - 按 stable 精确查询
   - 验证列与标签结构
   - 验证首列为时间戳

7. ✅ **GetDataDictionary** - 数据字典
   - 查询全部分类
   - 按 category_codes 过滤
   - 验证必需分类存在

#### 数据查询接口（边界场景全覆盖）
8. ✅ **QueryLatest** - 最新快照
   - 只指定站点
   - 指定点位集合（验证返回条数 ≤ min(page_size, len(point_ids))）
   - 按设备过滤
   - 按业务类型过滤
   - 记录始终返回 body_raw

9. ✅ **QuerySeries** - 单点位曲线
   - 正序分页（新增）
   - 验证时间戳递增
   - 降采样（已有测试覆盖）

10. ✅ **QueryRecords** - 按类型查询单/多点位原始记录
    - 倒序分页（新增）
    - 验证时间戳递减

11. ✅ **QueryTypeStats** - 类型统计
    - 指定 point_ids 过滤（新增）
    - 验证统计结果

12. ✅ **QueryPointStats** - 点位统计
    - 不同排序方式的游标不能混用（新增）
    - 验证游标排序方式检测

13. ✅ **QueryConsumption** - 聚合级累计量统计
    - 所有分组维度（NONE/STATION/LINK/DEVICE）（新增）
    - 验证 point_id 恒为空
    - 验证分组字段正确性

14. ✅ **QueryPointConsumption** - 点位级累计量统计
    - 已有测试覆盖

15. ✅ **QueryAnalogStats** - 聚合级模拟量统计
    - 所有分组维度（NONE/STATION/LINK/DEVICE）（新增）
    - 验证 point_id 恒为空
    - 验证 avg ∈ [min, max]

16. ✅ **QueryPointAnalogStats** - 点位级模拟量统计
    - 已有测试覆盖

17. ✅ **QueryCountStats** - 计数统计
    - 所有时间粒度（HOUR/DAY/MONTH/YEAR）（新增）
    - 验证时间桶完整性
    - 验证时间桶递增
    - 验证 bucket 格式
    - SQL 构造单测覆盖 5 种分组 × 4 种粒度（见 countstats_builder_test.go）

18. ✅ **QueryRaw** - 自定义只读 SQL
    - 合法查询
    - SQL 安全校验（拒绝 DROP/UPDATE/系统库/多语句）（新增）

### 现有测试文件

#### integration_test.go
- 基础接口调用验证
- 覆盖大部分接口的正常场景

#### integration_new_test.go
- 点位级统计验证
- 计数统计所有分组维度
- 设备过滤
- 降采样倒序分页边界测试

#### scope_test.go
- 参数解析和校验
- 游标编解码
- 点位类型校验
- 聚合级统计拒绝 point_ids
- 模拟量统计拒绝非模拟量类型
- 窗口游标边界处理

#### analog_verify_test.go
- 模拟量统计验证

#### countstats_verify_test.go
- 计数统计验证

#### countstats_builder_test.go
- 计数统计 SQL 构造单测
- 分组维度 SELECT / PARTITION BY 校验
- 小时/天/月/年窗口子句校验（`INTERVAL(1h)` / `INTERVAL(1d)` / `INTERVAL(1n)` / `INTERVAL(1y)`）

#### queryraw_test.go
- 自定义 SQL 查询测试

## 三、运行测试

### 3.1 环境变量设置

测试需要连接真实的 TDengine 时序库和关系库：

```bash
# 1.213 环境示例（根据实际环境修改）
export IEC_SCOPE_TEST_DSN="taos://root:taosdata@192.168.1.213:6041/iec104?timezone=Asia%2FShanghai"
export IEC_SCOPE_TEST_RELATION_DSN="mysql://user:pass@192.168.1.213:3306/allcore_cp_ng?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai"

# 或 2.199 时序库
export IEC_SCOPE_TEST_DSN="taos://root:taosdata@192.168.2.199:6041/iec104?timezone=Asia%2FShanghai"
```

### 3.2 运行所有测试

```bash
cd app/iecscope/internal/logic

# 运行所有集成测试
go test -v -run TestIntegration

# 运行完整覆盖测试
go test -v -run TestCompleteCoverage

# 运行所有测试（包括单元测试）
go test -v ./...
```

### 3.3 运行单个测试

```bash
# 只测试目录接口
go test -v -run TestCompleteCoverage/ListStations

# 只测试 QueryLatest
go test -v -run TestCompleteCoverage/QueryLatest

# 只测试 QueryCountStats 所有粒度
go test -v -run TestCompleteCoverage/QueryCountStats_AllGranularities
```

### 3.4 跳过集成测试

如果不设置环境变量，测试会自动跳过：

```bash
# 不设置 IEC_SCOPE_TEST_DSN
go test -v ./...
# 输出: SKIP: IEC_SCOPE_TEST_DSN 未设置，跳过集成测试
```

## 四、测试验证要点

### 4.1 SQL 条件闭环检查

每个接口的测试都验证：
- ✅ 过滤条件正确应用（station_id, link_id, device_ids, business_types, point_ids）
- ✅ 分页逻辑正确（page_size, page_token, 游标边界）
- ✅ 排序逻辑正确（正序/倒序，时间戳递增/递减）
- ✅ 聚合逻辑正确（分组维度、窗口切分、统计值范围）
- ✅ 时间范围过滤正确（start_time, end_time）

### 4.2 边界场景验证

- ✅ 空结果集
- ✅ 单条记录
- ✅ 大量数据分页
- ✅ 游标排序方式不匹配
- ✅ 非法参数拒绝
- ✅ SQL 注入防护

### 4.3 数据一致性验证

- ✅ QueryLatest 返回条数 ≤ min(page_size, len(point_ids))
- ✅ QueryConsumption/QueryAnalogStats 中 point_id 恒为空
- ✅ QueryPointConsumption/QueryPointAnalogStats 中 point_id 恒有值
- ✅ QueryAnalogStats 中 avg ∈ [min, max]
- ✅ QueryCountStats 时间桶完整铺满（包括零值桶）
- ✅ 分组字段正确性（DEVICE 分组时 device_id 必有值）

## 五、CI 集成

测试已集成到项目 CI 流程：
- 单元测试（无需数据库）：每次 push 自动运行
- 集成测试（需数据库）：通过环境变量控制，CI 环境自动跳过

## 六、问题排查

### 6.1 连接失败

```bash
# 检查 TDengine 是否可访问
curl http://192.168.2.199:6041

# 检查 DSN 格式
echo $IEC_SCOPE_TEST_DSN
```

### 6.2 测试数据不足

部分测试需要时序库中有数据，如果测试跳过（SKIP），可能是因为：
- 站点/链路/点位数据为空
- 时间范围内无数据

### 6.3 测试失败

如果测试失败，查看错误信息：
- SQL 条件不闭环：检查 WHERE 子句
- 游标分页错误：检查游标编解码逻辑
- 统计值异常：检查聚合函数和窗口切分

## 七、后续维护

### 7.1 新增接口

新增 gRPC 接口后，必须在 `complete_coverage_test.go` 中补充测试用例。

### 7.2 修改接口

修改接口定义后：
1. 更新 proto 文件
2. 运行 `./gen.sh` 生成代码
3. 更新对应的测试用例
4. 运行测试验证

### 7.3 修复 Bug

修复 Bug 后，添加回归测试用例，防止问题再次出现。
