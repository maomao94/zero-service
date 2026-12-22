package logic

import (
	"context"
	"sort"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
)

const (
	defaultDashboardTopN = 10
	maxDashboardTopN     = 20
)

// GetDashboardOverviewLogic 大屏概览查询。
type GetDashboardOverviewLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetDashboardOverviewLogic 创建大屏概览查询。
func NewGetDashboardOverviewLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetDashboardOverviewLogic {
	return &GetDashboardOverviewLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetDashboardOverview 一次返回场站/装置/点位/设备总数，以及按点位数排序的 Top N 场站。
func (l *GetDashboardOverviewLogic) GetDashboardOverview(in *iecscope.GetDashboardOverviewReq) (*iecscope.GetDashboardOverviewRes, error) {
	topN := in.GetTopN()
	if topN < 0 {
		return nil, paramRange("topN 不能为负数")
	}
	if topN == 0 {
		topN = defaultDashboardTopN
	}
	if topN > maxDashboardTopN {
		return nil, paramRange("topN 最大为 %d", maxDashboardTopN)
	}

	var (
		stationPointCounts []model.StationPointCount
		stationCount       int64
		linkCount          int64
		deviceCount        int64
	)
	if err := mr.Finish(
		func() error {
			var queryErr error
			stationPointCounts, queryErr = l.svcCtx.DevicePointMappingStore.ListStationPointCounts(l.ctx, nil)
			return queryErr
		},
		func() error {
			var queryErr error
			stationCount, linkCount, queryErr = l.svcCtx.IecLinkStore.CountTotals(l.ctx)
			return queryErr
		},
		func() error {
			var queryErr error
			deviceCount, queryErr = l.svcCtx.IecDeviceStore.CountAll(l.ctx)
			return queryErr
		},
	); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询大屏概览失败")
	}

	var totalPoints int64
	for _, item := range stationPointCounts {
		totalPoints += item.PointCount
	}
	sort.SliceStable(stationPointCounts, func(i, j int) bool {
		if stationPointCounts[i].PointCount != stationPointCounts[j].PointCount {
			return stationPointCounts[i].PointCount > stationPointCounts[j].PointCount
		}
		return stationPointCounts[i].StationId < stationPointCounts[j].StationId
	})
	if int64(len(stationPointCounts)) > topN {
		stationPointCounts = stationPointCounts[:topN]
	}
	topStationIDs := make([]string, 0, len(stationPointCounts))
	for _, item := range stationPointCounts {
		topStationIDs = append(topStationIDs, item.StationId)
	}

	linkCounts := make(map[string]int64, len(topStationIDs))
	deviceCounts := make(map[string]int64, len(topStationIDs))
	if len(topStationIDs) > 0 {
		if err := mr.Finish(
			func() error {
				var queryErr error
				linkCounts, queryErr = l.svcCtx.IecLinkStore.CountByStations(l.ctx, topStationIDs)
				return queryErr
			},
			func() error {
				var queryErr error
				deviceCounts, queryErr = l.svcCtx.IecDeviceStore.CountByStations(l.ctx, topStationIDs)
				return queryErr
			},
		); err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询大屏场站排行失败")
		}
	}

	topStations := make([]*iecscope.StationItem, 0, len(stationPointCounts))
	for _, item := range stationPointCounts {
		topStations = append(topStations, &iecscope.StationItem{
			StationId:   item.StationId,
			LinkCount:   linkCounts[item.StationId],
			PointCount:  item.PointCount,
			DeviceCount: deviceCounts[item.StationId],
		})
	}
	return &iecscope.GetDashboardOverviewRes{
		StationCount: stationCount,
		LinkCount:    linkCount,
		PointCount:   totalPoints,
		DeviceCount:  deviceCount,
		TopStations:  topStations,
	}, nil
}
