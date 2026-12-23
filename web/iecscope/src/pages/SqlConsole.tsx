import { useEffect, useMemo, useRef, useState } from 'react'
import type { Key } from 'react'
import { Alert, Button, Card, Drawer, Empty, Input, List, Space, Spin, Tag, Tooltip, Tree, message } from 'antd'
import {
  DatabaseOutlined,
  DeleteOutlined,
  InfoCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import type { TextAreaRef } from 'antd/es/input/TextArea'
import type { TreeDataNode } from 'antd'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { ResizableTable } from '../components'
import type {
  ListTablesRes,
  RawCell,
  RawResult,
  TableColumn,
  TableDetail,
  TableSummary,
} from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

interface QueryHistoryItem {
  sql: string
  code: number
  rows: number
  elapsedMs: number
  at: number
  queryId?: string
}

// 默认示例 SQL：使用真实换行，且不写死库名（后端会校验库名与连接配置一致）。
const SAMPLE_SQL = `SELECT ts, tag_station, tag_link_id, tag_point_id, ioa_value
FROM iec_measured_value_float
WHERE ts >= NOW - 1h
LIMIT 100`
const HISTORY_KEY = 'iecscope_sql_history'
// 前端默认裁剪单元格，避免 body_raw 这类长文本把结果撑爆；后端上限 8000。
const CELL_MAX_CHARS = 2000

const NUMERIC_TYPES = new Set([
  'TINYINT',
  'SMALLINT',
  'INT',
  'BIGINT',
  'UTINYINT',
  'USMALLINT',
  'UINT',
  'UBIGINT',
  'FLOAT',
  'DOUBLE',
  'DECIMAL',
])

// 生成某个超表的基础查询语句。
function buildQuerySql(stable: string): string {
  return `SELECT *\nFROM ${stable}\nLIMIT 100`
}

// 展开超表时一并展开它的字段/标签分组，避免逐层点开。
function groupKeysOf(keys: Key[]): Key[] {
  const result: Key[] = []
  for (const key of keys) {
    const value = String(key)
    result.push(value)
    if (value.startsWith('table:')) {
      const stable = value.slice('table:'.length)
      result.push(`group:${stable}:columns`, `group:${stable}:tags`)
    }
  }
  return result
}

export function SqlConsolePage(props: Props) {
  const [sql, setSql] = useState(SAMPLE_SQL)
  const [result, setResult] = useState<RawResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [tables, setTables] = useState<TableSummary[]>([])
  const [details, setDetails] = useState<Record<string, TableDetail>>({})
  const [catalogLoading, setCatalogLoading] = useState(false)
  const [tableFilter, setTableFilter] = useState('')
  const [expandedKeys, setExpandedKeys] = useState<Key[]>([])
  const [detailStable, setDetailStable] = useState('')
  const textareaRef = useRef<TextAreaRef>(null)
  // 记录「SELECT * 模板 → 选择列表」的拼装过程，用于连续点击字段。
  const pickerRef = useRef<{ rest: string; fields: string[] } | null>(null)
  const [history, setHistory] = useState<QueryHistoryItem[]>(() => {
    try {
      return JSON.parse(localStorage.getItem(HISTORY_KEY) || '[]')
    } catch {
      return []
    }
  })

  // 目录与详情一起加载：13 张超表的详情是对象树与搜索的基础数据。
  async function loadCatalog() {
    setCatalogLoading(true)
    try {
      const res = await invoke<ListTablesRes>(props.settings, 'iecscope.listTables', {})
      const summaries = res.tables ?? []
      setTables(summaries)
      const results = await Promise.allSettled(
        summaries.map((summary) =>
          invoke<TableDetail>(props.settings, 'iecscope.describeTable', { stable: summary.stable }),
        ),
      )
      const nextDetails: Record<string, TableDetail> = {}
      results.forEach((item, index) => {
        if (item.status === 'fulfilled') {
          nextDetails[summaries[index].stable] = item.value
        }
      })
      setDetails(nextDetails)
      if (results.some((item) => item.status === 'rejected')) {
        message.warning('部分超表详情加载失败，可点击刷新重试')
      }
    } catch (error) {
      message.error('加载超表目录失败')
    } finally {
      setCatalogLoading(false)
    }
  }

  useEffect(() => {
    void loadCatalog()
  }, [])

  // 首次加载后默认展开第一张超表及其字段/标签分组。
  useEffect(() => {
    if (tables.length > 0) {
      setExpandedKeys((prev) => (prev.length > 0 ? prev : groupKeysOf([`table:${tables[0].stable}`])))
    }
  }, [tables])

  // 在光标位置插入字段名；编辑器未聚焦时，自动补进 SELECT 选择列表。
  function insertField(name: string) {
    const textArea = textareaRef.current?.resizableTextArea?.textArea
    if (textArea && document.activeElement === textArea) {
      const start = textArea.selectionStart ?? sql.length
      const end = textArea.selectionEnd ?? start
      setSql(`${sql.slice(0, start)}${name}${sql.slice(end)}`)
      requestAnimationFrame(() => {
        textArea.focus()
        const caret = start + name.length
        textArea.setSelectionRange(caret, caret)
      })
      return
    }

    // SELECT * 模板：首次点击替换 *，后续点击继续追加字段，便于快速搭出查询列。
    const starMatch = sql.match(/^(\s*SELECT\s+)\*([\s\S]*)$/i)
    if (starMatch) {
      pickerRef.current = { rest: starMatch[2], fields: [name] }
      setSql(`SELECT ${name}${starMatch[2]}`)
      return
    }
    const picker = pickerRef.current
    if (picker && sql === `SELECT ${picker.fields.join(', ')}${picker.rest}`) {
      picker.fields.push(name)
      setSql(`SELECT ${picker.fields.join(', ')}${picker.rest}`)
      return
    }
    pickerRef.current = null
    setSql(`${sql}${/\s$/.test(sql) ? '' : ' '}${name}`)
  }

  // 关键字在本地过滤，覆盖表名、表注释、列名与列注释。
  const keyword = tableFilter.trim().toLowerCase()
  const matchedTables = useMemo(() => {
    if (!keyword) return tables
    return tables.filter((table) => {
      if (table.stable.toLowerCase().includes(keyword) || table.comment.toLowerCase().includes(keyword)) {
        return true
      }
      const detail = details[table.stable]
      if (!detail) return false
      return [...detail.columns, ...detail.tags].some(
        (column) =>
          column.name.toLowerCase().includes(keyword) || column.comment.toLowerCase().includes(keyword),
      )
    })
  }, [tables, details, keyword])

  // 列节点统一渲染：名称 + 类型 + 主值标记，悬停显示业务注释。
  function columnNode(stable: string, prefix: string, column: TableColumn, kindText: string): TreeDataNode {
    return {
      key: `${prefix}:${stable}:${column.name}`,
      isLeaf: true,
      title: (
        <Tooltip title={column.comment || undefined}>
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <span style={{ fontWeight: column.isValue ? 600 : undefined }}>{column.name}</span>
            <span style={{ color: 'var(--text-3)', fontSize: 11 }}>{kindText}</span>
            {column.isValue && <Tag color="blue" style={{ marginInlineEnd: 0, lineHeight: '16px', fontSize: 10 }}>值</Tag>}
          </span>
        </Tooltip>
      ),
    }
  }

  const treeData = useMemo<TreeDataNode[]>(() => {
    return matchedTables.map((table) => {
      const detail = details[table.stable]
      return {
        key: `table:${table.stable}`,
        title: (
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, maxWidth: '100%' }}>
            <Tooltip title={table.comment ? `${table.stable} — ${table.comment}` : table.stable}>
              <span
                style={{
                  fontWeight: 600,
                  maxWidth: 240,
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                }}
              >
                {table.stable}
              </span>
            </Tooltip>
            <PlayCircleOutlined
              style={{ fontSize: 12, color: 'var(--accent)' }}
              onClick={(event) => {
                event.stopPropagation()
                setSql(buildQuerySql(table.stable))
              }}
            />
            <InfoCircleOutlined
              style={{ fontSize: 12, color: 'var(--text-3)' }}
              onClick={(event) => {
                event.stopPropagation()
                setDetailStable(table.stable)
              }}
            />
          </span>
        ),
        children: detail
          ? [
              {
                key: `group:${table.stable}:columns`,
                title: <span style={{ color: 'var(--text-2)' }}>字段（{detail.columns.length}）</span>,
                selectable: false,
                children: detail.columns.map((column) =>
                  columnNode(table.stable, 'column', column, column.typeName || column.kind),
                ),
              },
              {
                key: `group:${table.stable}:tags`,
                title: <span style={{ color: 'var(--text-2)' }}>标签（{detail.tags.length}）</span>,
                selectable: false,
                children: detail.tags.map((column) =>
                  columnNode(table.stable, 'tag', column, column.typeName || column.kind),
                ),
              },
            ]
          : [],
      }
    })
  }, [matchedTables, details])

  // 搜索时自动展开命中的超表。
  const autoExpandedKeys = useMemo(
    () => (keyword ? groupKeysOf(matchedTables.map((table) => `table:${table.stable}`)) : []),
    [keyword, matchedTables],
  )

  // 只对“新展开”的超表补上分组展开，避免用户收起分组时被立即重新展开。
  function handleTreeExpand(keys: Key[]) {
    const current = new Set((keyword ? autoExpandedKeys : expandedKeys).map(String))
    const next = new Set(keys.map(String))
    for (const key of [...next]) {
      if (!key.startsWith('table:') || current.has(key)) continue
      const stable = key.slice('table:'.length)
      next.add(`group:${stable}:columns`)
      next.add(`group:${stable}:tags`)
    }
    setExpandedKeys([...next])
  }

  function handleTreeSelect(keys: Key[]) {
    const key = String(keys[0] ?? '')
    const parts = key.split(':')
    if (parts[0] === 'column' || parts[0] === 'tag') {
      insertField(parts[2])
    }
  }

  async function executeQuery() {
    if (!sql.trim()) {
      message.warning('请输入 SQL 查询语句')
      return
    }
    setLoading(true)
    const startTime = Date.now()
    try {
      const res = await invoke<RawResult>(props.settings, 'iecscope.queryRaw', {
        sql: sql.trim(),
        maxRows: 1000,
        timeoutMs: 30000,
        cellMaxChars: CELL_MAX_CHARS,
      })
      const elapsedMs = Date.now() - startTime
      setResult(res)
      message.success(`查询成功：${res.rowCount} 行，耗时 ${elapsedMs}ms`)

      const newHistory = [
        {
          sql: sql.trim(),
          code: 0,
          rows: res.rowCount,
          elapsedMs,
          at: Date.now(),
          queryId: res.queryId,
        },
        ...history.slice(0, 19),
      ]
      setHistory(newHistory)
      localStorage.setItem(HISTORY_KEY, JSON.stringify(newHistory))
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error('查询失败: ' + msg)
      const elapsedMs = Date.now() - startTime
      const newHistory = [{ sql: sql.trim(), code: 1, rows: 0, elapsedMs, at: Date.now() }, ...history.slice(0, 19)]
      setHistory(newHistory)
      localStorage.setItem(HISTORY_KEY, JSON.stringify(newHistory))
    } finally {
      setLoading(false)
    }
  }

  // 结果列按数据库类型对齐，数值列右对齐，NULL 显示为灰色 NULL。
  const columns: ColumnsType<any> = result?.columns.map((col, i) => {
    const numeric = NUMERIC_TYPES.has((col.typeName || '').toUpperCase())
    return {
      title: (
        <Tooltip title={`${col.name} · ${col.typeName || 'UNKNOWN'}`}>
          <span>{col.name}</span>
        </Tooltip>
      ),
      dataIndex: `col_${i}`,
      key: `col_${i}`,
      width: 160,
      align: numeric ? 'right' : 'left',
      render: (cell: RawCell | undefined) => {
        if (!cell || cell.isNull) return <span style={{ color: 'var(--text-3)' }}>NULL</span>
        if (cell.truncated) {
          return (
            <Tooltip title="内容超过单元格裁剪上限，已截断">
              <span>{cell.value}</span>
            </Tooltip>
          )
        }
        return cell.value
      },
    }
  }) ?? []

  const dataSource = result?.rows.map((row, rowIndex) => {
    const obj: any = { key: rowIndex }
    result.columns.forEach((_, colIndex) => {
      obj[`col_${colIndex}`] = row.cells[colIndex]
    })
    return obj
  }) ?? []

  const detail = detailStable ? details[detailStable] : undefined
  const detailColumns: ColumnsType<TableColumn> = [
    { title: '名称', dataIndex: 'name', key: 'name', width: 180 },
    { title: '类型', dataIndex: 'typeName', key: 'typeName', width: 100 },
    {
      title: '业务说明',
      dataIndex: 'comment',
      key: 'comment',
      render: (value: string, record) => (
        <span>
          {value || '-'}
          {record.isValue && <Tag color="blue" style={{ marginInlineStart: 6 }}>主值</Tag>}
        </span>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>SQL 管理器</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>TDengine 时序库查询控制台</p>
      </div>

      <Card style={{ marginBottom: 16 }} title="SQL 查询">
        <div style={{ display: 'flex', gap: 16, alignItems: 'flex-start', flexWrap: 'wrap' }}>
          <div style={{ flex: '1 1 480px', minWidth: 320 }}>
            <Space direction="vertical" size="middle" style={{ width: '100%' }}>
              <Input.TextArea
                ref={textareaRef}
                value={sql}
                onChange={(e) => setSql(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                    e.preventDefault()
                    void executeQuery()
                  }
                }}
                placeholder="输入 SQL 查询语句，Ctrl / ⌘ + Enter 执行"
                autoSize={{ minRows: 6, maxRows: 12 }}
                style={{ fontFamily: 'Monaco, Consolas, monospace', fontSize: '13px' }}
              />
              <Space wrap>
                <Button type="primary" icon={<PlayCircleOutlined />} onClick={() => void executeQuery()} loading={loading}>
                  执行查询
                </Button>
                <Button icon={<DeleteOutlined />} onClick={() => { setHistory([]); localStorage.removeItem(HISTORY_KEY); message.success('历史记录已清空') }}>
                  清空历史
                </Button>
                <span style={{ color: 'var(--text-3)', fontSize: '13px' }}>
                  最多返回 1000 行，超时 30 秒，单元格超过 {CELL_MAX_CHARS} 字符自动裁剪
                </span>
              </Space>
            </Space>
          </div>

          <div style={{ flex: '0 0 320px', minWidth: 260, borderLeft: '1px solid var(--border)', paddingLeft: 16 }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8 }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontWeight: 600 }}>
                <DatabaseOutlined />
                超表结构（{keyword ? `${matchedTables.length}/${tables.length}` : tables.length}）
              </span>
              <Button
                type="text"
                size="small"
                icon={<ReloadOutlined />}
                loading={catalogLoading}
                onClick={() => void loadCatalog()}
              />
            </div>
            <Input
              allowClear
              size="small"
              prefix={<SearchOutlined style={{ color: 'var(--text-3)' }} />}
              placeholder="搜索超表 / 字段 / 说明"
              value={tableFilter}
              onChange={(e) => setTableFilter(e.target.value)}
              style={{ marginBottom: 8 }}
            />
            {catalogLoading && tables.length === 0 ? (
              <div style={{ padding: 24, textAlign: 'center' }}><Spin size="small" /></div>
            ) : treeData.length > 0 ? (
              <Tree
                treeData={treeData}
                blockNode
                showLine={{ showLeafIcon: false }}
                expandedKeys={keyword ? autoExpandedKeys : expandedKeys}
                onExpand={(keys) => handleTreeExpand(keys)}
                onSelect={handleTreeSelect}
                style={{ maxHeight: 320, overflow: 'auto', fontSize: 13 }}
              />
            ) : (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={tables.length === 0 ? '暂无可查询超表' : '无匹配结果'}
              />
            )}
            <div style={{ marginTop: 8, color: 'var(--text-3)', fontSize: 12 }}>
              点击字段名插入光标处；▶ 生成查询；ⓘ 查看表详情
            </div>
          </div>
        </div>
      </Card>

      {result && (result.warnings?.length ?? 0) > 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="查询提示"
          description={
            <ul style={{ margin: 0, paddingInlineStart: 18 }}>
              {(result.warnings ?? []).map((warning) => (
                <li key={warning}>{warning}</li>
              ))}
            </ul>
          }
        />
      )}

      {result && (
        <Card
          style={{ marginBottom: 16 }}
          title={`查询结果（${result.rowCount} 行${result.truncated ? '，已截断' : ''}，耗时 ${result.elapsedMs}ms）`}
          extra={
            <span style={{ color: 'var(--text-3)', fontSize: 12 }}>
              {result.database} · {result.executedAt} · {result.queryId}
            </span>
          }
        >
          <ResizableTable
            columns={columns}
            dataSource={dataSource}
            pagination={{ showSizeChanger: true, defaultPageSize: 50, showTotal: (total) => `共 ${total} 行` }}
            scroll={{ x: 'max-content' }}
            bordered
            size="small"
          />
        </Card>
      )}

      {history.length > 0 && (
        <Card title={`查询历史（${history.length}）`}>
          <List
            size="small"
            dataSource={history}
            renderItem={(item) => (
              <List.Item
                style={{ cursor: 'pointer', background: item.code !== 0 ? 'var(--danger-soft)' : undefined }}
                onClick={() => setSql(item.sql)}
              >
                <div style={{ flex: 1, overflow: 'hidden' }}>
                  <code style={{ fontSize: '12px', display: 'block', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                    {item.sql}
                  </code>
                </div>
                <Space>
                  {item.code === 0 ? (
                    <Tag color="success">{item.rows} 行 · {item.elapsedMs}ms</Tag>
                  ) : (
                    <Tag color="error">失败</Tag>
                  )}
                  <span style={{ fontSize: '12px', color: 'var(--text-3)' }}>
                    {new Date(item.at).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })}
                  </span>
                </Space>
              </List.Item>
            )}
          />
        </Card>
      )}

      <Drawer
        width={720}
        open={!!detailStable}
        onClose={() => setDetailStable('')}
        title={detailStable ? `超表详情：${detailStable}` : '超表详情'}
      >
        {detail ? (
          <Space direction="vertical" size="large" style={{ width: '100%' }}>
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>{detail.summary.comment || '无业务说明'}</div>
              <Space size="middle" wrap style={{ color: 'var(--text-3)', fontSize: 12 }}>
                <span>库：{detail.database}</span>
                <span>主值列：{detail.summary.valueColumn || '无'}</span>
                <span>字段 {detail.summary.columnCount} 个 / 标签 {detail.summary.tagCount} 个</span>
              </Space>
            </div>
            <div>
              <div style={{ fontWeight: 600, marginBottom: 8 }}>字段</div>
              <ResizableTable
                rowKey="name"
                size="small"
                bordered
                pagination={false}
                columns={detailColumns}
                dataSource={detail.columns}
              />
            </div>
            <div>
              <div style={{ fontWeight: 600, marginBottom: 8 }}>标签</div>
              <ResizableTable
                rowKey="name"
                size="small"
                bordered
                pagination={false}
                columns={detailColumns}
                dataSource={detail.tags}
              />
            </div>
            <div>
              <div style={{ fontWeight: 600, marginBottom: 8 }}>DDL</div>
              {detail.ddl ? (
                <pre
                  style={{
                    margin: 0,
                    padding: 12,
                    background: 'var(--panel-2)',
                    border: '1px solid var(--border)',
                    borderRadius: 4,
                    fontSize: 12,
                    maxHeight: 320,
                    overflow: 'auto',
                  }}
                >
                  {detail.ddl}
                </pre>
              ) : (
                <span style={{ color: 'var(--text-3)' }}>TDengine 元数据不可用，暂无 DDL</span>
              )}
            </div>
          </Space>
        ) : (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="详情加载失败，请点击目录右上角刷新重试" />
        )}
      </Drawer>
    </div>
  )
}
