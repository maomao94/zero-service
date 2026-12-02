package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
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
	if l.svcCtx.DevicePointMappingStore == nil {
		return &ieccaller.ClearPointMappingCacheRes{}, nil
	}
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
	if len(in.KeyInfos) > 0 {
		for _, info := range in.KeyInfos {
			pointID, err := resolvePointID(info.PointId, info.LinkId, info.Host, info.Port, info.Coa, info.Ioa)
			if err != nil {
				l.Errorf("resolve point id failed | 解析点位标识失败, pointId: %s, linkId: %s, host: %s, port: %d, coa: %d, ioa: %d, error: %v", info.PointId, info.LinkId, info.Host, info.Port, info.Coa, info.Ioa, err)
				continue
			}
			key := l.svcCtx.DevicePointMappingStore.GenerateCacheKey(pointID)
			if _, exists := l.svcCtx.DevicePointMappingStore.GetCache(l.ctx, key); exists {
				if err := l.svcCtx.DevicePointMappingStore.RemoveCache(l.ctx, key); err != nil {
					return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_CACHE, err, "清除缓存失败(keyInfo)")
				}
				clearedCount++
			}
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
