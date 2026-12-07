import { useState } from 'react'
import { Card, Button, Space, Input, Table, Tag, List, message } from 'antd'
import { PlayCircleOutlined, DeleteOutlined, DatabaseOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { RawResult, TableSchema } from '../types'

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
}

const SAMPLE_SQL = 'SELECT ts, tag_station, tag_link_id, tag_point_id, ioa_value\\nFROM iec104.iec_measured_float\\nWHERE ts >= NOW - 1h\\nLIMIT 100'
const HISTORY_KEY = 'iecscope_sql_history'

export function SqlConsolePage(props: Props) {
  const [sql, setSql] = useState(SAMPLE_SQL)
  const [result, setResult] = useState<RawResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [tables, setTables] = useState<TableSchema[]>([])
  const [history, setHistory] = useState<QueryHistoryItem[]>(() => {
    try {
      return JSON.parse(localStorage.getItem(HISTORY_KEY) || '[]')
    } catch {
      return []
    }
  })

  async function loadTables() {
    try {
      const res = await invoke<{ tables: TableSchema[] }>(props.settings, 'iecscope.listTables', {})
      setTables(res.tables ?? [])
    } catch (error) {
      message.error('加载表列表失败')
    }
  }

  React.useEffect(() => {
    void loadTables()
  }, [])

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
      })
      const elapsedMs = Date.now() - startTime
      setResult(res)
      message.success(`查询成功：${res.rows?.length ?? 0} 行，耗时 ${elapsedMs}ms`)
      
      const newHistory = [{ sql: sql.trim(), code: 0, rows: res.rows?.length ?? 0, elapsedMs, at: Date.now() }, ...history.slice(0, 19)]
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

  const columns: ColumnsType<any> = result?.columns.map((col, i) => ({
    title: col.name,
    dataIndex: `col_${i}`,
    key: `col_${i}`,
    width: 150,
    render: (val) => {
      if (val === null || val === undefined) return <span style={{ color: '#999' }}>NULL</span>
      if (typeof val === 'number') return val.toLocaleString()
      return String(val)
    },
  })) ?? []

  const dataSource = result?.rows.map((row, rowIndex) => {
    const obj: any = { key: rowIndex }
    row.values.forEach((val, colIndex) => {
      obj[`col_${colIndex}`] = val
    })
    return obj
  }) ?? []

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>SQL 管理器</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>TDengine 时序库查询控制台</p>
      </div>

      <Card style={{ marginBottom: 16 }} title="SQL 查询">
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Input.TextArea
            value={sql}
            onChange={(e) => setSql(e.target.value)}
            placeholder="输入 SQL 查询语句..."
            autoSize={{ minRows: 6, maxRows: 12 }}
            style={{ fontFamily: 'Monaco, Consolas, monospace', fontSize: '13px' }}
          />
          <Space>
            <Button type="primary" icon={<PlayCircleOutlined />} onClick={() => void executeQuery()} loading={loading}>
              执行查询
            </Button>
            <Button icon={<DeleteOutlined />} onClick={() => { setHistory([]); localStorage.removeItem(HISTORY_KEY); message.success('历史记录已清空') }}>
              清空历史
            </Button>
            <span style={{ color: '#999', fontSize: '13px' }}>最大返回 1000 行，超时 30 秒</span>
          </Space>
        </Space>
      </Card>

      {result && (
        <Card style={{ marginBottom: 16 }} title={`查询结果（${result.rows?.length ?? 0} 行${result.truncated ? '，已截断' : ''}，耗时 ${result.elapsedMs}ms）`}>
          <Table
            columns={columns}
            dataSource={dataSource}
            pagination={{ showSizeChanger: true, defaultPageSize: 50, showTotal: (total) => `共 ${total} 行` }}
            scroll={{ x: 'max-content' }}
            bordered
            size="small"
          />
        </Card>
      )}

      <Card title={<><DatabaseOutlined /> 表列表（{tables.length}）</>} style={{ marginBottom: 16 }}>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(200px, 1fr))', gap: '8px' }}>
          {tables.map((t) => (
            <Tag
              key={t.stable}
              style={{ cursor: 'pointer', padding: '4px 8px' }}
              onClick={() => setSql(`SELECT * FROM ${t.stable} LIMIT 100`)}
            >
              {t.stable}
            </Tag>
          ))}
        </div>
      </Card>

      {history.length > 0 && (
        <Card title={`查询历史（${history.length}）`}>
          <List
            size="small"
            dataSource={history}
            renderItem={(item) => (
              <List.Item
                style={{ cursor: 'pointer', background: item.code !== 0 ? '#fff1f0' : undefined }}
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
                  <span style={{ fontSize: '12px', color: '#999' }}>
                    {new Date(item.at).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })}
                  </span>
                </Space>
              </List.Item>
            )}
          />
        </Card>
      )}
    </div>
  )
}

import React from 'react'
