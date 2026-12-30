# iecscope 前端控件统一规范

> 版本：v2.1
> 更新时间：2026-12-23
> 适用范围：iecscope 所有页面

---

## 一、设计原则

### 1.1 一体化原则
- 全站所有下拉控件统一使用 Ant Design Select 组件
- 统一的视觉风格：Tag颜色、字体大小、间距
- 统一的交互行为：搜索、多选、清空、加载状态

### 1.2 易用性原则
- 支持模糊搜索（拼音、汉字、ID）
- 单选/多选灵活切换
- Tooltip显示详细信息
- 加载状态明确提示
- 空状态友好提示

### 1.3 性能原则
- 按需加载数据（依赖联动）
- 分页加载大数据集
- 防抖搜索输入

---

## 二、控件规范

### 2.1 站点选择器（StationSelector）

**功能**：选择场站

**控件类型**：`Select`（单选）

**视觉规范**：
```tsx
<Select
  placeholder="选择场站"
  showSearch
  allowClear
  filterOption={(input, option) =>
    (option?.label ?? '').toLowerCase().includes(input.toLowerCase())
  }
  options={stations.map(s => ({
    label: s.name,
    value: s.stationId,
  }))}
/>
```

**数据加载**：
- 页面初始化时自动调用 `iecscope.listStations`
- 无依赖项，直接加载全部

**示例页面**：Points.tsx, Live.tsx, Stats.tsx

---

### 2.2 链路选择器（LinkSelector）

**功能**：选择采集链路

**控件类型**：`Select`（单选）

**依赖**：依赖站点选择（stationId）

**视觉规范**：
```tsx
<Select
  placeholder="选择链路"
  showSearch
  allowClear
  disabled={!stationId}
  filterOption={(input, option) =>
    (option?.label ?? '').toLowerCase().includes(input.toLowerCase())
  }
>
  {links.map(link => (
    <Option key={link.linkId} value={link.linkId}>
      <Space size={4}>
        <Tag color="purple">{link.linkKey}</Tag>
        <span>{link.host}:{link.port}</span>
      </Space>
    </Option>
  ))}
</Select>
```

**Tooltip详情**：
- 悬停显示：linkKey, host, port, 连接状态

**数据加载**：
- 监听 `stationId` 变化
- 调用 `iecscope.listLinks({ stationId })`

**示例页面**：Series.tsx, Stats.tsx, Live.tsx

---

### 2.3 设备选择器（DeviceSelector）

**功能**：选择业务设备

**控件类型**：`Select`（单选或多选）

**依赖**：依赖站点（stationId）和链路（linkId，可选）

**视觉规范**：

**单选模式**：
```tsx
<Select
  placeholder="选择设备"
  showSearch
  allowClear
  disabled={!stationId}
  filterOption={(input, option) => {
    const device = devices.find(d => d.deviceId === option?.value)
    if (!device) return false
    return (
      device.deviceId.toLowerCase().includes(input.toLowerCase()) ||
      device.name.toLowerCase().includes(input.toLowerCase())
    )
  }}
>
  {devices.map(device => (
    <Option key={device.deviceId} value={device.deviceId}>
      <Tooltip
        title={
          <div>
            <div>设备ID: {device.deviceId}</div>
            <div>设备名称: {device.name}</div>
            <div>绑定点位: {device.pointCount ?? 0} 个</div>
            <div>所属站点: {device.stationName}</div>
          </div>
        }
      >
        <Space size={4}>
          <Tag color="purple">{device.stationName}</Tag>
          <Tag color="green">{device.pointCount ?? 0} 点位</Tag>
          <span>{device.name || device.deviceId}</span>
        </Space>
      </Tooltip>
    </Option>
  ))}
</Select>
```

**多选模式**：
```tsx
<Select
  mode="multiple"
  placeholder="选择设备（可多选）"
  showSearch
  allowClear
  maxTagCount="responsive"
  disabled={!stationId}
  filterOption={/* 同上 */}
>
  {/* 同上 */}
</Select>
```

**数据加载**：
- 监听 `stationId` 或 `linkId` 变化
- 调用 `iecscope.listDevices({ stationId, linkIds: linkId ? [linkId] : undefined })`

**示例页面**：Points.tsx, Live.tsx, Devices.tsx

---

### 2.4 点位选择器（PointSelector）

**功能**：选择点位映射

**控件类型**：`Select`（单选或多选）

**依赖**：依赖站点（stationId）和链路（linkId，可选）

**视觉规范**：

