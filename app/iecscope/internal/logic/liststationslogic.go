package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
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

// ListStations 从关系库装置表分页获取站点目录，点位数实时聚合点位映射表。
//
// 目录是元数据口径，不再查询时序库，也不返回活跃点位/数据量/首末时间：
// 这些指标依赖 TDengine 全表扫描，在大量子表场景下开销不可控，已从目录接口移除。
func (l *ListStationsLogic) ListStations(in *iecscope.ListStationsReq) (*iecscope.ListStationsRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}

	var (
		stats             []model.StationStat
		total             int64
		stationPointCount []model.StationPointCount
	)
	pointStationIDs := []string(nil)
	if station != "" {
		pointStationIDs = []string{station}
	}
	if err := mr.Finish(
		func() error {
			var queryErr error
			stats, total, queryErr = l.svcCtx.IecLinkStore.ListStationStats(l.ctx, station, pageNum, pageSize)
			return queryErr
		}, func() error {
			var queryErr error
			stationPointCount, queryErr = l.svcCtx.DevicePointMappingStore.ListStationPointCounts(l.ctx, pointStationIDs)
			return queryErr
		},
	); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询站点目录失败")
	}
	stationIDs := make([]string, 0, len(stats))
	for _, s := range stats {
		stationIDs = append(stationIDs, s.StationId)
	}
	pointCountByStation := make(map[string]int64, len(stats))
	if len(stationIDs) > 0 {
		wanted := make(map[string]struct{}, len(stationIDs))
		for _, id := range stationIDs {
			wanted[id] = struct{}{}
		}
		for _, count := range stationPointCount {
			if _, ok := wanted[count.StationId]; ok {
				pointCountByStation[count.StationId] = count.PointCount
			}
		}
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
			PointCount:  pointCountByStation[s.StationId],
			DeviceCount: deviceCounts[s.StationId],
		})
	}
	return &iecscope.ListStationsRes{
		Items: items,
		Total: total,
	}, nil
}
