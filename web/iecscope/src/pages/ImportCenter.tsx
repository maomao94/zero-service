import { useEffect, useState } from 'react'
import { Alert, Button, Card, Modal, Select, Space, Tag, Upload, message } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { DownloadOutlined, FileExcelOutlined, ReloadOutlined, StopOutlined, UploadOutlined } from '@ant-design/icons'
import { invoke, requestFileDownloadUrl, triggerFileDownload, uploadFile } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatDisplayTime, formatDurationMs } from '../lib/format'
import { syncServerClock } from '../lib/serverClock'
import { CopyableText, EllipsisText, ResizableTable, StatusTag, TaskProgress, TaskSpinner } from '../components'
import type { StatusTone } from '../components'
import { ImportTaskStatus, LedgerType, resolveImportTaskStatus, resolveLedgerType } from '../types'
import type { CreateImportTaskRes, ImportTaskItem, ListImportTasksRes, StopImportTaskRes } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
  preset?: { ledgerType: LedgerType; nonce: number }
}

const TEMPLATE_BASE = `${import.meta.env.BASE_URL.replace(/\/?$/, '/')}templates/`
const IMPORT_TASK_STATUS_OPTIONS = [
  { label: '全部状态', value: ImportTaskStatus.UNSPECIFIED },
  { label: '待处理', value: ImportTaskStatus.PENDING },
  { label: '导入中', value: ImportTaskStatus.RUNNING },
  { label: '成功', value: ImportTaskStatus.SUCCEEDED },
  { label: '失败', value: ImportTaskStatus.FAILED },
  { label: '已停止', value: ImportTaskStatus.STOPPED },
]

// 上传票据需覆盖异步导入任务排队时长（默认 StaleAfter 24h），按临时文件保留期申请 7 天。
const IMPORT_UPLOAD_TICKET_TTL_SECONDS = 7 * 24 * 60 * 60

function downloadTemplate(asset: string, fileName: string) {
  const link = document.createElement('a')
  link.href = `${TEMPLATE_BASE}${asset}`
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  link.remove()
}

function ledgerTypeLabel(value: LedgerType | string): string {
  const resolved = resolveLedgerType(value)
  if (resolved === LedgerType.DEVICE) return '设备表台账'
  if (resolved === LedgerType.POINT) return '点表台账'
  return '未知类型'
}

function taskStatusMeta(value: ImportTaskStatus | string): { label: string; tone: StatusTone; running?: boolean } {
  const resolved = resolveImportTaskStatus(value)
  switch (resolved) {
    case ImportTaskStatus.PENDING:
      return { label: '待处理', tone: 'neutral' }
    case ImportTaskStatus.RUNNING:
      return { label: '导入中', tone: 'info', running: true }
    case ImportTaskStatus.SUCCEEDED:
      return { label: '成功', tone: 'success' }
    case ImportTaskStatus.FAILED:
      return { label: '失败', tone: 'danger' }
    case ImportTaskStatus.STOPPED:
      return { label: '已停止', tone: 'warning' }
    default:
      return { label: '未知', tone: 'neutral' }
  }
}

function countText(value: number | string | undefined): string {
  if (value === undefined || value === null || value === '') return '-'
  const numeric = Number(value)
  return Number.isNaN(numeric) ? String(value) : numeric.toLocaleString()
}

// 导入问题明细固定为 xlsx，以原台账文件名去掉扩展名后追加 -error.xlsx。
function importErrorFileName(fileName: string | undefined): string | undefined {
  const name = (fileName ?? '').trim()
  if (!name) return undefined
  const dot = name.lastIndexOf('.')
  const stem = dot > 0 ? name.slice(0, dot) : name
  return `${stem}-error.xlsx`
}

