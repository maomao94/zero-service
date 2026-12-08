# iecscope 前端控件统一规范

> 版本：v2.0  
> 更新时间：2026-12-08  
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

### 2.2 装置选择器（LinkSelector）

**功能**：选择链路装置

**控件类型**：`Select`（单选）

**依赖**：依赖站点选择（stationId）

**视觉规范**：
```tsx
<Select
  placeholder="选择装置"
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

**依赖**：依赖站点（stationId）和装置（linkId，可选）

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

**依赖**：依赖站点（stationId）和装置（linkId，可选）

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

## 三、统一的Tag颜色规范

| 控件类型 | Tag 1（左） | Tag 2（右） | 说明 |
|---------|-----------|-----------|------|
| **装置选择器** | 紫色站点Tag | 蓝色点位数Tag | `<Tag color="purple">{stationName}</Tag> <Tag color="blue">{pointCount} 点位</Tag>` |
| **设备选择器** | 紫色站点Tag | 绿色点位数Tag | `<Tag color="purple">{stationName}</Tag> <Tag color="green">{pointCount} 点位</Tag>` |
| **点位选择器** | 蓝色点位IDTag | 无 | `<Tag color="blue">{pointId}</Tag>` |

---

## 四、数据加载最佳实践

### 4.1 依赖联动加载

```tsx
// 示例：站点 → 装置 → 点位 三级联动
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
   - `<LinkSelect />` 通用装置选择器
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
- 2026-12-08：创建v2.0规范，统一全站控件标准
