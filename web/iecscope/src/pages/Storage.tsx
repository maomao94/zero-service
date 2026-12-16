import { useEffect, useState } from 'react'
import ReactECharts from 'echarts-for-react'
import type { EChartsOption } from 'echarts'
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Row,
  Space,
  Statistic,
  Switch,
  Tag,
  Tooltip,
  message,
} from 'antd'
import { BarChartOutlined, DatabaseOutlined, DeleteOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { describeError, invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatCount } from '../types'
import { DangerConfirmModal, ResizableTable } from '../components'

// DataMetricsStatus 与 proto 枚举对应。
// openapi 的 protojson 默认把枚举序列化为名称字符串，直接 gRPC 调试时可能是数字，
// 两种形态都要兼容。
const METRICS_SKIPPED = 1
const METRICS_OK = 2
const METRICS_TIMEOUT = 3
const METRICS_ERROR = 4

type MetricsState = 'ok' | 'timeout' | 'error' | 'skipped' | 'unknown'

function metricsState(status: number | string | undefined): MetricsState {
  const value = String(status ?? '')
  if (value === 'DATA_METRICS_STATUS_OK' || value === String(METRICS_OK)) return 'ok'
  if (value === 'DATA_METRICS_STATUS_TIMEOUT' || value === String(METRICS_TIMEOUT)) return 'timeout'
  if (value === 'DATA_METRICS_STATUS_ERROR' || value === String(METRICS_ERROR)) return 'error'
  if (value === 'DATA_METRICS_STATUS_SKIPPED' || value === String(METRICS_SKIPPED)) return 'skipped'
  return 'unknown'
}

interface StorageDatabase {
  name: string
  status: string
  version: string
  createTime: string
  stableCount: number
  tableCount: number
  vgroupCount: number
  replica: number
  precision: string
  keep: string
  duration: string
  comp: number
  walLevel: number
  singleStable: boolean
  rawDataBytes: number
  dataBytes: number
  walBytes: number
  tableMetaBytes: number
  cacheBytes: number
  ssBytes: number
  totalBytes: number
  dnodeCount: number
  dnodeReadyCount: number
}

interface StableStats {
  stable: string
  comment: string
  columnCount: number
  tagCount: number
  tableCount: number
  lastUpdate: string
  rowCount: number
  firstTs: string
  lastTs: string
  metricsStatus: number | string
  metricsError: string
  metricsElapsedMs: number
}

interface StorageStatsRes {
  database?: StorageDatabase
  stables?: StableStats[]
  partial?: boolean
  elapsedMs?: number
}

interface Props {
  settings: Settings
  onError: (message: string) => void
}

function formatBytes(value: number | string | undefined): string {
  const bytes = Number(value) || 0
  if (bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let size = bytes
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  return `${unit === 0 ? size : size.toFixed(1)} ${units[unit]}`
}

function formatInt(value: number | string | undefined): string {
  const num = Number(value) || 0
  return num.toLocaleString('zh-CN')
}

// metricCell 按数据指标状态渲染行数与首末时间。
function metricCell(item: StableStats, field: 'rowCount' | 'firstTs' | 'lastTs') {
  const state = metricsState(item.metricsStatus)
  if (state === 'ok') {
    if (field === 'rowCount') return formatInt(item.rowCount)
    return item[field] || '-'
  }
  if (state === 'timeout') {
    return <Tag color="orange">超时</Tag>
  }
  if (state === 'error') {
    return (
      <Tooltip title={item.metricsError || '统计失败'}>
        <Tag color="red">失败</Tag>
      </Tooltip>
    )
  }
  if (state === 'skipped') {
    return <span style={{ color: '#999' }}>未统计</span>
  }
  return <span style={{ color: '#999' }}>-</span>
}

// volumeRows 取出已完成数据量统计的超表，按行数倒序，供图表与结论使用。
function volumeRows(stables: StableStats[]): StableStats[] {
  return stables
    .filter((item) => metricsState(item.metricsStatus) === 'ok')
    .slice()
    .sort((a, b) => (Number(b.rowCount) || 0) - (Number(a.rowCount) || 0))
}

// buildVolumeOption 超表数据量对比：横向柱状图，最大的一张单独高亮并标注数值。
function buildVolumeOption(rows: StableStats[]): EChartsOption {
  // 横向柱状图自下而上绘制，反转后行数最多的超表落在顶部。
  const ordered = [...rows].reverse()
  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: any) => {
        const index = Array.isArray(params) ? params[0]?.dataIndex ?? 0 : 0
        const item = ordered[index]
        if (!item) return ''
        return [
          `<b>${item.stable}</b>`,
          item.comment || '无描述',
          `数据行数：${formatInt(item.rowCount)}`,
          `子表数：${formatInt(item.tableCount)}`,
          `时间范围：${item.firstTs || '-'} ~ ${item.lastTs || '-'}`,
        ].join('<br/>')
      },
    },
    grid: { left: 180, right: 96, top: 16, bottom: 28 },
    xAxis: {
      type: 'value',
      axisLabel: { formatter: (value: number) => formatCount(value) },
    },
    yAxis: {
      type: 'category',
      data: ordered.map((item) => item.stable),
      axisLabel: { fontSize: 11 },
    },
    series: [
      {
        type: 'bar',
        barMaxWidth: 16,
        data: ordered.map((item, index) => ({
          value: Number(item.rowCount) || 0,
          // 最后一条即行数最多的超表，红色高亮；其余统一蓝色。
          itemStyle: {
            color: index === ordered.length - 1 ? '#ff4d4f' : '#1677ff',
            borderRadius: [0, 3, 3, 0],
          },
        })),
        label: {
          show: true,
          position: 'right',
          fontSize: 11,
          formatter: (params: any) => formatCount(params.value),
        },
      },
    ],
  }
}

