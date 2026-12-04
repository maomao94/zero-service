import { useEffect, useState } from 'react'
import { Database, Play, Clock, AlertCircle, CheckCircle2, Trash2 } from 'lucide-react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { formatNumber } from '../lib/format'
import type { RawResult, TableSchema } from '../types'
import { Card, Empty, Field, Loading } from '../components/ui'
import type { Column } from '../components/ui'
import { DataTable } from '../components/ui'
import { HISTORY_KEY, loadHistory, saveHistory } from '../lib/storage'
import type { QueryHistoryItem } from '../lib/storage'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

const SAMPLE_SQL = 'SELECT ts, tag_station, tag_link_id, tag_point_id, ioa_value\nFROM iec104.iec_measured_float\nWHERE ts >= NOW - 1h\nLIMIT 100'

export function SqlConsolePage(props: Props) {
  const [tables, setTables] = useState<TableSchema[]>([])
  const [expanded, setExpanded] = useState<string>('')
  const [sql, setSql] = useState(SAMPLE_SQL)
  const [maxRows, setMaxRows] = useState(1000)
  const [timeoutMs, setTimeoutMs] = useState(5000)
  const [result, setResult] = useState<RawResult | null>(null)
  const [running, setRunning] = useState(false)
  const [history, setHistory] = useState<QueryHistoryItem[]>(() => loadHistory())

  useEffect(() => {
    void (async () => {
      try {
        const res = await invoke<{ tables: TableSchema[] }>(props.settings, 'iecscope.listTables', {})
        setTables(res.tables ?? [])
      } catch (error) {
        props.onError(error instanceof Error ? error.message : String(error))
      }
    })()
  }, [props.settings, props.onError])

  async function run() {
    if (!sql.trim()) {
      props.onError('SQL 不能为空')
      return
    }
    setRunning(true)
    const startedAt = new Date().toISOString()
    try {
      const res = await invoke<RawResult>(props.settings, 'iecscope.queryRaw', { sql, maxRows, timeoutMs })
      setResult(res)
      props.onError('')
      const item: QueryHistoryItem = {
        id: `${Date.now()}`,
        at: startedAt,
        sql,
        rows: res.rows?.length ?? 0,
        elapsedMs: res.elapsedMs,
        truncated: res.truncated,
        code: 0,
        msg: 'ok',
      }
      commitHistory(item)
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error)
      props.onError(message)
      commitHistory({
        id: `${Date.now()}`,
        at: startedAt,
        sql,
        rows: 0,
        elapsedMs: 0,
        truncated: false,
        code: (error as { code?: number }).code ?? -1,
        msg: message,
      })
    } finally {
      setRunning(false)
    }
  }

  function commitHistory(item: QueryHistoryItem) {
    setHistory((prev) => {
      const next = [item, ...prev].slice(0, 50)
      saveHistory(next)
      return next
    })
  }

  const columns: Column<{ values: string[] }>[] =
    result?.columns.map((column, index) => ({
      key: `${column.name}-${index}`,
      title: `${column.name} · ${column.typeName || column.type}`,
      align: isNumeric(column.type) ? 'right' : 'left',
      render: (row) => <span className={isNumeric(column.type) ? 'mono' : ''}>{row.values[index] ?? ''}</span>,
    })) ?? []

  return (
    <div className="sql-page">
      {/* 左侧：对象树 */}
      <aside className="sql-side">
        <Card
          title={
            <span style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
              <Database size={16} />
              对象树 ({tables.length})
            </span>
          }
        >
          {tables.length === 0 ? (
            <Empty text="未加载到超表" />
          ) : (
            <ul className="table-tree">
              {tables.map((table) => (
                <li key={table.stable}>
                  <button
                    type="button"
                    className="tree-node"
                    onClick={() => setExpanded(expanded === table.stable ? '' : table.stable)}
                  >
                    <span className="mono">{table.stable}</span>
                    <small>{table.columns.length + table.tags.length} 列</small>
                  </button>
                  {expanded === table.stable && (
                    <ul className="tree-columns">
                      {table.columns.map((column) => (
                        <li key={column.name}>
                          <code>{column.name}</code>
                          <span>{column.kind}</span>
                        </li>
                      ))}
                      {table.tags.map((tag) => (
                        <li key={`tag-${tag.name}`} className="tag-column">
                          <code>{tag.name}</code>
                          <span>TAG {tag.kind}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </aside>

      {/* 右侧：SQL 编辑器和结果 */}
      <div className="sql-main">
        {/* SQL 编辑器 */}
        <Card
          title="只读 SQL 查询"
          actions={
            <button
              type="button"
              className="button primary"
              onClick={() => void run()}
              disabled={running}
              style={{ display: 'flex', alignItems: 'center', gap: '6px' }}
            >
              {running ? (
                <>
                  <Clock size={14} />
                  执行中…
                </>
              ) : (
                <>
                  <Play size={14} />
                  执行查询
                </>
              )}
            </button>
          }
        >
          <textarea
            className="sql-editor"
            value={sql}
            onChange={(event) => setSql(event.target.value)}
            spellCheck={false}
            rows={8}
            placeholder="输入 SQL 查询语句..."
          />
          <div className="filters" style={{ marginTop: '12px' }}>
            <Field label="最大行数" hint="默认 1000，上限 10000">
              <input
                className="text-input"
                type="number"
                value={maxRows}
                onChange={(event) => setMaxRows(Number(event.target.value))}
              />
            </Field>
            <Field label="超时 (ms)" hint="默认 5000，上限 30000">
              <input
                className="text-input"
                type="number"
                value={timeoutMs}
                onChange={(event) => setTimeoutMs(Number(event.target.value))}
              />
            </Field>
          </div>
        </Card>

        {/* 查询结果 */}
        <Card title="查询结果">
          {running ? (
            <Loading text="正在执行 SQL 查询…" />
          ) : !result ? (
            <Empty text="执行查询后在此查看结果" />
          ) : (
            <>
              <div className="result-meta">
                <span>
                  <CheckCircle2 size={14} />
                  {formatNumber(result.rows.length)} 行
                </span>
                <span>
                  <Clock size={14} />
                  {result.elapsedMs} ms
                </span>
                {result.truncated && (
                  <span className="tag warn">
                    <AlertCircle size={12} />
                    已按 maxRows 截断
                  </span>
                )}
              </div>
              {result.rows.length === 0 ? (
                <Empty text="查询成功，无返回行" />
              ) : (
                <DataTable
                  columns={columns}
                  rows={result.rows}
                  rowKey={(_, index) => String(index)}
                  emptyText="查询成功，无返回行"
                />
              )}
            </>
          )}
        </Card>

        {/* 执行历史 */}
        <Card
          title={`执行历史（${history.length}）`}
          actions={
            history.length > 0 && (
              <button
                type="button"
                className="button ghost small"
                onClick={() => {
                  setHistory([])
                  window.localStorage.removeItem(HISTORY_KEY)
                }}
                style={{ display: 'flex', alignItems: 'center', gap: '4px' }}
              >
                <Trash2 size={12} />
                清空
              </button>
            )
          }
        >
          {history.length === 0 ? (
            <Empty text="暂无执行记录" />
          ) : (
            <ul className="history-list">
              {history.map((item) => (
                <li key={item.id}>
                  <button
                    type="button"
                    className="history-sql"
                    onClick={() => setSql(item.sql)}
                    title="点击加载此 SQL"
                  >
                    <code>{item.sql.split('\n')[0].slice(0, 120)}</code>
                  </button>
                  <span className={item.code === 0 ? 'tag ok' : 'tag'} style={{ background: item.code !== 0 ? 'var(--danger-soft)' : undefined, color: item.code !== 0 ? 'var(--danger)' : undefined }}>
                    {item.code === 0 ? (
                      <>
                        <CheckCircle2 size={11} />
                        {item.rows} 行 · {item.elapsedMs}ms
                      </>
                    ) : (
                      <>
                        <AlertCircle size={11} />
                        失败 {item.code}
                      </>
                    )}
                  </span>
                  <time>{new Date(item.at).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })}</time>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  )
}

function isNumeric(type: number): boolean {
  return type >= 2 && type <= 11
}
