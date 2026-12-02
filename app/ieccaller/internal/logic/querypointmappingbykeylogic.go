package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type QueryPointMappingByKeyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryPointMappingByKeyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPointMappingByKeyLogic {
	return &QueryPointMappingByKeyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 根据 pointId 或 host/port/coa/ioa 查询点位绑定信息
func (l *QueryPointMappingByKeyLogic) QueryPointMappingByKey(in *ieccaller.QueryPointMappingByKeyReq) (*ieccaller.QueryPointMappingByKeyRes, error) {
	if l.svcCtx.DevicePointMappingStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "device point mapping model is not initialized")
	}
	pointID, err := resolvePointID(in.PointId, in.LinkId, in.Host, in.Port, in.Coa, in.Ioa)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_PARAM_INVALID, err, "点位标识不合法")
	}
	mapping, err := l.svcCtx.DevicePointMappingStore.FindOneByPointID(l.ctx, pointID)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
	}
	return &ieccaller.QueryPointMappingByKeyRes{
		Mapping: toPbDevicePointMapping(mapping),
	}, nil
}