**单选模式**：
```tsx
<Select
  placeholder="选择点位"
  showSearch
  allowClear
  disabled={!stationId}
  filterOption={(input, option) => {
    const point = availablePoints.find(p => p.pointId === option?.value)
    if (!point) return false
    return (
      point.pointId.toLowerCase().includes(input.toLowerCase()) ||
      (point.description || '').toLowerCase().includes(input.toLowerCase()) ||
      (point.deviceId || '').toLowerCase().includes(input.toLowerCase())
    )
  }}
>
  {availablePoints.map(point => (
    <Option key={point.pointId} value={point.pointId}>
      <Tooltip
        title={
          <div>
            <div>点位ID: {point.pointId}</div>
            <div>COA: {point.coa}, IOA: {point.ioa}</div>
            <div>设备ID: {point.deviceId || '未分配'}</div>
            <div>业务类型: {point.businessType || '未分配'}</div>
            <div>描述: {point.description || '无'}</div>
          </div>
        }
      >
        <Space size={4}>
          <Tag color="blue">{point.pointId}</Tag>
          <span>{point.description || `COA:${point.coa} IOA:${point.ioa}`}</span>
        </Space>
      </Tooltip>
    </Option>
  ))}
</Select>
```

**多选模式**：
```tsx
<Select
  mode="multiple"
  placeholder="选择点位（可多选，支持搜索）"
  showSearch
  allowClear
  maxTagCount="responsive"
  disabled={!stationId}
  filterOption={/* 同上 */}
>
  {/* 同上 */}
</Select>
```

**数据加载**：
- 监听 `stationId` 或 `linkId` 变化
- 调用 `iecscope.listPoints({ stationId, linkKey: targetLink?.linkKey })`
- **注意**：接口参数是 `linkKey` 而非 `linkId`，需要通过 `links.find(l => l.linkId === linkId)?.linkKey` 反查

**示例页面**：Stats.tsx, Live.tsx, Points.tsx

---

### 2.5 业务类型选择器（BusinessTypeSelector）

**功能**：选择业务类型

**控件类型**：`Select`（单选或多选）

**视觉规范**：
```tsx
<Select
  placeholder="选择业务类型"
  showSearch
  allowClear
  mode="multiple" // 多选模式
  maxTagCount="responsive"
  filterOption={(input, option) =>
    (option?.label ?? '').toLowerCase().includes(input.toLowerCase())
  }
  options={bizTypes.map(bt => ({
    label: `${bt.code} - ${bt.name}`,
    value: bt.code,
  }))}
/>
```

**数据加载**：
- 页面初始化时调用 `iecscope.listBusinessTypes`
- 无依赖项，直接加载全部

**示例页面**：Points.tsx, Live.tsx

---

### 2.6 时间范围选择器（TimeRangePicker）

**功能**：选择查询的起止时间（必填）

**控件类型**：`DatePicker.RangePicker`（合并起止时间，禁止清空）

**统一实现**：`src/components/TimeRangePicker.tsx`，快捷档位复用 `src/components/RangePresets.tsx` 的 `TIME_RANGE_PRESETS`。

**视觉规范**：
```tsx
<TimeRangePicker
  start={startTime}
  end={endTime}
  onChange={(start, end) => {
    setStartTime(start)
    setEndTime(end)
  }}
/>
```

**交互规则**：
- 时间范围**必填**：`allowClear={false}`，不提供清空入口，避免清空后被静默回填上一次的值；
- 起止时间合并为一个区间控件，明确标注「时间范围 *」与「开始时间 ~ 结束时间」，不再使用两个孤立的 DatePicker；
- 统一格式 `YYYY-MM-DD HH:mm:ss`，与后端 `parseTimeParam` 完全一致；
- 快捷档位：通过「快捷范围」分组下拉选择，分「最近」与「自然日」两组；
  - 最近：最近 30 分钟 / 最近 1 小时 / 最近 6 小时 / 最近 12 小时 / 最近 24 小时 / 最近 7 天 / 最近 30 天（按点击时刻相对倒推）；
  - 自然日：今天 / 昨天；「今天」为当天 `00:00:00 ~ 23:59:59`；
  - 当前区间命中档位时下拉高亮对应档位，手动调整时间或外部重置后自动回退占位文案；
- 控件下方固定展示本次请求的 `startTime` / `endTime` 原值，参数所见即所发，并提供复制按钮；
- 开始时间晚于等于结束时间时，控件标红并提示，查询按钮同时禁用，避免发起必然空结果的查询；
- 页面默认值为当天 `00:00:00 ~ 23:59:59`。

**全局语言环境**：`src/main.tsx` 通过 `ConfigProvider locale={zhCN}` + `dayjs.locale('zh-cn')` 统一中文，日期面板、分页等内置文案不再出现英文。

**示例页面**：Records.tsx、Series.tsx、Stats.tsx

