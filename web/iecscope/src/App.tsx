import { useState } from 'react'
import { Alert } from 'antd'
import { Home, Building2, Link2, MapPin, MonitorSmartphone, Zap, TrendingUp, FileText, BarChart3, Terminal, BookOpen, Settings as SettingsIcon, Command, Tag, Database, Container, Upload as UploadIcon, Download as DownloadIcon, KeyRound, Repeat, Bell, X } from 'lucide-react'
import { loadSettings, saveSettings } from './lib/storage'
import type { Settings } from './lib/api'
import { ThemeToggle } from './components/ThemeToggle'
import { ConnectScreen } from './pages/ConnectScreen'
import { Dashboard } from './pages/Dashboard'
import { StationsPage } from './pages/Stations'
import { LinksPage } from './pages/Links'
import { PointsPage } from './pages/Points'
import { DevicesPage } from './pages/Devices'
import { LivePage } from './pages/Live'
import { SeriesPage } from './pages/Series'
import { RecordsPage } from './pages/Records'
import { ChangesPage } from './pages/Changes'
import { SinglePointAlarmsPage } from './pages/SinglePointAlarms'
import { StatsPage } from './pages/Stats'
import { SqlConsolePage } from './pages/SqlConsole'
import { DictionaryPage } from './pages/Dictionary'
import { CommandsPage } from './pages/Commands'
import { BusinessTypesPage } from './pages/BusinessTypes'
import { StoragePage } from './pages/Storage'
import { ServiceManagementPage } from './pages/ServiceManagement'
import { ImportCenterPage } from './pages/ImportCenter'
import { DownloadCenterPage } from './pages/DownloadCenter'
import { OpenGatewayKeysPage } from './pages/OpenGatewayKeys'
import type { GatewayCredentialsPatch } from './components'
import { LedgerType } from './types'

type Page = 'dashboard' | 'stations' | 'links' | 'points' | 'devices' | 'imports' | 'downloads' | 'live' | 'series' | 'records' | 'changes' | 'singlePointAlarms' | 'stats' | 'storage' | 'services' | 'keys' | 'sql' | 'dict' | 'commands' | 'businesstypes'

const NAV_ITEMS = [
  { key: 'dashboard' as const, label: '状态概览', icon: Home },
  { key: 'stations' as const, label: '场站概览', icon: Building2 },
  { key: 'links' as const, label: '链路目录', icon: Link2 },
  { key: 'points' as const, label: '点位管理', icon: MapPin },
  { key: 'devices' as const, label: '设备管理', icon: MonitorSmartphone },
  { key: 'imports' as const, label: '导入中心', icon: UploadIcon },
  { key: 'downloads' as const, label: '下载中心', icon: DownloadIcon },
  { key: 'businesstypes' as const, label: '业务类型', icon: Tag },
  { key: 'commands' as const, label: '控制指令', icon: Command },
  { key: 'live' as const, label: '实时快照', icon: Zap },
  { key: 'series' as const, label: '曲线分析', icon: TrendingUp },
  { key: 'records' as const, label: '原始记录', icon: FileText },
  { key: 'changes' as const, label: '变位查询', icon: Repeat },
  { key: 'singlePointAlarms' as const, label: '单点告警', icon: Bell },
  { key: 'stats' as const, label: '统计分析', icon: BarChart3 },
  { key: 'storage' as const, label: '存储运维', icon: Database },
  { key: 'services' as const, label: '服务管理', icon: Container },
  { key: 'keys' as const, label: '密钥管理', icon: KeyRound },
  { key: 'sql' as const, label: 'SQL 管理器', icon: Terminal },
  { key: 'dict' as const, label: '数据字典', icon: BookOpen },
]

// 固定标签：不允许关闭，保证标签栏至少保留一项
const AFFIX_PAGES: Page[] = ['dashboard']