export function StoragePage(props: Props) {
  const [loading, setLoading] = useState(false)
  const [withMetrics, setWithMetrics] = useState(false)
  const [data, setData] = useState<StorageStatsRes>({})
  const [loadedAt, setLoadedAt] = useState('')
  const [rowLoading, setRowLoading] = useState<Record<string, boolean>>({})
  const [clearTarget, setClearTarget] = useState<StableStats | null>(null)
  const [clearing, setClearing] = useState(false)

  async function load(includeMetrics = withMetrics) {
    setLoading(true)
    try {
      const res = await invoke<StorageStatsRes>(props.settings, 'iecscope.getStorageStats', {
        includeDataMetrics: includeMetrics,
      })
      setData(res)
      setLoadedAt(new Date().toLocaleTimeString('zh-CN', { hour12: false }))
      props.onError('')
      if (res.partial) {
        message.warning('部分超表数据量统计超时或失败，可点击对应行「统计」重试')
      }
    } catch (error) {
      props.onError(describeError(error))
    } finally {
      setLoading(false)
    }
  }

  // 单表刷新数据量：只统计一行，避免为了看一张表触发全量扫描。
  async function refreshMetrics(stable: string) {
    setRowLoading((prev) => ({ ...prev, [stable]: true }))
    try {
      const res = await invoke<StorageStatsRes>(props.settings, 'iecscope.getStorageStats', {
        stable,
        includeDataMetrics: true,
      })
      const updated = res.stables?.[0]
      if (updated) {
        setData((prev) => {
          const stables = (prev.stables ?? []).map((item) => (item.stable === stable ? updated : item))
          return {
            ...prev,
            stables,
            partial: stables.some((item) => {
              const state = metricsState(item.metricsStatus)
              return state === 'timeout' || state === 'error'
            }),
          }
        })
        const state = metricsState(updated.metricsStatus)
        if (state === 'timeout' || state === 'error') {
          message.warning(`${stable} 数据量统计未完成：${updated.metricsError || '超时'}`)
        }
      }
    } catch (error) {
      message.error(describeError(error))
    } finally {
      setRowLoading((prev) => ({ ...prev, [stable]: false }))
    }
  }

  // 清空超表数据：单条 DELETE 清空全部子表数据，保留超表、子表结构与标签。
  async function clearStableData() {
    const target = clearTarget
    if (!target) return
    setClearing(true)
    try {
      const res = await invoke<{ stable: string; deletedRows: number }>(
        props.settings,
        'iecscope.clearStableData',
        { stable: target.stable }
      )
      const deleted = Number(res.deletedRows) || 0
      message.success(
        deleted > 0
          ? `已清空 ${res.stable}，删除 ${formatInt(deleted)} 行数据`
          : `已清空 ${res.stable}（无可统计数据行）`
      )
      setClearTarget(null)
      // 只刷新该行数据量，避免为了看结果触发整页全量扫描。
      void refreshMetrics(target.stable)
    } catch (error) {
      message.error(`清空超表失败：${describeError(error)}`)
    } finally {
      setClearing(false)
    }
  }

  useEffect(() => {
    void load(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.settings])

  function toggleMetrics(checked: boolean) {
    setWithMetrics(checked)
    void load(checked)
  }

  const database = data.database
  const stables = data.stables ?? []
  const volume = volumeRows(stables)
  const volumeMax = volume[0]
  const dnodeReady = Number(database?.dnodeReadyCount) || 0
  const dnodeTotal = Number(database?.dnodeCount) || 0

  const columns: ColumnsType<StableStats> = [
    {
      title: '超表',
      dataIndex: 'stable',
      key: 'stable',
      width: 220,
      // 描述过长会挤压其余列，改为悬停超表名展示。
      render: (value: string, item) => (
        <Tooltip title={item.comment || '无描述'}>
          <code style={{ cursor: 'help' }}>{value}</code>
        </Tooltip>
      ),
    },
    {
      title: '列/标签',
      key: 'schema',
      width: 110,
      render: (_, item) => `${formatInt(item.columnCount)} / ${formatInt(item.tagCount)}`,
    },
    {
      title: '子表数',
      dataIndex: 'tableCount',
      key: 'tableCount',
      width: 110,
      sorter: (a, b) => Number(a.tableCount) - Number(b.tableCount),
      render: (value: number) => formatInt(value),
    },
    {
      title: '数据行数',
      dataIndex: 'rowCount',
      key: 'rowCount',
      width: 140,
      sorter: (a, b) => Number(a.rowCount) - Number(b.rowCount),
      render: (_, item) => metricCell(item, 'rowCount'),
    },
    {
      title: '最早数据',
      key: 'firstTs',
      width: 180,
      render: (_, item) => metricCell(item, 'firstTs'),
    },
    {
      title: '最新数据',
      key: 'lastTs',
      width: 180,
      render: (_, item) => metricCell(item, 'lastTs'),
    },
    {
      title: '结构更新时间',
      dataIndex: 'lastUpdate',
      key: 'lastUpdate',
      width: 180,
      render: (value: string) => value || '-',
    },
    {
      title: '操作',
      key: 'action',
      width: 96,
      render: (_, item) => (
        <Space size={4}>
          <Tooltip title="重新统计该超表数据量">
            <Button
              type="text"
              aria-label="统计"
              size="small"
              icon={<BarChartOutlined />}
              loading={rowLoading[item.stable]}
              onClick={() => void refreshMetrics(item.stable)}
            />
          </Tooltip>
          <Tooltip title="清空该超表下全部子表数据，保留表结构与标签">
            <Button
              type="text"
              aria-label="清空数据"
              size="small"
              danger
              icon={<DeleteOutlined />}
              onClick={() => setClearTarget(item)}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  return (
    <div style={{ padding: 24, backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>时序库存储运维</h1>
          <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
            TDengine 超表 / 子表 / 数据量与磁盘占用
            {loadedAt ? ` · 更新于 ${loadedAt}` : ''}
            {data.elapsedMs ? ` · 耗时 ${formatInt(data.elapsedMs)}ms` : ''}
          </p>
        </div>
        <Space>
          <Tooltip title="数据量统计需要遍历全部子表，子表多时单表可达数秒">
            <Space size={8}>
              <span style={{ color: '#666' }}>统计数据量</span>
              <Switch checked={withMetrics} onChange={toggleMetrics} loading={loading} />
            </Space>
          </Tooltip>
          <Button type="primary" icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
            刷新
          </Button>
        </Space>
      </div>

      {data.partial && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="部分超表数据量统计未完成"
          description="超时或失败的超表已标记，可点击对应行「统计」单独重试；其余元数据与磁盘信息不受影响。"
        />
      )}

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic
              title="超表数量"
              value={Number(database?.stableCount) || 0}
              suffix="张"
              prefix={<DatabaseOutlined />}
              valueStyle={{ color: '#1890ff' }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="子表总数" value={Number(database?.tableCount) || 0} suffix="张" valueStyle={{ color: '#52c41a' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic title="磁盘占用" value={formatBytes(database?.totalBytes)} valueStyle={{ color: '#faad14' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card>
            <Statistic
              title="数据节点"
              value={dnodeTotal > 0 ? `${dnodeReady}/${dnodeTotal}` : '-'}
              suffix={dnodeTotal > 0 ? '就绪' : ''}
              valueStyle={{ color: dnodeTotal === 0 ? '#999' : dnodeReady === dnodeTotal ? '#52c41a' : '#ff4d4f' }}
            />
          </Card>
        </Col>
      </Row>

      <Card title="数据库信息" style={{ marginBottom: 16 }}>
        <Descriptions
          column={{ xs: 1, sm: 2, md: 3 }}
          size="small"
          items={[
            { key: 'name', label: '数据库', children: database?.name || '-' },
            { key: 'version', label: 'TDengine 版本', children: database?.version || '-' },
            { key: 'status', label: '状态', children: database?.status || '-' },
            { key: 'createTime', label: '创建时间', children: database?.createTime || '-' },
            { key: 'vgroups', label: 'VGroups', children: formatInt(database?.vgroupCount) },
            { key: 'replica', label: '副本数', children: formatInt(database?.replica) },
            { key: 'precision', label: '时间精度', children: database?.precision || '-' },
            { key: 'keep', label: '保留周期', children: database?.keep || '-' },
            { key: 'duration', label: '切分跨度', children: database?.duration || '-' },
            { key: 'comp', label: '压缩级别', children: formatInt(database?.comp) },
            { key: 'walLevel', label: 'WAL 级别', children: formatInt(database?.walLevel) },
            { key: 'singleStable', label: '单列模式', children: database?.singleStable ? '是' : '否' },
          ]}
        />
      </Card>

      <Card title="磁盘占用明细" style={{ marginBottom: 16 }}>
        <Descriptions
          column={{ xs: 1, sm: 2, md: 4 }}
          size="small"
          items={[
            { key: 'total', label: '合计', children: <b>{formatBytes(database?.totalBytes)}</b> },
            { key: 'raw', label: '原始数据（压缩前）', children: formatBytes(database?.rawDataBytes) },
            { key: 'data', label: '数据文件', children: formatBytes(database?.dataBytes) },
            { key: 'wal', label: 'WAL', children: formatBytes(database?.walBytes) },
            { key: 'meta', label: '表元数据', children: formatBytes(database?.tableMetaBytes) },
            { key: 'cache', label: '缓存', children: formatBytes(database?.cacheBytes) },
            { key: 'ss', label: '预计算/流计算', children: formatBytes(database?.ssBytes) },
          ]}
        />
      </Card>

      <Card
        title="超表数据量对比"
        style={{ marginBottom: 16 }}
        extra={
          volumeMax ? (
            <span style={{ color: '#999', fontSize: 12 }}>
              按数据行数倒序 · 最大为 <code>{volumeMax.stable}</code>（{formatInt(volumeMax.rowCount)} 行）
            </span>
          ) : (
            <span style={{ color: '#999', fontSize: 12 }}>按数据行数倒序</span>
          )
        }
      >
        {volume.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '40px 0', color: '#999' }}>
            尚未统计数据量，开启右上角「统计数据量」或逐行点击「统计」后生成对比图
          </div>
        ) : (
          <ReactECharts
            option={buildVolumeOption(volume)}
            style={{ height: Math.max(220, volume.length * 30 + 48) }}
            notMerge
          />
        )}
      </Card>

      <Card
        title={`超表统计（${stables.length}）`}
        extra={
          <span style={{ color: '#999', fontSize: 12 }}>
            数据量按需统计，开启「统计数据量」或点击行内「统计」触发
          </span>
        }
      >
        <ResizableTable<StableStats>
          rowKey="stable"
          size="middle"
          loading={loading}
          columns={columns}
          dataSource={stables}
          pagination={false}
          scroll={{ x: 1330 }}
        />
      </Card>

      {/* 清空超表数据确认对话框 */}
      <DangerConfirmModal
        open={!!clearTarget}
        title="清空超表数据"
        warning={
          <>
            将执行 <code>DELETE FROM {clearTarget?.stable}</code>，删除该超表下全部子表的数据，
            并保留超表、子表结构与标签。删除后不可恢复。
          </>
        }
        target={clearTarget?.stable ?? ''}
        targetLabel="超表名"
        okText="清空数据"
        loading={clearing}
        onOk={clearStableData}
        onCancel={() => setClearTarget(null)}
      >
        {clearTarget && (
          <div style={{ padding: '12px', background: '#f5f5f5', borderRadius: '4px' }}>
            <div><strong>超表:</strong> {clearTarget.stable}</div>
            <div><strong>说明:</strong> {clearTarget.comment || '-'}</div>
            <div><strong>子表数:</strong> {formatInt(clearTarget.tableCount)}</div>
            <div>
              <strong>数据行数:</strong>{' '}
              {metricsState(clearTarget.metricsStatus) === 'ok'
                ? formatInt(clearTarget.rowCount)
                : '未统计'}
            </div>
          </div>
        )}
      </DangerConfirmModal>
    </div>
  )
}
