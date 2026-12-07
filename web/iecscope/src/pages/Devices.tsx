import { useState } from 'react'
import { Card, Table, Button, Input, Space, Select, Statistic, Row, Col, message } from 'antd'
import { SearchOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DeviceItem, StationItem, LinkItem } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function DevicesPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [keyword, setKeyword] = useState('')
  const [items, setItems] = useState<DeviceItem[]>([])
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
    void loadLinks(stationId)
  }, [stationId])

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: DeviceItem[]; nextPageToken: string }>(
        props.settings,
        'iecscope.listDevices',
        {
          stationId: stationId || undefined,
          linkId: linkId || undefined,
          keyword: keyword || undefined,
          pageSize: 200,
          pageToken: nextToken || undefined,
        }
      )
      setItems((prev) => (nextToken ? [...prev, ...(res.items ?? [])] : res.items ?? []))
      setNextToken(res.nextPageToken ?? '')
      if (!nextToken) message.success(`加载了 ${res.items?.length ?? 0} 个设备`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  const totalPoints = items.reduce((sum, row) => sum + (Number(row.pointCount) || 0), 0)

  const columns: ColumnsType<DeviceItem> = [
    {
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 200,
      fixed: 'left',
      render: (text) => <code style={{ color: '#1890ff' }}>{text}</code>,
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 200,
      render: (text) => text || '-',
    },
    {
      title: '所属场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 120,
    },
    {
      title: '关联点位数',
      dataIndex: 'pointCount',
      key: 'pointCount',
      width: 120,
      align: 'right',
      render: (val) => Number(val).toLocaleString(),
      sorter: (a, b) => Number(a.pointCount) - Number(b.pointCount),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>设备管理</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          按设备聚合点位，支持关键词搜索和分页查询
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <Select
              placeholder="选择场站"
              value={stationId || undefined}
              onChange={setStationId}
              style={{ width: 200 }}
              allowClear
              showSearch
              options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
            />
            <Select
              placeholder="选择装置"
              value={linkId || undefined}
              onChange={setLinkId}
              style={{ width: 200 }}
              allowClear
              showSearch
              disabled={!stationId}
              options={links.map((l) => ({ label: l.linkKey, value: l.linkId }))}
            />
            <Input
              placeholder="设备ID/名称关键词"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              style={{ width: 250 }}
              allowClear
              onPressEnter={() => { setItems([]); setNextToken(''); void query(); }}
            />
          </Space>
          <Space>
            <Button type="primary" icon={<SearchOutlined />} onClick={() => { setItems([]); setNextToken(''); void query(); }} loading={loading}>
              查询设备
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => { setItems([]); setNextToken(''); void query(); }} loading={loading}>
              刷新
            </Button>
          </Space>
        </Space>
      </Card>

      {items.length > 0 && (
        <Row gutter={16} style={{ marginBottom: 16 }}>
          <Col xs={24} sm={12}>
            <Card>
              <Statistic title="设备数量" value={items.length} suffix="个" />
            </Card>
          </Col>
          <Col xs={24} sm={12}>
            <Card>
              <Statistic title="关联点位总数" value={totalPoints} valueStyle={{ color: '#faad14' }} />
            </Card>
          </Col>
        </Row>
      )}

      <Card 
        title={`设备列表（${items.length}）`}
        extra={nextToken && (
          <Button onClick={() => void query()} loading={loading}>
            加载更多
          </Button>
        )}
      >
        <Table
          columns={columns}
          dataSource={items}
          rowKey="deviceId"
          loading={loading}
          pagination={{
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (total) => `共 ${total} 条`,
            defaultPageSize: 50,
            pageSizeOptions: ['20', '50', '100', '200', '500', '1000'],
          }}
          locale={{ emptyText: '点击「查询设备」开始检索' }}
          scroll={{ x: 600 }}
        />
      </Card>
    </div>
  )
}

import React from 'react'
