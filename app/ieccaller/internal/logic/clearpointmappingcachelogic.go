package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type ClearPointMappingCacheLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewClearPointMappingCacheLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ClearPointMappingCacheLogic {
	return &ClearPointMappingCacheLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 清除点位绑定缓存（支持批量）
func (l *ClearPointMappingCacheLogic) ClearPointMappingCache(in *ieccaller.ClearPointMappingCacheReq) (*ieccaller.ClearPointMappingCacheRes, error) {
	clearedCount := int64(0)

	// 按点位清除
	if len(in.Keys) > 0 {
		for _, key := range in.Keys {
			if _, exists := l.svcCtx.DevicePointMappingStore.GetCache(l.ctx, key); exists {
				if err := l.svcCtx.DevicePointMappingStore.RemoveCache(l.ctx, key); err != nil {
					return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_CACHE, err, "清除缓存失败(key)")
				}
				clearedCount++
			}
		}
	}

	// 按设备清除
	if len(in.DeviceInfos) > 0 {
		devices := make([]model.DeviceCacheKey, 0, len(in.DeviceInfos))
		for _, info := range in.DeviceInfos {
			if info == nil || info.Station == "" || info.DeviceId == "" {
				continue
			}
			devices = append(devices, model.DeviceCacheKey{Station: info.Station, DeviceID: info.DeviceId})
		}
		cleared, err := l.svcCtx.DevicePointMappingStore.RemoveCacheByDevices(l.ctx, devices)
		if err != nil {
			l.Errorf("clear device mapping cache failed | 清理设备点位缓存失败, devices: %d, error: %v", len(devices), err)
		} else {
			clearedCount += cleared
		}
	}

	if err := l.svcCtx.PushPbBroadcast(l.ctx, ieccaller.IecCaller_ClearPointMappingCache_FullMethodName, in); err != nil {
		l.Errorf("broadcast clear point mapping cache failed | 广播清除点位映射缓存失败, error: %v", err)
	}
	l.Infof("point mapping cache cleared | 点位映射缓存已清除, clearedCount: %d", clearedCount)
	return &ieccaller.ClearPointMappingCacheRes{
		ClearedCount: clearedCount,
	}, nil
}
