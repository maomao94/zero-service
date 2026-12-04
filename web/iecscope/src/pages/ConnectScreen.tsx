import { useState } from 'react'
import { Database, AlertCircle } from 'lucide-react'
import type { Settings } from '../lib/api'
import { invoke, ApiError, describeError } from '../lib/api'
import { Card, Field } from '../components/ui'

interface Props {
  settings: Settings
  onSave: (settings: Settings) => void
}

// 网关地址默认跟随当前访问地址（同源），例如通过 http://10.10.1.213:8092 打开时
// 网关就是 http://10.10.1.213:11005。
function defaultGateway(): string {
  if (typeof window === 'undefined') return ''
  const { protocol, hostname } = window.location
  return `${protocol}//${hostname}:11005`
}

export function ConnectScreen({ settings, onSave }: Props) {
  const [baseUrl, setBaseUrl] = useState(settings.baseUrl || defaultGateway())
  const [appId, setAppId] = useState(settings.appId)
  const [secret, setSecret] = useState(settings.secret)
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
          <h1 className="brand-title">动环数据台</h1>
          <p className="brand-subtitle">IEC 104 场站监控数据查询平台</p>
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
              <input
                className="text-input"
                type="password"
                placeholder="sec_xxx"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleSave()
                }}
                disabled={connecting}
              />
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
        </footer>
      </div>
    </div>
  )
}
