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
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryConsumptionLogic 累计量统计。
type QueryConsumptionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryConsumptionLogic 创建累计量统计。
func NewQueryConsumptionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryConsumptionLogic {
	return &QueryConsumptionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryConsumption 按窗口统计累计量差值（用电量等）。
//
// 窗口差值 = LAST(counter_reading) - FIRST(counter_reading)；
// 复位（差值为负）、进位或人工调整的窗口差值丢弃并标记 counter_reset。
// 聚合、排序与分页全部下推 TDengine（两层查询，TDengine 3.3.8.8 真库验证
// 通过），Go 侧只拿当前页数据，不做内存聚合、排序与切片。
func (l *QueryConsumptionLogic) QueryConsumption(in *iecscope.QueryConsumptionReq) (*iecscope.QueryConsumptionRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	// 聚合级接口不接受点位子集，点位粒度请使用 QueryPointConsumption。
	if err := rejectPointIDs(filter, "QueryPointConsumption"); err != nil {
		return nil, err
	}
	// 接口只统计累计量点位，类型固定，调用方无需传 point_type。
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
		return nil, paramMissing("累计量统计必须提供 startTime 与 endTime")
	}
	interval, err := parseDurationParam("interval", in.GetInterval(), 0)
	if err != nil {
		return nil, err
	}
	if err := validateStatsInterval(interval); err != nil {
		return nil, err
	}
	group, err := parseEnergyGroup(in.GetGroupBy())
	if err != nil {
		return nil, err
	}
	// 聚合级接口拒绝 POINT 分组，引导调用方使用点位级接口 QueryPointConsumption。
	if group == iecscope.EnergyGroup_ENERGY_GROUP_POINT {
		return nil, paramInvalid("group_by=POINT 不支持，请改用 QueryPointConsumption 接口")
	}
	if err := validateStatsWindows(start, end, interval, group, 0); err != nil {
		return nil, err
	}
	// 累计量差值按点位粒度取 FIRST/LAST 后在 SQL 内完成分组汇总，但内层
	// 仍会按点位物化中间行，这里先数点位数做上限校验，防止大范围请求在
	// 数据库侧产生海量中间行。
	pointCount, err := l.countPoints(info, filter, start, end)
	if err != nil {
		return nil, err
	}
	if pointCount > maxConsumptionPoints {
		return nil, paramRange("累计量统计范围内点位数不能超过 %d，请用 scope 缩小范围", maxConsumptionPoints)
	}
	windows := countWindows(start, end, interval)
	if int64(windows)*pointCount > maxEnergySamples {
		return nil, paramRange("窗口数 × 点位数不能超过 %d，请缩小时间范围或调大 interval", maxEnergySamples)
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

	rows, err := l.collect(info, filter, group, start, end, interval, pageSize, offset)
	if err != nil {
		return nil, err
	}

	// LIMIT 取 pageSize+1 用于探测下一页，多出的探测行不返回。
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	for _, row := range rows {
		deviceKeys = append(deviceKeys, model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID})
	}
	devices, deviceErr := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
	if deviceErr != nil {
		// 设备名称只是展示增强，查询失败不阻断统计结果。
		logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
	}
	samples := make([]*iecscope.ConsumptionSample, 0, len(rows))
	for _, row := range rows {
		samples = append(samples, &iecscope.ConsumptionSample{
			Ts:           formatSecondTime(valueTime(row.Ts)),
			StationId:    row.StationID,
			LinkId:       row.LinkID,
			PointId:      row.PointID,
			Consumption:  valueFloat(row.Consumption),
			SampleCount:  valueInt64(row.SampleCount),
			PointCount:   valueInt64(row.PointCount),
			CounterReset: valueInt64(row.HasReset) > 0,
			DeviceId:     row.DeviceID,
			DeviceName:   devices[model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID}].DeviceName,
			BusinessType: row.BusinessType,
		})
	}
	nextPageToken := dbx.NextOffsetToken(offset, pageSize, hasMore)
	return &iecscope.QueryConsumptionRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 两层下推采集累计量窗口差值（TDengine 3.3.8.8 真库验证通过）。
