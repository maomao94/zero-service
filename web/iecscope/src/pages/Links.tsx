import { useState } from 'react'
import { Card, Button, Space, Statistic, Row, Col, Tooltip, message } from 'antd'
import { SearchOutlined, LinkOutlined, ThunderboltOutlined, SendOutlined, EyeOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LinkItem } from '../types'
import { LinkCommandModal, LINK_COMMAND_DEFS, LinkDetailModal, StationSelect, ResizableTable } from '../components'
import type { LinkCommandDef } from '../components'

interface Props {
  settings: Settings
  stationId: string
  onStationChange: (value: string) => void
  onError: (message: string) => void
  onOpenPoints: (stationId: string, linkId: string) => void
  onOpenDevices?: (stationId: string, linkId: string) => void
}

export function LinksPage(props: Props) {
  const [items, setItems] = useState<LinkItem[]>([])
  const [loading, setLoading] = useState(false)
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)

  // 装置目录每行就是目标装置，命令弹窗无需再选择装置
  const [pending, setPending] = useState<{ def: LinkCommandDef; link: LinkItem } | null>(null)
  const [detailLink, setDetailLink] = useState<LinkItem | null>(null)

  async function query(page = pageNum, size = pageSize) {
    setLoading(true)
    try {
      const res = await invoke<{ items: LinkItem[]; total?: number }>(props.settings, 'iecscope.listLinks', {
        stationId: props.stationId || undefined,
        pageNum: page,
        pageSize: size,
      })
      setItems(res.items ?? [])
      setTotal(res.total ?? res.items?.length ?? 0)
      setPageNum(page)
      setPageSize(size)
      message.success(`加载了 ${res.items?.length ?? 0} 个装置`)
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

  const columns: ColumnsType<LinkItem> = [
    {
      title: '装置业务键',
      dataIndex: 'linkKey',
      key: 'linkKey',
      width: 200,
      fixed: 'left',
      render: (text) => <code style={{ color: 'var(--accent)' }}>{text}</code>,
    },
    {
      title: '技术标识',
      dataIndex: 'linkId',
      key: 'linkId',
      width: 200,
      render: (text) => <code style={{ fontSize: '12px' }}>{text}</code>,
    },
    {
      title: '场站',
      dataIndex: 'stationId',
      key: 'stationId',
      width: 150,
    },
    {
      title: '从站地址',
      key: 'endpoint',
      width: 180,
      render: (_, record) => (record.host ? `${record.host}:${record.port}` : '-'),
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
      width: 148,
      fixed: 'right',
      render: (_, record) => (
        <Space size={4}>
          <Tooltip title="装置详情">
            <Button
              type="text"
              aria-label="装置详情"
              size="small"
              icon={<EyeOutlined />}
              onClick={() => setDetailLink(record)}
            />
          </Tooltip>
          <Tooltip title="查看点位">
            <Button
              type="text"
              aria-label="查看点位"
              size="small"
              icon={<LinkOutlined />}
              onClick={() => props.onOpenPoints(record.stationId, record.linkId)}
            />
          </Tooltip>
          <Tooltip title="测试命令">
            <Button
              type="text"
              aria-label="测试命令"
              size="small"
              icon={<ThunderboltOutlined />}
              disabled={!record.host}
              onClick={() => setPending({ def: LINK_COMMAND_DEFS.test, link: record })}
            />
          </Tooltip>
          <Tooltip title="总召唤">
            <Button
              type="text"
              aria-label="总召唤"
              size="small"
              icon={<SendOutlined />}
              disabled={!record.host}
              onClick={() => setPending({ def: LINK_COMMAND_DEFS.interrogation, link: record })}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>装置目录</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          按场站查询装置（采集链路）及其点位统计
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space size="middle">
          <StationSelect
            settings={props.settings}
            value={props.stationId}
            onChange={props.onStationChange}
            style={{ width: 300 }}
          />
          <Button type="primary" icon={<SearchOutlined />} onClick={() => void query(1)} loading={loading}>
            查询装置
          </Button>
        </Space>
      </Card>

      {items.length > 0 && (
        <Row gutter={16} style={{ marginBottom: 16 }}>
          <Col xs={24} sm={12}>
            <Card>
              <Statistic title="装置数" value={items.length} suffix="个" />
            </Card>
          </Col>
          <Col xs={24} sm={12}>
            <Card>
              <Statistic title="点位总数" value={totalPoints} valueStyle={{ color: 'var(--warn)' }} />
            </Card>
          </Col>
        </Row>
      )}

      <Card title={`装置目录（${total}）`}>
        <ResizableTable
          columns={columns}
          dataSource={items}
          rowKey="linkId"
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
          locale={{ emptyText: '点击「查询装置」加载目录' }}
          scroll={{ x: 1000 }}
        />
      </Card>

      {pending && (
        <LinkCommandModal
          open
          settings={props.settings}
          def={pending.def}
          link={pending.link}
          onClose={() => setPending(null)}
          onError={props.onError}
          onSent={() => props.onError('')}
        />
      )}

      {detailLink && (
        <LinkDetailModal
          open
          settings={props.settings}
          stationId={detailLink.stationId}
          linkKey={detailLink.linkKey}
          linkId={detailLink.linkId}
          onClose={() => setDetailLink(null)}
          onError={props.onError}
          onOpenPoints={(stationId, linkId) => {
            setDetailLink(null)
            props.onOpenPoints(stationId, linkId)
          }}
          onOpenDevices={
            props.onOpenDevices
              ? (stationId, linkId) => {
                  setDetailLink(null)
                  props.onOpenDevices?.(stationId, linkId)
                }
              : undefined
          }
        />
      )}
    </div>
  )
}
