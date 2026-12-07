import { useState } from 'react'
import { Card, Table, Button, Input, Space, Statistic, Row, Col, message } from 'antd'
import { SearchOutlined, ReloadOutlined, LinkOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationItem } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
  onOpenLinks: (stationId: string) => void
}

export function StationsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [items, setItems] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)

  async function query() {
    setLoading(true)
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {
        stationId: stationId || undefined,
      })
      setItems(res.items ?? [])
      message.success(`加载了 ${res.items?.length ?? 0} 个场站`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  const totalLinks = items.reduce((sum, row) => sum + (Number(row.linkCount) || 0), 0)
  const totalPoints = items.reduce((sum, row) => sum + (Number(row.pointCount) || 0), 0)

  const columns: ColumnsType<StationItem> = [
    {
      title: '场站标识',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 200,
      fixed: 'left',
      render: (text) => <strong style={{ color: '#1890ff' }}>{text}</strong>,
    },
    {
      title: '装置数',
      dataIndex: 'linkCount',
      key: 'linkCount',
      width: 120,
      align: 'right',
      render: (val) => Number(val).toLocaleString(),
    },
    {
      title: '点位数',
      dataIndex: 'pointCount',
      key: 'pointCount',
      width: 120,
      align: 'right',
      render: (val) => Number(val).toLocaleString(),
    },
    {
      title: '操作',
      key: 'action',
      width: 120,
      fixed: 'right',
      render: (_, record) => (
        <Button
          type="link"
          size="small"
          icon={<LinkOutlined />}
          onClick={() => props.onOpenLinks(record.stationId)}
        >
          查看装置
        </Button>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>场站概览</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          查询已映射的场站及其装置、点位统计
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space size="middle">
          <Input
            placeholder="精确过滤某个场站"
            value={stationId}
            onChange={(e) => setStationId(e.target.value)}
            style={{ width: 300 }}
            allowClear
            onPressEnter={() => void query()}
          />
          <Button type="primary" icon={<SearchOutlined />} onClick={() => void query()} loading={loading}>
            查询场站
          </Button>
          <Button icon={<ReloadOutlined />} onClick={() => void query()} loading={loading}>
            刷新
          </Button>
        </Space>
      </Card>

      {items.length > 0 && (
        <Row gutter={16} style={{ marginBottom: 16 }}>
          <Col xs={24} sm={8}>
            <Card>
              <Statistic title="场站数" value={items.length} suffix="个" />
            </Card>
          </Col>
          <Col xs={24} sm={8}>
            <Card>
              <Statistic title="装置总数" value={totalLinks} valueStyle={{ color: '#52c41a' }} />
            </Card>
          </Col>
          <Col xs={24} sm={8}>
            <Card>
              <Statistic title="点位总数" value={totalPoints} valueStyle={{ color: '#faad14' }} />
            </Card>
          </Col>
        </Row>
      )}

      <Card title={`场站目录（${items.length}）`}>
        <Table
          columns={columns}
          dataSource={items}
          rowKey="stationId"
          loading={loading}
          pagination={{
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (total) => `共 ${total} 条`,
            defaultPageSize: 20,
            pageSizeOptions: ['20', '50', '100', '200', '500', '1000'],
          }}
          locale={{ emptyText: '点击「查询场站」加载目录' }}
          scroll={{ x: 600 }}
        />
      </Card>
    </div>
  )
}
