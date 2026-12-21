import { useEffect, useState } from 'react'
import { formatElapsedClock } from './format'
import { serverNowMs } from './serverClock'
import { parseTsMs } from './timeWindow'

// 任务滚动计时：传入开始/创建时间后按整秒边界刷新，返回格式化后的已耗时文本；时间无效时返回 null。
export function useElapsedClock(since?: string): string | null {
  const [nowMs, setNowMs] = useState(() => serverNowMs())
  const startedMs = since ? parseTsMs(since) : NaN
  const hasTimer = Number.isFinite(startedMs) && startedMs > 0

  useEffect(() => {
    if (!hasTimer) return
    let timer = 0
    const tick = () => {
      const now = serverNowMs()
      setNowMs(now)
      const elapsed = Math.max(0, now - startedMs)
      timer = window.setTimeout(tick, 1000 - (elapsed % 1000))
    }
    const elapsed = Math.max(0, serverNowMs() - startedMs)
    setNowMs(serverNowMs())
    timer = window.setTimeout(tick, 1000 - (elapsed % 1000))
    return () => window.clearTimeout(timer)
  }, [hasTimer, since, startedMs])

  if (!hasTimer) return null
  const displayNowMs = Math.max(nowMs, serverNowMs())
  return formatElapsedClock(Math.max(0, displayNowMs - startedMs))
}