---

## 三、统一的Tag颜色规范

| 控件类型 | Tag 1（左） | Tag 2（右） | 说明 |
|---------|-----------|-----------|------|
| **链路选择器** | 紫色站点Tag | 蓝色点位数Tag | `<Tag color="purple">{stationName}</Tag> <Tag color="blue">{pointCount} 点位</Tag>` |
| **设备选择器** | 紫色站点Tag | 绿色点位数Tag | `<Tag color="purple">{stationName}</Tag> <Tag color="green">{pointCount} 点位</Tag>` |
| **点位选择器** | 蓝色点位IDTag | 无 | `<Tag color="blue">{pointId}</Tag>` |

---

## 四、数据加载最佳实践

### 4.1 依赖联动加载

```tsx
// 示例：站点 → 链路 → 点位 三级联动
useEffect(() => {
  void loadStations()
}, [])

useEffect(() => {
  if (stationId) {
    void loadLinks(stationId)
    void loadDevices(stationId)
  } else {
    setLinks([])
    setDevices([])
  }
}, [stationId])

useEffect(() => {
  if (stationId && linkId) {
    void loadPoints(stationId, linkId)
  } else if (stationId) {
    void loadPoints(stationId)
  } else {
    setAvailablePoints([])
  }
}, [stationId, linkId])
```

### 4.2 错误处理

```tsx
async function loadDevices(stationId: string) {
  try {
    setLoading(true)
    const res = await invoke<{ items: DeviceItem[] }>(
      settings,
      'iecscope.listDevices',
      { stationId, pageSize: 200 }
    )
    setDevices(res.items ?? [])
  } catch (error) {
    message.error('加载设备列表失败')
    console.error('loadDevices error:', error)
  } finally {
    setLoading(false)
  }
}
```

### 4.3 空状态处理

```tsx
<Select
  placeholder={devices.length === 0 ? '请先选择场站' : '选择设备'}
  disabled={!stationId || devices.length === 0}
  notFoundContent={loading ? <Spin size="small" /> : '暂无设备'}
>
  {/* options */}
</Select>
```

---

## 五、待改造页面清单

### 5.1 高优先级（核心业务页面）

| 页面 | 状态 | 待改造项 |
|-----|------|---------|
| Points.tsx | ✅ 已改造 | 已统一控件，待验证 |
| Live.tsx | ✅ 已改造 | 已统一控件，待验证 |
| Stats.tsx | ✅ 已改造 | 已统一控件，待验证 |
| Series.tsx | ✅ 已改造 | 已统一控件，待验证 |
| Records.tsx | ✅ 已改造 | 已统一控件，待验证 |
| Devices.tsx | ✅ 已改造 | 已统一控件，待验证 |
| Dashboard.tsx | ✅ 已改造 | 已修复分页，待验证 |

### 5.2 中优先级（配置管理页面）

| 页面 | 状态 | 待改造项 |
|-----|------|---------|
| Links.tsx | ⏳ 待扫描 | 待确认 |
| Stations.tsx | ⏳ 待扫描 | 待确认 |
| BusinessTypes.tsx | ⏳ 待扫描 | 待确认 |

### 5.3 低优先级（工具页面）

| 页面 | 状态 | 待改造项 |
|-----|------|---------|
| Commands.tsx | ⏳ 待扫描 | 待确认 |
| ConnectScreen.tsx | ⏳ 待扫描 | 待确认 |
| Dictionary.tsx | ⏳ 待扫描 | 待确认 |
| SqlConsole.tsx | ⏳ 待扫描 | 待确认 |

---

## 六、验收标准

### 6.1 功能完整性
- [ ] 所有下拉控件支持搜索
- [ ] 设备/点位选择器支持单选/多选
- [ ] Tag颜色符合规范
- [ ] Tooltip显示完整信息
- [ ] 依赖联动正确加载

### 6.2 用户体验
- [ ] 加载状态明确提示
- [ ] 错误提示友好
- [ ] 空状态有说明
- [ ] 表单验证完善
- [ ] 操作响应迅速

### 6.3 代码质量
- [ ] 无TypeScript错误
- [ ] 无ESLint警告
- [ ] 无重复代码
- [ ] 命名规范统一
- [ ] 注释清晰完整

### 6.4 兼容性
- [ ] Chrome浏览器正常
- [ ] Safari浏览器正常
- [ ] 1920×1080分辨率正常
- [ ] 1366×768分辨率正常

---

## 七、后续优化方向

1. **抽取通用组件**：
   - `<StationSelect />` 通用站点选择器
   - `<LinkSelect />` 通用链路选择器
   - `<DeviceSelect />` 通用设备选择器
   - `<PointSelect />` 通用点位选择器

