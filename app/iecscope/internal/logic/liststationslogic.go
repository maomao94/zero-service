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

// ListStationsLogic 站点目录查询。
type ListStationsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListStationsLogic 创建站点目录查询。
func NewListStationsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListStationsLogic {
	return &ListStationsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListStations 从关系库点位映射表聚合站点下的装置数与点位数。
//
// 目录是元数据口径，不再查询时序库，也不返回活跃点位/数据量/首末时间：
// 这些指标依赖 TDengine 全表扫描，在大量子表场景下开销不可控，已从目录接口移除。
func (l *ListStationsLogic) ListStations(in *iecscope.ListStationsReq) (*iecscope.ListStationsRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	stats, err := l.svcCtx.DevicePointMappingStore.ListStationStats(l.ctx, station)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询站点目录失败")
	}
	stationIDs := make([]string, 0, len(stats))
	for _, s := range stats {
		stationIDs = append(stationIDs, s.StationId)
	}
	deviceCounts, err := l.svcCtx.IecDeviceStore.CountByStations(l.ctx, stationIDs)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询站点设备数失败")
	}
	items := make([]*iecscope.StationItem, 0, len(stats))
	for _, s := range stats {
		items = append(items, &iecscope.StationItem{
			StationId:   s.StationId,
			LinkCount:   s.LinkCount,
			PointCount:  s.PointCount,
			DeviceCount: deviceCounts[s.StationId],
		})
	}
	// 站点目录是整体聚合结果，一次性返回全部站点，不做分页。
	return &iecscope.ListStationsRes{Items: items}, nil
}