//
// 内层 PARTITION BY TBNAME + INTERVAL 每点位每窗口一行，计算 LAST-FIRST 差值
// 与复位标记（差值为负、进位、人工调整）；外层按分组维度 GROUP BY 汇总：
// 复位点位的差值不计入（delta * (1 - is_reset)），任意点位复位则整组标记
// counter_reset（MAX(is_reset)），去重点位数由 COUNT(*) 直接得出（内层每点位
// 每窗口恰一行）。外层排序与分页用 goqu 原生 ORDER BY + LIMIT pageSize+1
// OFFSET 下推，Go 侧只拿当前页数据。
// 时间等条件由 goqu 默认渲染内联转义（无占位符），内层 SQL 可安全拼接
// TDengine 专有子句后作为外层子查询来源。
func (l *QueryConsumptionLogic) collect(info pointTypeInfo, filter scopeFilter, group iecscope.EnergyGroup, start, end time.Time, interval time.Duration, pageSize, offset int) ([]statRow, error) {
	resetCase := "CASE WHEN LAST(counter_reading) - FIRST(counter_reading) < 0 " +
		"OR MAX(CAST(has_carry AS INT)) > 0 OR MAX(CAST(is_adjusted AS INT)) > 0 THEN 1 ELSE 0 END"
	innerCols := []any{goqu.C("tag_point_id")}
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_STATION:
		innerCols = append(innerCols, goqu.C("tag_station"))
	case iecscope.EnergyGroup_ENERGY_GROUP_LINK:
		innerCols = append(innerCols, goqu.C("tag_station"), goqu.C("tag_link_id"))
	case iecscope.EnergyGroup_ENERGY_GROUP_DEVICE:
		innerCols = append(innerCols, goqu.C("tag_station"), goqu.C("tag_device_id"), goqu.C("tag_business_type"))
	}
	innerCols = append(innerCols,
		tsdbx.WStart().As("ts"),
		goqu.L("LAST(counter_reading) - FIRST(counter_reading)").As("delta"),
		goqu.L("COUNT(*)").As("cnt"),
		goqu.L(resetCase).As("is_reset"),
	)
	inner := l.svcCtx.DB.From(info.stable).Select(innerCols...)
	inner = filter.apply(inner)
	inner = applyTimeRange(inner, start, end)
	innerSQL, _, err := inner.ToSQL()
	if err != nil {
		return nil, dbError(err)
	}
	innerExpr := goqu.L("(" + innerSQL + " " +
		tsdbx.PartitionByTBNameClause + " " + energyIntervalClause(interval) + ") AS inner_query")

	var dimNames []string
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_STATION:
		dimNames = []string{"tag_station"}
	case iecscope.EnergyGroup_ENERGY_GROUP_LINK:
		dimNames = []string{"tag_station", "tag_link_id"}
	case iecscope.EnergyGroup_ENERGY_GROUP_DEVICE:
		dimNames = []string{"tag_station", "tag_device_id"}
	}
	outerCols := make([]any, 0, len(dimNames)+7)
	for _, name := range dimNames {
		outerCols = append(outerCols, goqu.C(name).As(statColumnAlias(name)))
	}
	outerCols = append(outerCols,
		goqu.C("ts"),
		goqu.L("SUM(delta * (1 - is_reset))").As("consumption"),
		goqu.L("MAX(is_reset)").As("has_reset"),
		goqu.L("SUM(cnt)").As("sample_count"),
		goqu.L("COUNT(*)").As("point_count"),
	)
	if group == iecscope.EnergyGroup_ENERGY_GROUP_DEVICE {
		outerCols = append(outerCols, goqu.L("MAX(tag_business_type)").As("business_type"))
	}
	groupCols := make([]any, 0, len(dimNames)+1)
	order := make([]exp.OrderedExpression, 0, len(dimNames)+1)
	order = append(order, goqu.C("ts").Asc())
	for _, name := range dimNames {
		groupCols = append(groupCols, goqu.C(name))
		order = append(order, goqu.C(name).Asc())
	}
	groupCols = append(groupCols, goqu.C("ts"))
	outer := l.svcCtx.DB.FromLiteral(innerExpr).Select(outerCols...).GroupBy(groupCols...).
		Order(order...).Limit(uint(pageSize + 1))
	if offset > 0 {
		outer = outer.Offset(uint(offset))
	}
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, outer, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}

// countPoints 统计满足过滤条件与时间范围内的点位数量（去重 TBNAME）。
// 用于累计量统计的前置上限检查，避免内层点位级物化产生海量中间行。
func (l *QueryConsumptionLogic) countPoints(info pointTypeInfo, filter scopeFilter, start, end time.Time) (int64, error) {
	inner := l.svcCtx.DB.From(info.stable).
		Select(tsdbx.TBName()).
		Distinct()
	inner = filter.apply(inner)
	inner = applyTimeRange(inner, start, end)
	outer := l.svcCtx.DB.FromSub(inner, "t").
		Select(goqu.L("COUNT(*)").As("point_count"))
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, outer, &rows); err != nil {
		return 0, dbError(err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return valueInt64(rows[0].PointCount), nil
}