export function App() {
  const [settings, setSettings] = useState<Settings>(() => loadSettings())
  const [page, setPage] = useState<Page>('dashboard')
  // 已打开的页面标签，页面组件保持挂载以保留各自的查询条件与结果
  const [openPages, setOpenPages] = useState<Page[]>(['dashboard'])
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [errorMessage, setErrorMessage] = useState('')
  const [showSettings, setShowSettings] = useState(false)
  const [importPreset, setImportPreset] = useState<{ ledgerType: LedgerType; nonce: number } | undefined>()

  const configured = settings.baseUrl.trim() && settings.appId.trim() && settings.secret.trim()

  // 打开页面：已打开则仅切换，未打开则追加标签
  function openPage(target: Page) {
    setOpenPages((prev) => (prev.includes(target) ? prev : [...prev, target]))
    setPage(target)
  }

  // 关闭标签：固定标签不可关闭；关闭当前页时优先切换到左侧标签
  function closePage(target: Page) {
    if (AFFIX_PAGES.includes(target)) return
    const index = openPages.indexOf(target)
    if (index === -1) return
    const remaining = openPages.filter((item) => item !== target)
    setOpenPages(remaining)
    if (page === target) {
      const fallback = remaining[Math.max(index - 1, 0)] ?? AFFIX_PAGES[0]
      setPage(fallback)
    }
  }

  function handleSaveSettings(newSettings: Settings) {
    saveSettings(newSettings)
    setSettings(newSettings)
    setErrorMessage('')
    setShowSettings(false)
  }

  function handleApplyCredentials(patch: GatewayCredentialsPatch) {
    const next: Settings = {
      ...settings,
      baseUrl: patch.baseUrl?.trim() || settings.baseUrl,
      appId: patch.appId ?? settings.appId,
      secret: patch.secret ?? settings.secret,
      signKey: patch.signKey ?? settings.signKey,
    }
    saveSettings(next)
    setSettings(next)
    setErrorMessage('')
  }

  // 增强的错误处理：检测认证错误并自动跳转登录页
  function handleError(message: string) {
    // 仅根据错误码判断，不依赖网关返回的 message 文案。
    const authErrorCodes = [100110, 100401, 130001, 130002, 130006, 130101]
    const codeMatch = message.match(/\[(\d+)\]/)
    const code = codeMatch ? Number(codeMatch[1]) : null
    const hasAuthError = code !== null && authErrorCodes.includes(code)

    if (hasAuthError) {
      // 保留网关地址，便于在连接页重新填写或签入新凭据。
      const emptySettings: Settings = { baseUrl: settings.baseUrl, appId: '', secret: '', signKey: '' }
      saveSettings(emptySettings)
      setSettings(emptySettings)
      let reason = '认证失败或凭据已失效，请重新登录'
      if (code === 130001) reason = '应用不存在或已停用，请确认应用状态后重新登录'
      else if (code === 130002) reason = '应用密钥无效，请检查或重置应用密钥后重新登录'
      else if (code === 130006) reason = '签名校验失败，请检查或重新获取签名密钥后重新登录'
      setErrorMessage(reason)
      setShowSettings(false) // 确保显示登录页而不是设置面板
    } else {
      // 其他业务错误，正常显示
      setErrorMessage(message)
    }
  }

  if (!configured || showSettings) {
    return (
      <ConnectScreen
        settings={settings}
        onSave={handleSaveSettings}
        initialError={!configured ? errorMessage : undefined}
      />
    )
  }

  // 页面只渲染一次并保持挂载，切换标签时仅隐藏非激活页面
  function renderPage(target: Page, active: boolean) {
    switch (target) {
      case 'dashboard':
        return (
          <Dashboard settings={settings} onNavigate={(p) => openPage(p as Page)} onError={handleError} />
        )
      case 'stations':
        return (
          <StationsPage
            settings={settings}
            onError={handleError}
            onOpenLinks={(id) => {
              setStationId(id)
              setLinkId('')
              openPage('links')
            }}
            onOpenPoints={(id) => {
              setStationId(id)
              setLinkId('')
              openPage('points')
            }}
            onOpenDevices={(id) => {
              setStationId(id)
              setLinkId('')
              openPage('devices')
            }}
          />
        )
      case 'links':
        return (
          <LinksPage
            settings={settings}
            stationId={stationId}
            onStationChange={setStationId}
            onError={handleError}
            onOpenPoints={(station, link) => {
              setStationId(station)
              setLinkId(link)
              openPage('points')
            }}
            onOpenDevices={(station, link) => {
              setStationId(station)
              setLinkId(link)
              openPage('devices')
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
            onError={handleError}
            onOpenImport={(ledgerType) => {
              setImportPreset({ ledgerType, nonce: Date.now() })
              openPage('imports')
            }}
            onOpenDownloads={() => openPage('downloads')}
            onOpenLinks={(station) => {
              setStationId(station)
              setLinkId('')
              openPage('links')
            }}
          />
        )
      case 'devices':
        return (
          <DevicesPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onError={handleError}
            onOpenImport={(ledgerType) => {
              setImportPreset({ ledgerType, nonce: Date.now() })
              openPage('imports')
            }}
            onOpenDownloads={() => openPage('downloads')}
          />
        )
      case 'imports':
        return (
          <ImportCenterPage
            settings={settings}
            onError={handleError}
            preset={importPreset}
          />
        )
      case 'downloads':
        return <DownloadCenterPage settings={settings} onError={handleError} active={page === 'downloads'} />
      case 'live':
        return <LivePage settings={settings} onError={handleError} />
      case 'series':
        return <SeriesPage settings={settings} onError={handleError} />
      case 'records':
        return <RecordsPage settings={settings} onError={handleError} />
      case 'changes':
        return <ChangesPage settings={settings} onError={handleError} />
      case 'singlePointAlarms':
        return <SinglePointAlarmsPage settings={settings} onError={handleError} />
      case 'stats':
        return (
          <StatsPage
            settings={settings}
            stationId={stationId}
            linkId={linkId}
            onStationChange={setStationId}
            onLinkChange={setLinkId}
            onError={handleError}
          />
        )
      case 'sql':
        return <SqlConsolePage settings={settings} onError={handleError} />
      case 'storage':
        return <StoragePage settings={settings} onError={handleError} active={active} />
      case 'services':
        return <ServiceManagementPage settings={settings} onError={handleError} />
      case 'keys':
        return <OpenGatewayKeysPage settings={settings} onApplyCredentials={handleApplyCredentials} />
      case 'dict':
        return <DictionaryPage settings={settings} onError={handleError} />
      case 'commands':
        return <CommandsPage settings={settings} onError={handleError} />
      case 'businesstypes':
        return <BusinessTypesPage settings={settings} onError={handleError} />
      default:
        return null
    }
  }

  return (
    <div className="app-layout">
      <aside className="app-sidebar">
        <div className="sidebar-header">
          <h2>IEC 104 监控平台</h2>
          <p className="sidebar-subtitle">IEC 104 · 电力自动化</p>
        </div>
        <nav className="sidebar-nav">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon
            return (
              <button
                key={item.key}
                type="button"
                className={`nav-item ${page === item.key ? 'active' : ''}`}
                onClick={() => openPage(item.key)}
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
        <div className="app-tabs" role="tablist" aria-label="页面标签">
          {openPages.map((key) => {
            const item = NAV_ITEMS.find((nav) => nav.key === key)
            if (!item) return null
            const Icon = item.icon
            const closable = !AFFIX_PAGES.includes(key)
            return (
              <div
                key={key}
                role="tab"
                aria-selected={page === key}
                tabIndex={0}
                className={`app-tab ${page === key ? 'active' : ''}`}
                onClick={() => setPage(key)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault()
                    setPage(key)
                  }
                }}
                onAuxClick={(event) => {
                  // 中键关闭，与浏览器标签页习惯一致
                  if (event.button === 1) closePage(key)
                }}
              >
                <Icon size={14} className="app-tab-icon" />
                <span className="app-tab-label">{item.label}</span>
                {closable && (
                  <button
                    type="button"
                    className="app-tab-close"
                    aria-label={`关闭 ${item.label}`}
                    title={`关闭 ${item.label}`}
                    onClick={(event) => {
                      event.stopPropagation()
                      closePage(key)
                    }}
                  >
                    <X size={12} />
                  </button>
                )}
              </div>
            )
          })}
        </div>

        {errorMessage && (
          <div className="app-error-bar">
            <Alert
              type="error"
              showIcon
              closable
              message={errorMessage}
              onClose={() => setErrorMessage('')}
            />
          </div>
        )}

        <div className="app-panes">
          {openPages.map((key) => (
            <div key={key} className="tab-pane" hidden={page !== key}>
              {renderPage(key, page === key)}
            </div>
          ))}
        </div>
      </main>
    </div>
  )
}

export default App
