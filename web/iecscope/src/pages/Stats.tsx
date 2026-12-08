import { useState } from 'react'
import { Card, Table, Tabs, Button, Space, DatePicker, Select, Row, Col, message, Tag, Tooltip } from 'antd'
import { BarChartOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { POINT_TYPES, pointTypeLabel } from '../types'
import type { TypeStat, PointStat, ConsumptionSample, AnalogSample, CountSample, StationItem, LinkItem, PointMappingItem } from '../types'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

export function StatsPage(props: Props) {
  const [tab, setTab] = useState('type')
  const [pointType, setPointType] = useState(0)
  const [startTime, setStartTime] = useState(dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(dayjs().endOf('day'))
  const [activeWindow, setActiveWindow] = useState('5m')
  const [interval, setInterval] = useState('1h')
  const [groupBy, setGroupBy] = useState(1)
  const [pointIds, setPointIds] = useState<string[]>([])

  const [typeStats, setTypeStats] = useState<TypeStat[]>([])
  const [pointStats, setPointStats] = useState<PointStat[]>([])
  const [consumption, setConsumption] = useState<ConsumptionSample[]>([])
  const [analog, setAnalog] = useState<AnalogSample[]>([])
  const [countStats, setCountStats] = useState<CountSample[]>([])
  const [granularity, setGranularity] = useState(1) // 1=小时, 2=天, 3=月, 4=年
  const [loading, setLoading] = useState(false)
  const [stations, setStations] = useState<StationItem[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])
  const [availablePoints, setAvailablePoints] = useState<PointMappingItem[]>([])

  async function loadStations() {
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {})
      setStations(res.items ?? [])
    } catch (error) {
      message.error('加载场站失败')
    }
  }

  async function loadLinks(station: string) {
    if (!station) {
      setLinks([])
      return
    }
    try {
      const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
        stationId: station,
      })
      setLinks(res.items ?? [])
    } catch (error) {
      message.error('加载装置失败')
    }
  }

  React.useEffect(() => {
    if (stations.length === 0) void loadStations()
  }, [])

  React.useEffect(() => {
    void loadLinks(props.stationId)
  }, [props.stationId])

  async function loadAvailablePoints() {
    if (!props.stationId) {
      setAvailablePoints([])
      return
    }
    try {
      // listPoints 的过滤参数是 linkKey（业务键），需要从 links 反查
      const targetLink = links.find((l) => l.linkId === props.linkId)
      const res = await invoke<{ items: PointMappingItem[] }>(props.settings, 'iecscope.listPoints', {
        stationId: props.stationId,
        linkKey: targetLink?.linkKey || undefined,
        pageSize: 200,
      })
      setAvailablePoints(res.items ?? [])
    } catch (error) {
      // 忽略错误，用户可以手动输入
    }
  }

  React.useEffect(() => {
    void loadAvailablePoints()
  }, [props.stationId, props.linkId, links])  // 添加links依赖，因为loadAvailablePoints内部使用links.find反查linkKey

  async function queryTypeStats() {
    setLoading(true)
    try {
      const scope: Record<string, unknown> = {}

      // 优先使用 pointIds，否则使用范围过滤
      if (pointIds.length > 0) {
        if (pointIds.length > 200) {
          message.error('点位数量不能超过 200 个')
          setLoading(false)
          return
        }
        scope.pointIds = pointIds
      } else {
        if (props.stationId) scope.stationId = props.stationId
        if (props.linkId) scope.linkId = props.linkId
      }

      const res = await invoke<{ items: TypeStat[] }>(props.settings, 'iecscope.queryTypeStats', {
        scope,
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        activeWindow,
      })
      setTypeStats(res.items ?? [])
      message.success(`加载了 ${res.items?.length ?? 0} 条类型统计`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  async function queryPointStats() {
    setLoading(true)
    try {
      const scope: Record<string, unknown> = {}

      // 优先使用 pointIds，否则使用范围过滤
      if (pointIds.length > 0) {
        if (pointIds.length > 200) {
          message.error('点位数量不能超过 200 个')
          setLoading(false)
          return
        }
        scope.pointIds = pointIds
      } else {
        if (props.stationId) scope.stationId = props.stationId
        if (props.linkId) scope.linkId = props.linkId
      }

      const res = await invoke<{ items: PointStat[] }>(props.settings, 'iecscope.queryPointStats', {
        scope,
        pointType: pointType || undefined,
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        order: 1,
        pageSize: 200,
      })
      setPointStats(res.items ?? [])
      message.success(`加载了 ${res.items?.length ?? 0} 条点位统计`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  async function queryConsumption() {
    setLoading(true)
    try {
      const res = await invoke<{ samples: ConsumptionSample[] }>(props.settings, 'iecscope.queryConsumption', {
        scope: {
          stationId: props.stationId || undefined,
          linkId: props.linkId || undefined,
        },
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        interval,
        groupBy,
        pageSize: 200,
      })
      setConsumption(res.samples ?? [])
      message.success(`加载了 ${res.samples?.length ?? 0} 条累计量统计`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  async function queryAnalogStats() {
    setLoading(true)
    try {
      const res = await invoke<{ samples: AnalogSample[] }>(props.settings, 'iecscope.queryAnalogStats', {
        scope: {
          stationId: props.stationId || undefined,
          linkId: props.linkId || undefined,
        },
        pointType: pointType || 6,
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        interval,
        groupBy,
        pageSize: 200,
      })
      setAnalog(res.samples ?? [])
      message.success(`加载了 ${res.samples?.length ?? 0} 条模拟量统计`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  async function queryPointConsumption() {
    if (!pointIds.length) {
      message.warning('请选择或输入点位 ID（最多 200 个）')
      return
    }
    setLoading(true)
    try {
      if (pointIds.length > 200) {
        message.error('点位数量不能超过 200 个')
        return
      }
      const res = await invoke<{ samples: ConsumptionSample[] }>(props.settings, 'iecscope.queryPointConsumption', {
        scope: { pointIds },
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        interval,
      })
      setConsumption(res.samples ?? [])
      message.success(`加载了 ${res.samples?.length ?? 0} 条点位级累计量统计`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  async function queryPointAnalogStats() {
    if (!pointIds.length) {
      message.warning('请选择或输入点位 ID（最多 200 个）')
      return
    }
    setLoading(true)
    try {
      if (pointIds.length > 200) {
        message.error('点位数量不能超过 200 个')
        return
      }
      const res = await invoke<{ samples: AnalogSample[] }>(props.settings, 'iecscope.queryPointAnalogStats', {
        scope: { pointIds },
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        interval,
      })
      setAnalog(res.samples ?? [])
      message.success(`加载了 ${res.samples?.length ?? 0} 条点位级模拟量统计`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  async function queryCountStats() {
    if (tab !== 'count') return
    if (!pointType) {
      message.warning('请选择点位类型')
      return
    }
    if (groupBy === 4 && !pointIds.length) {
      message.warning('点位级分组需要选择或输入点位 ID')
      return
    }
    setLoading(true)
    try {
      const scope: Record<string, unknown> = {}
      if (props.stationId) scope.stationId = props.stationId
      if (props.linkId) scope.linkId = props.linkId
      if (groupBy === 4) scope.pointIds = pointIds

      const res = await invoke<{ samples: CountSample[] }>(props.settings, 'iecscope.queryCountStats', {
        scope,
        pointType,
        startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
        endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
        granularity,
        groupBy,
      })
      setCountStats(res.samples ?? [])
      message.success(`统计完成，共 ${res.samples?.length ?? 0} 条记录`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
    } finally {
      setLoading(false)
    }
  }

  const typeColumns: ColumnsType<TypeStat> = [
    { title: '点位类型', key: 'pointType', render: (_, row) => pointTypeLabel(row.pointType) },
    { title: '点位总数', dataIndex: 'pointCount', align: 'right', render: (val) => Number(val).toLocaleString() },
    { title: '活跃点位', dataIndex: 'activePointCount', align: 'right', render: (val) => Number(val).toLocaleString() },
    { title: '数据量', dataIndex: 'dataCount', align: 'right', render: (val) => Number(val).toLocaleString() },
    { title: '首次上报', dataIndex: 'firstTs', render: (val) => val || '-' },
    { title: '最近上报', dataIndex: 'lastTs', render: (val) => val || '-' },
  ]

  const pointColumns: ColumnsType<PointStat> = [
    { title: '点位ID', dataIndex: 'pointId', fixed: 'left', width: 200, render: (text) => <code style={{ fontSize: '12px' }}>{text}</code> },
    { title: '数据量', dataIndex: 'dataCount', align: 'right', sorter: (a, b) => Number(a.dataCount) - Number(b.dataCount), render: (val) => Number(val).toLocaleString() },
    { title: '最近上报', dataIndex: 'lastTs', render: (val) => val || '-' },
  ]

  const consumptionColumns: ColumnsType<ConsumptionSample> = [
    { title: '时间窗口', dataIndex: 'ts', width: 180 },
    { title: '场站', dataIndex: 'stationId', width: 120 },
    { title: '装置', dataIndex: 'linkId', width: 120, render: (val) => val || '-' },
    { title: '设备', dataIndex: 'deviceId', width: 150, render: (val) => val || '-' },
    { title: '点位ID', dataIndex: 'pointId', width: 200, render: (val) => val ? <code style={{ fontSize: '12px' }}>{val}</code> : '-' },
    { title: '累计量差值', dataIndex: 'consumption', align: 'right', render: (val) => Number(val).toFixed(2) },
    { title: '初值', dataIndex: 'firstValue', align: 'right', render: (val) => Number(val).toFixed(2) },
    { title: '末值', dataIndex: 'lastValue', align: 'right', render: (val) => Number(val).toFixed(2) },
  ]

  const analogColumns: ColumnsType<AnalogSample> = [
    { title: '时间窗口', dataIndex: 'ts', width: 180 },
    { title: '场站', dataIndex: 'stationId', width: 120 },
    { title: '装置', dataIndex: 'linkId', width: 120, render: (val) => val || '-' },
    { title: '设备', dataIndex: 'deviceId', width: 150, render: (val) => val || '-' },
    { title: '点位ID', dataIndex: 'pointId', width: 200, render: (val) => val ? <code style={{ fontSize: '12px' }}>{val}</code> : '-' },
    { title: '均值', dataIndex: 'avg', align: 'right', render: (val) => Number(val).toFixed(2) },
    { title: '最大值', dataIndex: 'max', align: 'right', render: (val) => Number(val).toFixed(2) },
    { title: '最小值', dataIndex: 'min', align: 'right', render: (val) => Number(val).toFixed(2) },
    { title: '条数', dataIndex: 'count', align: 'right', render: (val) => Number(val).toLocaleString() },
  ]

  const countColumns: ColumnsType<CountSample> = [
    { title: '时间桶', dataIndex: 'bucket', width: 180 },
    { title: '场站', dataIndex: 'stationId', width: 120 },
    { title: '装置', dataIndex: 'linkId', width: 120, render: (val) => val || '-' },
    { title: '设备', dataIndex: 'deviceId', width: 150, render: (val) => val || '-' },
    { title: '点位ID', dataIndex: 'pointId', width: 200, render: (val) => val ? <code style={{ fontSize: '12px' }}>{val}</code> : '-' },
    { title: '记录条数', dataIndex: 'count', align: 'right', render: (val) => Number(val).toLocaleString() },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>统计分析</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>多维度统计与分析</p>
      </div>

      <Card title="筛选条件" style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="large" style={{ width: '100%' }}>
          {/* 通用筛选条件 */}
          {(tab === 'type' || tab === 'point' || tab === 'consumption' || tab === 'analog') && (
            <>
              <Row gutter={[16, 16]}>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>场站</div>
                  <Select
                    placeholder="选择场站"
                    value={props.stationId || undefined}
                    onChange={props.onStationChange}
                    style={{ width: '100%' }}
                    allowClear
                    showSearch
                    filterOption={(input, option) =>
                      (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
                    }
                    options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
                  />
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>装置</div>
                  <Select
                    placeholder="选择装置"
                    value={props.linkId || undefined}
                    onChange={props.onLinkChange}
                    style={{ width: '100%' }}
                    allowClear
                    showSearch
                    disabled={!props.stationId}
                    options={links.map((l) => ({ 
                      label: (
                        <Tooltip 
                          title={
                            <div>
                              <div><strong>装置业务键：</strong>{l.linkKey}</div>
                              <div><strong>装置ID：</strong>{l.linkId}</div>
                              <div><strong>所属站点：</strong>{l.stationId}</div>
                              <div><strong>关联点位：</strong>{l.pointCount}个</div>
                            </div>
                          }
                          placement="right"
                          mouseEnterDelay={0.3}
                        >
                          <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                            <div>{l.linkKey}</div>
                            <div style={{ display: 'flex', gap: '4px' }}>
                              <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                                站点：{l.stationId}
                              </Tag>
                              <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                                {l.pointCount}个点位
                              </Tag>
                            </div>
                          </div>
                        </Tooltip>
                      ),
                      value: l.linkId 
                    }))}
                    filterOption={(input, option) =>
                      (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
                    }
                  />
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>统计开始</div>
                  <DatePicker
                    showTime
                    value={startTime}
                    onChange={(val) => val && setStartTime(val)}
                    format="YYYY-MM-DD HH:mm:ss"
                    style={{ width: '100%' }}
                  />
                </Col>
              </Row>
              <Row gutter={[16, 16]}>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>统计结束</div>
                  <DatePicker
                    showTime
                    value={endTime}
                    onChange={(val) => val && setEndTime(val)}
                    format="YYYY-MM-DD HH:mm:ss"
                    style={{ width: '100%' }}
                  />
                </Col>
                {tab === 'point' && (
                  <Col xs={24} sm={12} md={8}>
                    <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>点位类型</div>
                    <Select
                      placeholder="点位类型"
                      value={pointType || undefined}
                      onChange={setPointType}
                      style={{ width: '100%' }}
                      allowClear
                      options={POINT_TYPES.map((pt) => ({ label: pt.label, value: pt.value }))}
                    />
                  </Col>
                )}
                {tab === 'type' && (
                  <Col xs={24} sm={12} md={8}>
                    <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>活跃窗口</div>
                    <Select
                      value={activeWindow}
                      onChange={setActiveWindow}
                      style={{ width: '100%' }}
                      options={[{ label: '1分钟', value: '1m' }, { label: '5分钟', value: '5m' }, { label: '15分钟', value: '15m' }, { label: '1小时', value: '1h' }]}
                    />
                  </Col>
                )}
                {(tab === 'consumption' || tab === 'analog') && (
                  <>
                    <Col xs={24} sm={12} md={8}>
                      <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>时间间隔</div>
                      <Select
                        value={interval}
                        onChange={setInterval}
                        style={{ width: '100%' }}
                        options={[{ label: '15分钟', value: '15m' }, { label: '1小时', value: '1h' }, { label: '1天', value: '1d' }]}
                      />
                    </Col>
                    <Col xs={24} sm={12} md={8}>
                      <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>聚合维度</div>
                      <Select
                        value={groupBy}
                        onChange={setGroupBy}
                        style={{ width: '100%' }}
                        options={[{ label: '按场站', value: 1 }, { label: '按装置', value: 2 }, { label: '按设备', value: 3 }]}
                      />
                    </Col>
                  </>
                )}
              </Row>
              {/* 点位 ID 列表输入（TypeStats 和 PointStats）*/}
              {(tab === 'type' || tab === 'point') && (
                <Row gutter={[16, 16]}>
                  <Col span={24}>
                    <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>
                      点位 ID 列表（可选，最多 200 个；留空则按站点/装置范围统计）
                    </div>
                    <Select
                      mode="tags"
                      placeholder="选择或输入点位 ID（最多 200 个）"
                      value={pointIds}
                      onChange={setPointIds}
                      style={{ width: '100%' }}
                      options={availablePoints.map(p => ({
                        label: p.pointId,
                        value: p.pointId
                      }))}
                      showSearch
                      filterOption={(input, option) =>
                        (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
                      }
                      maxTagCount="responsive"
                    />
                  </Col>
                </Row>
              )}
            </>
          )}

          {/* 点位级筛选条件 */}
          {(tab === 'pointConsumption' || tab === 'pointAnalog') && (
            <>
              <Row gutter={[16, 16]}>
                <Col xs={24} md={12}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>点位 ID 列表（最多 200 个）</div>
                  <Select
                    mode="tags"
                    placeholder="选择或输入点位 ID（最多 200 个）"
                    value={pointIds}
                    onChange={setPointIds}
                    style={{ width: '100%' }}
                    options={availablePoints.map(p => ({
                      label: p.pointId,
                      value: p.pointId
                    }))}
                    showSearch
                    filterOption={(input, option) =>
                      (option?.label ?? '').toLowerCase().includes(input.toLowerCase())
                    }
                    maxTagCount="responsive"
                  />
                </Col>
                <Col xs={24} md={12}>
                  <Row gutter={[16, 16]}>
                    <Col span={12}>
                      <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>统计开始</div>
                      <DatePicker
                        showTime
                        value={startTime}
                        onChange={(val) => val && setStartTime(val)}
                        format="YYYY-MM-DD HH:mm:ss"
                        style={{ width: '100%' }}
                      />
                    </Col>
                    <Col span={12}>
                      <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>统计结束</div>
                      <DatePicker
                        showTime
                        value={endTime}
                        onChange={(val) => val && setEndTime(val)}
                        format="YYYY-MM-DD HH:mm:ss"
                        style={{ width: '100%' }}
                      />
                    </Col>
                    <Col span={12}>
                      <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>时间间隔</div>
                      <Select
                        value={interval}
                        onChange={setInterval}
                        style={{ width: '100%' }}
                        options={[{ label: '15分钟', value: '15m' }, { label: '1小时', value: '1h' }, { label: '1天', value: '1d' }]}
                      />
                    </Col>
                  </Row>
                </Col>
              </Row>
            </>
          )}

          {/* 计数统计筛选条件 */}
          {tab === 'count' && (
            <>
              <Row gutter={[16, 16]}>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>点位类型</div>
                  <Select
                    value={pointType}
                    onChange={setPointType}
                    style={{ width: '100%' }}
                    options={POINT_TYPES}
                  />
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>统计开始</div>
                  <DatePicker
                    showTime
                    value={startTime}
                    onChange={(val) => val && setStartTime(val)}
                    format="YYYY-MM-DD HH:mm:ss"
                    style={{ width: '100%' }}
                  />
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>统计结束</div>
                  <DatePicker
                    showTime
                    value={endTime}
                    onChange={(val) => val && setEndTime(val)}
                    format="YYYY-MM-DD HH:mm:ss"
                    style={{ width: '100%' }}
                  />
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>时间粒度</div>
                  <Select
                    value={granularity}
                    onChange={setGranularity}
                    style={{ width: '100%' }}
                    options={[
                      { label: '小时', value: 1 },
                      { label: '天', value: 2 },
                      { label: '月', value: 3 },
                      { label: '年', value: 4 },
                    ]}
                  />
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>分组维度</div>
                  <Select
                    value={groupBy}
                    onChange={setGroupBy}
                    style={{ width: '100%' }}
                    options={[
                      { label: '汇总', value: 1 },
                      { label: '按场站', value: 2 },
                      { label: '按装置', value: 3 },
                      { label: '按点位', value: 4 },
                      { label: '按设备', value: 5 },
                    ]}
                  />
                </Col>
                {groupBy === 4 && (
                  <Col xs={24}>
                    <div style={{ marginBottom: 4, fontSize: 13, color: '#666' }}>点位 ID 列表（最多 200 个）</div>
                    <Select
                      mode="tags"
                      placeholder="选择或输入点位 ID（最多 200 个）"
                      value={pointIds}
                      onChange={setPointIds}
                      style={{ width: '100%' }}
                      options={availablePoints.map(p => ({
                        label: p.pointId,
                        value: p.pointId
                      }))}
                      showSearch
                      filterOption={(input, option) =>
                        (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
                      }
                      maxTagCount="responsive"
                    />
                  </Col>
                )}
              </Row>
            </>
          )}

          {/* 操作按钮 */}
          <div style={{ paddingTop: 8 }}>
            {tab === 'type' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryTypeStats()} loading={loading} size="large">
                开始统计
              </Button>
            )}
            {tab === 'point' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryPointStats()} loading={loading} size="large">
                开始统计
              </Button>
            )}
            {tab === 'consumption' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryConsumption()} loading={loading} size="large">
                开始统计
              </Button>
            )}
            {tab === 'analog' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryAnalogStats()} loading={loading} size="large">
                开始统计
              </Button>
            )}
            {tab === 'pointConsumption' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryPointConsumption()} loading={loading} size="large">
                开始统计
              </Button>
            )}
            {tab === 'pointAnalog' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryPointAnalogStats()} loading={loading} size="large">
                开始统计
              </Button>
            )}
            {tab === 'count' && (
              <Button type="primary" icon={<BarChartOutlined />} onClick={() => void queryCountStats()} loading={loading} size="large">
                开始统计
              </Button>
            )}
          </div>
        </Space>
      </Card>

      <Card>
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            { key: 'type', label: '类型统计', children: <Table columns={typeColumns} dataSource={typeStats} rowKey={(row) => row.pointType} loading={loading} pagination={false} locale={{ emptyText: '选择条件后开始统计' }} /> },
            { key: 'point', label: '点位统计', children: <Table columns={pointColumns} dataSource={pointStats} rowKey="pointId" loading={loading} pagination={{ showSizeChanger: true, showTotal: (total) => `共 ${total} 条`, defaultPageSize: 50 }} locale={{ emptyText: '选择条件后开始统计' }} scroll={{ x: 800 }} /> },
            { key: 'consumption', label: '累计量统计（聚合）', children: <Table columns={consumptionColumns} dataSource={consumption} rowKey={(row, index) => `${row.ts}-${index}`} loading={loading} pagination={{ showSizeChanger: true, defaultPageSize: 50 }} locale={{ emptyText: '选择条件后开始统计' }} scroll={{ x: 1200 }} /> },
            { key: 'pointConsumption', label: '累计量统计（点位级）', children: <Table columns={consumptionColumns} dataSource={consumption} rowKey={(row, index) => `${row.ts}-${row.pointId}-${index}`} loading={loading} pagination={{ showSizeChanger: true, defaultPageSize: 50 }} locale={{ emptyText: '输入点位 ID 列表后开始统计' }} scroll={{ x: 1200 }} /> },
            { key: 'analog', label: '模拟量统计（聚合）', children: <Table columns={analogColumns} dataSource={analog} rowKey={(row, index) => `${row.ts}-${index}`} loading={loading} pagination={{ showSizeChanger: true, defaultPageSize: 50 }} locale={{ emptyText: '选择条件后开始统计' }} scroll={{ x: 1200 }} /> },
            { key: 'pointAnalog', label: '模拟量统计（点位级）', children: <Table columns={analogColumns} dataSource={analog} rowKey={(row, index) => `${row.ts}-${row.pointId}-${index}`} loading={loading} pagination={{ showSizeChanger: true, defaultPageSize: 50 }} locale={{ emptyText: '输入点位 ID 列表后开始统计' }} scroll={{ x: 1200 }} /> },
            { key: 'count', label: '计数统计', children: <Table columns={countColumns} dataSource={countStats} rowKey={(row, index) => `${row.bucket}-${row.pointId || ''}-${index}`} loading={loading} pagination={{ showSizeChanger: true, defaultPageSize: 50 }} locale={{ emptyText: '选择条件后开始统计' }} scroll={{ x: 1000 }} /> },
          ]}
        />
      </Card>
    </div>
  )
}

import React from 'react'
