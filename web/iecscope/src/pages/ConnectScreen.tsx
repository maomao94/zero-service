import { useState } from 'react'
import { Alert, Button, Card, Drawer, Input } from 'antd'
import { Database, Eye, EyeOff, KeyRound } from 'lucide-react'
import type { Settings } from '../lib/api'
import { invoke, ApiError, describeError } from '../lib/api'
import { Field } from '../components/Field'
import { OpenGatewayKeyManager } from '../components/OpenGatewayKeyManager'

interface Props {
  settings: Settings
  onSave: (settings: Settings) => void
  initialError?: string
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

export function ConnectScreen({ settings, onSave, initialError }: Props) {
  const [baseUrl, setBaseUrl] = useState(settings.baseUrl || defaultGateway())
  const [appId, setAppId] = useState(settings.appId)
  const [secret, setSecret] = useState(settings.secret)
  const [signKey, setSignKey] = useState(settings.signKey)
  const [showSecret, setShowSecret] = useState(false)
  const [showSignKey, setShowSignKey] = useState(false)
  const [connecting, setConnecting] = useState(false)
  const [error, setError] = useState(initialError ?? '')
  const [keyManagerOpen, setKeyManagerOpen] = useState(false)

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
      signKey: signKey.trim(),
    }

    try {
      // 调用轻量级接口验证连接（数据字典接口无参数，响应小）
      await invoke(testSettings, 'iecscope.getDataDictionary', {})
      // 连接成功，保存设置并进入主界面
      onSave(testSettings)
    } catch (err) {
      // 连接失败，显示错误并停留在登录页
      if (err instanceof ApiError) {
        if (err.code === 130001) {
          setError('应用不存在或已停用\n请检查 App ID，或在「管理开放网关密钥」中确认该应用处于启用状态')
        } else if (err.code === 130002) {
          setError('应用密钥无效\n请检查 App Secret，或在「管理开放网关密钥」中重置密钥')
        } else if (err.code === 100401 || err.code === 130101) {
          setError('应用凭据验证失败，请检查 App ID 和 Secret 是否正确')
        } else if (err.code === 130006) {
          setError('签名校验失败\n请检查签名密钥是否与当前应用一致，或使用「管理开放网关密钥」查看最新 Sign Key')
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
          <p className="brand-subtitle">站点、链路、点位查询与实时监控</p>
        </div>

        <Card styles={{ body: { padding: 24 } }}>
          <div className="connect-form">
            {error && (
              <Alert
                type="error"
                showIcon
                closable
                message={<span style={{ whiteSpace: 'pre-wrap' }}>{error}</span>}
                onClose={() => setError('')}
                style={{ marginBottom: 16 }}
              />
            )}

            <Field label="网关地址" hint="OpenGTW API 网关地址">
              <Input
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
              <Input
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
              <Input
                type={showSecret ? 'text' : 'password'}
                placeholder="sec_xxx"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleSave()
                }}
                disabled={connecting}
                suffix={
                  <Button
                    type="text"
                    size="small"
                    aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
                    title={showSecret ? '隐藏密钥' : '显示密钥'}
                    icon={showSecret ? <EyeOff size={16} /> : <Eye size={16} />}
                    onClick={() => setShowSecret((v) => !v)}
                    disabled={connecting}
                    style={{ marginInlineEnd: -7 }}
                  />
                }
              />
            </Field>
            <Field label="签名密钥（可选）" hint="网关开启签名校验时填写，用于生成请求签名">
              <Input
                type={showSignKey ? 'text' : 'password'}
                placeholder="sk_xxx"
                value={signKey}
                onChange={(e) => setSignKey(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleSave()
                }}
                disabled={connecting}
                suffix={
                  <Button
                    type="text"
                    size="small"
                    aria-label={showSignKey ? '隐藏签名密钥' : '显示签名密钥'}
                    title={showSignKey ? '隐藏签名密钥' : '显示签名密钥'}
                    icon={showSignKey ? <EyeOff size={16} /> : <Eye size={16} />}
                    onClick={() => setShowSignKey((v) => !v)}
                    disabled={connecting}
                    style={{ marginInlineEnd: -7 }}
                  />
                }
              />
            </Field>
            <div className="connect-action">
              <Button
                type="primary"
                size="large"
                block
                onClick={() => void handleSave()}
                loading={connecting}
              >
                连接数据平台
              </Button>
              <Button
                size="large"
                block
                icon={<KeyRound size={16} />}
                onClick={() => setKeyManagerOpen(true)}
                disabled={connecting}
                style={{ marginTop: 10 }}
              >
                管理开放网关密钥
              </Button>
              <div style={{ marginTop: 8, textAlign: 'center', color: 'var(--text-3)', fontSize: 12 }}>
                首次部署可在此签发应用凭据与签名密钥，仅限内网使用
              </div>
            </div>
          </div>
        </Card>

        <footer className="connect-info">
          <small>IEC 60870-5-104 · 电力自动化数据采集</small>
          <span className="connect-slogan">AI 面前人人平等</span>
        </footer>
      </div>

      <Drawer
        title="开放网关密钥管理"
        width="min(1120px, 100vw)"
        open={keyManagerOpen}
        onClose={() => setKeyManagerOpen(false)}
        destroyOnHidden
        styles={{ body: { paddingTop: 16 } }}
      >
        <OpenGatewayKeyManager
          baseUrl={baseUrl.trim()}
          currentAppId={appId.trim()}
          onApplyCredentials={(patch) => {
            if (patch.baseUrl?.trim()) setBaseUrl(patch.baseUrl.trim())
            if (patch.appId !== undefined) setAppId(patch.appId)
            if (patch.secret !== undefined) setSecret(patch.secret)
            if (patch.signKey !== undefined) setSignKey(patch.signKey)
            setKeyManagerOpen(false)
          }}
        />
      </Drawer>
    </div>
  )
}
