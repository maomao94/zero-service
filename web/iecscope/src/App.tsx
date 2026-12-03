import { useCallback, useMemo, useState } from 'react'
import { Activity, BarChart3, Database, FileSearch, Gauge, Layers, ListTree, Plug, Radio, Settings as SettingsIcon, Terminal, Waves } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import type { Settings } from './lib/api'
import { loadSettings, saveSettings } from './lib/storage'
import { StationsPage } from './pages/Stations'
import { LinksPage } from './pages/Links'
import { PointsPage } from './pages/Points'
import { LivePage } from './pages/Live'
import { SeriesPage } from './pages/Series'
import { RecordsPage } from './pages/Records'
import { StatsPage } from './pages/Stats'
import { SqlConsolePage } from './pages/SqlConsole'
import { DictionaryPage } from './pages/Dictionary'

type PageKey = 'stations' | 'links' | 'points' | 'live' | 'series' | 'records' | 'stats' | 'sql' | 'dictionary'

interface NavItem {
  key: PageKey
  label: string
  icon: LucideIcon
  hint: string
}

const NAV: NavItem[] = [
  { key: 'stations', label: '站点概览', icon: Gauge, hint: '站点规模与活跃点位' },
  { key: 'links', label: '装置目录', icon: Layers, hint: '采集链路与点位规模' },
  { key: 'points', label: '点位目录', icon: ListTree, hint: '按站点/装置/类型检索' },
  { key: 'live', label: '实时快照', icon: Radio, hint: '最新值与品质' },
  { key: 'series', label: '曲线分析', icon: Waves, hint: '降采样时间序列' },
  { key: 'records', label: '原始记录', icon: FileSearch, hint: '排查、审计与回放' },
  { key: 'stats', label: '统计分析', icon: BarChart3, hint: '类型/点位/累计量/模拟量' },
  { key: 'sql', label: 'SQL 管理器', icon: Terminal, hint: '只读 SQL 自助查询' },
  { key: 'dictionary', label: '数据字典', icon: Database, hint: '点位类型与品质编码' },
]

export default function App() {
  const [settings, setSettings] = useState<Settings>(() => loadSettings())
  const [page, setPage] = useState<PageKey>('stations')
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [error, setError] = useState('')
  const [showSettings, setShowSettings] = useState(false)

  const onError = useCallback((message: string) => setError(message), [])

  const update = useCallback((patch: Partial<Settings>) => {
    setSettings((prev) => {
      const next = { ...prev, ...patch }
      saveSettings(next)
      return next
    })
  }, [])

  const current = NAV.find((item) => item.key === page) ?? NAV[0]
  const configured = settings.appId.trim() !== '' && settings.secret.trim() !== ''

  const content = useMemo(() => {
    switch (page) {
      case 'stations':
        return <StationsPage settings={settings} onError={onError} onOpenLinks={(id) => { setStationId(id); setPage('links') }} />
      case 'links':
        return (
          <LinksPage
            settings={settings}
            stationId={stationId}
            onStationChange={setStationId}
            onError={onError}
            onOpenPoints={(station, link) => {
              setStationId(station)
              setLinkId(link)
              setPage('points')
            }}
          />
        )
      case 'points':
        return (
          <PointsPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={onError}
          />
        )
      case 'live':
        return (
          <LivePage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={onError}
          />
        )
      case 'series':
        return <SeriesPage settings={settings} onError={onError} />
      case 'records':
        return <RecordsPage settings={settings} onError={onError} />
      case 'stats':
        return (
          <StatsPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={onError}
          />
        )
      case 'sql':
        return <SqlConsolePage settings={settings} onError={onError} />
      case 'dictionary':
        return <DictionaryPage settings={settings} onError={onError} />
      default:
        return null
    }
  }, [page, settings, stationId, linkId, onError])

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand">
          <span className="brand-mark">
            <Activity size={18} />
          </span>
          <div>
            <b>动环数据台</b>
            <small>IEC 104 · 数采数据查询</small>
          </div>
        </div>
        <div className="topbar-tags">
          <span className="tag module-tag">动环</span>
          <span className="tag muted">IEC104</span>
          <span className={`tag ${configured ? 'ok' : 'warn'}`}>{configured ? '凭据已配置' : '未配置凭据'}</span>
        </div>
        <button type="button" className="button ghost" onClick={() => setShowSettings((value) => !value)}>
          <SettingsIcon size={15} /> 连接设置
        </button>
      </header>

      {showSettings && (
        <section className="settings-panel">
          <div className="settings-grid">
            <label className="field">
              <span className="field-label">网关地址</span>
              <input
                className="text-input"
                placeholder="留空表示同源（nginx 反代 /v1/）"
                value={settings.baseUrl}
                onChange={(event) => update({ baseUrl: event.target.value })}
              />
            </label>
            <label className="field">
              <span className="field-label">App ID</span>
              <input
                className="text-input mono"
                placeholder="动环只读应用 appId"
                value={settings.appId}
                onChange={(event) => update({ appId: event.target.value.trim() })}
              />
            </label>
            <label className="field">
              <span className="field-label">App Secret</span>
              <input
                className="text-input mono"
                type="password"
                placeholder="应用密钥，仅保存在当前浏览器"
                value={settings.secret}
                onChange={(event) => update({ secret: event.target.value.trim() })}
              />
            </label>
          </div>
          <p className="settings-hint">
            凭据仅保存在当前浏览器 localStorage，适用于测试环境。建议为动环单独创建只读应用，停用后该工作台立即失效。
          </p>
        </section>
      )}

      <div className="layout">
        <nav className="sidebar">
          {NAV.map((item) => {
            const Icon = item.icon
            return (
              <button
                key={item.key}
                type="button"
                className={page === item.key ? 'nav-item active' : 'nav-item'}
                onClick={() => setPage(item.key)}
              >
                <Icon size={16} />
                <span>
                  <b>{item.label}</b>
                  <small>{item.hint}</small>
                </span>
              </button>
            )
          })}
        </nav>
        <main className="content">
          <div className="page-head">
            <div>
              <span className="eyebrow">动环数据台</span>
              <h1>{current.label}</h1>
              <p>{current.hint}</p>
            </div>
            <div className="breadcrumbs">
              {stationId && <span className="tag">站点 {stationId}</span>}
              {linkId && <span className="tag">装置 {linkId}</span>}
              {(stationId || linkId) && (
                <button
                  type="button"
                  className="button ghost small"
                  onClick={() => {
                    setStationId('')
                    setLinkId('')
                  }}
                >
                  清除筛选
                </button>
              )}
            </div>
          </div>

          {!configured && (
            <div className="notice">
              <Plug size={16} />
              <span>尚未配置动环应用凭据。点击右上角「连接设置」填写 App ID 与 Secret 后再查询。</span>
            </div>
          )}
          {error && (
            <div className="error-box" role="alert">
              <span>{error}</span>
              <button type="button" className="button ghost small" onClick={() => setError('')}>
                关闭
              </button>
            </div>
          )}

          {content}
        </main>
      </div>
      <footer className="footer">
        <span>动环数据台 · IEC 104 只读查询</span>
        <span>凭据仅存于本浏览器</span>
      </footer>
    </div>
  )
}
