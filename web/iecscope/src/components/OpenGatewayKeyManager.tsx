import { useEffect, useRef, useState } from 'react'
import {
  Alert,
  Avatar,
  Button,
  Card,
  Checkbox,
  Dropdown,
  Empty,
  Input,
  Modal,
  Radio,
  Select,
  Space,
  Tag,
  message,
} from 'antd'
import {
  CheckCircleOutlined,
  CopyOutlined,
  EyeOutlined,
  KeyOutlined,
  MoreOutlined,
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  StopOutlined,
} from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import {
  adminRequest,
  createAdminToken,
  describeAdminFailure,
  formatEpochSeconds,
  readTokenExpiry,
} from '../lib/openAdmin'
import type {
  AdminResult,
  AppListData,
  AppRecord,
  CreateAppData,
  DisableAppData,
  GeneratedAdminToken,
  ResetSecretData,
  RevealSignKeyData,
} from '../lib/openAdmin'
import { formatDisplayTime } from '../lib/format'
import { copyText } from '../lib/clipboard'
import { loadAdminToken, saveAdminToken } from '../lib/storage'
import { CopyableText } from './CopyableText'
import { ResizableTable } from './ResizableTable'
import { StatusTag } from './StatusTag'

export interface GatewayCredentialsPatch {
  baseUrl?: string
  appId?: string
  secret?: string
  signKey?: string
}

export interface OpenGatewayKeyManagerProps {
  /** 当前连接页/连接设置中的网关地址，作为管理面地址默认值。 */
  baseUrl: string
  /** 当前连接的应用 ID，用于仅回填签名密钥时判断是否同一应用。 */
  currentAppId?: string
  /** 填入当前连接设置；未提供时隐藏回填按钮。 */
  onApplyCredentials?: (credentials: GatewayCredentialsPatch) => void
}

type AuthMode = 'token' | 'secret'

interface CredentialNotice {
  title: string
  hint: string
  appId: string
  /** 获取该凭据时已验证可用的管理面地址，填入连接设置时一并同步为网关地址。 */
  baseUrl?: string
  secret?: string
  signKey?: string
}

const EXPIRE_OPTIONS = [
  { label: '1 小时', value: 1 },
  { label: '8 小时', value: 8 },
  { label: '24 小时', value: 24 },
]

function getConfirmContainer(): HTMLElement {
  // 密钥管理抽屉打开时，把确认弹窗挂到抽屉内容区，使弹窗在卡片/抽屉内居中。
  return document.querySelector<HTMLElement>('.ant-drawer-open .ant-drawer-content-wrapper') ?? document.body
}

// 默认预填与仓库内 opengtw/gateway 测试配置一致的 AccessSecret；部署环境可用 VITE_OPENAPI_ADMIN_SECRET 覆盖。
const DEFAULT_ADMIN_SECRET = (import.meta.env.VITE_OPENAPI_ADMIN_SECRET || '629c6233-1a76-471b-bd25-b87208762219').trim()

const STATUS_OPTIONS = [
  { label: '全部状态', value: 0 },
  { label: '启用', value: 1 },
  { label: '停用', value: 2 },
]

/**
 * 开放网关密钥管理（仅限内网运维使用）。
 *
 * 直接调用当前 opengtw 的 /open-admin/v1 管理接口，支持应用创建、启停、
 * 签名开关、密钥重置与查看 signKey；所有管理请求均在浏览器直连网关完成。
 */
