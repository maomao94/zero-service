import { useEffect, useState } from 'react'
import { Alert, Button, Card, Form, Input, Modal, Select, Space, Tag, message } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { DownloadOutlined, FileExcelOutlined, FileTextOutlined, ReloadOutlined, StopOutlined } from '@ant-design/icons'
import { invoke, requestFileDownloadUrl, triggerFileDownload } from '../lib/api'
import type { Settings } from '../lib/api'
import { computeProgressPercent, formatDisplayTime, formatDurationMs, formatProgressPercent } from '../lib/format'
import { syncServerClock } from '../lib/serverClock'
import { BusinessTypeSelect, CopyableText, DeviceSelect, EllipsisText, LinkSelect, PointSelect, PointTypeMultiSelect, ResizableTable, StationSelect, StatusTag, TaskProgress } from '../components'
import type { StatusTone } from '../components'
import {
  ExportTaskStatus,
  LedgerExportFormat,
  LedgerType,
  resolveExportFormat,
  resolveExportTaskStatus,
  resolveLedgerType,
} from '../types'
import type { CreateExportTaskRes, ExportTaskItem, ListExportTasksRes, StopExportTaskRes } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
  active?: boolean
}

function ledgerTypeLabel(value: LedgerType | string): string {
  const resolved = resolveLedgerType(value)
  if (resolved === LedgerType.DEVICE) return '设备表台账'
  if (resolved === LedgerType.POINT) return '点表台账'
  return '未知类型'
}

const EXPORT_TASK_STATUS_OPTIONS = [
  { label: '全部状态', value: ExportTaskStatus.UNSPECIFIED },
  { label: '待处理', value: ExportTaskStatus.PENDING },
  { label: '导出中', value: ExportTaskStatus.RUNNING },
  { label: '成功', value: ExportTaskStatus.SUCCEEDED },
  { label: '失败', value: ExportTaskStatus.FAILED },
  { label: '已过期', value: ExportTaskStatus.EXPIRED },
  { label: '已停止', value: ExportTaskStatus.STOPPED },
]

function exportStatusMeta(value: ExportTaskStatus | string): { label: string; tone: StatusTone; running?: boolean } {
  const resolved = resolveExportTaskStatus(value)
  switch (resolved) {
    case ExportTaskStatus.PENDING:
      return { label: '待处理', tone: 'neutral' }
    case ExportTaskStatus.RUNNING:
      return { label: '导出中', tone: 'info', running: true }
    case ExportTaskStatus.SUCCEEDED:
      return { label: '成功', tone: 'success' }
    case ExportTaskStatus.FAILED:
      return { label: '失败', tone: 'danger' }
    case ExportTaskStatus.EXPIRED:
      return { label: '已过期', tone: 'warning' }
    case ExportTaskStatus.STOPPED:
      return { label: '已停止', tone: 'warning' }
    default:
      return { label: '未知', tone: 'neutral' }
  }
}

function countText(value: number | string | undefined): string {
  if (value === undefined || value === null || value === '') return '0'
  const numeric = Number(value)
  return Number.isNaN(numeric) ? String(value) : numeric.toLocaleString()
}

