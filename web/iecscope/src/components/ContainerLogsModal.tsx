import { startTransition, useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Modal, Select, Space, Switch, Tag } from 'antd'
import { ArrowsAltOutlined, ReloadOutlined, ShrinkOutlined, VerticalAlignBottomOutlined } from '@ant-design/icons'
import { describeError, invoke } from '../lib/api'
import type { Settings } from '../lib/api'

interface LogEntry {
  timestamp: string
  line: string
}

interface LogTarget {
  id: string
  name: string
  state: string
}

interface Props {
  open: boolean
  settings: Settings
  node: string
  target: LogTarget | null
  onClose: () => void
}

// 单次会话最多保留的日志行数，避免长时间自动跟随导致 DOM 文本无限增长。
const MAX_LOG_ENTRIES = 5000

function logEntryKey(entry: LogEntry): string {
  return `${entry.timestamp}\u0000${entry.line}`
}

function formatLogTimestamp(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const pad = (input: number, width = 2) => String(input).padStart(width, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}.${pad(date.getMilliseconds(), 3)}`
}

function appendLogEntries(previous: LogEntry[], incoming: LogEntry[]): LogEntry[] {
  if (incoming.length === 0) return previous
  const seen = new Set(previous.map(logEntryKey))
  const next = incoming.filter((entry) => !seen.has(logEntryKey(entry)))
  if (next.length === 0) return previous
  const merged = [...previous, ...next]
  return merged.length > MAX_LOG_ENTRIES ? merged.slice(merged.length - MAX_LOG_ENTRIES) : merged
}

/**
 * 容器日志独立组件。
 * 日志轮询只更新本组件，避免 ServiceManagementPage 整个页面每 2 秒重渲染。
 */
export function ContainerLogsModal(props: Props) {
  const { open, settings, node, target, onClose } = props
  const targetId = target?.id ?? ''

  const [tail, setTail] = useState(200)
  const [entries, setEntries] = useState<LogEntry[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [truncated, setTruncated] = useState(false)
  const [following, setFollowing] = useState(true)
  const [wrap, setWrap] = useState(false)
  const [maximized, setMaximized] = useState(false)

  const nextRef = useRef('')
  const sessionRef = useRef(0)
  const requestRef = useRef(0)
  const followRef = useRef(true)
  const preRef = useRef<HTMLPreElement | null>(null)
  const scrollFrameRef = useRef<number>(0)
  const pendingRef = useRef(false)

  const fetchLogs = useCallback(
    async (initial: boolean, tailValue = tail) => {
      if (!node || !targetId) return
      if (pendingRef.current) return
      pendingRef.current = true
      const session = sessionRef.current
      const requestId = ++requestRef.current
      if (initial) setLoading(true)
      setError('')
      try {
        const payload: Record<string, unknown> = { node, id: targetId, tail: tailValue }
        const cursor = initial ? '' : nextRef.current
        if (cursor) payload.cursor = cursor
        const res = await invoke<{ entries?: LogEntry[]; nextCursor?: string; truncated?: boolean }>(
          settings,
          'pod.logs',
          payload,
        )
        if (session !== sessionRef.current || requestId !== requestRef.current) return
        const incoming = res.entries ?? []
        if (initial) {
          startTransition(() => setEntries(incoming))
        } else if (incoming.length > 0) {
          startTransition(() => setEntries((previous) => appendLogEntries(previous, incoming)))
        }
        if (res.nextCursor) nextRef.current = res.nextCursor
        if (res.truncated) setTruncated(true)
      } catch (err) {
        if (session !== sessionRef.current || requestId !== requestRef.current) return
        if (initial) setEntries([])
        setError(describeError(err))
      } finally {
        pendingRef.current = false
        if (session === sessionRef.current) setLoading(false)
      }
    },
    [node, targetId, tail, settings],
  )

  useEffect(() => {
    sessionRef.current += 1
    nextRef.current = ''
    followRef.current = true
    setFollowing(true)
    setEntries([])
    setError('')
    setTruncated(false)
    setLoading(false)
    if (open && targetId) {
      void fetchLogs(true, tail)
    }
    // 只在打开或切换容器时重新初始化，tail 变化由选择器显式触发。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, targetId])

  useEffect(() => {
    // 已停止容器不会产生新日志，不再进行无意义的轮询。
    // 跟随最新日志时高频拉取，向上查看历史时降低频率，避免打断阅读。
    if (!open || !targetId || target?.state !== 'running') return
    const interval = following ? 1000 : 2500
    const timer = window.setInterval(() => {
      if (document.hidden) return
      void fetchLogs(false)
    }, interval)
    return () => window.clearInterval(timer)
  }, [open, targetId, target?.state, following, fetchLogs])

  useEffect(() => {
    if (!open) return
    return () => {
      if (scrollFrameRef.current) window.cancelAnimationFrame(scrollFrameRef.current)
    }
  }, [open])

  useEffect(() => {
    if (!open || !followRef.current) return
    // 等本次日志渲染完成后再滚动，避免滚动位置落后于新增内容。
    if (scrollFrameRef.current) window.cancelAnimationFrame(scrollFrameRef.current)
    scrollFrameRef.current = window.requestAnimationFrame(() => {
      const element = preRef.current
      if (element) element.scrollTop = element.scrollHeight
    })
  }, [entries, open])

  function handleScroll(event: React.UIEvent<HTMLPreElement>) {
    const element = event.currentTarget
    const isFollowing = element.scrollHeight - element.scrollTop - element.clientHeight < 40
    followRef.current = isFollowing
    setFollowing(isFollowing)
  }

  function scrollToBottom() {
    followRef.current = true
    setFollowing(true)
    const element = preRef.current
    if (element) element.scrollTop = element.scrollHeight
  }

  function handleTailChange(value: number) {
    setTail(value)
    nextRef.current = ''
    setEntries([])
    setTruncated(false)
    void fetchLogs(true, value)
  }

  const logHeight = maximized ? 'calc(100vh - 220px)' : 520

  return (
    <Modal
      title={
        <Space size={8}>
          <span>{target ? `容器日志 · ${target.name}` : '容器日志'}</span>
          {target && <span className="log-id">ID {target.id.slice(0, 12)}</span>}
        </Space>
      }
      open={open}
      onCancel={onClose}
      footer={null}
      width={maximized ? '96vw' : 1000}
      style={maximized ? { top: 16, maxWidth: '96vw' } : undefined}
      destroyOnHidden
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <div className="log-toolbar">
          <div className="log-toolbar-group">
            <span className="log-toolbar-label">末尾行数</span>
            <Select
              style={{ width: 110 }}
              value={tail}
              onChange={handleTailChange}
              options={[200, 500, 1000, 5000].map((value) => ({ value, label: String(value) }))}
            />
            <Button
              icon={<ReloadOutlined />}
              loading={loading}
              onClick={() => {
                nextRef.current = ''
                void fetchLogs(true)
              }}
            >
              刷新
            </Button>
            {following ? (
              <Tag color="green" style={{ margin: 0 }}>
                自动跟随
              </Tag>
            ) : (
              <Button size="small" icon={<VerticalAlignBottomOutlined />} onClick={scrollToBottom}>
                回到最新
              </Button>
            )}
          </div>
          <div className="log-toolbar-group">
            <span className="log-toolbar-label">自动换行</span>
            <Switch size="small" checked={wrap} onChange={setWrap} />
            <Button
              size="small"
              icon={maximized ? <ShrinkOutlined /> : <ArrowsAltOutlined />}
              onClick={() => setMaximized((value) => !value)}
            >
              {maximized ? '还原' : '放大'}
            </Button>
          </div>
        </div>
        {truncated && (
          <Alert type="warning" showIcon message="日志量超过单次 4 MiB，已只保留最新部分，可调小末尾行数重新拉取" />
        )}
        {error ? (
          <Alert type="warning" showIcon message={error} />
        ) : (
          <pre
            ref={preRef}
            onScroll={handleScroll}
            className={`log-view${wrap ? ' log-view-wrap' : ''}`}
            style={{ height: logHeight }}
          >
            {entries.length > 0
              ? entries.map((entry) => `${formatLogTimestamp(entry.timestamp)} ${entry.line}`).join('\n')
              : loading
                ? '正在加载日志…'
                : '暂无日志'}
          </pre>
        )}
      </Space>
    </Modal>
  )
}
