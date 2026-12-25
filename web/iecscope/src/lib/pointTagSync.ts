import { invoke } from './api'
import type { Settings } from './api'
import type { SyncPointMappingTagsRes } from '../types'

/** 单次同步 TDengine 子表标签的点位上限，与 iecscope.syncPointMappingTags 保持一致。 */
export const POINT_TAG_SYNC_BATCH_LIMIT = 200

function normalizePointIds(pointIds: string[]): string[] {
  return Array.from(new Set(pointIds.map((id) => String(id ?? '').trim()).filter(Boolean)))
}

/** 分批调用 iecscope.syncPointMappingTags 刷新已落库子表的设备和业务类型标签。 */
export async function syncPointMappingTags(
  settings: Settings,
  pointIds: string[]
): Promise<SyncPointMappingTagsRes> {
  const ids = normalizePointIds(pointIds)
  let synced = 0
  let skipped = 0
  for (let start = 0; start < ids.length; start += POINT_TAG_SYNC_BATCH_LIMIT) {
    const chunk = ids.slice(start, start + POINT_TAG_SYNC_BATCH_LIMIT)
    const res = await invoke<Partial<SyncPointMappingTagsRes>>(settings, 'iecscope.syncPointMappingTags', {
      pointIds: chunk,
    })
    synced += Number(res.synced ?? 0)
    skipped += Number(res.skipped ?? 0)
  }
  return { synced, skipped }
}
