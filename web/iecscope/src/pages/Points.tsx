import { useState } from 'react'
import { Card, Table, Button, Input, Space, Select, message } from 'antd'
import { SearchOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointMappingItem, StationItem, LinkItem } from '../types'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

const PAGE_SIZE = 50

export function PointsPage(props: Props) {
  const [linkKey, setLinkKey] = useState('')
  const [deviceId, setDeviceId] = useState('')
  const [keyword, setKeyword] = useState('')
  const [items, setItems] = useState<PointMappingItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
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

  async function loadLinks(stationId: string) {
    if (!stationId) {
      setLinks([])
      return
    }
    try {
      const res = await invoke<{ items: LinkItem[] }>(props.settings, 'iecscope.listLinks', {
        stationId,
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

  async function query(page = 1) {
    setLoading(true)
    setPageNum(page)
    try {
      const res = await invoke<{ items: PointMappingItem[]; total: number; pageNum: number; pageSize: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: props.stationId || undefined,
          linkKey: linkKey || undefined,
          deviceId: deviceId || undefined,
          keyword: keyword || undefined,
          pageSize: PAGE_SIZE,
          pageNum: page,
        }
      )
      setItems(res.items ?? [])
      setTotal(res.total ?? 0)
      message.success(`加载了 ${res.items?.length ?? 0} 条点位映射`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  const columns: ColumnsType<PointMappingItem> = [
    {
      title: '点位ID',
      dataIndex: 'pointId',
      key: 'pointId',
      width: 200,
      fixed: 'left',
      render: (text) => <code style={{ fontSize: '12px', color: '#1890ff' }}>{text}</code>,
    },
    {
      title: '场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 120,
    },
    {
      title: '装置业务键',
      dataIndex: 'linkKey',
      key: 'linkKey',
      width: 150,
      render: (text) => <code style={{ fontSize: '12px' }}>{text}</code>,
    },
    {
      title: 'COA',
      dataIndex: 'coa',
      key: 'coa',
      width: 80,
      align: 'right',
    },
    {
      title: 'IOA',
      dataIndex: 'ioa',
      key: 'ioa',
      width: 80,
      align: 'right',
    },
    {
      title: '设备ID',
      dataIndex: 'deviceId',
      key: 'deviceId',
      width: 150,
      render: (text) => text || '-',
    },
    {
      title: '设备名称',
      dataIndex: 'deviceName',
      key: 'deviceName',
      width: 150,
      render: (text) => text || '-',
    },
    {
      title: '业务类型',
      dataIndex: 'businessType',
      key: 'businessType',
      width: 120,
    },
    {
      title: '允许推送',
      dataIndex: 'enablePush',
      key: 'enablePush',
      width: 100,
      render: (val) => (Number(val) === 1 ? '是' : '否'),
    },
    {
      title: '备注',
      dataIndex: 'description',
      key: 'description',
      width: 200,
      render: (text) => text || '-',
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>点位映射</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          查询关系库点位配置信息（映射关系、业务归属）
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
            <Input
              placeholder="装置业务键"
              value={linkKey}
              onChange={(e) => setLinkKey(e.target.value)}
              style={{ width: 150 }}
              allowClear
            />
            <Input
              placeholder="设备ID"
              value={deviceId}
              onChange={(e) => setDeviceId(e.target.value)}
              style={{ width: 150 }}
              allowClear
            />
            <Input
              placeholder="关键词"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              style={{ width: 200 }}
              allowClear
              onPressEnter={() => void query(1)}
            />
          </Space>
          <Space>
            <Button type="primary" icon={<SearchOutlined />} onClick={() => void query(1)} loading={loading}>
              查询点位
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => void query(pageNum)} loading={loading}>
              刷新
            </Button>
          </Space>
        </Space>
      </Card>

      <Card title={`点位映射（${items.length} / ${total}）`}>
        <Table
          columns={columns}
          dataSource={items}
          rowKey="pointId"
          loading={loading}
          pagination={{
            current: pageNum,
            pageSize: PAGE_SIZE,
            total,
            showSizeChanger: false,
            showQuickJumper: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: (page) => void query(page),
          }}
          locale={{ emptyText: '点击「查询点位」加载映射' }}
          scroll={{ x: 1200 }}
        />
      </Card>
    </div>
  )
}

import React from 'react'
