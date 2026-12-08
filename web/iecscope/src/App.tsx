import { useState } from 'react'
import { Home, Building2, Link2, MapPin, Activity, MonitorSmartphone, Zap, TrendingUp, FileText, BarChart3, Terminal, BookOpen, Settings as SettingsIcon, Command, Tag } from 'lucide-react'
import { loadSettings, saveSettings } from './lib/storage'
import type { Settings } from './lib/api'
import { useTheme } from './hooks/useTheme'
import { ThemeToggle } from './components/ThemeToggle'
import { ConnectScreen } from './pages/ConnectScreen'
import { Dashboard } from './pages/Dashboard'
import { StationsPage } from './pages/Stations'
import { LinksPage } from './pages/Links'
import { PointsPage } from './pages/Points'
import { TimeSeriesPointsPage } from './pages/TimeSeriesPoints'
import { DevicesPage } from './pages/Devices'
import { LivePage } from './pages/Live'
import { SeriesPage } from './pages/Series'
import { RecordsPage } from './pages/Records'
import { StatsPage } from './pages/Stats'
import { SqlConsolePage } from './pages/SqlConsole'
import { DictionaryPage } from './pages/Dictionary'
import { CommandsPage } from './pages/Commands'
import { BusinessTypesPage } from './pages/BusinessTypes'
import { ErrorAlert } from './components/ErrorAlert'

type Page = 'dashboard' | 'stations' | 'links' | 'points' | 'tspoints' | 'devices' | 'live' | 'series' | 'records' | 'stats' | 'sql' | 'dict' | 'commands' | 'businesstypes'

const NAV_ITEMS = [
  { key: 'dashboard' as const, label: '状态概览', icon: Home },
  { key: 'stations' as const, label: '场站概览', icon: Building2 },
  { key: 'links' as const, label: '装置目录', icon: Link2 },
  { key: 'points' as const, label: '点位映射', icon: MapPin },
  { key: 'tspoints' as const, label: '时序点位', icon: Activity },
  { key: 'devices' as const, label: '设备管理', icon: MonitorSmartphone },
  { key: 'businesstypes' as const, label: '业务类型', icon: Tag },
  { key: 'commands' as const, label: '控制指令', icon: Command },
  { key: 'live' as const, label: '实时快照', icon: Zap },
  { key: 'series' as const, label: '曲线分析', icon: TrendingUp },
  { key: 'records' as const, label: '原始记录', icon: FileText },
  { key: 'stats' as const, label: '统计分析', icon: BarChart3 },
  { key: 'sql' as const, label: 'SQL 管理器', icon: Terminal },
  { key: 'dict' as const, label: '数据字典', icon: BookOpen },
]

export function App() {
  const [settings, setSettings] = useState<Settings>(() => loadSettings())
  const [page, setPage] = useState<Page>('dashboard')
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [errorMessage, setErrorMessage] = useState('')
  const [showSettings, setShowSettings] = useState(false)

  // 初始化主题系统
  useTheme()

  const configured = settings.baseUrl.trim() && settings.appId.trim() && settings.secret.trim()

  function handleSaveSettings(newSettings: Settings) {
    saveSettings(newSettings)
    setSettings(newSettings)
    setShowSettings(false)
  }

  // 增强的错误处理：检测认证错误并自动跳转登录页
  function handleError(message: string) {
    // 认证相关错误码：100401(未认证)、130101(应用已停用)
    const authErrorCodes = [100401, 130101]
    const hasAuthError = authErrorCodes.some(code => message.includes(`[${code}]`))

    if (hasAuthError) {
      // 认证失败，清除设置并返回登录页
      const emptySettings: Settings = { baseUrl: '', appId: '', secret: '' }
      saveSettings(emptySettings)
      setSettings(emptySettings)
      setErrorMessage('认证失败或凭据已失效，请重新登录')
      setShowSettings(false) // 确保显示登录页而不是设置面板
    } else {
      // 其他业务错误，正常显示
      setErrorMessage(message)
    }
  }

  if (!configured || showSettings) {
    return <ConnectScreen settings={settings} onSave={handleSaveSettings} />
  }

  return (
    <div className="app-layout">
      <aside className="app-sidebar">
        <div className="sidebar-header">
          <h2>动环数据台</h2>
          <p>IEC 104</p>
        </div>
        <nav className="sidebar-nav">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon
            return (
              <button
                key={item.key}
                type="button"
                className={`nav-item ${page === item.key ? 'active' : ''}`}
                onClick={() => setPage(item.key)}
              >
                <Icon size={18} className="nav-icon" />
                <span className="nav-label">{item.label}</span>
              </button>
            )
          })}
        </nav>
        <div className="sidebar-footer">
          <ThemeToggle />
          <button type="button" className="nav-item" onClick={() => setShowSettings(true)}>
            <SettingsIcon size={18} className="nav-icon" />
            <span className="nav-label">连接设置</span>
          </button>
        </div>
      </aside>

      <main className="app-main">
        {errorMessage && <ErrorAlert message={errorMessage} onDismiss={() => setErrorMessage('')} />}

        {page === 'dashboard' && (
          <Dashboard settings={settings} onNavigate={(p) => setPage(p as Page)} onError={handleError} />
        )}
        {page === 'stations' && (
          <StationsPage
            settings={settings}
            onError={handleError}
            onOpenLinks={(id) => {
              setStationId(id)
              setPage('links')
            }}
          />
        )}
        {page === 'links' && (
          <LinksPage
            settings={settings}
            stationId={stationId}
            onStationChange={setStationId}
            onError={handleError}
            onOpenPoints={(station, link) => {
              setStationId(station)
              setLinkId(link)
              setPage('points')
            }}
          />
        )}
        {page === 'points' && (
          <PointsPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={handleError}
          />
        )}
        {page === 'tspoints' && (
          <TimeSeriesPointsPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={handleError}
          />
        )}
        {page === 'devices' && <DevicesPage settings={settings} onError={handleError} />}
        {page === 'live' && (
          <LivePage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={handleError}
          />
        )}
        {page === 'series' && <SeriesPage settings={settings} onError={handleError} />}
        {page === 'records' && <RecordsPage settings={settings} onError={handleError} />}
        {page === 'stats' && (
          <StatsPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={handleError}
          />
        )}
        {page === 'sql' && <SqlConsolePage settings={settings} onError={handleError} />}
        {page === 'dict' && <DictionaryPage settings={settings} onError={handleError} />}
        {page === 'commands' && <CommandsPage settings={settings} onError={handleError} />}
        {page === 'businesstypes' && <BusinessTypesPage settings={settings} onError={handleError} />}
      </main>
    </div>
  )
}

export default App
