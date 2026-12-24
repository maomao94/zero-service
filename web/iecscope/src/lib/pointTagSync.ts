import { Modal, message } from 'antd'
import { invoke } from './api'
import type { Settings } from './api'

/** 单次同步 TDengine 子表标签的点位上限，与 iecscope.syncPointMappingTags 保持一致。 */
export const POINT_TAG_SYNC_BATCH_LIMIT = 200

export interface SyncPointMappingTagsResult {
  synced: number
  skipped: number
}

function normalizePointIds(pointIds: string[]): string[] {
  return Array.from(new Set(pointIds.map((id) => String(id ?? '').trim()).filter(Boolean)))
}

/** 分批调用 iecscope.syncPointMappingTags 刷新已落库子表的设备和业务类型标签。 */
export async function syncPointMappingTags(
  settings: Settings,
  pointIds: string[]
): Promise<SyncPointMappingTagsResult> {
  const ids = normalizePointIds(pointIds)
  let synced = 0
  let skipped = 0
  for (let start = 0; start < ids.length; start += POINT_TAG_SYNC_BATCH_LIMIT) {
    const chunk = ids.slice(start, start + POINT_TAG_SYNC_BATCH_LIMIT)
    const res = await invoke<Partial<SyncPointMappingTagsResult>>(settings, 'iecscope.syncPointMappingTags', {
      pointIds: chunk,
    })
    synced += Number(res.synced ?? 0)
    skipped += Number(res.skipped ?? 0)
  }
  return { synced, skipped }
}

/**
 * 点位映射变更成功后提示用户是否同步时序标签。
 * 确认后直接调用 iecscope，ieccaller 不感知时序库。
 */
export function promptSyncPointMappingTags(
  settings: Settings,
  pointIds: string[],
  actionLabel = '更新'
): void {
  const ids = normalizePointIds(pointIds)
  if (ids.length === 0) return
  Modal.confirm({
    title: '是否同步时序标签？',
    content: `${actionLabel}点位映射成功（${ids.length} 个点位）。是否同步刷新已落库 TDengine 子表的设备/业务类型标签？未落库点位会自动跳过。`,
    okText: '同步标签',
    cancelText: '暂不同步',
    onOk: async () => {
      try {
        const res = await syncPointMappingTags(settings, ids)
        message.success(`时序标签同步完成：更新 ${res.synced} 个，跳过 ${res.skipped} 个`)
      } catch (error) {
        const msg = error instanceof Error ? error.message : String(error)
        message.error(`时序标签同步失败: ${msg}`)
        throw error
      }
    },
  })
}
