export interface Settings {
  baseUrl: string
  appId: string
  secret: string
}

export class ApiError extends Error {
  code: number
  constructor(code: number, message: string) {
    super(message)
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

export async function invoke<T>(settings: Settings, method: string, data: unknown): Promise<T> {
  if (!settings.appId.trim() || !settings.secret.trim()) {
    throw new ApiError(100110, '请先在「连接设置」中填写 App ID 与 Secret')
  }
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), 120_000)
  try {
    const response = await fetch(`${settings.baseUrl.replace(/\/$/, '')}/v1/gateway`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: basicAuth(settings.appId.trim(), settings.secret.trim()),
      },
      body: JSON.stringify({ method, data, tid: requestId() }),
      signal: controller.signal,
    })
    const text = await response.text()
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
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw new ApiError(-1, '请求超时（120s）')
    }
    throw error
  } finally {
    window.clearTimeout(timeout)
  }
}

export function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    return `[${error.code}] ${error.message}`
  }
  if (error instanceof Error) {
    return error.message
  }
  return String(error)
}
