import { useState } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import { Card, Button, Space, DatePicker, Select, Switch, Statistic, Row, Col, message, Tag, Tooltip } from 'antd'
import { LineChartOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { SeriesPoint, StationItem, LinkItem, PointMappingItem } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function SeriesPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [pointIds, setPointIds] = useState<string[]>([])
  const [startTime, setStartTime] = useState(dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(dayjs().endOf('day'))
  const [points, setPoints] = useState<SeriesPoint[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [desc, setDesc] = useState(false)
  const [useDownsample, setUseDownsample] = useState(false)
  const [interval, setInterval] = useState('1m')
  const [aggFunc, setAggFunc] = useState(1)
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

  async function loadAvailablePoints() {
    if (!stationId) {
      setAvailablePoints([])
      return
    }
    try {
      // listPoints 的过滤参数是 linkKey（业务键），需要从 links 反查
      const targetLink = links.find((l) => l.linkId === linkId)
      const res = await invoke<{ items: PointMappingItem[] }>(props.settings, 'iecscope.listPoints', {
        stationId: stationId || undefined,
        linkKey: targetLink?.linkKey || undefined,
        pageSize: 200,
      })
      setAvailablePoints(res.items ?? [])
    } catch (error) {
      message.error('加载点位失败')
    }
  }

  React.useEffect(() => {
    if (stations.length === 0) void loadStations()
  }, [])

  React.useEffect(() => {
    void loadLinks(stationId)
    void loadAvailablePoints()
  }, [stationId])

  React.useEffect(() => {
    void loadAvailablePoints()
  }, [linkId])

  async function query() {
    if (pointIds.length === 0) {
      message.warning('请选择至少一个点位')
      return
    }
    if (pointIds.length > 1) {
      message.warning('曲线分析暂只支持单点位查询，已自动选择第一个点位')
    }
    const pointId = pointIds[0]
    setLoading(true)
    try {
      const res = await invoke<{ pointId: string; points: SeriesPoint[]; nextPageToken: string }>(
        props.settings,
        'iecscope.querySeries',
        {
          pointId,
          startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
          endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
          pageSize: 200,
          pageToken: nextToken || undefined,
          desc,
          downsample: useDownsample ? { interval, func: aggFunc } : undefined,
        }
      )
      setPoints((prev) => (nextToken ? [...prev, ...(res.points ?? [])] : res.points ?? []))
      setNextToken(res.nextPageToken ?? '')
      if (!nextToken) message.success(`加载了 ${res.points?.length ?? 0} 个数据点`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  const stats = points.length > 0 ? {
    last: points[points.length - 1]?.value ?? 0,
    avg: points.reduce((sum, p) => sum + Number(p.value), 0) / points.length,
    max: Math.max(...points.map((p) => Number(p.value))),
    min: Math.min(...points.map((p) => Number(p.value))),
  } : null

  const option: EChartsOption = {
    title: { text: `点位曲线 ${pointIds[0] || ''}`, left: 'center', top: 10, textStyle: { fontSize: 14 } },
    tooltip: { trigger: 'axis', axisPointer: { type: 'cross' } },
    grid: { left: 60, right: 20, bottom: 60, top: 50 },
    xAxis: {
      type: 'time',
      axisLabel: { rotate: 30, fontSize: 11 },
    },
    yAxis: { type: 'value', name: '值', nameTextStyle: { fontSize: 11 } },
    dataZoom: [
      { type: 'slider', start: 0, end: 100 },
      { type: 'inside', start: 0, end: 100 },
    ],
    series: [
      {
        type: 'line',
        data: points.map((p) => [p.ts, Number(p.value)]),
        smooth: true,
        itemStyle: { color: '#1890ff' },
        areaStyle: { color: 'rgba(24, 144, 255, 0.1)' },
      },
    ],
  }

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>曲线分析</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          时序数据可视化与统计分析
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <Select
              placeholder="选择场站"
              value={stationId || undefined}
              onChange={(val) => { setStationId(val || ''); setLinkId(''); setPointIds([]); }}
              style={{ width: 200 }}
              allowClear
              showSearch
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
            />
            <Select
              placeholder="选择装置"
              value={linkId || undefined}
              onChange={(val) => { setLinkId(val || ''); setPointIds([]); }}
              style={{ width: 250 }}
              allowClear
              showSearch
              disabled={!stationId}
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
            <Select
              mode="tags"
              placeholder="选择点位（暂支持单点位）"
              value={pointIds}
              onChange={setPointIds}
              style={{ width: 350 }}
              allowClear
              showSearch
              disabled={!stationId}
              maxTagCount="responsive"
              maxCount={1}
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              options={availablePoints.map((p) => ({ label: p.pointId, value: p.pointId }))}
            />
            <DatePicker
              showTime
              value={startTime}
              onChange={(val) => val && setStartTime(val)}
              format="YYYY-MM-DD HH:mm:ss"
            />
            <DatePicker
              showTime
              value={endTime}
              onChange={(val) => val && setEndTime(val)}
              format="YYYY-MM-DD HH:mm:ss"
            />
            <Switch checkedChildren="降序" unCheckedChildren="升序" checked={desc} onChange={setDesc} />
          </Space>
          <Space wrap>
            <Switch
              checkedChildren="启用降采样"
              unCheckedChildren="原始数据"
              checked={useDownsample}
              onChange={setUseDownsample}
            />
            {useDownsample && (
              <>
                <Select
                  value={interval}
                  onChange={setInterval}
                  style={{ width: 120 }}
                  options={[
                    { label: '1分钟', value: '1m' },
                    { label: '5分钟', value: '5m' },
                    { label: '15分钟', value: '15m' },
                    { label: '1小时', value: '1h' },
                  ]}
                />
                <Select
                  value={aggFunc}
                  onChange={setAggFunc}
                  style={{ width: 120 }}
                  options={[
                    { label: '平均值', value: 1 },
                    { label: '最大值', value: 2 },
                    { label: '最小值', value: 3 },
                    { label: '首值', value: 4 },
                    { label: '末值', value: 5 },
                  ]}
                />
              </>
            )}
          </Space>
          <Space>
            <Button
              type="primary"
              icon={<LineChartOutlined />}
              onClick={() => { setPoints([]); setNextToken(''); void query(); }}
              loading={loading}
            >
              查询曲线
            </Button>
            {nextToken && (
              <Button onClick={() => void query()} loading={loading}>
                加载更多
              </Button>
            )}
          </Space>
        </Space>
      </Card>

      {stats && (
        <Row gutter={16} style={{ marginBottom: 16 }}>
          <Col xs={12} sm={6}>
            <Card>
              <Statistic title="最新值" value={stats.last.toFixed(2)} precision={2} />
            </Card>
          </Col>
          <Col xs={12} sm={6}>
            <Card>
              <Statistic title="平均值" value={stats.avg.toFixed(2)} precision={2} valueStyle={{ color: '#1890ff' }} />
            </Card>
          </Col>
          <Col xs={12} sm={6}>
            <Card>
              <Statistic title="最大值" value={stats.max.toFixed(2)} precision={2} valueStyle={{ color: '#ff4d4f' }} />
            </Card>
          </Col>
          <Col xs={12} sm={6}>
            <Card>
              <Statistic title="最小值" value={stats.min.toFixed(2)} precision={2} valueStyle={{ color: '#52c41a' }} />
            </Card>
          </Col>
        </Row>
      )}

      <Card title={`曲线数据（${points.length} 点）`}>
        {points.length > 0 ? (
          <ReactECharts option={option} style={{ height: '400px' }} />
        ) : (
          <div style={{ textAlign: 'center', padding: '60px 0', color: '#999' }}>
            选择场站、点位后查询曲线
          </div>
        )}
      </Card>
    </div>
  )
}

import React from 'react'
