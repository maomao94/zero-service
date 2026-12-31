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

// 点位维护：批量绑定设备，经 iecscope 调用 ieccaller 落关系库。
func (l *BindDevicePointsLogic) BindDevicePoints(in *iecscope.BindDevicePointsReq) (*iecscope.BindDevicePointsRes, error) {
	client := l.svcCtx.IecCallerClient
	if _, err := client.BindDevicePoints(l.ctx, &ieccaller.BindDevicePointsReq{
		Station:  in.GetStation(),
		DeviceId: in.GetDeviceId(),
		PointIds: in.GetPointIds(),
	}); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "批量绑定点位到设备失败")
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
	return &iecscope.BindDevicePointsRes{}, nil
}
