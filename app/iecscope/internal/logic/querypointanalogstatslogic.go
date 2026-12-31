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

// QueryPointAnalogStats 按点位集合或范围过滤统计窗口内均值/极值/条数。
//
// scope.point_ids 可选且最多 200 个；为空时必须至少指定站点/链路/设备/业务类型之一，
// 按范围查询所有匹配点位，每点位每窗口一行。
func (l *QueryPointAnalogStatsLogic) QueryPointAnalogStats(in *iecscope.QueryPointAnalogStatsReq) (*iecscope.QueryPointAnalogStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	if len(filter.pointIDs) > maxPointIDs {
		return nil, paramRange("scope.point_ids 最多 %d 个", maxPointIDs)
	}
	if len(filter.pointIDs) == 0 && !filter.hasRangeFilter() {
		return nil, paramMissing("scope.point_ids 为空时必须至少指定站点/链路/设备/业务类型过滤条件")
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
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultEnergyPageSize, maxEnergyPageSize)
	if err != nil {
		return nil, err
	}
	offset, err := decodeOffset(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	// 显式点位时，与原实现一致：时序聚合与点位名称查询并发执行，避免额外串行往返；
	// 范围查询点位 ID 只有查完才知道，名称与设备名称在结果返回后再并发回填。
	var (
		rows       []statRow
		rowsErr    error
		pointMetas map[string]model.IecDevicePointMapping
	)
	if len(filter.pointIDs) > 0 {
		mr.FinishVoid(
			func() { rows, rowsErr = l.collect(info, filter, start, end, interval, pageSize, offset) },
			func() {
				metas, nameErr := l.svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(l.ctx, filter.pointIDs)
				if nameErr != nil {
					logx.WithContext(l.ctx).Errorf("load point names failed | 查询点位名称失败, error: %v", nameErr)
				} else {
					pointMetas = metas
				}
			},
		)
		if rowsErr != nil {
			return nil, rowsErr
		}
	} else {
		rows, rowsErr = l.collect(info, filter, start, end, interval, pageSize, offset)
		if rowsErr != nil {
			return nil, rowsErr
		}
	}
	// LIMIT 取 pageSize+1 用于探测下一页，多出的探测行不返回。
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	deviceKeys := make([]model.DeviceKey, 0, len(rows))
	for _, row := range rows {
		deviceKeys = append(deviceKeys, model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID})
	}
	var devices map[model.DeviceKey]model.IecDevice
	if len(filter.pointIDs) == 0 {
		pointIDs := make([]string, 0, len(rows))
		seenIDs := make(map[string]struct{}, len(rows))
		for _, row := range rows {
			if _, ok := seenIDs[row.PointID]; ok {
				continue
			}
			seenIDs[row.PointID] = struct{}{}
			pointIDs = append(pointIDs, row.PointID)
		}
		var (
			nameErr   error
			deviceErr error
		)
		mr.FinishVoid(
			func() {
				if len(pointIDs) == 0 {
					return
				}
				pointMetas, nameErr = l.svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(l.ctx, pointIDs)
				if nameErr != nil {
					logx.WithContext(l.ctx).Errorf("load point names failed | 查询点位名称失败, error: %v", nameErr)
				}
			},
			func() {
				if len(deviceKeys) == 0 {
					return
				}
				devices, deviceErr = l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
				if deviceErr != nil {
					logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
				}
			},
		)
	} else {
		var err error
		devices, err = l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
		if err != nil {
			logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", err)
		}
	}
	samples := make([]*iecscope.AnalogSample, 0, len(rows))
	for _, row := range rows {
		ts := valueTime(row.Ts)
		count := valueInt64(row.SampleCount)
		avg := valueFloat(row.Avg)
		firstValue := valueFloat(row.FirstValue)
		lastValue := valueFloat(row.LastValue)
		if count == 0 {
			avg = 0
			firstValue = 0
			lastValue = 0
		}
		samples = append(samples, &iecscope.AnalogSample{
			Ts:                  formatSecondTime(ts),
			StationId:           row.StationID,
			LinkId:              row.LinkID,
			PointId:             row.PointID,
			RelationBindingHash: mappingBindingHash(mappingPtr(pointMetas, row.PointID)),
			TsdbBindingHash:     row.BindingHash,
			Avg:                 avg,
			Max:                 valueFloat(row.Max),
			Min:                 valueFloat(row.Min),
			FirstValue:          firstValue,
			LastValue:           lastValue,
			Delta:               lastValue - firstValue,
			SampleCount:         count,
			PointCount:          1,
			DeviceId:            row.DeviceID,
			DeviceName:          devices[model.DeviceKey{Station: row.StationID, DeviceId: row.DeviceID}].DeviceName,
			BusinessType:        row.BusinessType,
			PointName:           pointMetas[row.PointID].PointName.String,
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
// 使用 PARTITION BY TBNAME，每个绑定指纹版本子表每窗口一行，聚合在数据库侧完成；
// 排序与分页同样下推 TDengine（TDengine 3.3.8.8 实测窗口聚合带 ORDER BY 时
// LIMIT/OFFSET 全局生效），Go 侧只拿当前页数据，不做内存排序与切片。
func (l *QueryPointAnalogStatsLogic) collect(info pointTypeInfo, filter scopeFilter, start, end time.Time, interval time.Duration, pageSize, offset int) ([]statRow, error) {
	col := info.valueColumn
	selects := append(pointTags(),
		tsdbx.WStart().As("ts"),
		goqu.L(fmt.Sprintf("AVG(CAST(%s AS DOUBLE))", col)).As("avg_value"),
		goqu.L(fmt.Sprintf("MAX(CAST(%s AS DOUBLE))", col)).As("max_value"),
		goqu.L(fmt.Sprintf("MIN(CAST(%s AS DOUBLE))", col)).As("min_value"),
		goqu.L(fmt.Sprintf("FIRST(CAST(%s AS DOUBLE))", col)).As("first_value"),
		goqu.L(fmt.Sprintf("LAST(CAST(%s AS DOUBLE))", col)).As("last_value"),
		goqu.L(fmt.Sprintf("COUNT(%s)", col)).As("sample_count"),
	)
	query := l.svcCtx.DB.From(info.stable).Select(selects...)
	query = filter.apply(query)
	query = applyTimeRange(query, start, end)
	suffix := tsdbx.PageSuffix(
		tsdbx.PartitionByTBNameClause+" "+energyIntervalClause(interval),
		[]string{"point_id", "binding_hash"}, pageSize, offset)
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
		return nil, dbError(err)
	}
	return rows, nil
}