// 下载地址与 API 请求使用同一基地址；网关地址留空时由浏览器按当前访问地址解析。
function resolveDownloadUrl(settings: Settings, raw: string): string {
  if (/^https?:\/\//i.test(raw)) return raw
  return `${settings.baseUrl.replace(/\/$/, '')}/${raw.replace(/^\//, '')}`
}

export function ImportCenterPage(props: Props) {
  const [ledgerType, setLedgerType] = useState<LedgerType>(LedgerType.DEVICE)
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const [taskLedgerTypeFilter, setTaskLedgerTypeFilter] = useState<LedgerType>(LedgerType.UNSPECIFIED)
  const [taskStatusFilter, setTaskStatusFilter] = useState<ImportTaskStatus>(ImportTaskStatus.UNSPECIFIED)

  const [items, setItems] = useState<ImportTaskItem[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [hasGlobalActiveTask, setHasGlobalActiveTask] = useState(false)

  useEffect(() => {
    if (props.preset) {
      setLedgerType(props.preset.ledgerType)
    }
  }, [props.preset])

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
      if (nextStatus !== ImportTaskStatus.UNSPECIFIED) {
        request.statuses = [nextStatus]
      }
      const res = await invoke<ListImportTasksRes>(props.settings, 'iecscope.listImportTasks', request)
      const nextItems = res.items ?? []
      const nextTotal = Number(res.total ?? 0)
      const runningTask = nextItems.find((task) => resolveImportTaskStatus(task.status) === ImportTaskStatus.RUNNING)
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
        message.error(`加载导入任务失败：${msg}`)
      }
    } finally {
      if (!silent) setLoading(false)
    }
  }

  async function refreshGlobalActiveTask() {
    try {
      const [pending, running] = await Promise.all([
        invoke<ListImportTasksRes>(props.settings, 'iecscope.listImportTasks', {
          pageNum: 1,
          pageSize: 1,
          statuses: [ImportTaskStatus.PENDING],
        }),
        invoke<ListImportTasksRes>(props.settings, 'iecscope.listImportTasks', {
          pageNum: 1,
          pageSize: 1,
          statuses: [ImportTaskStatus.RUNNING],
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

  const hasActiveTask = items.some((task) => {
    const status = resolveImportTaskStatus(task.status)
    return status === ImportTaskStatus.PENDING || status === ImportTaskStatus.RUNNING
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

  function handleTaskStatusFilterChange(value: ImportTaskStatus) {
    setTaskStatusFilter(value)
    setPageNum(1)
    void loadTasks(1, pageSize, false, taskLedgerTypeFilter, value)
  }

  async function handleSubmitImport() {
    if (!selectedFile) {
      message.warning('请先选择台账文件')
      return
    }
    setSubmitting(true)
    try {
      const uploaded = await uploadFile(props.settings, selectedFile, 'ledger', IMPORT_UPLOAD_TICKET_TTL_SECONDS)
      const uploadedUrl = resolveDownloadUrl(props.settings, uploaded.url)
      const created = await invoke<CreateImportTaskRes>(props.settings, 'iecscope.createImportTask', {
        url: uploadedUrl,
        fileName: uploaded.name || selectedFile.name,
        ledgerType,
      })
      message.success(`导入任务已创建：${created.task?.id ?? ''}`)
      syncServerClock(props.settings.baseUrl, created.task?.createTime)
      setSelectedFile(null)
      setTaskLedgerTypeFilter(LedgerType.UNSPECIFIED)
      setTaskStatusFilter(ImportTaskStatus.UNSPECIFIED)
      setHasGlobalActiveTask(true)
      await loadTasks(1, pageSize, true, LedgerType.UNSPECIFIED, ImportTaskStatus.UNSPECIFIED)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`发起导入失败：${msg}`)
    } finally {
      setSubmitting(false)
    }
  }

  function confirmStopTask(task: ImportTaskItem) {
    Modal.confirm({
      title: '确认停止导入任务',
      content: `确定要停止导入任务 ${task.id} 吗？停止后已提交批次保留，未处理数据不再导入。`,
      okText: '停止',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          const res = await invoke<StopImportTaskRes>(props.settings, 'iecscope.stopImportTask', { id: task.id })
          const status = resolveImportTaskStatus(res.task?.status)
          if (status === ImportTaskStatus.STOPPED) {
            message.success('导入任务已停止')
          } else if (status === ImportTaskStatus.SUCCEEDED) {
            message.info('任务在停止前已完成')
          } else if (status === ImportTaskStatus.PENDING || status === ImportTaskStatus.RUNNING) {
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
          message.error(`停止导入任务失败：${msg}`)
        }
      },
    })
  }

  async function handleDownloadFile(relPath: string, label: string, fileName?: string) {
    try {
      const result = await requestFileDownloadUrl(props.settings, relPath)
      const url = resolveDownloadUrl(props.settings, result.url)
      triggerFileDownload(url, fileName)
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`申请${label}下载失败：${msg}`)
    }
  }

  const columns: ColumnsType<ImportTaskItem> = [
    {
      title: '任务ID',
      dataIndex: 'id',
      key: 'id',
      width: 150,
      render: (value: string) => value ? <CopyableText text={value} label="任务ID" /> : '-',
    },
    {
      title: '台账类型',
      dataIndex: 'ledgerType',
      key: 'ledgerType',
      width: 120,
      render: (value: LedgerType | string) => {
        const resolved = resolveLedgerType(value)
        return <Tag color={resolved === LedgerType.POINT ? 'purple' : 'blue'}>{ledgerTypeLabel(value)}</Tag>
      },
    },
    {
      title: '文件名',
      dataIndex: 'fileName',
      key: 'fileName',
      width: 220,
      render: (value: string) => value ? <EllipsisText text={value} label="文件名" /> : '-',
    },
    {
      title: '源文件',
      dataIndex: 'sourceFilePath',
      key: 'sourceFilePath',
      width: 90,
      render: (value: string, task: ImportTaskItem) => value
        ? (
          <Button
            type="link"
            size="small"
            icon={<DownloadOutlined />}
            onClick={() => void handleDownloadFile(value, '源文件', task.fileName)}
          >
            下载
          </Button>
        )
        : '-',
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 110,
      render: (value: ImportTaskStatus | string) => {
        const meta = taskStatusMeta(value)
        return <StatusTag tone={meta.tone} running={meta.running}>{meta.label}</StatusTag>
      },
    },
    {
      title: '进度',
      key: 'progress',
      width: 220,
      render: (_, task) => {
        const status = resolveImportTaskStatus(task.status)
        const processed = countText(task.total)
        if (status === ImportTaskStatus.PENDING) {
          return (
            <TaskSpinner
              state="pending"
              meta="等待处理"
              since={task.createTime}
            />
          )
        }
        if (status === ImportTaskStatus.RUNNING) {
          const processedCount = Number(task.total)
          const parsingFile = !Number.isFinite(processedCount) || processedCount <= 0
          // 导入任务流式处理不预统计总行数，无法计算真实百分比，使用动态圆环展示处理中状态。
          return (
            <TaskSpinner
              state="running"
              meta={parsingFile ? '正在解析文件，请稍候…' : `导入中 · 已处理 ${processed} 行`}
              since={task.startTime || task.createTime}
            />
          )
        }
        if (status === ImportTaskStatus.SUCCEEDED) {
          return (
            <TaskProgress
              percent={100}
              label="100%"
              status="success"
              meta={`已完成 · 共 ${processed} 行`}
            />
          )
        }
        if (status === ImportTaskStatus.FAILED) {
          return (
            <TaskProgress
              percent={100}
              label="失败"
              status="exception"
              meta={`导入失败 · 已处理 ${processed} 行`}
            />
          )
        }
        if (status === ImportTaskStatus.STOPPED) {
          return (
            <TaskProgress
              percent={100}
              label="已停止"
              status="warning"
              meta={`已停止 · 已处理 ${processed} 行`}
            />
          )
        }
        return '-'
      },
    },
    {
      title: '已处理行数',
      dataIndex: 'total',
      key: 'total',
      width: 100,
      align: 'right',
      render: (value: number | string) => countText(value),
    },
    {
      title: '新增',
      dataIndex: 'created',
      key: 'created',
      width: 90,
      align: 'right',
      render: (value: number | string) => countText(value),
    },
    {
      title: '更新',
      dataIndex: 'updated',
      key: 'updated',
      width: 90,
      align: 'right',
      render: (value: number | string) => countText(value),
    },
    {
      title: '重复跳过',
      dataIndex: 'skipped',
      key: 'skipped',
      width: 90,
      align: 'right',
      render: (value: number | string) => countText(value),
    },
    {
      title: '校验忽略',
      dataIndex: 'ignored',
      key: 'ignored',
      width: 90,
      align: 'right',
      render: (value: number | string) => countText(value),
    },
    {
      title: '问题文件',
      dataIndex: 'errorFilePath',
      key: 'errorFilePath',
      width: 100,
      render: (value: string, task: ImportTaskItem) => value
        ? (
          <Button
            type="link"
            size="small"
            icon={<DownloadOutlined />}
            onClick={() => void handleDownloadFile(value, '问题文件', importErrorFileName(task.fileName))}
          >
            下载
          </Button>
        )
        : '-',
    },
    {
      title: '错误信息',
      dataIndex: 'errorMessage',
      key: 'errorMessage',
      width: 260,
      render: (value: string) => value
        ? <span style={{ color: 'var(--danger)' }}><EllipsisText text={value} label="错误信息" /></span>
        : '-',
    },
    {
      title: '创建时间',
      dataIndex: 'createTime',
      key: 'createTime',
      width: 200,
      render: (value: string) => formatDisplayTime(value),
    },
    {
      title: '更新时间',
      dataIndex: 'updateTime',
      key: 'updateTime',
      width: 200,
      render: (value: string) => formatDisplayTime(value),
    },
    {
      title: '完成时间',
      dataIndex: 'finishTime',
      key: 'finishTime',
      width: 200,
      render: (value: string) => formatDisplayTime(value),
    },
    {
      title: '耗时',
      dataIndex: 'durationMs',
      key: 'durationMs',
      width: 110,
      render: (value: number | string, task: ImportTaskItem) => {
        const status = resolveImportTaskStatus(task.status)
        if (status === ImportTaskStatus.PENDING || status === ImportTaskStatus.RUNNING) return '-'
        return formatDurationMs(value)
      },
    },
    {
      title: '操作',
      key: 'actions',
      width: 80,
      fixed: 'right',
      render: (_, task) => {
        const status = resolveImportTaskStatus(task.status)
        if (status !== ImportTaskStatus.PENDING && status !== ImportTaskStatus.RUNNING) return '-'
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
      },
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>导入中心</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          上传设备表台账或点表台账文件，后台异步解析并刷新关系库；支持查看导入结果与失败原因
        </p>
      </div>

      <Card title="模板下载" style={{ marginBottom: 16 }}>
        <Space wrap size="middle">
          <Button icon={<DownloadOutlined />} onClick={() => downloadTemplate('device-ledger-template.xlsx', '设备表台账模板.xlsx')}>
            设备表台账模板
          </Button>
          <Button icon={<DownloadOutlined />} onClick={() => downloadTemplate('point-ledger-template.xlsx', '点表台账模板.xlsx')}>
            点表台账模板
          </Button>
          <span style={{ color: 'var(--text-3)', fontSize: 13 }}>
            模板列说明见文件内「填写说明」工作表；设备表和点表均须填写机构编码（最多 64 个字符），缺失行跳过并写入问题明细文件；设备表还须填写场站、设备ID、设备名称、设备类型；点表台账业务类型编码必须是业务类型中已配置且启用的编码，导入模板不包含设备名称、设备类型列，设备信息以设备ID关联设备台账为准。
          </span>
        </Space>
      </Card>

      <Card title="发起导入" style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap align="center">
            <span style={{ color: 'var(--text-2)' }}>台账类型：</span>
            <Select
              value={ledgerType}
              onChange={(value) => setLedgerType(value)}
              style={{ width: 180 }}
              options={[
                { label: '设备表台账', value: LedgerType.DEVICE },
                { label: '点表台账', value: LedgerType.POINT },
              ]}
            />
            <Upload
              accept=".xlsx,.csv"
              showUploadList={false}
              beforeUpload={(file) => {
                setSelectedFile(file as File)
                return false
              }}
            >
              <Button icon={<UploadOutlined />}>选择台账文件</Button>
            </Upload>
            {selectedFile && (
              <Space size={8}>
                <FileExcelOutlined style={{ color: 'var(--ok)' }} />
                <span>{selectedFile.name}</span>
                <span style={{ color: 'var(--text-3)' }}>({(selectedFile.size / 1024).toFixed(1)} KB)</span>
                <Button type="link" size="small" onClick={() => setSelectedFile(null)}>移除</Button>
              </Space>
            )}
            <Button
              type="primary"
              icon={<UploadOutlined />}
              loading={submitting}
              disabled={!selectedFile}
              onClick={() => void handleSubmitImport()}
            >
              上传并创建导入任务
            </Button>
          </Space>
          <Alert
            type="info"
            showIcon
            message="流程说明"
            description="第一步将文件上传至网关文件服务，第二步由 iecscope 后台统一下载归档到共享卷、按批校验并刷新关系库；单行校验失败会跳过并计入校验忽略，可下载问题明细文件。导入任务按单实例并发上限执行（默认 5 个），达到上限时创建会提示并发已满并记录失败原因，可先继续检查或整理台账文件，待并发空闲后再创建任务，无需反复提交；请勿同时导入多个超大文件，建议按场站拆分后分批导入；运行中任务可点击「停止」中止，已提交批次保留。任务创建后可离开本页，列表自动刷新状态与进度。"
          />
        </Space>
      </Card>

      <Card
        title={`导入任务（共 ${total} 条）`}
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
              onChange={(value) => handleTaskStatusFilterChange(value as ImportTaskStatus)}
              style={{ width: 130 }}
              aria-label="导入状态筛选"
              options={IMPORT_TASK_STATUS_OPTIONS}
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
          locale={{ emptyText: '暂无导入任务' }}
          scroll={{ x: 2300 }}
        />
      </Card>
    </div>
  )
}
