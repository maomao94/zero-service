package logic

import (
	"context"

	"zero-service/app/iecscope/internal/svc"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/logx"
)

// deviceNameMap 一次性加载 (station, device_id) 对应的设备名称。
//
// 设备名称只存在于关系库 iec_device，时序查询不再读取冗余列；
// 页面结果按页去重后批量查询，成本只与设备数相关。
// 关系库未配置或查询失败时返回空 map，接口继续返回其它字段。
func deviceNameMap(ctx context.Context, svcCtx *svc.ServiceContext, keys []model.DeviceKey) map[model.DeviceKey]string {
	out := make(map[model.DeviceKey]string, len(keys))
	if svcCtx == nil || svcCtx.IecDeviceStore == nil || len(keys) == 0 {
		return out
	}
	seen := make(map[model.DeviceKey]struct{}, len(keys))
	unique := make([]model.DeviceKey, 0, len(keys))
	for _, key := range keys {
		if key.Station == "" || key.DeviceId == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, key)
	}
	if len(unique) == 0 {
		return out
	}
	devices, err := svcCtx.IecDeviceStore.FindByKeys(ctx, unique)
	if err != nil {
		logx.WithContext(ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", err)
		return out
	}
	for key, device := range devices {
		out[key] = device.DeviceName
	}
	return out
}

// deviceKeyOf 组装设备键，空值返回零值（查询时会被跳过）。
func deviceKeyOf(stationID, deviceID string) model.DeviceKey {
	return model.DeviceKey{Station: stationID, DeviceId: deviceID}
}
