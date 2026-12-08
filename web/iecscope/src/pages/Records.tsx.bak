import { useState, useEffect } from 'react'
import { Card, Table, Button, Space, DatePicker, Select, Switch, Modal, message, Tag, Tooltip } from 'antd'
import { FileTextOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointRecord, StationItem, LinkItem, PointMappingItem } from '../types'
import { useCotDict } from '../hooks/useCotDict'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function RecordsPage(props: Props) {
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [pointId, setPointId] = useState('')
  const [startTime, setStartTime] = useState(dayjs().startOf('day'))
  const [endTime, setEndTime] = useState(dayjs().endOf('day'))
  const [records, setRecords] = useState<PointRecord[]>([])
  const [nextToken, setNextToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [desc, setDesc] = useState(true)
  const [includeBodyRaw, setIncludeBodyRaw] = useState(false)
  const [selected, setSelected] = useState<PointRecord | null>(null)
  const [stations, setStations] = useState<StationItem[]>([])
  const [links, setLinks] = useState<LinkItem[]>([])
  const [pointOptions, setPointOptions] = useState<PointMappingItem[]>([])
  const { cotLabel } = useCotDict(props.settings, props.onError)
  
  // 点位搜索状态
  const [pointSearchKeyword, setPointSearchKeyword] = useState('')
  const [pointPageNum, setPointPageNum] = useState(1)
  const [pointLoading, setPointLoading] = useState(false)
  const [pointHasMore, setPointHasMore] = useState(false)

  async function loadStations() {
    try {
      const res = await invoke<{ items: StationItem[] }>(props.settings, 'iecscope.listStations', {})
      setStations(res.items ?? [])
    } catch (error) {
      message.error('加载场站列表失败')
    }
  }

  async function loadLinks(station: string) {
    if (!station) {
      setLinks([])
      return
    }
    try {
      const res = await invoke<{ items: LinkItem[] }>(
        props.settings,
        'iecscope.listLinks',
        { stationId: station, pageSize: 200 }
      )
      setLinks(res.items ?? [])
    } catch (error) {
      message.error('加载装置列表失败')
    }
  }

  async function loadPoints(station: string, link?: string) {
    if (!station) {
      setPointOptions([])
      return
    }
    try {
      // listPoints 的过滤参数是 linkKey（业务键），需要从 links 反查
      const targetLink = links.find((l) => l.linkId === link)
      const res = await invoke<{ items: PointMappingItem[]; total: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId: station,
          linkKey: targetLink?.linkKey || undefined,
          pageSize: 200,
          pageNum: 1
        }
      )
      setPointOptions(res.items ?? [])
      setPointHasMore(res.total > 200)
      setPointPageNum(1)
      setPointSearchKeyword('')
    } catch (error) {
      message.error('加载点位列表失败')
    }
  }

  // 点位搜索函数
  async function searchPoints(keyword: string, page: number = 1, append: boolean = false) {
    if (!stationId) return
    setPointLoading(true)
    try {
      const targetLink = links.find((l) => l.linkId === linkId)
      const res = await invoke<{ items: PointMappingItem[]; total: number }>(
        props.settings,
        'iecscope.listPoints',
        {
          stationId,
          linkKey: targetLink?.linkKey || undefined,
          keyword: keyword || undefined,
          pageSize: 50,
          pageNum: page,
        }
      )
      if (append) {
        setPointOptions([...pointOptions, ...(res.items ?? [])])
      } else {
        setPointOptions(res.items ?? [])
      }
      const hasMore = page * 50 < res.total
      setPointHasMore(hasMore)
      setPointPageNum(page)
      setPointSearchKeyword(keyword)
    } catch (error) {
      message.error('搜索点位失败')
    } finally {
      setPointLoading(false)
    }
  }

  // 点位滚动加载
  function handlePointScroll(e: React.UIEvent<HTMLDivElement>) {
    const target = e.target as HTMLDivElement
    const bottom = target.scrollHeight - target.scrollTop <= target.clientHeight + 10
    if (bottom && pointHasMore && !pointLoading) {
      void searchPoints(pointSearchKeyword, pointPageNum + 1, true)
    }
  }

  useEffect(() => {
    void loadStations()
  }, [])

  useEffect(() => {
    void loadLinks(stationId)
    setLinkId('')
    setPointId('')
  }, [stationId])

  useEffect(() => {
    void loadPoints(stationId, linkId)
    setPointId('')
  }, [stationId, linkId, links])  // 添加links依赖，因为loadPoints内部使用links.find反查linkKey

  async function query() {
    if (!pointId) {
      message.warning('请输入点位 ID')
      return
    }
    setLoading(true)
    try {
      const res = await invoke<{ records: PointRecord[]; nextPageToken: string }>(
        props.settings,
        'iecscope.queryRecords',
        {
          pointId,
          startTime: startTime.format('YYYY-MM-DD HH:mm:ss'),
          endTime: endTime.format('YYYY-MM-DD HH:mm:ss'),
          pageSize: 200,
          pageToken: nextToken || undefined,
          desc,
          includeBodyRaw,
        }
      )
      setRecords((prev) => (nextToken ? [...prev, ...(res.records ?? [])] : res.records ?? []))
      setNextToken(res.nextPageToken ?? '')
      if (!nextToken) message.success(`加载了 ${res.records?.length ?? 0} 条记录`)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  const columns: ColumnsType<PointRecord> = [
    {
      title: '时间',
      dataIndex: 'ts',
      key: 'ts',
      width: 180,
      fixed: 'left',
    },
    {
      title: '值',
      dataIndex: 'value',
      key: 'value',
      width: 100,
      align: 'right',
      render: (val) => Number(val).toFixed(2),
    },
    {
      title: 'COT',
      dataIndex: 'cot',
      key: 'cot',
      width: 140,
      render: (val) => `${val} ${cotLabel(val)}`,
    },
    {
      title: 'IV',
      dataIndex: 'iv',
      key: 'iv',
      width: 60,
      render: (val) => (val ? '✓' : ''),
    },
    {
      title: 'NT',
      dataIndex: 'nt',
      key: 'nt',
      width: 60,
      render: (val) => (val ? '✓' : ''),
    },
    {
      title: 'SB',
      dataIndex: 'sb',
      key: 'sb',
      width: 60,
      render: (val) => (val ? '✓' : ''),
    },
    {
      title: 'BL',
      dataIndex: 'bl',
      key: 'bl',
      width: 60,
      render: (val) => (val ? '✓' : ''),
    },
    {
      title: 'OV',
      dataIndex: 'ov',
      key: 'ov',
      width: 60,
      render: (val) => (val ? '✓' : ''),
    },
    {
      title: '操作',
      key: 'action',
      width: 100,
      fixed: 'right',
      render: (_, record) => (
        <Button type="link" size="small" onClick={() => setSelected(record)}>
          详情
        </Button>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>原始记录</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          查询点位的时序原始记录
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <Select
              showSearch
              placeholder="选择场站"
              value={stationId || undefined}
              onChange={setStationId}
              style={{ width: 180 }}
              allowClear
              options={stations.map((s) => ({ label: s.stationId, value: s.stationId }))}
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
            />
            <Select
              showSearch
              placeholder="选择装置（可选）"
              value={linkId || undefined}
              onChange={setLinkId}
              style={{ width: 200 }}
              allowClear
              disabled={!stationId}
              options={links.map((l) => ({ label: l.linkKey, value: l.linkId }))}
              filterOption={(input, option) =>
                (option?.value ?? '').toLowerCase().includes(input.toLowerCase())
              }
            />
            <Select
              showSearch
              placeholder="选择点位"
              value={pointId || undefined}
              onChange={setPointId}
              style={{ width: 300 }}
              allowClear
              disabled={!stationId}
              loading={pointLoading}
              onSearch={(value) => {
                if (value) {
                  void searchPoints(value, 1, false)
                } else {
                  void loadPoints(stationId, linkId)
                }
              }}
              onPopupScroll={handlePointScroll}
              options={pointOptions.map((p) => ({
                label: (
                  <Tooltip 
                    title={
                      <div>
                        <div><strong>点位ID：</strong>{p.pointId}</div>
                        <div><strong>所属站点：</strong>{p.stationId}</div>
                        <div><strong>所属装置：</strong>{p.linkKey}</div>
                        <div><strong>设备ID：</strong>{p.deviceId || '-'}</div>
                        <div><strong>设备名称：</strong>{p.deviceName || '-'}</div>
                        <div><strong>业务类型：</strong>{p.businessType || '-'}</div>
                      </div>
                    }
                    placement="right"
                    mouseEnterDelay={0.3}
                  >
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
                      <div>{p.pointId}</div>
                      <div style={{ display: 'flex', gap: '4px' }}>
                        <Tag color="purple" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          站点：{p.stationId}
                        </Tag>
                        <Tag color="blue" style={{ margin: 0, fontSize: '11px', lineHeight: '18px' }}>
                          装置：{p.linkKey}
                        </Tag>
                      </div>
                    </div>
                  </Tooltip>
                ),
                value: p.pointId
              }))}
              filterOption={false}
              notFoundContent={!stationId ? '请先选择场站' : '暂无点位数据'}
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
          </Space>
          <Space>
            <Switch checkedChildren="降序" unCheckedChildren="升序" checked={desc} onChange={setDesc} />
            <Switch
              checkedChildren="完整 Body"
              unCheckedChildren="精简"
              checked={includeBodyRaw}
              onChange={setIncludeBodyRaw}
            />
            <Button
              type="primary"
              icon={<FileTextOutlined />}
              onClick={() => { setRecords([]); setNextToken(''); void query(); }}
              loading={loading}
            >
              查询记录
            </Button>
            {nextToken && (
              <Button onClick={() => void query()} loading={loading}>
                加载更多
              </Button>
            )}
          </Space>
        </Space>
      </Card>

      <Card title={`记录（${records.length}）`}>
        <Table
          columns={columns}
          dataSource={records}
          rowKey={(row, index) => `${row.ts}-${index}`}
          loading={loading}
          pagination={false}
          locale={{ emptyText: '选择点位后查询原始记录' }}
          scroll={{ x: 800 }}
        />
      </Card>

      <Modal
        title="记录详情"
        open={!!selected}
        onCancel={() => setSelected(null)}
        footer={null}
        width={800}
      >
        {selected && (
          <pre style={{ background: '#f5f5f5', padding: '16px', borderRadius: '4px', overflow: 'auto', maxHeight: '500px' }}>
            {JSON.stringify(selected, null, 2)}
          </pre>
        )}
      </Modal>
    </div>
  )
}
