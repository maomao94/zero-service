import { useState } from 'react'
import { Card, Table, Button, Space, Select, Tag, Switch, message, Tooltip } from 'antd'
import { ReloadOutlined, ThunderboltOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { POINT_TYPES, pointTypeLabel } from '../types'
import type { LatestItem, StationItem, LinkItem, DeviceItem, BusinessTypeItem, PointMappingItem } from '../types'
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
  const [pointIds, setPointIds] = useState<string[]>([])
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessTypes, setBusinessTypes] = useState<string[]>([])
  const [devices, setDevices] = useState<DeviceItem[]>([])
  const [bizTypes, setBizTypes] = useState<BusinessTypeItem[]>([])
  const [availablePoints, setAvailablePoints] = useState<PointMappingItem[]>([])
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

  async function loadDevices() {
    try {
      const res = await invoke<{ items: DeviceItem[] }>(props.settings, 'iecscope.listDevices', {
        stationId: props.stationId || undefined,
        linkIds: props.linkId ? [props.linkId] : undefined,
        pageSize: 200,
      })
      setDevices(res.items ?? [])
    } catch (error) {
      message.error('加载设备失败')
    }
  }

  async function loadBusinessTypes() {
    try {
      const res = await invoke<{ items: BusinessTypeItem[] }>(props.settings, 'iecscope.listBusinessTypes', {
        includeDisabled: false,
      })
      setBizTypes((res.items ?? []).sort((a, b) => a.sort - b.sort))
    } catch (error) {
      message.error('加载业务类型失败')
    }
  }

  async function loadAvailablePoints() {
    try {
      // listPoints 的过滤参数是 linkKey（业务键），需要从 links 反查
      const targetLink = links.find((l) => l.linkId === props.linkId)
      const res = await invoke<{ items: PointMappingItem[] }>(props.settings, 'iecscope.listPoints', {
        stationId: props.stationId || undefined,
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
    if (bizTypes.length === 0) void loadBusinessTypes()
  }, [])

  // 加载links（依赖stationId）
  React.useEffect(() => {
    void loadLinks(props.stationId)
  }, [props.stationId])

  // 加载devices和points（依赖stationId、linkId和links，因为loadAvailablePoints内部使用links.find反查linkKey）
  React.useEffect(() => {
    void loadDevices()
    void loadAvailablePoints()
  }, [props.stationId, props.linkId, links])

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
            <Select
              placeholder="选择场站"
              value={props.stationId || undefined}
              onChange={props.onStationChange}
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
              value={props.linkId || undefined}
              onChange={props.onLinkChange}
              style={{ width: 250 }}
              allowClear
              showSearch
              disabled={!props.stationId}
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
              placeholder="点位类型"
              value={pointType}
              onChange={setPointType}
              style={{ width: 200 }}
              options={POINT_TYPES.map((pt) => ({ label: pt.label, value: pt.value }))}
            />
            <Select
              mode="multiple"
              placeholder="选择点位（最多200个）"
              value={pointIds}
              onChange={setPointIds}
              style={{ width: 300 }}
              allowClear
              showSearch
              maxTagCount="responsive"
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              options={availablePoints.map((p) => ({ label: p.pointId, value: p.pointId }))}
            />
            <Select
              mode="multiple"
              placeholder="选择设备"
              value={deviceIds}
              onChange={setDeviceIds}
              style={{ width: 300 }}
              allowClear
              showSearch
              maxTagCount="responsive"
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              options={devices.map((d) => ({
                label: (
                  <Tooltip 
                    title={
                      <div>
                        <div><strong>设备ID：</strong>{d.deviceId}</div>
                        <div><strong>设备名称：</strong>{d.deviceName || '-'}</div>
                        <div><strong>所属站点：</strong>{d.stationId}</div>
                        <div><strong>关联点位：</strong>{d.pointCount}个</div>
                      </div>
                    }
                    placement="right"
                    mouseEnterDelay={0.3}
                  >
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                      <div>{d.deviceId} {d.deviceName && `(${d.deviceName})`}</div>
                      <div style={{ display: 'flex', gap: '4px' }}>
                        <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          站点：{d.stationId}
                        </Tag>
                        <Tag color="green" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          {d.pointCount}个点位
                        </Tag>
                      </div>
                    </div>
                  </Tooltip>
                ),
                value: d.deviceId
              }))}
            />
            <Select
              mode="multiple"
              placeholder="选择业务类型"
              value={businessTypes}
              onChange={setBusinessTypes}
              style={{ width: 200 }}
              allowClear
              showSearch
              maxTagCount="responsive"
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
              options={bizTypes.map((bt) => ({ label: bt.name, value: bt.code }))}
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
