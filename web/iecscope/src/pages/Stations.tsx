import { useState } from 'react'
import { Card, Button, Input, Space, Statistic, Row, Col, Tooltip, message } from 'antd'
import {
  SearchOutlined,
  LinkOutlined,
  ThunderboltOutlined,
  SendOutlined,
  EyeOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationItem } from '../types'
import { LinkCommandModal, LINK_COMMAND_DEFS, ResizableTable, StationDetailModal } from '../components'
import type { LinkCommandDef } from '../components'

interface Props {
  settings: Settings
  onError: (message: string) => void
  onOpenLinks: (stationId: string) => void
  onOpenPoints?: (stationId: string) => void
  onOpenDevices?: (stationId: string) => void
}

interface PendingCommand {
  def: LinkCommandDef
  station: StationItem
}

export function StationsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [items, setItems] = useState<StationItem[]>([])
  const [loading, setLoading] = useState(false)
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)

  // 场站只是命令入口，弹窗内必须先选择该场站下的装置
  const [pending, setPending] = useState<PendingCommand | null>(null)
  const [detailStationId, setDetailStationId] = useState('')

  async function query(page = pageNum, size = pageSize) {
    setLoading(true)
    try {
      const res = await invoke<{ items: StationItem[]; total?: number }>(props.settings, 'iecscope.listStations', {
        stationId: stationId || undefined,
        pageNum: page,
        pageSize: size,
      })
      setItems(res.items ?? [])
      setTotal(res.total ?? res.items?.length ?? 0)
      setPageNum(page)
      setPageSize(size)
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
  const totalDevices = items.reduce((sum, row) => sum + (Number(row.deviceCount) || 0), 0)

  const columns: ColumnsType<StationItem> = [
    {
      title: '场站标识',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 180,
      fixed: 'left',
      render: (text) => <strong style={{ color: 'var(--accent)' }}>{text}</strong>,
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
      title: '设备数',
      dataIndex: 'deviceCount',
      key: 'deviceCount',
      width: 120,
      align: 'right',
      render: (val) => Number(val).toLocaleString(),
    },
    {
      title: '操作',
      key: 'action',
      width: 152,
      fixed: 'right',
      render: (_, record) => (
        <Space size={4}>
          <Tooltip title="站点详情">
            <Button
              type="text"
              aria-label="站点详情"
              size="small"
              icon={<EyeOutlined />}
              onClick={() => setDetailStationId(record.stationId)}
            />
          </Tooltip>
          <Tooltip title="查看装置">
            <Button
              type="text"
              aria-label="查看装置"
              size="small"
              icon={<LinkOutlined />}
              onClick={() => props.onOpenLinks(record.stationId)}
            />
          </Tooltip>
          <Tooltip title="测试命令">
            <Button
              type="text"
              aria-label="测试命令"
              size="small"
              icon={<ThunderboltOutlined />}
              disabled={record.linkCount < 1}
              onClick={() => setPending({ def: LINK_COMMAND_DEFS.test, station: record })}
            />
          </Tooltip>
          <Tooltip title="总召唤">
            <Button
              type="text"
              aria-label="总召唤"
              size="small"
              icon={<SendOutlined />}
              disabled={record.linkCount < 1}
              onClick={() => setPending({ def: LINK_COMMAND_DEFS.interrogation, station: record })}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>场站概览</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          查询已配置的场站及其装置、点位统计；下发链路命令前先选择装置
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
            onPressEnter={() => void query(1)}
          />
          <Button type="primary" icon={<SearchOutlined />} onClick={() => void query(1)} loading={loading}>
            查询场站
          </Button>
        </Space>
      </Card>

      {items.length > 0 && (
        <Row gutter={16} style={{ marginBottom: 16 }}>
          <Col xs={12} md={6}>
            <Card>
              <Statistic title="场站数" value={items.length} suffix="个" />
            </Card>
          </Col>
          <Col xs={12} md={6}>
            <Card>
              <Statistic title="装置总数" value={totalLinks} valueStyle={{ color: 'var(--ok)' }} />
            </Card>
          </Col>
          <Col xs={12} md={6}>
            <Card>
              <Statistic title="点位总数" value={totalPoints} valueStyle={{ color: 'var(--warn)' }} />
            </Card>
          </Col>
          <Col xs={12} md={6}>
            <Card>
              <Statistic title="设备总数" value={totalDevices} valueStyle={{ color: 'var(--chart-4)' }} />
            </Card>
          </Col>
        </Row>
      )}

      <Card title={`场站目录（${total}）`}>
        <ResizableTable
          columns={columns}
          dataSource={items}
          rowKey="stationId"
          loading={loading}
          pagination={{
            current: pageNum,
            pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (t) => `共 ${t} 条`,
            pageSizeOptions: ['20', '50', '100', '200'],
            onChange: (page, size) => {
              void query(page, size || pageSize)
            },
          }}
          locale={{ emptyText: '点击「查询场站」加载目录' }}
          scroll={{ x: 800 }}
        />
      </Card>

      {pending && (
        <LinkCommandModal
          open
          settings={props.settings}
          def={pending.def}
          stationId={pending.station.stationId}
          onClose={() => setPending(null)}
          onError={props.onError}
          onSent={() => props.onError('')}
        />
      )}

      <StationDetailModal
        open={detailStationId !== ''}
        settings={props.settings}
        stationId={detailStationId}
        onClose={() => setDetailStationId('')}
        onError={props.onError}
        onOpenPoints={
          props.onOpenPoints
            ? (stationId) => {
                setDetailStationId('')
                props.onOpenPoints?.(stationId)
              }
            : undefined
        }
        onOpenDevices={
          props.onOpenDevices
            ? (stationId) => {
                setDetailStationId('')
                props.onOpenDevices?.(stationId)
              }
            : undefined
        }
        onOpenLinks={
          props.onOpenLinks
            ? (stationId) => {
                setDetailStationId('')
                props.onOpenLinks?.(stationId)
              }
            : undefined
        }
      />
    </div>
  )
}
