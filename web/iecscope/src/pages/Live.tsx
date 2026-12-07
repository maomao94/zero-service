import { useState } from 'react'
import { Card, Table, Button, Space, Select, Tag, Switch, message } from 'antd'
import { ReloadOutlined, ThunderboltOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { POINT_TYPES, pointTypeLabel } from '../types'
import type { LatestItem, StationItem, LinkItem } from '../types'
import { useCotDict } from '../hooks/useCotDict'

interface Props {
  settings: Settings
  stationId: string
  linkId: string
  onStationChange: (value: string) => void
  onLinkChange: (value: string) => void
  onError: (message: string) => void
}

function formatQuality(row: { iv: boolean; nt: boolean; sb: boolean; bl: boolean; ov: boolean }): string {
  const flags: string[] = []
  if (row.iv) flags.push('无效')
  if (row.nt) flags.push('非当前')
  if (row.sb) flags.push('取代')
  if (row.bl) flags.push('闭锁')
  if (row.ov) flags.push('溢出')
  return flags.length === 0 ? '正常' : flags.join('·')
}

export function LivePage(props: Props) {
  const [pointType, setPointType] = useState(6)
  const [items, setItems] = useState<LatestItem[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [stations, setStations] = useState<StationItem[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])
  const [includeBodyRaw, setIncludeBodyRaw] = useState(false)
  const { cotLabel } = useCotDict(props.settings, props.onError)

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
          includeBodyRaw,
        }
      )
      setItems((prev) => (nextToken ? [...prev, ...(res.items ?? [])] : res.items ?? []))
      setNextToken(res.nextPageToken ?? '')
      if (!nextToken) message.success(`加载了 ${res.items?.length ?? 0} 个快照`)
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
      width: 100,
      render: (_, row) => row.point.stationId,
    },
    {
      title: '装置',
      key: 'linkId',
      width: 120,
      render: (_, row) => <code style={{ fontSize: '11px' }}>{row.point.linkId}</code>,
    },
    {
      title: '类型',
      key: 'pointType',
      width: 120,
      render: (_, row) => <Tag color="blue">{pointTypeLabel(row.point.pointType)}</Tag>,
    },
    {
      title: '最新值',
      key: 'value',
      width: 100,
      align: 'right',
      render: (_, row) => (row.record ? Number(row.record.value).toFixed(2) : '-'),
    },
    {
      title: '品质',
      key: 'quality',
      width: 100,
      render: (_, row) => {
        if (!row.record) return '-'
        const quality = formatQuality(row.record)
        return <Tag color={quality === '正常' ? 'success' : 'warning'}>{quality}</Tag>
      },
    },
    {
      title: '时间',
      key: 'ts',
      width: 180,
      render: (_, row) => (row.record ? row.record.ts : '-'),
    },
    {
      title: 'COT',
      key: 'cot',
      width: 140,
      render: (_, row) => {
        if (!row.record) return '-'
        return `${row.record.cot} ${cotLabel(row.record.cot)}`
      },
    },
    {
      title: '设备',
      key: 'deviceName',
      width: 150,
      render: (_, row) => row.point.deviceName || row.point.deviceId || '-',
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>实时快照</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          查询点位最新值与时序状态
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
            <Switch
              checkedChildren="完整 Body"
              unCheckedChildren="精简"
              checked={includeBodyRaw}
              onChange={setIncludeBodyRaw}
            />
          </Space>
          <Space>
            <Button type="primary" icon={<ThunderboltOutlined />} onClick={() => { setItems([]); setNextToken(''); void query(); }} loading={loading}>
              刷新快照
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => { setItems([]); setNextToken(''); void query(); }} loading={loading}>
              重新加载
            </Button>
          </Space>
        </Space>
      </Card>

      <Card 
        title={`快照结果（${items.length}）`}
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
          locale={{ emptyText: '点击「刷新快照」加载数据' }}
          scroll={{ x: 1200 }}
        />
      </Card>
    </div>
  )
}

import React from 'react'