export function OpenGatewayKeyManager(props: OpenGatewayKeyManagerProps) {
  const [adminBaseUrl, setAdminBaseUrl] = useState(props.baseUrl)
  const [authMode, setAuthMode] = useState<AuthMode>('token')
  const [adminToken, setAdminToken] = useState(() => loadAdminToken())
  const [secretInput, setSecretInput] = useState(DEFAULT_ADMIN_SECRET)
  const [expireHours, setExpireHours] = useState(8)
  const [signing, setSigning] = useState(false)
  const [authExpanded, setAuthExpanded] = useState(true)

  const [apps, setApps] = useState<AppRecord[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [statusFilter, setStatusFilter] = useState(0)
  const [loading, setLoading] = useState(false)
  const [verified, setVerified] = useState(false)
  const [adminError, setAdminError] = useState('')
  const [notice, setNotice] = useState<CredentialNotice | null>(null)

  const [createOpen, setCreateOpen] = useState(false)
  const [createName, setCreateName] = useState('')
  const [createRemark, setCreateRemark] = useState('')
  const [createSignRequired, setCreateSignRequired] = useState(false)
  const [creating, setCreating] = useState(false)

  const seqRef = useRef(0)
  const bootedRef = useRef(false)
  const lastBaseRef = useRef(props.baseUrl)

  // 连接页的网关地址变化时同步管理面地址，并清空旧列表避免误操作。
  useEffect(() => {
    if (lastBaseRef.current === props.baseUrl) return
    lastBaseRef.current = props.baseUrl
    seqRef.current += 1
    setLoading(false)
    setAdminBaseUrl(props.baseUrl)
    setVerified(false)
    setApps([])
    setTotal(0)
    setAdminError('')
    setNotice(null)
  }, [props.baseUrl])

  // 首次挂载时如浏览器已保存管理 Token，则自动验证并加载列表。
  useEffect(() => {
    if (bootedRef.current) return
    bootedRef.current = true
    if (adminToken.trim() && adminBaseUrl.trim()) {
      void loadApps({ page: 1, token: adminToken })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  async function loadApps(options: {
    page?: number
    size?: number
    keyword?: string
    status?: number
    token?: string
    baseUrl?: string
  } = {}): Promise<boolean> {
    const base = (options.baseUrl ?? adminBaseUrl).trim()
    const token = (options.token ?? adminToken).trim()
    if (!base) {
      seqRef.current += 1
      setLoading(false)
      setVerified(false)
      setAuthExpanded(true)
      setAdminError('请填写管理面地址（例如 http://host:11005）')
      return false
    }
    if (!token) {
      seqRef.current += 1
      setLoading(false)
      setVerified(false)
      setAuthExpanded(true)
      setAdminError('请填写管理 JWT，或填写 AccessSecret 在本地签发管理 Token')
      return false
    }
    const page = options.page ?? pageNum
    const size = options.size ?? pageSize
    const nextKeyword = (options.keyword ?? keyword).trim()
    const nextStatus = options.status ?? statusFilter
    const seq = ++seqRef.current
    setLoading(true)
    setAdminError('')
    const result = await adminRequest<AppListData>({
      baseUrl: base,
      token,
      path: '/open-admin/v1/app/list',
      query: {
        keyword: nextKeyword,
        status: nextStatus || undefined,
        pageNum: page,
        pageSize: size,
      },
    })
    if (seq !== seqRef.current) return false
    setLoading(false)
    if (!result.ok || !result.data) {
      setVerified(false)
      setAuthExpanded(true)
      setAdminError(describeAdminFailure(result, token))
      return false
    }
    const data = result.data
    const items = Array.isArray(data.items) ? data.items : []
    const nextTotal = Number(data.total ?? 0)
    setApps(items)
    setTotal(Number.isFinite(nextTotal) ? nextTotal : 0)
    const responsePage = Number(data.pageNum ?? page)
    const responseSize = Number(data.pageSize ?? size)
    setPageNum(Number.isFinite(responsePage) && responsePage > 0 ? responsePage : page)
    setPageSize(Number.isFinite(responseSize) && responseSize > 0 ? responseSize : size)
    setVerified(true)
    setAuthExpanded(false)
    saveAdminToken(token)
    return true
  }

  function handleAdminBaseUrlChange(value: string) {
    seqRef.current += 1
    setLoading(false)
    setAdminBaseUrl(value)
    setVerified(false)
    setApps([])
    setTotal(0)
    setAdminError('')
  }

  function handleTokenChange(value: string) {
    seqRef.current += 1
    setLoading(false)
    setAdminToken(value)
    setVerified(false)
    setApps([])
    setTotal(0)
    setAdminError('')
  }

  async function handleGenerateToken() {
    if (!secretInput.trim()) {
      message.warning('请填写 JwtAuth.AccessSecret')
      return
    }
    let generated: GeneratedAdminToken
    try {
      generated = createAdminToken(secretInput, { expireSeconds: expireHours * 3600 })
    } catch (error) {
      message.error(error instanceof Error ? error.message : String(error))
      return
    }
    setSigning(true)
    try {
      setAdminToken(generated.token)
      setVerified(false)
      setAdminError('')
      const ok = await loadApps({ page: 1, token: generated.token })
      if (ok) {
        message.success(
          `已在本地签发管理 JWT（有效期至 ${formatEpochSeconds(generated.expireAt)}），AccessSecret 未落盘`,
        )
      }
    } finally {
      setSigning(false)
    }
  }

  function handleClearAdminAuth() {
    setAdminToken('')
    setSecretInput(DEFAULT_ADMIN_SECRET)
    setApps([])
    setTotal(0)
    setPageNum(1)
    setKeyword('')
    setKeywordInput('')
    setStatusFilter(0)
    setVerified(false)
    setAuthExpanded(true)
    setAdminError('')
    setNotice(null)
    seqRef.current += 1
    setLoading(false)
    saveAdminToken('')
    message.success('已清除管理凭据')
  }

  function showAdminFailure(result: AdminResult<unknown>) {
    const text = describeAdminFailure(result, adminToken)
    if (result.code === 100110) {
      setVerified(false)
      setAuthExpanded(true)
      setAdminError(text)
    }
    message.error(text)
  }

  function handleSearch() {
    const nextKeyword = keywordInput.trim()
    setKeyword(nextKeyword)
    setPageNum(1)
    void loadApps({ page: 1, keyword: nextKeyword, status: statusFilter })
  }

  function handleKeywordChange(value: string) {
    setKeywordInput(value)
    if (!value && keyword) {
      setKeyword('')
      setPageNum(1)
      void loadApps({ page: 1, keyword: '' })
    }
  }

  function handleStatusChange(value: number) {
    setStatusFilter(value)
    setPageNum(1)
    void loadApps({ page: 1, status: value, keyword })
  }

  function handleReload() {
    void loadApps({ page: pageNum, size: pageSize })
  }

  function openCreateModal() {
    setCreateName('')
    setCreateRemark('')
    setCreateSignRequired(false)
    setCreateOpen(true)
  }

  async function handleCreate() {
    if (creating) return
    if (!createName.trim()) {
      message.warning('请输入应用名称')
      return
    }
    if (!verified) {
      message.warning('请先验证管理 JWT 并加载应用列表')
      return
    }
    setCreating(true)
    const result = await adminRequest<CreateAppData>({
      baseUrl: adminBaseUrl.trim(),
      token: adminToken.trim(),
      path: '/open-admin/v1/app/create',
      method: 'POST',
      body: {
        name: createName.trim(),
        remark: createRemark.trim(),
        signRequired: createSignRequired,
      },
    })
    setCreating(false)
    if (!result.ok || !result.data) {
      showAdminFailure(result)
      return
    }
    const data = result.data
    setCreateOpen(false)
    setNotice({
      title: '应用已创建',
      hint: data.signRequired
        ? 'App Secret 与 Sign Key 仅返回一次，请立即保存或填入连接设置。'
        : 'App Secret 仅返回一次，请立即保存或填入连接设置。',
      appId: data.appId,
      baseUrl: adminBaseUrl.trim(),
      secret: data.secret,
      signKey: data.signRequired ? data.signKey ?? '' : '',
    })
    message.success('应用创建成功')
    setKeyword('')
    setKeywordInput('')
    setStatusFilter(0)
    setPageNum(1)
    void loadApps({ page: 1, keyword: '', status: 0 })
  }

  function confirmToggleStatus(app: AppRecord) {
    const disabling = app.status === 1
    Modal.confirm({
      centered: true,
      getContainer: getConfirmContainer,
      title: disabling ? '停用应用' : '启用应用',
      okText: disabling ? '确认停用' : '确认启用',
      okType: disabling ? 'danger' : 'primary',
      cancelText: '取消',
      content: disabling
        ? `停用「${app.name}」后，所有使用该应用凭据的请求会立即返回业务码 130001（HTTP 200）。`
        : `启用「${app.name}」后，现有有效凭据立即恢复鉴权。`,
      onOk: async () => {
        const result = await adminRequest<DisableAppData>({
          baseUrl: adminBaseUrl.trim(),
          token: adminToken.trim(),
          path: '/open-admin/v1/app/disable',
          method: 'POST',
          body: { appId: app.appId, status: disabling ? 2 : 1 },
        })
        if (!result.ok || !result.data) {
          showAdminFailure(result)
          return
        }
        message.success(disabling ? '应用已停用' : '应用已启用')
        void loadApps({ page: pageNum, size: pageSize })
      },
    })
  }

  function confirmResetSecret(app: AppRecord) {
    Modal.confirm({
      centered: true,
      getContainer: getConfirmContainer,
      title: '重置应用密钥',
      okText: '生成新密钥',
      okType: 'danger',
      cancelText: '取消',
      content: `将为「${app.name}」生成新的 App Secret${app.signRequired ? ' 与 Sign Key' : ''}。旧密钥保留 24 小时后失效，期间新旧密钥都可用。`,
      onOk: async () => {
        const result = await adminRequest<ResetSecretData>({
          baseUrl: adminBaseUrl.trim(),
          token: adminToken.trim(),
          path: '/open-admin/v1/app/secret/reset',
          method: 'POST',
          body: { appId: app.appId },
        })
        if (!result.ok || !result.data) {
          showAdminFailure(result)
          return
        }
        const data = result.data
        setNotice({
          title: '密钥已重置',
          hint: `旧密钥${data.signKey ? '（App Secret 与 Sign Key）' : '（App Secret）'}将在 ${formatDisplayTime(data.oldSecretExpireAt)} 失效，期间新旧密钥同时可用；请在失效前更新调用方。`,
          appId: data.appId,
          baseUrl: adminBaseUrl.trim(),
          secret: data.secret,
          signKey: data.signKey ?? '',
        })
        message.success('密钥已重置')
        void loadApps({ page: pageNum, size: pageSize })
      },
    })
  }

  function confirmToggleSign(app: AppRecord) {
    if (!app.signRequired) {
      Modal.confirm({
        centered: true,
        getContainer: getConfirmContainer,
        title: '开启请求签名',
        okText: '开启并生成签名密钥',
        cancelText: '取消',
        content: (
          <Space direction="vertical" size={8}>
            <span>
              开启后将为「{app.name}」生成新的 Sign Key 并立即替换当前签名密钥，旧密钥不会保留 24 小时。
            </span>
            <span>
              调用方后续请求必须携带 X-Sign，请同步更新连接设置；服务端需配置 SignKeyEncryptionKey 与 Redis。
            </span>
          </Space>
        ),
        onOk: async () => {
          const result = await adminRequest<DisableAppData>({
            baseUrl: adminBaseUrl.trim(),
            token: adminToken.trim(),
            path: '/open-admin/v1/app/disable',
            method: 'POST',
            body: { appId: app.appId, status: app.status, signRequired: true },
          })
          if (!result.ok || !result.data) {
            showAdminFailure(result)
            return
          }
          const data = result.data
          setNotice({
            title: '请求签名已开启',
            hint: '新的 Sign Key 已生效，旧签名密钥立即失效；当前 Sign Key 未设置过期时间，仅在重置密钥或重新开启签名时替换。',
            appId: data.appId,
            signKey: data.signKey ?? '',
          })
          message.success('已开启请求签名')
          void loadApps({ page: pageNum, size: pageSize })
        },
      })
      return
    }
    Modal.confirm({
      centered: true,
      getContainer: getConfirmContainer,
      title: '关闭请求签名',
      okText: '关闭签名',
      okType: 'danger',
      cancelText: '取消',
      content: `关闭后「${app.name}」仅校验 Basic 鉴权，不再要求 X-Sign；之后重新开启会生成新的 Sign Key。`,
      onOk: async () => {
        const result = await adminRequest<DisableAppData>({
          baseUrl: adminBaseUrl.trim(),
          token: adminToken.trim(),
          path: '/open-admin/v1/app/disable',
          method: 'POST',
          body: { appId: app.appId, status: app.status, signRequired: false },
        })
        if (!result.ok || !result.data) {
          showAdminFailure(result)
          return
        }
        message.success('已关闭请求签名')
        void loadApps({ page: pageNum, size: pageSize })
      },
    })
  }

  function confirmRevealSignKey(app: AppRecord) {
    Modal.confirm({
      centered: true,
      getContainer: getConfirmContainer,
      title: '查看签名密钥',
      okText: '查看密钥',
      cancelText: '取消',
      content: `将查看「${app.name}」当前生效的 Sign Key，并记录本次操作审计日志。请妥善保管，不要转发到公开渠道。`,
      onOk: async () => {
        const result = await adminRequest<RevealSignKeyData>({
          baseUrl: adminBaseUrl.trim(),
          token: adminToken.trim(),
          path: '/open-admin/v1/app/sign-key/reveal',
          method: 'POST',
          body: { appId: app.appId },
        })
        if (!result.ok || !result.data) {
          showAdminFailure(result)
          return
        }
        const data = result.data
        setNotice({
          title: '当前签名密钥',
          hint: `查看时间 ${formatDisplayTime(data.revealedAt)}；当前生效的 Sign Key 未设置过期时间，仅在重置密钥或重新开启签名时替换；该操作已记录审计日志，请勿转发到公开渠道。`,
          appId: data.appId,
          signKey: data.signKey,
        })
        message.success('已获取当前签名密钥')
      },
    })
  }

  function applyNotice(target: CredentialNotice) {
    if (!props.onApplyCredentials || !target.secret) return
    props.onApplyCredentials({
      baseUrl: target.baseUrl || adminBaseUrl.trim(),
      appId: target.appId,
      secret: target.secret,
      signKey: target.signKey ?? '',
    })
    message.success('已填入连接设置')
  }

  const currentAppId = props.currentAppId?.trim() ?? ''
  const hasNoticeSecret = Boolean(notice?.secret)
  const tokenExpiry = readTokenExpiry(adminToken)
  const tokenExpired = tokenExpiry !== null && tokenExpiry * 1000 <= Date.now()
  const credentialsText = notice ? buildCredentialText(notice) : ''

  function moreMenuItems(app: AppRecord) {
    const items = [
      {
        key: 'toggle-status',
        icon: app.status === 1 ? <StopOutlined /> : <CheckCircleOutlined />,
        label: app.status === 1 ? '停用应用' : '启用应用',
      },
    ]
    if (app.signRequired) {
      items.push({
        key: 'toggle-sign',
        icon: <SafetyCertificateOutlined />,
        label: '关闭请求签名',
      })
    }
    return items
  }

  const columns: ColumnsType<AppRecord> = [
    {
      title: '应用',
      key: 'app',
      width: 300,
      render: (_, app) => (
        <Space align="start" size={10} style={{ width: '100%' }}>
          <Avatar
            size={32}
            icon={<KeyOutlined />}
            style={{ flex: '0 0 auto', backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }}
          />
          <div style={{ minWidth: 0 }}>
            <Space size={6} wrap>
              <span style={{ fontWeight: 600 }}>{app.name}</span>
              {currentAppId === app.appId && (
                <Tag color="cyan" style={{ marginInlineEnd: 0 }}>
                  当前连接
                </Tag>
              )}
            </Space>
            <div style={{ marginTop: 2, fontSize: 12 }}>
              <CopyableText text={app.appId} label="App ID" />
            </div>
            {app.remark && (
              <div style={{ marginTop: 2, color: 'var(--text-3)', fontSize: 12 }}>{app.remark}</div>
            )}
          </div>
        </Space>
      ),
    },
    {
      title: '状态',
      key: 'status',
      width: 140,
      render: (_, app) => (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 4, alignItems: 'flex-start' }}>
          <StatusTag tone={app.status === 1 ? 'success' : 'neutral'}>
            {app.status === 1 ? '启用' : '停用'}
          </StatusTag>
          <StatusTag tone={app.signRequired ? 'accent' : 'neutral'}>
            {app.signRequired ? '已开启签名' : '仅 Basic'}
          </StatusTag>
        </div>
      ),
    },
    {
      title: '最近调用 / 创建',
      key: 'time',
      width: 180,
      render: (_, app) => (
        <Space direction="vertical" size={0}>
          <span style={{ fontSize: 12, whiteSpace: 'nowrap' }}>
            {app.lastUsedAt ? formatDisplayTime(app.lastUsedAt) : '从未调用'}
          </span>
          <span style={{ color: 'var(--text-3)', fontSize: 11, whiteSpace: 'nowrap' }}>
            创建 {app.createdAt ? formatDisplayTime(app.createdAt) : '-'}
          </span>
        </Space>
      ),
    },
    {
      title: '操作',
      key: 'actions',
      width: 280,
      fixed: 'right',
      render: (_, app) => (
        <Space size={0} wrap>
          <Button type="link" size="small" icon={<ReloadOutlined />} onClick={() => confirmResetSecret(app)}>
            重置密钥
          </Button>
          {app.signRequired ? (
            <Button type="link" size="small" icon={<EyeOutlined />} onClick={() => confirmRevealSignKey(app)}>
              查看签名密钥
            </Button>
          ) : (
            <Button type="link" size="small" icon={<SafetyCertificateOutlined />} onClick={() => confirmToggleSign(app)}>
              开启签名
            </Button>
          )}
          <Dropdown
            trigger={['click']}
            menu={{
              items: moreMenuItems(app),
              onClick: ({ key }) => {
                if (key === 'toggle-status') confirmToggleStatus(app)
                else if (key === 'toggle-sign') confirmToggleSign(app)
              },
            }}
          >
            <Button type="link" size="small" icon={<MoreOutlined />}>
              更多
            </Button>
          </Dropdown>
        </Space>
      ),
    },
  ]

  return (
    <Space direction="vertical" size={16} style={{ width: '100%' }}>
      <Alert
        type="warning"
        showIcon
        message="仅限内网运维使用"
        description="密钥管理直接连接 opengtw 管理面 /open-admin/v1；前端直连网关本身不合规，仅允许在可信内网临时使用。管理 Token 保存在当前浏览器，AccessSecret 与返回的密钥不会写入浏览器存储。"
      />

      {verified && !authExpanded ? (
        <Card
          size="small"
          style={{ borderColor: 'var(--accent-line)', background: 'var(--accent-soft)' }}
          styles={{ body: { padding: '10px 14px' } }}
        >
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
              flexWrap: 'wrap',
            }}
          >
            <Space wrap size={8}>
              <CheckCircleOutlined style={{ color: 'var(--ok)', fontSize: 16 }} />
              <span style={{ fontWeight: 600 }}>管理面已连接</span>
              <span style={{ color: 'var(--text-2)', fontSize: 12 }}>
                {adminBaseUrl.trim() || '同源'}
              </span>
              {tokenExpiry !== null && (
                <Tag
                  color={tokenExpired ? 'red' : 'green'}
                  style={{ marginInlineEnd: 0, fontSize: 11 }}
                >
                  {tokenExpired ? 'Token 已过期' : `Token 至 ${formatEpochSeconds(tokenExpiry)}`}
                </Tag>
              )}
            </Space>
            <Button size="small" onClick={() => setAuthExpanded(true)}>
              更换凭据
            </Button>
          </div>
        </Card>
      ) : (
        <Card
          size="small"
          title="管理面连接"
          extra={verified ? (
            <Button type="link" size="small" onClick={() => setAuthExpanded(false)}>
              收起
            </Button>
          ) : undefined}
        >
          <Space direction="vertical" size={12} style={{ width: '100%' }}>
            <div>
              <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 4 }}>管理面地址</div>
              <Input
                value={adminBaseUrl}
                onChange={(event) => handleAdminBaseUrlChange(event.target.value)}
                placeholder="http://host:11005"
                allowClear
                autoComplete="off"
                spellCheck={false}
              />
              <div style={{ marginTop: 4, color: 'var(--text-3)', fontSize: 12 }}>
                通常与连接设置中的网关地址一致；默认 nginx 入口不转发 /open-admin/，需直连 opengtw。
              </div>
            </div>

            <Radio.Group
              optionType="button"
              buttonStyle="solid"
              value={authMode}
              onChange={(event) => setAuthMode(event.target.value as AuthMode)}
              options={[
                { label: '粘贴管理 JWT', value: 'token' },
                { label: '本地签发 JWT', value: 'secret' },
              ]}
            />

            {authMode === 'token' ? (
              <div>
                <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 4 }}>管理 JWT</div>
                <Input.Password
                  value={adminToken}
                  onChange={(event) => handleTokenChange(event.target.value)}
                  placeholder="粘贴 Bearer Token（不要带 Bearer 前缀）"
                  autoComplete="off"
                  spellCheck={false}
                />
                <div style={{ marginTop: 4, color: 'var(--text-3)', fontSize: 12 }}>
                  由 JwtAuth.AccessSecret 签发的 HS256 JWT，仅保存在当前浏览器。
                </div>
              </div>
            ) : (
              <div>
                <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 4 }}>JwtAuth.AccessSecret</div>
                <Input.Password
                  value={secretInput}
                  onChange={(event) => setSecretInput(event.target.value)}
                  placeholder="与 opengtw 配置 JwtAuth.AccessSecret 一致"
                  autoComplete="off"
                  spellCheck={false}
                />
                <Space wrap style={{ marginTop: 8 }}>
                  <Select
                    value={expireHours}
                    onChange={setExpireHours}
                    options={EXPIRE_OPTIONS}
                    style={{ width: 120 }}
                    aria-label="Token 有效期"
                  />
                  <Button
                    type="primary"
                    loading={signing}
                    onClick={() => void handleGenerateToken()}
                  >
                    本地签发并加载
                  </Button>
                </Space>
                <div style={{ marginTop: 4, color: 'var(--text-3)', fontSize: 12 }}>
                  默认已填入测试配置 AccessSecret，可按需替换；仅用于浏览器内 HS256 签名，不写入存储，签发的 Token 按所选有效期过期。
                </div>
              </div>
            )}

            <Space wrap>
              {authMode === 'token' && (
                <Button
                  type="primary"
                  icon={<ReloadOutlined />}
                  loading={loading}
                  onClick={() => void loadApps({ page: 1 })}
                >
                  验证并加载
                </Button>
              )}
              {(adminToken || secretInput) && (
                <Button onClick={handleClearAdminAuth}>清除管理凭据</Button>
              )}
              <Tag color={verified ? 'green' : 'default'} style={{ marginInlineEnd: 0 }}>
                {verified ? '管理面已连接' : '待验证'}
              </Tag>
              {tokenExpiry !== null && (
                <span style={{ color: tokenExpired ? 'var(--danger)' : 'var(--text-3)', fontSize: 12 }}>
                  {tokenExpired
                    ? `Token 已过期（${formatEpochSeconds(tokenExpiry)}）`
                    : `Token 有效期至 ${formatEpochSeconds(tokenExpiry)}`}
                </span>
              )}
            </Space>

            {adminError && <Alert type="error" showIcon message={adminError} />}
          </Space>
        </Card>
      )}

      {notice && (
        <Alert
          type="warning"
          showIcon
          closable
          onClose={() => setNotice(null)}
          message={(
            <Space size={8} wrap>
              <span>{notice.title}</span>
              <Tag color="orange" style={{ marginInlineEnd: 0 }}>
                敏感凭据
              </Tag>
            </Space>
          )}
          description={
            <Space direction="vertical" size={8} style={{ width: '100%' }}>
              <span>{notice.hint}</span>
              <CredentialRow label="App ID" value={notice.appId} />
              {notice.secret && <CredentialRow label="App Secret" value={notice.secret} />}
              {notice.signKey && <CredentialRow label="Sign Key" value={notice.signKey} />}
              <Space wrap size={8}>
                {props.onApplyCredentials && hasNoticeSecret && (
                  <Button type="primary" size="small" onClick={() => applyNotice(notice)}>
                    填入连接设置
                  </Button>
                )}
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  onClick={() => void copyText(credentialsText, '全部凭据')}
                >
                  复制全部
                </Button>
              </Space>
            </Space>
          }
        />
      )}

      <Card
        size="small"
        title={`开放应用（共 ${total} 个）`}
        extra={(
          <Space wrap size={8}>
            <Input
              value={keywordInput}
              onChange={(event) => handleKeywordChange(event.target.value)}
              onPressEnter={handleSearch}
              placeholder="搜索 App ID 或名称"
              allowClear
              style={{ width: 220 }}
            />
            <Button icon={<SearchOutlined />} onClick={handleSearch} loading={loading}>
              查询
            </Button>
            <Select
              value={statusFilter}
              onChange={handleStatusChange}
              options={STATUS_OPTIONS}
              style={{ width: 120 }}
              aria-label="应用状态筛选"
            />
            <Button icon={<ReloadOutlined />} disabled={!verified} loading={loading} onClick={handleReload}>
              刷新
            </Button>
            <Button type="primary" icon={<PlusOutlined />} disabled={!verified} onClick={openCreateModal}>
              创建应用
            </Button>
          </Space>
        )}
      >
        <div style={{ marginBottom: 8, color: 'var(--text-3)', fontSize: 12 }}>
          App Secret 仅保存摘要，无法查看；需要新密钥时使用「重置密钥」（旧密钥保留 24 小时）。当前生效密钥不会自动过期，Sign Key 可通过「查看签名密钥」读取。
        </div>
        <ResizableTable<AppRecord>
          rowKey="appId"
          size="small"
          columns={columns}
          dataSource={apps}
          loading={loading}
          scroll={{ x: 900 }}
          locale={{
            emptyText: (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={
                  verified
                    ? '暂无应用，可点击「创建应用」签发新凭据'
                    : '填写管理 JWT 或在本地签发后，点击「验证并加载」'
                }
              />
            ),
          }}
          pagination={{
            current: pageNum,
            pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (value) => `共 ${value} 条`,
            pageSizeOptions: ['10', '20', '50'],
            onChange: (page, size) => {
              const nextSize = size || pageSize
              setPageNum(page)
              setPageSize(nextSize)
              void loadApps({ page, size: nextSize })
            },
          }}
        />
      </Card>

      <Modal
        title={(
          <Space size={8}>
            <KeyOutlined />
            <span>创建应用</span>
          </Space>
        )}
        open={createOpen}
        okText="创建应用"
        cancelText="取消"
        confirmLoading={creating}
        okButtonProps={{ disabled: !createName.trim() }}
        destroyOnHidden
        onOk={() => void handleCreate()}
        onCancel={() => setCreateOpen(false)}
      >
        <Space direction="vertical" size={14} style={{ width: '100%' }}>
          <Alert
            type="info"
            showIcon
            message="应用凭据将在创建成功后展示一次，请立即保存或填入连接设置。"
          />
          <div>
            <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 4 }}>
              应用名称 <span style={{ color: 'var(--danger)' }}>*</span>
            </div>
            <Input
              value={createName}
              onChange={(event) => setCreateName(event.target.value)}
              onPressEnter={() => {
                if (createName.trim()) void handleCreate()
              }}
              placeholder="例如：IEC 104 监控平台 / 测试环境"
              maxLength={64}
              showCount
              autoComplete="off"
              spellCheck={false}
              autoFocus
            />
          </div>
          <div>
            <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 4 }}>备注（可选）</div>
            <Input
              value={createRemark}
              onChange={(event) => setCreateRemark(event.target.value)}
              placeholder="说明调用方与用途"
              maxLength={255}
              autoComplete="off"
              spellCheck={false}
            />
          </div>
          <div
            style={{
              display: 'flex',
              alignItems: 'flex-start',
              gap: 10,
              padding: '10px 12px',
              border: '1px solid var(--border)',
              borderRadius: 8,
              background: 'var(--panel-2)',
            }}
          >
            <Checkbox
              checked={createSignRequired}
              onChange={(event) => setCreateSignRequired(event.target.checked)}
              style={{ marginTop: 1 }}
            />
            <div
              style={{ cursor: 'pointer', flex: 1 }}
              onClick={() => setCreateSignRequired((value) => !value)}
            >
              <div style={{ fontSize: 13, fontWeight: 500 }}>启用请求签名（signRequired）</div>
              <div style={{ color: 'var(--text-3)', fontSize: 12, marginTop: 2 }}>
                开启后同时签发 Sign Key，请求需携带 X-Sign；需要服务端配置 SignKeyEncryptionKey 与 Redis。
              </div>
            </div>
          </div>
        </Space>
      </Modal>
    </Space>
  )
}

function buildCredentialText(notice: CredentialNotice): string {
  const lines = [`App ID: ${notice.appId}`]
  if (notice.secret) lines.push(`App Secret: ${notice.secret}`)
  if (notice.signKey) lines.push(`Sign Key: ${notice.signKey}`)
  return lines.join('\n')
}

function CredentialRow(props: { label: string; value: string }) {
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
      <span style={{ color: 'var(--text-2)', fontSize: 12, minWidth: 72 }}>{props.label}</span>
      <code
        style={{
          fontSize: 12,
          wordBreak: 'break-all',
          flex: '1 1 260px',
          color: 'var(--text)',
          fontFamily: 'var(--mono)',
          background: 'var(--bg-surface)',
          border: '1px solid var(--border)',
          borderRadius: 6,
          padding: '3px 8px',
          lineHeight: '20px',
        }}
      >
        {props.value}
      </code>
      <Button
        type="text"
        size="small"
        icon={<CopyOutlined />}
        title={`复制 ${props.label}`}
        aria-label={`复制 ${props.label}`}
        onClick={() => void copyText(props.value, props.label)}
      />
    </div>
  )
}
