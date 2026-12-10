# iecscope 统一下拉组件

## 组件列表

### 1. StationSelect - 场站选择器
```tsx
import { StationSelect } from '@/components'

<StationSelect
  settings={settings}
  value={stationId}
  onChange={setStationId}
  placeholder="选择场站"
  style={{ width: 200 }}
/>
```

**特性：**
- 自动加载场站列表
- 支持本地搜索过滤

---

### 2. LinkSelect - 装置选择器
```tsx
import { LinkSelect } from '@/components'

<LinkSelect
  settings={settings}
  stationId={stationId}
  value={linkId}
  onChange={setLinkId}
  mode="multiple"  // 可选：单选/多选
  placeholder="选择装置"
  style={{ width: 250 }}
/>
```

**特性：**
- 依赖场站（stationId）自动加载装置列表
- 显示紫色站点Tag + 蓝色点位Tag
- Tooltip显示详细信息（装置业务键、ID、站点、点位数）
- 支持模糊搜索（调用后端接口）
- 支持滚动加载更多数据

---

### 3. DeviceSelect - 设备选择器
```tsx
import { DeviceSelect } from '@/components'

<DeviceSelect
  settings={settings}
  stationId={stationId}
  linkIds={linkIds}  // 可选：按装置过滤
  value={deviceIds}
  onChange={setDeviceIds}
  mode="multiple"
  placeholder="选择设备"
  style={{ width: 250 }}
/>
```

**特性：**
- 依赖场站（stationId）自动加载设备列表
- 显示紫色站点Tag + 绿色点位Tag
- Tooltip显示详细信息（设备ID、名称、站点、点位数）
- 支持模糊搜索
- 支持滚动加载

---

### 4. PointSelect - 点位选择器
```tsx
import { PointSelect } from '@/components'

<PointSelect
  settings={settings}
  stationId={stationId}
  linkId={linkId}  // 可选：按装置过滤
  links={links}    // 必需：用于反查linkKey
  deviceIds={deviceIds}  // 可选：按设备过滤
  value={pointIds}
  onChange={setPointIds}
  mode="tags"
  maxCount={200}
  placeholder="选择点位（最多200个）"
  style={{ width: 300 }}
/>
```

**特性：**
- 依赖场站（stationId）自动加载点位列表
- 显示紫色站点Tag + 蓝色装置Tag
- Tooltip显示详细信息（点位ID、站点、装置、设备ID、设备名称、业务类型）
- 支持模糊搜索
- 支持滚动加载
- 支持maxCount限制最大选择数量

**注意：** PointSelect需要传入`links`数组用于反查linkKey

---

### 5. BusinessTypeSelect - 业务类型选择器
```tsx
import { BusinessTypeSelect } from '@/components'

<BusinessTypeSelect
  settings={settings}
  value={businessTypes}
  onChange={setBusinessTypes}
  mode="multiple"
  placeholder="选择业务类型"
  style={{ width: 200 }}
/>
```

**特性：**
- 自动加载业务类型字典
- 显示格式：name (code)
- 支持本地搜索过滤

---

### 6. PointTypeSelect - 点位类型选择器
```tsx
import { PointTypeSelect } from '@/components'
import { PointType } from '@/types'

// 全部类型（默认排除 UNKNOWN）
<PointTypeSelect value={pointType} onChange={setPointType} placeholder="点位类型" style={{ width: 200 }} />

// 只开放模拟量三类
<PointTypeSelect
  value={pointTypeAnalog}
  onChange={setPointTypeAnalog}
  types={[PointType.MEASURED_SCALED, PointType.MEASURED_NORMAL, PointType.MEASURED_FLOAT]}
/>
```

**特性：**
- 选项来自 `POINT_TYPE_LABELS`，默认排除 `UNKNOWN`
- 中文名 + 英文分类名双列：英文取后端 `dictionary.PointTypeName`（如 `SinglePoint`、`MeasuredValueFloat`，与落库超表 `iec_*` 一一对应）
- 搜索同时匹配中文名、英文名、短名（YX/YCF）与类型编号
- `types` 可限定可选类型范围（如模拟量只保留标度化/归一化/短浮点）

---

## 统一特性

所有组件均支持：
- `disabled` - 禁用状态
- `allowClear` - 允许清空（默认true）
- `style` - 自定义样式
- `placeholder` - 占位文本

搜索和滚动加载组件（Link/Device/Point）：
- 自动调用后端接口搜索
- 滚动到底部自动加载下一页
- 防抖和去重处理

---

## 使用示例

### 完整页面示例
```tsx
import { useState, useEffect } from 'react'
import { StationSelect, LinkSelect, DeviceSelect, PointSelect } from '@/components'
import type { LinkItem } from '@/types'

export function MyPage(props: { settings: Settings }) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])

  // 加载装置列表（用于PointSelect反查linkKey）
  useEffect(() => {
    if (stationId) {
      loadLinks(stationId).then(setLinks)
    } else {
      setLinks([])
    }
  }, [stationId])

  return (
    <Space wrap>
      <StationSelect
        settings={props.settings}
        value={stationId}
        onChange={setStationId}
      />

      <LinkSelect
        settings={props.settings}
        stationId={stationId}
        value={linkId}
        onChange={setLinkId}
      />

      <DeviceSelect
        settings={props.settings}
        stationId={stationId}
        value={deviceIds}
        onChange={setDeviceIds}
        mode="multiple"
      />

      <PointSelect
        settings={props.settings}
        stationId={stationId}
        linkId={linkId}
        links={links}
        value={pointIds}
        onChange={setPointIds}
        mode="tags"
        maxCount={200}
      />
    </Space>
  )
}
```

---

## 迁移指南

### 替换原有的场站选择器
```tsx
// 旧代码
<Select
  placeholder="选择场站"
  value={stationId || undefined}
  onChange={setStationId}
  options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
  // ...
/>

// 新代码
<StationSelect
  settings={settings}
  value={stationId}
  onChange={setStationId}
/>
```

### 替换原有的装置选择器
```tsx
// 旧代码
<Select
  placeholder="选择装置"
  value={linkId || undefined}
  onChange={setLinkId}
  disabled={!stationId}
  options={links.map(...)}
  // ...
/>

// 新代码
<LinkSelect
  settings={settings}
  stationId={stationId}
  value={linkId}
  onChange={setLinkId}
/>
```

### 迁移后可以删除的代码
- `loadStations` 函数（StationSelect内部处理）
- `loadLinks` 函数（LinkSelect内部处理，但PointSelect仍需要links数组）
- `loadDevices` 函数（DeviceSelect内部处理）
- `loadPoints`/`searchPoints`/`handlePointScroll` 等（PointSelect内部处理）
- 相关的loading、pageNum、hasMore等状态变量

---

## 注意事项

1. **PointSelect的links参数**：由于listPoints接口需要linkKey参数，而前端状态存储的是linkId，因此需要传入links数组用于反查。这是唯一需要额外维护的依赖。

2. **自动数据加载**：所有依赖组件（Link/Device/Point）会在依赖参数变化时自动重新加载数据，无需手动调用加载函数。

3. **搜索防抖**：组件内部已处理搜索防抖，无需外部处理。

4. **分页策略**：初始加载50条，搜索时重置为第一页，滚动时追加下一页数据。