function formatFileSize(value: number | string | undefined): string {
  const bytes = Number(value ?? 0)
  if (!bytes || Number.isNaN(bytes) || bytes <= 0) return '-'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(2)} MB`
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
}

// 下载地址与 API 请求使用同一基地址；网关地址留空时由浏览器按当前访问地址解析。
function resolveDownloadUrl(settings: Settings, raw: string): string {
  if (/^https?:\/\//i.test(raw)) return raw
  return `${settings.baseUrl.replace(/\/$/, '')}/${raw.replace(/^\//, '')}`
}

export function DownloadCenterPage(props: Props) {
  const [ledgerType, setLedgerType] = useState<LedgerType>(LedgerType.DEVICE)
  const [submitting, setSubmitting] = useState(false)
  const [exportModalOpen, setExportModalOpen] = useState(false)
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [deviceIds, setDeviceIds] = useState<string[]>([])
  const [businessType, setBusinessType] = useState('')
  const [pointTypes, setPointTypes] = useState<number[]>([])
  const [pointIds, setPointIds] = useState<string[]>([])
  const [keyword, setKeyword] = useState('')

  const [taskLedgerTypeFilter, setTaskLedgerTypeFilter] = useState<LedgerType>(LedgerType.UNSPECIFIED)
  const [taskStatusFilter, setTaskStatusFilter] = useState<ExportTaskStatus>(ExportTaskStatus.UNSPECIFIED)

  const [items, setItems] = useState<ExportTaskItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [hasGlobalActiveTask, setHasGlobalActiveTask] = useState(false)

  async function loadTasks(
    nextPage = pageNum,
    nextSize = pageSize,
    silent = false,
    nextLedgerType = taskLedgerTypeFilter,
    nextStatus = taskStatusFilter,
  ) {
    if (!silent) setLoading(true)
    try {
      const request: Record<string, unknown> = {
        pageNum: nextPage,
        pageSize: nextSize,
      }
      if (nextLedgerType !== LedgerType.UNSPECIFIED) {
        request.ledgerType = nextLedgerType
      }
      if (nextStatus !== ExportTaskStatus.UNSPECIFIED) {
        request.statuses = [nextStatus]
      }
      const res = await invoke<ListExportTasksRes>(props.settings, 'iecscope.listExportTasks', request)
      const nextItems = res.items ?? []
      const nextTotal = Number(res.total ?? 0)
      const runningTask = nextItems.find((task) => resolveExportTaskStatus(task.status) === ExportTaskStatus.RUNNING)
      if (runningTask) syncServerClock(props.settings.baseUrl, runningTask.updateTime)
      setItems(nextItems)
      setTotal(Number.isNaN(nextTotal) ? 0 : nextTotal)
      setPageNum(Number(res.pageNum ?? nextPage) || nextPage)
      setPageSize(Number(res.pageSize ?? nextSize) || nextSize)
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      if (!silent) {
        props.onError(msg)
        message.error(`加载导出任务失败：${msg}`)
      }
    } finally {
      if (!silent) setLoading(false)
    }
  }

  async function refreshGlobalActiveTask() {
    try {
      const [pending, running] = await Promise.all([
        invoke<ListExportTasksRes>(props.settings, 'iecscope.listExportTasks', {
          pageNum: 1,
          pageSize: 1,
          statuses: [ExportTaskStatus.PENDING],
        }),
        invoke<ListExportTasksRes>(props.settings, 'iecscope.listExportTasks', {
          pageNum: 1,
          pageSize: 1,
          statuses: [ExportTaskStatus.RUNNING],
        }),
      ])
      const pendingTotal = Number(pending.total ?? 0)
      const runningTotal = Number(running.total ?? 0)
      setHasGlobalActiveTask(pendingTotal > 0 || runningTotal > 0)
    } catch {
      // 活跃任务探测失败不打断当前列表刷新
    }
  }

  useEffect(() => {
    void loadTasks(1, pageSize, false)
    void refreshGlobalActiveTask()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (!props.active) return
    void loadTasks(1, pageSize, false)
    void refreshGlobalActiveTask()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.active])

  const hasActiveTask = items.some((task) => {
    const status = resolveExportTaskStatus(task.status)
    return status === ExportTaskStatus.PENDING || status === ExportTaskStatus.RUNNING
  })
  const shouldPollTasks = hasActiveTask || hasGlobalActiveTask

  useEffect(() => {
    if (!shouldPollTasks) return
    const timer = window.setInterval(() => {
      void loadTasks(pageNum, pageSize, true)
      void refreshGlobalActiveTask()
    }, 1000)
    return () => window.clearInterval(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shouldPollTasks, pageNum, pageSize, taskLedgerTypeFilter, taskStatusFilter])

  function handleTaskLedgerTypeFilterChange(value: LedgerType) {
    setTaskLedgerTypeFilter(value)
    setPageNum(1)
    void loadTasks(1, pageSize, false, value, taskStatusFilter)
  }

  function handleTaskStatusFilterChange(value: ExportTaskStatus) {
    setTaskStatusFilter(value)
    setPageNum(1)
    void loadTasks(1, pageSize, false, taskLedgerTypeFilter, value)
  }

  function openExportModal() {
    setStationId('')
    setLinkId('')
    setDeviceIds([])
    setBusinessType('')
    setPointTypes([])
    setPointIds([])
    setKeyword('')
    setExportModalOpen(true)
  }

  async function handleSubmitExport() {
    if (ledgerType === LedgerType.POINT && !stationId) {
      message.warning('点表台账导出必须选择场站')
      return
    }
    const filter: Record<string, unknown> = {}
    if (stationId) filter.stationId = stationId
    if (deviceIds.length > 0) filter.deviceIds = deviceIds
    if (keyword.trim()) filter.keyword = keyword.trim()
    if (ledgerType === LedgerType.POINT) {
      if (linkId) filter.linkIds = [linkId]
      if (businessType) filter.businessType = businessType
      if (pointTypes.length > 0) filter.pointTypes = pointTypes
      if (pointIds.length > 0) filter.pointIds = pointIds
    }
    setSubmitting(true)
    try {
      const created = await invoke<CreateExportTaskRes>(props.settings, 'iecscope.createExportTask', {
        ledgerType,
        filter,
      })
      message.success(`导出任务已创建：${created.task?.id ?? ''}`)
      syncServerClock(props.settings.baseUrl, created.task?.createTime)
      setExportModalOpen(false)
      setTaskLedgerTypeFilter(LedgerType.UNSPECIFIED)
      setTaskStatusFilter(ExportTaskStatus.UNSPECIFIED)
      setHasGlobalActiveTask(true)
      await loadTasks(1, pageSize, true, LedgerType.UNSPECIFIED, ExportTaskStatus.UNSPECIFIED)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`发起导出失败：${msg}`)
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDownload(filePath: string) {
    try {
      const result = await requestFileDownloadUrl(props.settings, filePath)
      const url = resolveDownloadUrl(props.settings, result.url)
      triggerFileDownload(url)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`申请导出文件下载失败：${msg}`)
    }
  }

  function confirmStopTask(task: ExportTaskItem) {
    Modal.confirm({
      title: '确认停止导出任务',
      content: `确定要停止导出任务 ${task.id} 吗？停止后临时导出文件会被清理，不生成可下载文件。`,
      okText: '停止',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          const res = await invoke<StopExportTaskRes>(props.settings, 'iecscope.stopExportTask', { id: task.id })
          const status = resolveExportTaskStatus(res.task?.status)
          if (status === ExportTaskStatus.STOPPED) {
            message.success('导出任务已停止')
          } else if (status === ExportTaskStatus.SUCCEEDED) {
            message.info('任务在停止前已完成')
          } else if (status === ExportTaskStatus.PENDING || status === ExportTaskStatus.RUNNING) {
            message.success('停止请求已发送')
          } else {
            message.info('任务在停止前已结束')
          }
          props.onError('')
          await loadTasks(pageNum, pageSize, true)
          await refreshGlobalActiveTask()
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          props.onError(msg)
          message.error(`停止导出任务失败：${msg}`)
        }
      },
    })
  }

  const columns: ColumnsType<ExportTaskItem> = [
    {
      title: '任务ID',
      dataIndex: 'id',
      key: 'id',
      width: 120,
      render: (value: string) => value ? <CopyableText text={value} label="任务ID" /> : '-',
    },
    {
      title: '台账类型',
      dataIndex: 'ledgerType',
      key: 'ledgerType',
      width: 96,
      render: (value: LedgerType | string) => {
        const resolved = resolveLedgerType(value)
        return <Tag color={resolved === LedgerType.POINT ? 'purple' : 'blue'}>{ledgerTypeLabel(value)}</Tag>
      },
    },
    {
      title: '格式',
      dataIndex: 'format',
      key: 'format',
      width: 72,
      render: (value: LedgerExportFormat | string) => {
        const resolved = resolveExportFormat(value)
        const label = resolved === LedgerExportFormat.CSV ? 'CSV' : 'XLSX'
        return (
          <Tag icon={resolved === LedgerExportFormat.CSV ? <FileTextOutlined /> : <FileExcelOutlined />} color={resolved === LedgerExportFormat.CSV ? 'cyan' : 'green'}>
            {label}
          </Tag>
        )
      },
    },
    {
      title: '文件名',
      dataIndex: 'fileName',
      key: 'fileName',
      width: 200,
      render: (value: string) => value ? <EllipsisText text={value} label="文件名" /> : '-',
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 96,
      render: (value: ExportTaskStatus | string) => {
        const meta = exportStatusMeta(value)
        return <StatusTag tone={meta.tone} running={meta.running}>{meta.label}</StatusTag>
      },
    },
    {
      title: '进度',
      key: 'progress',
      width: 260,
      render: (_, task) => {
        const status = resolveExportTaskStatus(task.status)
        const exported = Number(task.exported ?? 0)
        const totalRows = Number(task.total ?? 0)
        if (status === ExportTaskStatus.PENDING) {
          return (
            <TaskProgress
              percent={0}
              label="0%"
              meta="等待处理"
              status="normal"
              since={task.createTime}
              elapsedLabel="已等待"
            />
          )
        }
        if (status === ExportTaskStatus.RUNNING) {
          const percent = computeProgressPercent(exported, totalRows)
          const generatingFile = totalRows > 0 && exported >= totalRows
          const preparingData = !generatingFile && exported <= 0
          const meta = generatingFile
            ? '正在生成文件，请稍候...'
            : preparingData
              ? '数据处理中，请稍候...'
              : `导出中 · ${countText(exported)}${totalRows > 0 ? ` / ${countText(totalRows)}` : ''} 行`
          if (percent === null) {
            return (
              <TaskProgress
                indeterminate
                label="处理中"
                meta={meta}
                status="active"
                since={task.startTime || task.createTime}
              />
            )
          }
          return (
            <TaskProgress
              percent={percent}
              label={formatProgressPercent(percent)}
              status="active"
              meta={meta}
              since={task.startTime || task.createTime}
            />
          )
        }
        if (status === ExportTaskStatus.SUCCEEDED) {
          return (
            <TaskProgress
              percent={100}
              label="100%"
              status="success"
              meta={`已完成 · 共 ${countText(exported || totalRows)} 行`}
            />
          )
        }
        if (status === ExportTaskStatus.FAILED) {
          const percent = computeProgressPercent(exported, totalRows) ?? 0
          return (
            <TaskProgress
              percent={percent}
              label={formatProgressPercent(percent)}
              status="exception"
              meta="导出失败"
            />
          )
        }
        if (status === ExportTaskStatus.EXPIRED) {
          return (
            <TaskProgress
              percent={100}
              label="100%"
              status="warning"
              meta="文件已过期"
            />
          )
        }
        if (status === ExportTaskStatus.STOPPED) {
          const percent = computeProgressPercent(exported, totalRows) ?? 0
          return (
            <TaskProgress
              percent={percent}
              label={formatProgressPercent(percent)}
              status="warning"
              meta={`已停止 · 已导出 ${countText(exported)} 行`}
            />
          )
        }
        return '-'
      },
    },
    {
      title: '文件大小',
      dataIndex: 'fileSize',
      key: 'fileSize',
      width: 84,
      align: 'right',
      render: (value: number | string) => formatFileSize(value),
    },
    {
      title: '过期时间',
      dataIndex: 'expiresAt',
      key: 'expiresAt',
      width: 200,
      render: (value: string) => value ? <span style={{ whiteSpace: 'nowrap' }}>{formatDisplayTime(value)}</span> : '-',
    },
    {
      title: '错误信息',
      dataIndex: 'errorMessage',
      key: 'errorMessage',
      width: 180,
      render: (value: string) => value
        ? <span style={{ color: 'var(--danger)' }}><EllipsisText text={value} label="错误信息" /></span>
        : '-',
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 200,
      render: (value: string) => value ? <span style={{ whiteSpace: 'nowrap' }}>{formatDisplayTime(value)}</span> : '-',
    },
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 200,
      render: (value: string) => value ? <span style={{ whiteSpace: 'nowrap' }}>{formatDisplayTime(value)}</span> : '-',
    },
    {
      title: '耗时',
      dataIndex: 'durationMs',
      key: 'durationMs',
      width: 110,
      render: (value: number | string, task: ExportTaskItem) => {
        const status = resolveExportTaskStatus(task.status)
        if (status === ExportTaskStatus.PENDING || status === ExportTaskStatus.RUNNING) return '-'
        return formatDurationMs(value)
      },
    },
    {
      title: '操作',
      key: 'actions',
      width: 80,
      fixed: 'right',
      render: (_, task) => {
        const status = resolveExportTaskStatus(task.status)
        if (status === ExportTaskStatus.PENDING || status === ExportTaskStatus.RUNNING) {
          return (
            <Button
              type="link"
              size="small"
              danger
              icon={<StopOutlined />}
              onClick={() => confirmStopTask(task)}
            >
              停止
            </Button>
          )
        }
        if (status !== ExportTaskStatus.SUCCEEDED || !task.filePath) return '-'
        return (
          <Button
            type="link"
            size="small"
            icon={<DownloadOutlined />}
            onClick={() => void handleDownload(task.filePath)}
          >
            下载
          </Button>
        )
      },
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>下载中心</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          异步导出台账文件，支持设备表台账与点表台账，导出完成后可下载并直接回填后重新导入
        </p>
      </div>

      <Card title="发起导出" style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap align="center">
            <span style={{ color: 'var(--text-2)' }}>台账类型：</span>
            <Select
              value={ledgerType}
              onChange={(value) => setLedgerType(value)}
              style={{ width: 180 }}
              aria-label="导出台账类型"
              options={[
                { label: '设备表台账', value: LedgerType.DEVICE },
                { label: '点表台账', value: LedgerType.POINT },
              ]}
            />
            <Button
              type="primary"
              icon={<DownloadOutlined />}
              onClick={openExportModal}
            >
              创建导出任务
            </Button>
          </Space>
          <Alert
            type="info"
            showIcon
            message="导出说明"
            description="导出任务由后台按单实例并发上限执行（默认 5 个），达到上限时创建会提示并发已满并记录失败原因，可待并发空闲后再创建任务，无需反复提交；每个任务分批查询关系库并流式写入 CSV 文件（UTF-8 BOM），不阻塞当前页面，也避免大文件导出占用网关请求线程；运行中任务可点击「停止」中止并清理临时文件，停止后不生成可下载文件。点击创建导出任务后按台账类型补充筛选条件，点表台账必须选择场站按站导出。创建任务后可离开本页，列表自动刷新进度。设备表台账导出列与导入模板一致；点表台账导出在导入列基础上额外包含设备名称、设备类型展示列。导出文件可直接回填重新导入（点表展示列导入时忽略）；导出文件超过保留期会自动清理。"
          />
        </Space>
      </Card>

      <Card
        title={`导出任务（共 ${total} 条）`}
        extra={(
          <Space size="small" wrap>
            <span style={{ color: 'var(--text-2)' }}>台账类型：</span>
            <Select
              value={taskLedgerTypeFilter}
              onChange={(value) => handleTaskLedgerTypeFilterChange(value)}
              style={{ width: 150 }}
              aria-label="台账类型筛选"
              options={[
                { label: '全部类型', value: LedgerType.UNSPECIFIED },
                { label: '设备表台账', value: LedgerType.DEVICE },
                { label: '点表台账', value: LedgerType.POINT },
              ]}
            />
            <span style={{ color: 'var(--text-2)' }}>状态：</span>
            <Select
              value={taskStatusFilter}
              onChange={(value) => handleTaskStatusFilterChange(value)}
              style={{ width: 130 }}
              aria-label="导出状态筛选"
              options={EXPORT_TASK_STATUS_OPTIONS}
            />
            <Button icon={<ReloadOutlined />} loading={loading} onClick={() => void loadTasks(pageNum, pageSize, false)}>
              刷新
            </Button>
          </Space>
        )}
      >
        <ResizableTable
          columns={columns}
          dataSource={items}
          rowKey="id"
          loading={loading}
          pagination={{
            current: pageNum,
            pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (value) => `共 ${value} 条`,
            pageSizeOptions: ['20', '50', '100'],
            onChange: (page, size) => {
              const nextSize = size || pageSize
              setPageNum(page)
              setPageSize(nextSize)
              void loadTasks(page, nextSize, false)
            },
          }}
          locale={{ emptyText: '暂无导出任务' }}
          scroll={{ x: 1500 }}
        />
      </Card>

      <Modal
        title={`补充导出条件 - ${ledgerTypeLabel(ledgerType)}`}
        open={exportModalOpen}
        width={640}
        okText="创建导出任务"
        cancelText="取消"
        confirmLoading={submitting}
        onOk={() => void handleSubmitExport()}
        onCancel={() => setExportModalOpen(false)}
        destroyOnHidden
      >
        <Alert
          type={ledgerType === LedgerType.POINT ? 'info' : 'warning'}
          showIcon
          style={{ marginBottom: 16 }}
          message={ledgerType === LedgerType.POINT
            ? '点表台账必须选择场站，可继续补充链路、设备、业务类型、点位类型、点位或关键词缩小导出范围。'
            : '设备表台账可按需补充场站、设备或关键词条件，不填写则导出全部设备。'}
        />
        <Form layout="vertical">
          <Form.Item
            label="场站"
            required={ledgerType === LedgerType.POINT}
            tooltip={ledgerType === LedgerType.POINT ? '点表台账按场站维度导出，必选' : '不选择则导出全部场站设备'}
          >
            <StationSelect
              settings={props.settings}
              value={stationId}
              onChange={(value) => {
                setStationId(value || '')
                setLinkId('')
                setDeviceIds([])
                setPointIds([])
              }}
              style={{ width: '100%' }}
              placeholder={ledgerType === LedgerType.POINT ? '选择场站（必选）' : '选择场站（可选）'}
            />
          </Form.Item>
          {ledgerType === LedgerType.POINT && (
            <Form.Item label="链路">
              <LinkSelect
                settings={props.settings}
                stationId={stationId}
                value={linkId}
                onChange={(value) => {
                  setLinkId(Array.isArray(value) ? value[0] || '' : value || '')
                  setDeviceIds([])
                  setPointIds([])
                }}
                style={{ width: '100%' }}
                placeholder={stationId ? '选择链路（可选）' : '请先选择场站'}
                allowClear
              />
            </Form.Item>
          )}
          <Form.Item label="设备ID">
            <DeviceSelect
              settings={props.settings}
              stationId={stationId}
              linkIds={ledgerType === LedgerType.POINT && linkId ? [linkId] : undefined}
              value={deviceIds}
              onChange={(value) => {
                setDeviceIds(Array.isArray(value) ? value : value ? [value] : [])
                setPointIds([])
              }}
              mode="tags"
              style={{ width: '100%' }}
              placeholder={stationId ? '设备ID（可多选或输入，可选）' : '请先选择场站'}
              allowClear
            />
          </Form.Item>
          {ledgerType === LedgerType.POINT && (
            <>
              <Form.Item label="业务类型">
                <BusinessTypeSelect
                  settings={props.settings}
                  value={businessType}
                  onChange={(value) => {
                    setBusinessType(Array.isArray(value) ? value[0] || '' : value || '')
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                  placeholder="选择业务类型（可选）"
                  allowClear
                />
              </Form.Item>
              <Form.Item label="点位类型">
                <PointTypeMultiSelect
                  value={pointTypes}
                  onChange={(value) => {
                    setPointTypes(value)
                    setPointIds([])
                  }}
                  style={{ width: '100%' }}
                  placeholder="点位类型（可多选，可选）"
                  allowClear
                  maxCount={20}
                />
              </Form.Item>
              <Form.Item label="点位">
                <PointSelect
                  settings={props.settings}
                  stationId={stationId}
                  linkIds={linkId ? [linkId] : undefined}
                  deviceIds={deviceIds}
                  businessType={businessType || undefined}
                  pointTypes={pointTypes.length > 0 ? pointTypes : undefined}
                  value={pointIds}
                  onChange={(value) => setPointIds(Array.isArray(value) ? value : value ? [value] : [])}
                  mode="tags"
                  style={{ width: '100%' }}
                  placeholder={stationId ? '点位ID（可多选或输入，最多200个，可选）' : '请先选择场站'}
                  allowClear
                  maxCount={200}
                />
              </Form.Item>
            </>
          )}
          <Form.Item label="关键词">
            <Input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder={ledgerType === LedgerType.POINT
                ? '支持点位ID/点位名称/设备ID/设备名称，可选'
                : '支持设备ID/设备名称等模糊查询，可选'}
              allowClear
            />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
