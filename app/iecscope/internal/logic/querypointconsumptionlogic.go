package logic

import (
	"context"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
	"zero-service/model"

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
	offset, err := decodeOffset(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	if offset > maxEnergyOffset {
		return nil, paramRange("pageToken 偏移不能超过 %d", maxEnergyOffset)
	}

	rows, err := l.collect(info, filter, start, end, interval, pageSize, offset)
	if err != nil {
		return nil, err
	}

	// LIMIT 取 pageSize+1 用于探测下一页，多出的探测行不返回。
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	pointIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		deviceKeys = append(deviceKeys, deviceKeyOf(row.StationID, row.DeviceID))
		pointIDs = append(pointIDs, row.PointID)
	}
	names := deviceNameMap(l.ctx, l.svcCtx, deviceKeys)
	pointNames := pointNameMap(l.ctx, l.svcCtx, pointIDs)
	samples := make([]*iecscope.ConsumptionSample, 0, len(rows))
	for _, row := range rows {
		first := valueFloat(row.FirstValue)
		last := valueFloat(row.LastValue)
		delta := last - first
		reset := delta < 0 || valueInt64(row.HasCarry) > 0 || valueInt64(row.IsAdjusted) > 0
		consumption := 0.0
		if !reset {
			consumption = delta
		}
		samples = append(samples, &iecscope.ConsumptionSample{
			Ts:           formatSecondTime(valueTime(row.Ts)),
			StationId:    row.StationID,
			LinkId:       row.LinkID,
			PointId:      row.PointID,
			Consumption:  consumption,
			SampleCount:  valueInt64(row.SampleCount),
			PointCount:   1,
			CounterReset: reset,
			DeviceId:     row.DeviceID,
			DeviceName:   names[deviceKeyOf(row.StationID, row.DeviceID)],
			BusinessType: row.BusinessType,
			PointName:    pointNames[row.PointID],
		})
	}
	nextPageToken := dbx.NextOffsetToken(offset, pageSize, hasMore)
	return &iecscope.QueryPointConsumptionRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 按点位粒度采集每个点位每个窗口的累计量首末值。
//
// 使用 PARTITION BY TBNAME + INTERVAL，每点位每窗口一行，聚合在数据库侧完成；
// 排序与分页同样下推 TDengine（TDengine 3.3.8.8 实测窗口聚合带 ORDER BY 时
// LIMIT/OFFSET 全局生效），Go 侧只拿当前页数据，不做内存排序与切片。
func (l *QueryPointConsumptionLogic) collect(info pointTypeInfo, filter scopeFilter, start, end time.Time, interval time.Duration, pageSize, offset int) ([]statRow, error) {
	selects := append(pointTags(),
		tsdbx.WStart().As("ts"),
		goqu.L("FIRST(counter_reading)").As("first_value"),
		goqu.L("LAST(counter_reading)").As("last_value"),
		goqu.L("COUNT(*)").As("sample_count"),
		goqu.L("MAX(CAST(has_carry AS INT))").As("has_carry"),
		goqu.L("MAX(CAST(is_adjusted AS INT))").As("is_adjusted"),
	)
	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	suffix := tsdbx.PageSuffix(
		tsdbx.PartitionByTBNameClause+" "+energyIntervalClause(interval),
		[]string{"point_id"}, pageSize, offset)
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}
