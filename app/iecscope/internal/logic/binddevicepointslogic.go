package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type BindDevicePointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBindDevicePointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BindDevicePointsLogic {
	return &BindDevicePointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位维护：批量绑定设备，经 iecscope 调用 ieccaller 落关系库后自动同步已落库子表标签。
func (l *BindDevicePointsLogic) BindDevicePoints(in *iecscope.BindDevicePointsReq) (*iecscope.BindDevicePointsRes, error) {
	if l.svcCtx == nil || l.svcCtx.IecCallerClient == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "iecscope 未配置 IecCallerConf，无法处理点位映射变更")
	}
	client := l.svcCtx.IecCallerClient
	if _, err := client.BindDevicePoints(l.ctx, &ieccaller.BindDevicePointsReq{
		Station:  in.GetStation(),
		DeviceId: in.GetDeviceId(),
		PointIds: in.GetPointIds(),
	}); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "批量绑定点位到设备失败")
	}
	pointIDs := in.GetPointIds()
	var synced, skipped int32
	if len(pointIDs) > 0 && l.svcCtx.PointTagSyncer != nil {
		result, syncErr := l.svcCtx.PointTagSyncer.Sync(l.ctx, pointIDs)
		synced, skipped = result.Synced, result.Skipped
		if syncErr != nil {
			l.Errorf("sync point mapping tags after bind device failed | 点位映射标签同步失败, point_count=%d, synced=%d, skipped=%d, error=%v",
				len(pointIDs), result.Synced, result.Skipped, syncErr)
		}
	}
	if len(pointIDs) > 0 {
		if _, err := client.ClearPointMappingCache(l.ctx, &ieccaller.ClearPointMappingCacheReq{
			Keys: pointIDs,
		}); err != nil {
			l.Errorf("clear point mapping cache after tag sync failed | 标签同步后清除点位映射缓存失败, point_count=%d, error=%v",
				len(pointIDs), err)
		}
	}
	return &iecscope.BindDevicePointsRes{Synced: synced, Skipped: skipped}, nil
}
