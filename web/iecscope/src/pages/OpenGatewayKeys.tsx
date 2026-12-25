import type { Settings } from '../lib/api'
import { OpenGatewayKeyManager } from '../components/OpenGatewayKeyManager'
import type { GatewayCredentialsPatch } from '../components/OpenGatewayKeyManager'

interface Props {
  settings: Settings
  onApplyCredentials: (credentials: GatewayCredentialsPatch) => void
}

/** 开放网关密钥管理页：复用连接页的密钥管理组件，仅限内网运维使用。 */
export function OpenGatewayKeysPage({ settings, onApplyCredentials }: Props) {
  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ maxWidth: 1280, margin: '0 auto' }}>
        <div style={{ marginBottom: 24 }}>
          <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>开放网关密钥管理</h1>
          <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
            管理当前 opengtw 开放网关应用的凭据签发、启停、请求签名与密钥重置（仅限内网运维使用）
          </p>
        </div>
        <OpenGatewayKeyManager
          baseUrl={settings.baseUrl}
          currentAppId={settings.appId}
          onApplyCredentials={onApplyCredentials}
        />
      </div>
    </div>
  )
}
