import type { Settings } from './api'

const SETTINGS_KEY = 'zero.iecscope.settings.v1'
export const HISTORY_KEY = 'zero.iecscope.history.v1'

export const defaultSettings: Settings = {
  baseUrl: (import.meta.env.VITE_GATEWAY_URL ?? '').trim(),
  appId: (import.meta.env.VITE_APP_ID ?? '').trim(),
  secret: (import.meta.env.VITE_APP_SECRET ?? '').trim(),
  signKey: (import.meta.env.VITE_APP_SIGN_KEY ?? '').trim(),
}

export function loadSettings(): Settings {
  try {
    const raw = window.localStorage.getItem(SETTINGS_KEY)
    if (!raw) return { ...defaultSettings }
    const parsed = JSON.parse(raw) as Partial<Settings>
    return {
      baseUrl: typeof parsed.baseUrl === 'string' ? parsed.baseUrl : defaultSettings.baseUrl,
      appId: typeof parsed.appId === 'string' ? parsed.appId : defaultSettings.appId,
      secret: typeof parsed.secret === 'string' ? parsed.secret : defaultSettings.secret,
      signKey: typeof parsed.signKey === 'string' ? parsed.signKey : defaultSettings.signKey,
    }
  } catch {
    return { ...defaultSettings }
  }
}

export function saveSettings(settings: Settings) {
  try {
    window.localStorage.setItem(SETTINGS_KEY, JSON.stringify(settings))
  } catch {
    // localStorage 不可用时静默降级，不影响本次会话。
  }
}

export interface QueryHistoryItem {
  id: string
  at: string
  sql: string
  rows: number
  elapsedMs: number
  truncated: boolean
  code: number
  msg: string
}

export function loadHistory(): QueryHistoryItem[] {
  try {
    const raw = window.localStorage.getItem(HISTORY_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw) as QueryHistoryItem[]
    return Array.isArray(parsed) ? parsed.slice(0, 50) : []
  } catch {
    return []
  }
}

export function saveHistory(items: QueryHistoryItem[]) {
  try {
    window.localStorage.setItem(HISTORY_KEY, JSON.stringify(items.slice(0, 50)))
  } catch {
    // 忽略存储失败
  }
}
