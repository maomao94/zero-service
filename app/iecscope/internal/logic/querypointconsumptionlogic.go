package logic

import (
	"context"
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryPointConsumptionLogic 点位级累计量统计。
type QueryPointConsumptionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryPointConsumptionLogic 创建点位级累计量统计。
func NewQueryPointConsumptionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPointConsumptionLogic {
	return &QueryPointConsumptionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryPointConsumption 按指定点位集合统计窗口内累计量差值。
//
// scope.point_ids 必填且最多 200 个，每点位每窗口一行；
// 窗口差值 = LAST(counter_reading) - FIRST(counter_reading)；
// 复位（差值为负）、进位或人工调整的窗口差值丢弃并标记 counter_reset。
func (l *QueryPointConsumptionLogic) QueryPointConsumption(in *iecscope.QueryPointConsumptionReq) (*iecscope.QueryPointConsumptionRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	// 点位级接口强制要求 point_ids 必填。
	if len(filter.pointIDs) == 0 {
		return nil, paramMissing("点位级累计量统计 scope.point_ids 必填")
	}
	if len(filter.pointIDs) > maxPointIDs {
		return nil, paramRange("scope.point_ids 最多 %d 个", maxPointIDs)
	}
	// 接口只统计累计量点位，类型固定。
	info, err := parsePointType(iecscope.PointType_POINT_TYPE_COUNTER)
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
		return nil, paramMissing("点位级累计量统计必须提供 startTime 与 endTime")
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
	cursor, err := decodePrefixedCursor(in.GetPageToken(), "pc:")
	if err != nil {
		return nil, err
	}

	rows, err := l.collect(info, filter, start, end, interval)
	if err != nil {
		return nil, err
	}

	items := make([]windowItem[*iecscope.ConsumptionSample], 0, len(rows))
	for _, row := range rows {
		first := rowFloat(row, "first_value")
		last := rowFloat(row, "last_value")
		delta := last - first
		reset := delta < 0 || rowInt64(row, "has_carry") > 0 || rowInt64(row, "is_adjusted") > 0
		consumption := 0.0
		if !reset {
			consumption = delta
		}
		ts := rowTime(row, "ts")
		stationID := rowString(row, "station_id")
		linkID := rowString(row, "link_id")
		pointID := rowString(row, "point_id")
		deviceID := rowString(row, "device_id")
		items = append(items, windowItem[*iecscope.ConsumptionSample]{
			key: energyKey(ts, stationID, linkID, pointID, deviceID),
			value: &iecscope.ConsumptionSample{
				Ts:           formatSecondTime(ts),
				StationId:    stationID,
				LinkId:       linkID,
				PointId:      pointID,
				Consumption:  consumption,
				SampleCount:  rowInt64(row, "sample_count"),
				PointCount:   1,
				CounterReset: reset,
				DeviceId:     deviceID,
				DeviceName:   rowString(row, "device_name"),
				BusinessType: rowString(row, "business_type"),
			},
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })
	samples, nextPageToken := paginateWindowItems(items, cursor, "pc:", pageSize)
	return &iecscope.QueryPointConsumptionRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 按点位粒度采集每个点位每个窗口的累计量首末值。
// 使用 PARTITION BY TBNAME + INTERVAL，每点位每窗口一行。
func (l *QueryPointConsumptionLogic) collect(info pointTypeInfo, filter scopeFilter, start, end time.Time, interval time.Duration) ([]tsdbx.Row, error) {
	selects := append(pointTags(),
		tsdbx.WStart().As("ts"),
		goqu.L("FIRST(counter_reading)").As("first_value"),
		goqu.L("LAST(counter_reading)").As("last_value"),
		goqu.L("COUNT(*)").As("sample_count"),
		goqu.L("MAX(CAST(has_carry AS INT))").As("has_carry"),
		goqu.L("MAX(CAST(is_adjusted AS INT))").As("is_adjusted"),
		goqu.L("MAX(device_name)").As("device_name"),
	)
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
