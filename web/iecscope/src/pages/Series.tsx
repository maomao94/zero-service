import { useState } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import { Card, Button, Space, DatePicker, Select, Switch, Statistic, Row, Col, message } from 'antd'
import { LineChartOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { SeriesPoint, LinkItem } from '../types'
import { StationSelect, LinkSelect, PointSelect } from '../components'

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
  const [links, setLinks] = useState<LinkItem[]>([])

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
    void loadLinks(stationId)
  }, [stationId])

  async function query() {
    if (pointIds.length === 0) {
      message.warning('请选择点位')
      return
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
            <StationSelect
              settings={props.settings}
              value={stationId}
              onChange={(val) => { 
                setStationId(val || ''); 
                setLinkId(''); 
                setPointIds([]); 
              }}
            />
            <LinkSelect
              settings={props.settings}
              stationId={stationId}
              value={linkId}
              onChange={(val) => { 
                const newLinkId = Array.isArray(val) ? (val[0] || '') : (val || '');
                setLinkId(newLinkId); 
                setPointIds([]); 
              }}
            />
            <PointSelect
              settings={props.settings}
              stationId={stationId}
              linkId={linkId}
              links={links}
              value={pointIds[0]}
              onChange={(value) => {
                const pointId = Array.isArray(value) ? (value[0] || '') : (value || '');
                setPointIds(pointId ? [pointId] : []);
              }}
              placeholder="选择点位"
              style={{ width: 350 }}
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
