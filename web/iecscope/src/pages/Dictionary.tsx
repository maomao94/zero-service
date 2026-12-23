import { useState, useEffect } from 'react'
import { Card, Tabs, Spin, message } from 'antd'
import { BookOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DictionaryCategory } from '../types'
import { EllipsisText, ResizableTable } from '../components'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function DictionaryPage(props: Props) {
  const [categories, setCategories] = useState<DictionaryCategory[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    void (async () => {
      setLoading(true)
      try {
        const res = await invoke<{ categories: DictionaryCategory[] }>(props.settings, 'iecscope.getDataDictionary', {})
        setCategories(res.categories ?? [])
        message.success(`加载了 ${res.categories?.length ?? 0} 个字典分类`)
        props.onError('')
      } catch (error) {
        const msg = error instanceof Error ? error.message : String(error)
        props.onError(msg)
        message.error(msg)
      } finally {
        setLoading(false)
      }
    })()
  }, [props.settings])

  const columns: ColumnsType<any> = [
    {
      title: '编码',
      dataIndex: 'code',
      key: 'code',
      width: 150,
      render: (text) => <code style={{ fontSize: '12px', color: 'var(--accent)' }}>{text}</code>,
    },
    {
      title: '英文名',
      dataIndex: 'name',
      key: 'name',
      width: 200,
    },
    {
      title: '中文名',
      dataIndex: 'nameZh',
      key: 'nameZh',
      width: 150,
    },
    {
      title: '值',
      dataIndex: 'value',
      key: 'value',
      width: 100,
      render: (text) => <code style={{ fontSize: '12px' }}>{text}</code>,
    },
    {
      title: '说明',
      dataIndex: 'description',
      key: 'description',
      render: (value?: string) => (value ? <EllipsisText text={value} label="说明" /> : '-'),
    },
  ]

  if (loading) {
    return (
      <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
        <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '400px' }}>
          <Spin size="large" tip="加载数据字典..." />
        </div>
      </div>
    )
  }

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>
          <BookOutlined style={{ marginRight: 8 }} />
          数据字典
        </h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          系统枚举值与编码规范
        </p>
      </div>

      <Card>
        {categories.length === 0 ? (
          <div style={{ textAlign: 'center', padding: '60px 0', color: 'var(--text-3)' }}>
            暂无字典数据
          </div>
        ) : (
          <Tabs
            tabPosition="left"
            items={categories.map((cat) => ({
              key: cat.code,
              label: `${cat.name}（${cat.items.length}）`,
              children: (
                <div>
                  <h3 style={{ marginTop: 0, marginBottom: 16, fontSize: 16 }}>
                    {cat.name} <code style={{ fontSize: '13px', color: 'var(--text-2)', marginLeft: 8 }}>{cat.code}</code>
                  </h3>
                  <ResizableTable
                    columns={columns}
                    dataSource={cat.items}
                    rowKey={(row) => `${row.code}-${row.value}`}
                    pagination={false}
                    bordered
                    size="small"
                  />
                </div>
              ),
            }))}
          />
        )}
      </Card>
    </div>
  )
}
