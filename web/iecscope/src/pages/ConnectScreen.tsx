import { useState } from 'react'
import { Database, AlertCircle, Eye, EyeOff } from 'lucide-react'
import type { Settings } from '../lib/api'
import { invoke, ApiError, describeError } from '../lib/api'
import { Card, Field } from '../components/ui'

interface Props {
  settings: Settings
  onSave: (settings: Settings) => void
}

// 网关地址默认跟随当前访问地址：
//   - 同源部署（如 1.213 通过 nginx :8000 提供 /iecscope/ 且代理 /v1/）直接用 origin；
//   - 本地工作台/动环在 8091/8092 独立端口，但 /v1/ 由 80 端口 nginx 代理，回落 80。
function defaultGateway(): string {
  if (typeof window === 'undefined') return ''
  const { protocol, hostname, port } = window.location
  if (port === '8091' || port === '8092') return `${protocol}//${hostname}`
  return `${protocol}//${hostname}${port ? `:${port}` : ''}`
}

export function ConnectScreen({ settings, onSave }: Props) {
  const [baseUrl, setBaseUrl] = useState(settings.baseUrl || defaultGateway())
  const [appId, setAppId] = useState(settings.appId)
  const [secret, setSecret] = useState(settings.secret)
  const [showSecret, setShowSecret] = useState(false)
  const [connecting, setConnecting] = useState(false)
  const [error, setError] = useState('')

  async function handleSave() {
    // 基本校验
    if (!baseUrl.trim()) {
      setError('请输入网关地址')
      return
    }
    if (!appId.trim() || !secret.trim()) {
      setError('请输入应用凭据')
      return
    }

    // 验证连接
    setConnecting(true)
    setError('')

    const testSettings: Settings = {
      baseUrl: baseUrl.trim(),
      appId: appId.trim(),
      secret: secret.trim(),
    }

    try {
      // 调用轻量级接口验证连接（数据字典接口无参数，响应小）
      await invoke(testSettings, 'iecscope.getDataDictionary', {})
      // 连接成功，保存设置并进入主界面
      onSave(testSettings)
    } catch (err) {
      // 连接失败，显示错误并停留在登录页
      if (err instanceof ApiError) {
        if (err.code === 100401 || err.code === 130101) {
          setError('应用凭据验证失败，请检查 App ID 和 Secret 是否正确')
        } else if (err.code === -1 && err.message.includes('fetch')) {
          setError(`无法连接到网关：${baseUrl}\n请检查网关地址是否正确，以及网络是否可达`)
        } else {
          setError(describeError(err))
        }
      } else {
        setError(describeError(err))
      }
    } finally {
      setConnecting(false)
    }
  }

  return (
    <div className="connect-screen">
      <div className="connect-container">
        <div className="connect-brand">
          <div className="brand-icon">
            <Database size={36} strokeWidth={1.5} />
          </div>
          <h1 className="brand-title">IEC 104 监控平台</h1>
          <p className="brand-subtitle">站点、装置、点位查询与实时监控</p>
        </div>

        <Card title="">
          <div className="connect-form">
            {error && (
              <div className="error-box" style={{ marginBottom: '16px' }}>
                <AlertCircle size={16} />
                <span style={{ flex: 1, whiteSpace: 'pre-wrap' }}>{error}</span>
                <button
                  type="button"
                  className="button ghost small"
                  onClick={() => setError('')}
                  style={{ marginLeft: '8px' }}
                >
                  关闭
                </button>
              </div>
            )}

            <Field label="网关地址" hint="OpenGTW API 网关地址">
              <input
                className="text-input"
                type="text"
                placeholder="http://hostname:11005"
                value={baseUrl}
                onChange={(e) => setBaseUrl(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleSave()
                }}
                disabled={connecting}
              />
            </Field>
            <Field label="应用标识" hint="Application ID">
              <input
                className="text-input"
                type="text"
                placeholder="app_xxx"
                value={appId}
                onChange={(e) => setAppId(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleSave()
                }}
                disabled={connecting}
              />
            </Field>
            <Field label="应用密钥" hint="Application Secret">
              <div className="input-with-toggle">
                <input
                  className="text-input"
                  type={showSecret ? 'text' : 'password'}
                  placeholder="sec_xxx"
                  value={secret}
                  onChange={(e) => setSecret(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') void handleSave()
                  }}
                  disabled={connecting}
                />
                <button
                  type="button"
                  className="input-toggle"
                  aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                  title={showSecret ? '隐藏密钥' : '显示密钥'}
                  onClick={() => setShowSecret((v) => !v)}
                  disabled={connecting}
                  tabIndex={-1}
                >
                  {showSecret ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
            </Field>
            <div className="connect-action">
              <button
                type="button"
                className="button primary large"
                onClick={() => void handleSave()}
                disabled={connecting}
              >
                {connecting ? '正在验证连接…' : '连接数据平台'}
              </button>
            </div>
          </div>
        </Card>

        <footer className="connect-info">
          <small>IEC 60870-5-104 · 电力自动化数据采集</small>
          <span className="connect-slogan">AI 面前人人平等</span>
        </footer>
      </div>
    </div>
  )
}
