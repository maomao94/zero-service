import { parseTsMs } from './timeWindow'

let activeClockKey = ''
let serverClockOffsetMs = 0
let serverClockSynced = false

// 用服务端时间戳校准浏览器本地时钟偏差；服务端时间可能受本机/测试机时钟不同步影响，
// 不能直接用 Date.now() 与接口时间为开始时间做差。仅向更接近服务端时间的方向修正。
export function syncServerClock(key: string, serverTime?: string): void {
  if (key !== activeClockKey) {
    activeClockKey = key
    serverClockOffsetMs = 0
    serverClockSynced = false
  }
  if (!serverTime) return
  const serverMs = parseTsMs(serverTime)
  if (!Number.isFinite(serverMs) || serverMs <= 0) return
  const candidate = serverMs - Date.now()
  if (!serverClockSynced || candidate > serverClockOffsetMs) {
    serverClockOffsetMs = candidate
    serverClockSynced = true
  }
}

// 返回按服务端时钟校准后的当前毫秒时间戳。
export function serverNowMs(): number {
  return Date.now() + (serverClockSynced ? serverClockOffsetMs : 0)
}
