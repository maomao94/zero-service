import { useState } from 'react'
import { Card, Table, Button, Space, Switch, message, Tag } from 'antd'
import { ReloadOutlined, ThunderboltOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { pointTypeLabel } from '../types'
import type { LatestItem, LinkItem } from '../types'
import { useCotDict } from '../hooks/useCotDict'
import { StationSelect, LinkSelect, DeviceSelect, PointSelect, BusinessTypeSelect, PointTypeSelect } from '../components'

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
  const [links, setLinks] = useState<LinkItem[]>([])
  const [includeBodyRaw, setIncludeBodyRaw] = useState(false)
  const [pointIds, setPointIds] = useState<string[]>([])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessTypes, setBusinessTypes] = useState<string[]>([])
  const { cotLabel } = useCotDict(props.settings, props.onError)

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
            pointIds: pointIds.length > 0 ? pointIds : undefined,
            deviceIds: deviceIds.length > 0 ? deviceIds : undefined,
            businessTypes: businessTypes.length > 0 ? businessTypes : undefined,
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
            <StationSelect
              settings={props.settings}
              value={props.stationId}
              onChange={(val) => {
                const stationId = Array.isArray(val) ? (val[0] || '') : (val || '');
                props.onStationChange(stationId);
              }}
            />
            <LinkSelect
              settings={props.settings}
              stationId={props.stationId}
              value={props.linkId}
              onChange={(val) => {
                const linkId = Array.isArray(val) ? (val[0] || '') : (val || '');
                props.onLinkChange(linkId);
              }}
            />
            <PointTypeSelect
              value={pointType}
              onChange={setPointType}
            />
            <PointSelect
              settings={props.settings}
              stationId={props.stationId}
              linkId={props.linkId}
              links={links}
              value={pointIds}
              onChange={(value) => setPointIds(Array.isArray(value) ? value : (value ? [value] : []))}
              mode="multiple"
              placeholder="选择点位（最多200个）"
              style={{ width: 300 }}
            />
            <DeviceSelect
              settings={props.settings}
              stationId={props.stationId}
              value={deviceIds}
              onChange={(value) => setDeviceIds(Array.isArray(value) ? value : (value ? [value] : []))}
              mode="multiple"
              placeholder="选择设备"
              style={{ width: 300 }}
            />
            <BusinessTypeSelect
              settings={props.settings}
              value={businessTypes}
              onChange={(value) => setBusinessTypes(Array.isArray(value) ? value : (value ? [value] : []))}
              mode="multiple"
              style={{ width: 200 }}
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
            {nextToken && (
              <Button onClick={() => void query()} loading={loading} type="dashed">
                加载更多 (已加载 {items.length} 条)
              </Button>
            )}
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
          pagination={false}
          locale={{ emptyText: '点击「刷新快照」加载数据' }}
          scroll={{ x: 1200 }}
        />
      </Card>
    </div>
  )
}

import React from 'react'
