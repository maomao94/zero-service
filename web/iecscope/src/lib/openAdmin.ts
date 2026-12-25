// opengtw 管理面（/open-admin/v1）客户端。
//
// 监控平台仅在内网使用，直接连接当前开放网关的管理面；
// 管理面使用 JWT 鉴权，与开放面 Basic 凭据相互独立。
import { shortId } from './format'
import { hmacSha256Hex } from './signature'

export interface AppRecord {
  appId: string
  name: string
  remark: string
  status: number
  signRequired: boolean
  lastUsedAt?: string
  createdAt: string
}

export interface AppListData {
  items: AppRecord[]
  total: number
  pageNum: number
  pageSize: number
}

export interface CreateAppData {
  appId: string
  name: string
  secret: string
  status: number
  signRequired: boolean
  signKey?: string
  createdAt: string
}

export interface DisableAppData {
  appId: string
  status: number
  signRequired: boolean
  signKey?: string
}

export interface ResetSecretData {
  appId: string
  secret: string
  oldSecretExpireAt: string
  signKey?: string
  signKeyExpireAt?: string
}

export interface RevealSignKeyData {
  appId: string
  signKey: string
  signRequired: boolean
  revealedAt: string
}

export interface AdminResult<T> {
  /** 信封存在时仅以 code===0 为成功判定；管理面恒为 HTTP 200。 */
  ok: boolean
  httpStatus: number
  code: number
  msg: string
  data: T | null
  requestId: string
}

export interface AdminRequestInput {
  baseUrl: string
  token: string
  path: string
  method?: 'GET' | 'POST'
  query?: Record<string, string | number | boolean | undefined>
  body?: unknown
  timeoutMs?: number
}

function normalizeBaseUrl(value: string): string {
  return value.trim().replace(/\/+$/, '')
}

export function buildAdminUrl(baseUrl: string, path: string, query?: AdminRequestInput['query']): string {
  const base = normalizeBaseUrl(baseUrl)
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  const params = new URLSearchParams()
  Object.entries(query ?? {}).forEach(([key, value]) => {
    if (value !== undefined && value !== '') params.set(key, String(value))
  })
  const queryText = params.toString()
  return `${base}${normalizedPath}${queryText ? `?${queryText}` : ''}`
}

function httpFailureMessage(status: number, statusText: string): string {
  if (status === 404) {
    return '管理面 /open-admin/ 未开放（HTTP 404）：当前入口未转发该路径。请将管理面地址填为 opengtw 直连地址，或由可信内网入口放行'
  }
  switch (status) {
    case 401:
      return 'HTTP 401：缺少或无效的管理面凭据'
    case 502:
      return 'HTTP 502：无法连接 opengtw 管理面，请检查网关地址与服务状态'
    case 504:
      return 'HTTP 504：opengtw 管理面响应超时'
    default: {
      const suffix = statusText ? ` ${statusText}` : ''
      return `HTTP ${status}${suffix}：管理面响应不是有效的 {code,msg,data} 信封`
    }
  }
}

interface Envelope<T> {
  code: number
  msg: string
  data?: T
}

function parseBody(text: string): unknown {
  if (!text) return undefined
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

/**
 * 管理面统一请求。
 * 网络错误与业务错误都返回结果对象，避免 UI 到处 try/catch。
 */
export async function adminRequest<T>(input: AdminRequestInput): Promise<AdminResult<T>> {
  const token = input.token.trim()
  if (!token) {
    return {
      ok: false,
      httpStatus: 401,
      code: 100110,
      msg: '请先填写管理面 JWT 或本地签发 Token',
      data: null,
      requestId: '',
    }
  }
  if (!input.baseUrl.trim()) {
    return {
      ok: false,
      httpStatus: 0,
      code: -1,
      msg: '请先填写管理面地址（例如 http://host:11005）',
      data: null,
      requestId: '',
    }
  }

  const url = buildAdminUrl(input.baseUrl, input.path, input.query)
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), input.timeoutMs ?? 30_000)
  try {
    const response = await fetch(url, {
      method: input.method ?? 'GET',
      headers: {
        ...(input.body === undefined ? {} : { 'Content-Type': 'application/json' }),
        Authorization: `Bearer ${token}`,
      },
      body: input.body === undefined ? undefined : JSON.stringify(input.body),
      signal: controller.signal,
    })
    const raw = await response.text()
    const envelope = parseBody(raw)
    const requestId = response.headers.get('X-Request-Id') ?? ''
    if (envelope && typeof envelope === 'object') {
      const candidate = envelope as Envelope<T>
      if (typeof candidate.code === 'number' && typeof candidate.msg === 'string') {
        return {
          ok: candidate.code === 0,
          httpStatus: response.status,
          code: candidate.code,
          msg: candidate.msg,
          data: (candidate.data as T | undefined) ?? null,
          requestId,
        }
      }
    }
    return {
      ok: false,
      httpStatus: response.status,
      code: -1,
      msg: httpFailureMessage(response.status, response.statusText),
      data: null,
      requestId,
    }
  } catch (error) {
    const aborted = error instanceof DOMException && error.name === 'AbortError'
    return {
      ok: false,
      httpStatus: 0,
      code: -1,
      msg: aborted
        ? '管理面请求超时（30s）'
        : `无法连接管理面：${error instanceof Error ? error.message : '网络错误或 CORS 被拒绝'}`,
      data: null,
      requestId: '',
    }
  } finally {
    window.clearTimeout(timeout)
  }
}

