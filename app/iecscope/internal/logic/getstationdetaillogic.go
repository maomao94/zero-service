package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// GetStationDetailLogic 站点详情查询。
type GetStationDetailLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetStationDetailLogic 创建站点详情查询。
func NewGetStationDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetStationDetailLogic {
	return &GetStationDetailLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetStationDetail 返回单站点内点位、设备、业务类型的绑定计数（关系库元数据口径）。
// station_id 必填，查询范围始终收敛在单个站点内。
func (l *GetStationDetailLogic) GetStationDetail(in *iecscope.GetStationDetailReq) (*iecscope.GetStationDetailRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station == "" {
		return nil, paramInvalid("stationId 不能为空")
	}
	if !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}

	pointStat, err := l.svcCtx.DevicePointMappingStore.GetStationBindingStat(l.ctx, station)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询站点绑定统计失败")
	}
	linkCount, err := l.svcCtx.IecLinkStore.CountByStation(l.ctx, station)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询站点链路数失败")
	}
	deviceStat, err := l.svcCtx.IecDeviceStore.GetStationDeviceBindingStat(l.ctx, station)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询站点设备统计失败")
	}
	unboundDeviceCount := deviceStat.DeviceCount - deviceStat.BoundDeviceCount
	if unboundDeviceCount < 0 {
		unboundDeviceCount = 0
	}

	return &iecscope.GetStationDetailRes{
		StationId:                     station,
		LinkCount:                     linkCount,
		PointCount:                    pointStat.PointCount,
		DeviceCount:                   deviceStat.DeviceCount,
		BoundDeviceCount:              deviceStat.BoundDeviceCount,
		UnboundDeviceCount:            unboundDeviceCount,
		BoundPointCount:               pointStat.BoundPointCount,
		UnboundPointCount:             pointStat.UnboundPointCount,
		BusinessTypeBoundPointCount:   pointStat.BusinessTypeBoundPointCount,
		BusinessTypeUnboundPointCount: pointStat.BusinessTypeUnboundPointCount,
	}, nil
}
