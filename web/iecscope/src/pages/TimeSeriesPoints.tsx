import { useState } from 'react'
import { Card, Table, Button, Space, Select, Tag, Statistic, message } from 'antd'
import { SearchOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { POINT_TYPES, pointTypeLabel } from '../types'
import type { LatestItem, StationItem, LinkItem } from '../types'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

export function TimeSeriesPointsPage(props: Props) {
  const [pointType, setPointType] = useState(6)
  const [items, setItems] = useState<LatestItem[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [stations, setStations] = useState<StationItem[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])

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

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: LatestItem[]; nextPageToken: string }>(
        props.settings,
        'iecscope.queryLatest',
        {
          scope: {
            stationId: props.stationId || undefined,
            linkId: props.linkId || undefined,
          },
          pointType,
          pageSize: 200,
          pageToken: nextToken || undefined,
          includeBodyRaw: false,
        }
      )
      setItems((prev) => (nextToken ? [...prev, ...(res.items ?? [])] : res.items ?? []))
      setNextToken(res.nextPageToken ?? '')
      if (!nextToken) message.success(`加载了 ${res.items?.length ?? 0} 个点位`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  const columns: ColumnsType<LatestItem> = [
    {
      title: '点位ID',
      key: 'pointId',
      width: 200,
      fixed: 'left',
      render: (_, row) => <code style={{ fontSize: '12px', color: '#1890ff' }}>{row.point.pointId}</code>,
    },
    {
      title: '场站',
      key: 'stationId',
      width: 120,
      render: (_, row) => row.point.stationId,
    },
    {
      title: '装置',
      key: 'linkId',
      width: 150,
      render: (_, row) => <code style={{ fontSize: '12px' }}>{row.point.linkId}</code>,
    },
    {
      title: '点位类型',
      key: 'pointType',
      width: 150,
      render: (_, row) => <Tag color="blue">{pointTypeLabel(row.point.pointType)}</Tag>,
    },
    {
      title: 'COA',
      key: 'coa',
      width: 80,
      align: 'right',
      render: (_, row) => row.point.coa,
    },
    {
      title: 'IOA',
      key: 'ioa',
      width: 80,
      align: 'right',
      render: (_, row) => row.point.ioa,
    },
    {
      title: '设备ID',
      key: 'deviceId',
      width: 150,
      render: (_, row) => row.point.deviceId || '-',
    },
    {
      title: '设备名称',
      key: 'deviceName',
      width: 150,
      render: (_, row) => row.point.deviceName || '-',
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>时序点位</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          查询时序库点位元数据（点位类型、COA/IOA、业务归属）
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <Select
              placeholder="选择场站"
              value={props.stationId || undefined}
              onChange={props.onStationChange}
              style={{ width: 200 }}
              allowClear
              showSearch
              options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
            />
            <Select
              placeholder="选择装置"
              value={props.linkId || undefined}
              onChange={props.onLinkChange}
              style={{ width: 200 }}
              allowClear
              showSearch
              disabled={!props.stationId}
              options={links.map((l) => ({ label: l.linkKey, value: l.linkId }))}
            />
            <Select
              placeholder="点位类型"
              value={pointType}
              onChange={setPointType}
              style={{ width: 200 }}
              options={POINT_TYPES.map((pt) => ({ label: pt.label, value: pt.value }))}
            />
          </Space>
          <Space>
            <Button type="primary" icon={<SearchOutlined />} onClick={() => { setItems([]); setNextToken(''); void query(); }} loading={loading}>
              查询点位
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => { setItems([]); setNextToken(''); void query(); }} loading={loading}>
              刷新
            </Button>
          </Space>
        </Space>
      </Card>

      {items.length > 0 && (
        <Card style={{ marginBottom: 16 }}>
          <Statistic title="点位数" value={items.length} />
        </Card>
      )}

      <Card 
        title={`时序点位（${items.length}）`}
        extra={nextToken && (
          <Button onClick={() => void query()} loading={loading}>
            加载更多
          </Button>
        )}
      >
        <Table
          columns={columns}
          dataSource={items}
          rowKey={(row) => row.point.pointId}
          loading={loading}
          pagination={{
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (total) => `共 ${total} 条`,
            defaultPageSize: 50,
            pageSizeOptions: ['20', '50', '100', '200', '500', '1000'],
          }}
          locale={{ emptyText: '点击「查询点位」加载数据' }}
          scroll={{ x: 1200 }}
        />
      </Card>
    </div>
  )
}

import React from 'react'
