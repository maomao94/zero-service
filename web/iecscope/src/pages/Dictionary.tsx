import { useEffect, useState } from 'react'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { DictionaryCategory } from '../types'
import { Card, Empty, Loading } from '../components/ui'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function DictionaryPage(props: Props) {
  const [categories, setCategories] = useState<DictionaryCategory[]>([])
  const [active, setActive] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    void (async () => {
      setLoading(true)
      try {
        const res = await invoke<{ categories: DictionaryCategory[] }>(props.settings, 'iecscope.getDataDictionary', {})
        const list = res.categories ?? []
        setCategories(list)
        setActive(list[0]?.code ?? '')
        props.onError('')
      } catch (error) {
        props.onError(error instanceof Error ? error.message : String(error))
      } finally {
        setLoading(false)
      }
    })()
  }, [props.settings, props.onError])

  const current = categories.find((item) => item.code === active)

  return (
    <div className="page">
      <Card title="字典分类">
        <div className="tabs">
          {categories.map((category) => (
            <button
              key={category.code}
              type="button"
              className={category.code === active ? 'tab active' : 'tab'}
              onClick={() => setActive(category.code)}
            >
              {category.name}
            </button>
          ))}
        </div>
      </Card>
      {loading ? (
        <Loading />
      ) : !current ? (
        <Card title="字典">
          <Empty text="没有字典数据" />
        </Card>
      ) : (
        <Card title={`${current.name}（${current.items.length}）`}>
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>编码</th>
                  <th>英文名</th>
                  <th>中文名</th>
                  <th>值</th>
                  <th>说明</th>
                </tr>
              </thead>
              <tbody>
                {current.items.map((item) => (
                  <tr key={`${item.code}-${item.value}`}>
                    <td><code className="mono">{item.code}</code></td>
                    <td>{item.name}</td>
                    <td>{item.nameZh}</td>
                    <td className="mono">{item.value}</td>
                    <td>{item.description}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}
    </div>
  )
}
