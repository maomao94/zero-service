package logic

import (
	"context"
	"fmt"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryPointAnalogStatsLogic 点位级模拟量统计。
type QueryPointAnalogStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryPointAnalogStatsLogic 创建点位级模拟量统计。
func NewQueryPointAnalogStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPointAnalogStatsLogic {
	return &QueryPointAnalogStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryPointAnalogStats 按指定点位集合统计窗口内均值/极值/条数。
//
// scope.point_ids 必填且最多 200 个，每点位每窗口一行；
// 使用 PARTITION BY TBNAME + INTERVAL，聚合在数据库侧完成。
func (l *QueryPointAnalogStatsLogic) QueryPointAnalogStats(in *iecscope.QueryPointAnalogStatsReq) (*iecscope.QueryPointAnalogStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	// 点位级接口强制要求 point_ids 必填。
	if len(filter.pointIDs) == 0 {
		return nil, paramMissing("点位级模拟量统计 scope.point_ids 必填")
	}
	if len(filter.pointIDs) > maxPointIDs {
		return nil, paramRange("scope.point_ids 最多 %d 个", maxPointIDs)
	}
	if in.PointType == nil {
		return nil, paramMissing("pointType 不能为空")
	}
	info, err := parseAnalogPointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	start, err := parseTimeParam("startTime", in.GetStartTime())
	if err != nil {
		return nil, err
	}
	end, err := parseTimeParam("endTime", in.GetEndTime())
	if err != nil {
		return nil, err
	}
	if start.IsZero() || end.IsZero() {
		return nil, paramMissing("点位级模拟量统计必须提供 startTime 与 endTime")
	}
	interval, err := parseDurationParam("interval", in.GetInterval(), 0)
	if err != nil {
		return nil, err
	}
	if err := validateStatsInterval(interval); err != nil {
		return nil, err
	}
	// 点位级接口固定 POINT 分组，校验窗口数量上限。
	if err := validateStatsWindows(start, end, interval, iecscope.EnergyGroup_ENERGY_GROUP_POINT, len(filter.pointIDs)); err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultEnergyPageSize, maxEnergyPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodePrefixedCursor(in.GetPageToken(), "pa:")
	if err != nil {
		return nil, err
	}

	rows, err := l.collect(info, filter, start, end, interval)
	if err != nil {
		return nil, err
	}

	items := make([]windowItem[*iecscope.AnalogSample], 0, len(rows))
	for _, row := range rows {
		ts := rowTime(row, "ts")
		stationID := rowString(row, "station_id")
		linkID := rowString(row, "link_id")
		pointID := rowString(row, "point_id")
		deviceID := rowString(row, "device_id")
		count := rowInt64(row, "sample_count")
		avg := rowFloat(row, "avg_value")
		if count == 0 {
			avg = 0
		}
		items = append(items, windowItem[*iecscope.AnalogSample]{
			key: energyKey(ts, stationID, linkID, pointID, deviceID),
			value: &iecscope.AnalogSample{
				Ts:           formatSecondTime(ts),
				StationId:    stationID,
				LinkId:       linkID,
				PointId:      pointID,
				Avg:          avg,
				Max:          rowFloat(row, "max_value"),
				Min:          rowFloat(row, "min_value"),
				SampleCount:  count,
				PointCount:   1,
				DeviceId:     deviceID,
				DeviceName:   rowString(row, "device_name"),
				BusinessType: rowString(row, "business_type"),
			},
		})
	}
	sortWindowItems(items)
	samples, nextPageToken := paginateWindowItems(items, cursor, "pa:", pageSize)
	return &iecscope.QueryPointAnalogStatsRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 按点位粒度采集每个点位每个窗口的均值/极值/条数。
// 使用 PARTITION BY TBNAME + INTERVAL，每点位每窗口一行，聚合在数据库侧完成。
func (l *QueryPointAnalogStatsLogic) collect(info pointTypeInfo, filter scopeFilter, start, end time.Time, interval time.Duration) ([]tsdbx.Row, error) {
	col := info.valueColumn
	selects := []any{
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_device_id").As("device_id"),
		goqu.L("MAX(device_name)").As("device_name"),
		goqu.C("tag_business_type").As("business_type"),
		tsdbx.WStart().As("ts"),
		goqu.L(fmt.Sprintf("AVG(CAST(%s AS DOUBLE))", col)).As("avg_value"),
		goqu.L(fmt.Sprintf("MAX(CAST(%s AS DOUBLE))", col)).As("max_value"),
		goqu.L(fmt.Sprintf("MIN(CAST(%s AS DOUBLE))", col)).As("min_value"),
		goqu.L(fmt.Sprintf("COUNT(%s)", col)).As("sample_count"),
	}
	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	suffix := tsdbx.PartitionByTBNameClause + " " + energyIntervalClause(interval)
	rows, err := l.svcCtx.DB.RunSuffix(l.ctx, query, suffix)
	if err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}
