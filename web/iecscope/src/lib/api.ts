import { buildSignHeader, createNonce } from './signature'

export interface Settings {
  baseUrl: string
  appId: string
  secret: string
  signKey: string
}

export class ApiError extends Error {
  code: number
  constructor(code: number, message: string) {
    // 错误分支统一按 [code] 识别，message 只作为展示文案，不参与逻辑判断。
    super(message ? `[${code}] ${message}` : `[${code}]`)
    this.name = 'ApiError'
    this.code = code
  }
}

interface Envelope<T> {
  code: number
  msg: string
  data?: T
}

function basicAuth(appId: string, secret: string): string {
  const raw = `${appId}:${secret}`
  const bytes = new TextEncoder().encode(raw)
  let binary = ''
  bytes.forEach((byte) => {
    binary += String.fromCharCode(byte)
  })
  return `Basic ${btoa(binary)}`
}

function requestId(): string {
  return `web-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

export interface UploadFileResult {
  name: string
  path: string
  bizType: string
  size: number | string
  contentType: string
  url: string
  expiresAt: string
}

export interface FileDownloadUrlResult {
  path: string
  url: string
  expiresAt: string
}

function parseEnvelope<T>(response: Response, text: string): T {
  let envelope: Envelope<T>
  try {
    envelope = JSON.parse(text) as Envelope<T>
  } catch {
    throw new ApiError(-1, `网关返回非 JSON 响应（HTTP ${response.status}）`)
  }
  if (typeof envelope.code !== 'number') {
    throw new ApiError(-1, `网关返回非信封响应（HTTP ${response.status}）`)
  }
  if (envelope.code !== 0) {
    throw new ApiError(envelope.code, envelope.msg || `请求失败（${envelope.code}）`)
  }
  return (envelope.data ?? {}) as T
}

export async function invoke<T>(settings: Settings, method: string, data: unknown, options?: { signal?: AbortSignal }): Promise<T> {
  const appId = settings.appId.trim()
  const secret = settings.secret.trim()
  const signKey = settings.signKey?.trim() ?? ''
  if (!appId || !secret) {
    throw new ApiError(100110, '请先在「连接设置」中填写 App ID 与 Secret')
  }
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), 120_000)
  const externalSignal = options?.signal
  const abortFromExternal = () => controller.abort()
  if (externalSignal) {
    if (externalSignal.aborted) controller.abort()
    else externalSignal.addEventListener('abort', abortFromExternal, { once: true })
  }
  try {
    // body 只序列化一次：签名对这段字节算 bodyHash，发送时也必须是同一段字节。
    const bodyText = JSON.stringify({
      method,
      data,
      tid: requestId(),
      timestamp: Date.now(),
      nonce: createNonce(),
    })
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      Authorization: basicAuth(appId, secret),
    }
    if (signKey) {
      headers['X-Sign'] = buildSignHeader(appId, signKey, '/v1/gateway', bodyText)
    }
    const response = await fetch(`${settings.baseUrl.replace(/\/$/, '')}/v1/gateway`, {
      method: 'POST',
      headers,
      body: bodyText,
      signal: controller.signal,
    })
    const text = await response.text()
    return parseEnvelope<T>(response, text)
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw new ApiError(-1, externalSignal?.aborted ? '请求已取消' : '请求超时（120s）')
    }
    throw error
  } finally {
    window.clearTimeout(timeout)
    externalSignal?.removeEventListener('abort', abortFromExternal)
  }
}

// JSON 文件接口复用网关签名协议：配置了 signKey 时生成 X-Sign，未配置时仅走 Basic。
async function postSignedJson<T>(settings: Settings, path: string, payload: Record<string, unknown>): Promise<T> {
  const appId = settings.appId.trim()
  const secret = settings.secret.trim()
  const signKey = settings.signKey?.trim() ?? ''
  if (!appId || !secret) {
    throw new ApiError(100110, '请先在「连接设置」中填写 App ID 与 Secret')
  }
  const bodyText = JSON.stringify({
    ...payload,
    timestamp: Date.now(),
    nonce: createNonce(),
  })
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    Authorization: basicAuth(appId, secret),
  }
  if (signKey) {
    headers['X-Sign'] = buildSignHeader(appId, signKey, path, bodyText)
  }
  const response = await fetch(`${settings.baseUrl.replace(/\/$/, '')}${path}`, {
    method: 'POST',
    headers,
    body: bodyText,
  })
  const text = await response.text()
  return parseEnvelope<T>(response, text)
}

// uploadFile 上传台账文件到开放网关 /v1/file/upload，返回带临时票据的下载地址。
// multipart/form-data 无法按 v1 整包签名协议构造 bodyHash，按网关约定仅走 Basic 鉴权。
// ticketTTL 可选，单位秒；不传时使用网关 File.TicketTTL 默认值。
export async function uploadFile(settings: Settings, file: File, bizType = 'ledger', ticketTTL?: number): Promise<UploadFileResult> {
  if (!settings.appId.trim() || !settings.secret.trim()) {
    throw new ApiError(100110, '请先在「连接设置」中填写 App ID 与 Secret')
  }
  const form = new FormData()
  form.append('bizType', bizType)
  if (ticketTTL !== undefined && ticketTTL > 0) {
    form.append('ticketTTL', String(Math.trunc(ticketTTL)))
  }
  form.append('file', file, file.name)
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), 300_000)
  try {
    const response = await fetch(`${settings.baseUrl.replace(/\/$/, '')}/v1/file/upload`, {
      method: 'POST',
      headers: {
        Authorization: basicAuth(settings.appId.trim(), settings.secret.trim()),
      },
      body: form,
      signal: controller.signal,
    })
    const text = await response.text()
    return parseEnvelope<UploadFileResult>(response, text)
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw new ApiError(-1, '文件上传超时（300s）')
    }
    throw error
  } finally {
    window.clearTimeout(timeout)
  }
}

// 通过临时 <a> 触发下载：服务端返回 Content-Disposition: attachment，
// 不会导航当前页，也避免预先 window.open('about:blank') 在下载完成后残留空白标签页。
// 传入 fileName 时通过 filename 查询参数覆盖服务端下载文件名，兼容前后端不同源场景。
export function triggerFileDownload(url: string, fileName?: string) {
  const name = fileName?.trim()
  let target = url
  if (name) {
    try {
      const parsed = new URL(url, window.location.origin)
      parsed.searchParams.set('filename', name)
      target = parsed.toString()
    } catch {
      target = url
    }
  }
  const link = document.createElement('a')
  link.href = target
  if (name) link.download = name
  link.rel = 'noopener'
  link.style.display = 'none'
  document.body.appendChild(link)
  link.click()
  link.remove()
}

export function describeError(error: unknown): string {
  if (error instanceof Error) {
    return error.message
  }
  return String(error)
}

export interface FileDownloadUrlBatchItem {
  path: string
  url?: string
  expiresAt?: string
  code: number
  msg?: string
}

export interface FileDownloadUrlBatchResult {
  items: FileDownloadUrlBatchItem[]
}

// 向 opengtw 申请文件临时下载地址：JSON 接口复用 gateway 的签名协议，按实际请求路径生成 X-Sign。
export async function requestFileDownloadUrl(settings: Settings, path: string): Promise<FileDownloadUrlResult> {
  return postSignedJson<FileDownloadUrlResult>(settings, '/v1/file/download-url', { path })
}

export async function requestFileDownloadUrlBatch(settings: Settings, paths: string[]): Promise<FileDownloadUrlBatchResult> {
  return postSignedJson<FileDownloadUrlBatchResult>(settings, '/v1/file/download-url/batch', { paths })
}