/** 将管理面失败结果转成可读提示，包含 X-Request-Id 方便排查。 */
export function describeAdminFailure(result: AdminResult<unknown>, token: string): string {
  const rid = result.requestId ? ` · rid ${shortId(result.requestId, 12)}` : ''
  if (result.code === 100110) {
    const message = token.trim()
      ? '管理 JWT 无效或已过期，请重新填写或本地签发新的 Token'
      : '请先填写管理面 JWT 或本地签发 Token'
    return `${message}${rid}`
  }
  if (result.httpStatus === 404 && result.code === -1) {
    return `${httpFailureMessage(404, '')}${rid}`
  }
  const message = result.msg || `管理面请求失败（HTTP ${result.httpStatus || 0}）`
  if (result.httpStatus === 0) {
    return `${message}；请检查管理面地址、opengtw 是否可达以及 CORS 配置${rid}`
  }
  return `${message}${rid}`
}

function base64UrlFromBytes(bytes: Uint8Array): string {
  let binary = ''
  for (let i = 0; i < bytes.length; i += 1) {
    binary += String.fromCharCode(bytes[i])
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

function base64UrlFromJson(value: unknown): string {
  return base64UrlFromBytes(new TextEncoder().encode(JSON.stringify(value)))
}

function hexToBytes(hex: string): Uint8Array {
  const length = Math.floor(hex.length / 2)
  const bytes = new Uint8Array(length)
  for (let i = 0; i < length; i += 1) {
    bytes[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16)
  }
  return bytes
}

export interface AdminTokenOptions {
  expireSeconds?: number
  userId?: string
  userName?: string
}

export interface GeneratedAdminToken {
  token: string
  expireAt: number
}

/**
 * 在浏览器本地签发 opengtw 管理面 HS256 JWT。
 *
 * 与 common/tool/jwtutil.go 的 signToken 保持一致：header = {"alg":"HS256","typ":"JWT"}，
 * payload 包含 exp / iat / user-id / user-name / auth-type。
 * 使用纯 TS HMAC 实现，避免内网 HTTP 非安全上下文缺少 crypto.subtle。
 */
export function createAdminToken(secret: string, options: AdminTokenOptions = {}): GeneratedAdminToken {
  const normalizedSecret = secret.trim()
  if (!normalizedSecret) {
    throw new Error('请输入 JwtAuth.AccessSecret')
  }
  const now = Math.floor(Date.now() / 1000)
  const expireSeconds = Math.max(60, Math.floor(options.expireSeconds ?? 8 * 3600))
  const expireAt = now + expireSeconds
  const signingInput = `${base64UrlFromJson({ alg: 'HS256', typ: 'JWT' })}.${base64UrlFromJson({
    exp: expireAt,
    iat: now,
    'user-id': options.userId?.trim() || 'iecscope-admin',
    'user-name': options.userName?.trim() || 'IECScope 密钥管理',
    'auth-type': 'user',
  })}`
  const signature = base64UrlFromBytes(hexToBytes(hmacSha256Hex(signingInput, normalizedSecret)))
  return { token: `${signingInput}.${signature}`, expireAt }
}

/** 解析 JWT payload 中的 exp（仅用于界面提示，不校验签名）。 */
export function readTokenExpiry(token: string): number | null {
  const parts = token.trim().split('.')
  if (parts.length !== 3) return null
  try {
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/')
    const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4)
    const binary = atob(padded)
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0))
    const payload = JSON.parse(new TextDecoder().decode(bytes)) as { exp?: unknown }
    return typeof payload.exp === 'number' && Number.isFinite(payload.exp) ? payload.exp : null
  } catch {
    return null
  }
}

export function formatEpochSeconds(epochSeconds: number): string {
  const date = new Date(epochSeconds * 1000)
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}
