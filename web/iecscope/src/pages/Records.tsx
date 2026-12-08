import { useState, useEffect } from 'react'
import { Card, Table, Button, Space, DatePicker, Switch, Modal, message } from 'antd'
import { FileTextOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import dayjs from 'dayjs'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { PointRecord, LinkItem } from '../types'
import { useCotDict } from '../hooks/useCotDict'
import { StationSelect, LinkSelect, PointSelect } from '../components'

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
  const [links, setLinks] = useState<LinkItem[]>([])
  const { cotLabel } = useCotDict(props.settings, props.onError)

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

  // 点位搜索函数

  useEffect(() => {
    void loadLinks(stationId)
    setLinkId('')
    setPointId('')
  }, [stationId])

  // 添加links依赖，因为loadPoints内部使用links.find反查linkKey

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
            <StationSelect
              settings={props.settings}
              value={stationId}
              onChange={setStationId}
              style={{ width: 180 }}
            />
            <LinkSelect
              settings={props.settings}
              stationId={stationId}
              value={linkId}
              onChange={(val) => setLinkId(Array.isArray(val) ? (val[0] || '') : (val || ''))}
              style={{ width: 200 }}
            />
            <PointSelect
              settings={props.settings}
              stationId={stationId}
              linkId={linkId}
              links={links}
              value={pointId}
              onChange={(val) => setPointId(Array.isArray(val) ? (val[0] || '') : (val || ''))}
              placeholder="选择点位"
              style={{ width: 350 }}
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
