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

type UnbindDevicePointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnbindDevicePointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnbindDevicePointsLogic {
	return &UnbindDevicePointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位维护：批量解绑设备，经 iecscope 调用 ieccaller 落关系库。
func (l *UnbindDevicePointsLogic) UnbindDevicePoints(in *iecscope.UnbindDevicePointsReq) (*iecscope.UnbindDevicePointsRes, error) {
	client := l.svcCtx.IecCallerClient
	if _, err := client.UnbindDevicePoints(l.ctx, &ieccaller.UnbindDevicePointsReq{
		Station:  in.GetStation(),
		DeviceId: in.GetDeviceId(),
		PointIds: in.GetPointIds(),
	}); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "批量解绑设备点位失败")
	}
	pointIDs := in.GetPointIds()
	if len(pointIDs) > 0 {
		if _, err := client.ClearPointMappingCache(l.ctx, &ieccaller.ClearPointMappingCacheReq{
			Keys: pointIDs,
		}); err != nil {
			l.Errorf("clear point mapping cache failed | 清除点位映射缓存失败, point_count=%d, error=%v",
				len(pointIDs), err)
		}
	}
	return &iecscope.UnbindDevicePointsRes{}, nil
}
