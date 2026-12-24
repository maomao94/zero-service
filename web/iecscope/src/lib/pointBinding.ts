import { invoke } from './api'
import type { Settings } from './api'
import { UNASSIGNED_CODE } from './format'
import type { PointMappingItem } from '../types'

/** 单次批量绑定/解绑点位上限，与 PointSelect 的最大选择数保持一致。 */
export const POINT_BIND_BATCH_LIMIT = 200

/** 点位绑定目标：业务设备或业务类型。 */
export type PointBindTarget =
  | {
      type: 'device'
      stationId: string
      deviceId: string
      deviceName?: string
      deviceType?: string
      deptCode?: string
    }
  | {
      type: 'businessType'
      code: string
      name?: string
    }

/** 目标稳定键，用于抽屉/弹窗在切换目标时重置状态。 */
export function bindTargetKey(target: PointBindTarget | null): string {
  if (!target) return ''
  return target.type === 'device'
    ? `device:${target.stationId}:${target.deviceId}`
    : `businessType:${target.code}`
}

/** 点位是否已绑定到指定属性（设备或业务类型）；空值与 __unassigned__ 均视为未绑定。 */
export function isPointBound(
  point: Pick<PointMappingItem, 'deviceId' | 'businessType'>,
  target: PointBindTarget
): boolean {
  const value = target.type === 'device' ? point.deviceId : point.businessType
  return !!value && value !== UNASSIGNED_CODE
}

/** 点位当前绑定的目标值（设备ID或业务类型编码），未绑定时返回空串。 */
export function boundTargetValue(
  point: Pick<PointMappingItem, 'deviceId' | 'businessType'>,
  target: PointBindTarget
): string {
  const value = target.type === 'device' ? point.deviceId : point.businessType
  return value && value !== UNASSIGNED_CODE ? value : ''
}

// TODO(backend): 以下批量绑定/解绑方法名为前端预定契约，待 ieccaller 新增批量 RPC 后对齐。
// 约定：绑定只更新目标字段（device_id 或 business_type），不得覆盖另一个绑定维度。
export async function bindPointsToTarget(
  settings: Settings,
  target: PointBindTarget,
  pointIds: string[],
  stationId?: string
): Promise<unknown> {
  if (target.type === 'device') {
    return invoke(settings, 'ieccaller.bindDevicePoints', {
      station: target.stationId,
      deviceId: target.deviceId,
      pointIds,
    })
  }
  return invoke(settings, 'ieccaller.bindBusinessTypePoints', {
    station: stationId || '',
    businessType: target.code,
    pointIds,
  })
}

export async function unbindPointsFromTarget(
  settings: Settings,
  target: PointBindTarget,
  pointIds: string[],
  stationId?: string
): Promise<unknown> {
  if (target.type === 'device') {
    return invoke(settings, 'ieccaller.unbindDevicePoints', {
      station: target.stationId,
      deviceId: target.deviceId,
      pointIds,
    })
  }
  return invoke(settings, 'ieccaller.unbindBusinessTypePoints', {
    station: stationId || '',
    businessType: target.code,
    pointIds,
  })
}
