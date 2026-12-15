package logic

import (
	"context"
	"fmt"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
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
	offset, err := decodeOffset(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	if offset > maxEnergyOffset {
		return nil, paramRange("pageToken 偏移不能超过 %d", maxEnergyOffset)
	}

	// 时序聚合与点位名称互不依赖，并发查询；名称只做展示增强。
	var (
		rows         []statRow
		rowsErr      error
		pointNames   map[string]string
		pointNameErr error
	)
	mr.FinishVoid(
		func() {
			rows, rowsErr = l.collect(info, filter, start, end, interval, pageSize, offset)
		},
		func() {
			pointNames, pointNameErr = l.svcCtx.DevicePointMappingStore.FindPointNamesByPointIDs(l.ctx, filter.pointIDs)
			if pointNameErr != nil {
				logx.WithContext(l.ctx).Errorf("load point names failed | 查询点位名称失败, error: %v", pointNameErr)
			}
		},
	)
	if rowsErr != nil {
		return nil, rowsErr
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
	samples := make([]*iecscope.AnalogSample, 0, len(rows))
	for _, row := range rows {
		ts := valueTime(row.Ts)
		count := valueInt64(row.SampleCount)
		avg := valueFloat(row.Avg)
		if count == 0 {
			avg = 0
		}
		samples = append(samples, &iecscope.AnalogSample{
			Ts:           formatSecondTime(ts),
			StationId:    row.StationID,
			LinkId:       row.LinkID,
			PointId:      row.PointID,
			Avg:          avg,
			Max:          valueFloat(row.Max),
			Min:          valueFloat(row.Min),
			SampleCount:  count,
			PointCount:   1,
			DeviceId:     row.DeviceID,
			DeviceName:   devices[model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID}].DeviceName,
			BusinessType: row.BusinessType,
			PointName:    pointNames[row.PointID],
		})
	}
	nextPageToken := dbx.NextOffsetToken(offset, pageSize, hasMore)
	return &iecscope.QueryPointAnalogStatsRes{
		Samples:       samples,
		NextPageToken: nextPageToken,
	}, nil
}

// collect 按点位粒度采集每个点位每个窗口的均值/极值/条数。
//
// 使用 PARTITION BY TBNAME + INTERVAL，每点位每窗口一行，聚合在数据库侧完成；
// 排序与分页同样下推 TDengine（TDengine 3.3.8.8 实测窗口聚合带 ORDER BY 时
// LIMIT/OFFSET 全局生效），Go 侧只拿当前页数据，不做内存排序与切片。
func (l *QueryPointAnalogStatsLogic) collect(info pointTypeInfo, filter scopeFilter, start, end time.Time, interval time.Duration, pageSize, offset int) ([]statRow, error) {
	col := info.valueColumn
	selects := []any{
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_device_id").As("device_id"),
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
	suffix := tsdbx.PageSuffix(
		tsdbx.PartitionByTBNameClause+" "+energyIntervalClause(interval),
		[]string{"point_id"}, pageSize, offset)
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}