2. **性能优化**：
   - 虚拟滚动大数据集
   - 防抖搜索输入
   - 缓存已加载数据

3. **交互增强**：
   - 快捷键支持（Ctrl+K打开搜索）
   - 批量操作（全选、反选）
   - 拖拽排序

---

**更新记录：**
- 2026-12-08：创建 v2.0 规范，统一全站控件标准
- 2026-12-23：v2.1 升级开源底座与统一分页/时间规范（见第八节）

---

## 八、开源底座与统一实现规范（v2.1）

### 8.1 组件选型原则

- 基础控件优先使用 Ant Design 6 现成实现，禁止重复自研已有能力：
  - 状态呼吸效果：`Tag` + `Badge status="processing"` 内置脉冲动画，不手写 `@keyframes`；
  - 进度/等待/未知总量：`Progress`、`Spin`、`Skeleton.Input active`；
  - 空状态/错误提示：`Empty`、`Alert`（可关闭）；
  - 主题切换：`Segmented`；
  - 长文本省略/悬浮详情/复制：`Typography.Text ellipsis/copyable` + `Popover`；
  - 表格/分页：`Table`、`Pagination`、`Select`。
- 只允许保留业务薄封装：如站点→链路→设备→点位联动选择、必填时间范围、二次确认弹窗、动态列宽表格等。
- 新增基础能力前先确认 Ant Design / TanStack Query / ECharts 是否已有成熟实现。

### 8.2 游标分页统一规范

- 通用实现：`src/hooks/useCursorQueries.ts`（基于 `@tanstack/react-query` 的 `useQueries`）+ `src/components/CursorPagination.tsx`（基于 Ant Design `Pagination simple` + `Select` + `Typography.Text`）。
- 页面禁止自行维护请求序号、游标栈、loading 状态或拼接「上一页/下一页」按钮和每页条数下拉。
- 每个 Tab 的游标实例使用独立 id；筛选条件变更时调用 `reset(id)` 清空结果与游标；首屏查询调用 `run(id, snapshot)`；翻页统一调用 `goTo/next/prev`。
- 后端接口只返回 `nextPageToken` 时由 hook 内部维护页游标栈，表格只渲染当前页数据；需要多字段联合游标时仅在 `queryFn` 内做适配，不扩散到页面状态。
- 已知总数的本地切片分页直接使用 Ant Design `Pagination`（如统计结果表格），不用游标分页 hook。

### 8.3 时间字段展示规范

- 关系库/管理类接口时间（创建时间、更新时间、完成时间、过期时间、容器元数据时间等）通过 `formatDisplayTime(value)` 在前端渲染层裁剪到秒级 `yyyy-MM-dd HH:mm:ss`，不修改后端返回值。
- 时序库 `ts`、样本时间等需要高精度的时间字段保持后端原始字符串，原样用于展示、排序、图表与游标计算；业务确实不需要小数秒时仅由展示层按需裁剪，禁止改动接口原始精度。
- 网关请求/查询参数时间仍使用 `YYYY-MM-DD HH:mm:ss`，与后端 `parseTimeParam` 一致。

### 8.4 筛选表单与布局规范

- 筛选区统一使用 `components/FilterField.tsx`（标签行 + 提示 + 控件）和 Ant Design `Row/Col` 栅格：
  - `FILTER_COL`：标准字段列（`xs=24 sm=12 lg=8 xl=6`，桌面四列、平板三列、窄屏逐级折叠）；
  - `FILTER_COL_WIDE`：宽字段列（点位选择、长条件组合等，桌面占两列）；
  - `FILTER_COL_FULL`：整行字段（`TimeRangePicker`、告警、说明）；
  - 所有控件统一 `width: 100%`，标签与提示同一行展示，避免固定像素宽度造成错位。
- 多个筛选项放在同一个 `Row gutter={[16, 16]} align="bottom"` 中按字段语义顺序排列，禁止使用多段孤立 `Space` 拼出参差布局。
- 筛选卡片底部操作按钮统一右对齐放在 `.filter-actions` 中；警告/说明文案使用 `Alert` 或独立提示行展示。
- `TimeRangePicker` 统一由 `FilterField` 承载标签，区间选择器、跨度 Tag、快捷范围下拉在同一行自动换行，实际请求预览在下方独立展示。

### 8.5 主题兼容

- 新增/改造组件必须验证浅色、深色、暗淡三套主题。
- 颜色优先使用 Ant Design Token 或 `styles.css` 主题变量，不在组件里写死浅色背景/边框/文字色。
- 第三方开源组件通过 `ConfigProvider` 主题算法和语义变量适配，不重复造主题切换逻辑。
