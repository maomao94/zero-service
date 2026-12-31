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

type BindBusinessTypePointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBindBusinessTypePointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BindBusinessTypePointsLogic {
	return &BindBusinessTypePointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位维护：批量绑定业务类型，经 iecscope 调用 ieccaller 落关系库。
func (l *BindBusinessTypePointsLogic) BindBusinessTypePoints(in *iecscope.BindBusinessTypePointsReq) (*iecscope.BindBusinessTypePointsRes, error) {
	client := l.svcCtx.IecCallerClient
	if _, err := client.BindBusinessTypePoints(l.ctx, &ieccaller.BindBusinessTypePointsReq{
		Station:      in.GetStation(),
		BusinessType: in.GetBusinessType(),
		PointIds:     in.GetPointIds(),
	}); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "批量绑定点位到业务类型失败")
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
	return &iecscope.BindBusinessTypePointsRes{}, nil
}
