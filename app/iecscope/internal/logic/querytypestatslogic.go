package logic

import (
	"context"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryTypeStatsLogic 点位类型统计。
type QueryTypeStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryTypeStatsLogic 创建点位类型统计。
func NewQueryTypeStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryTypeStatsLogic {
	return &QueryTypeStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryTypeStats 统计每种点位类型的点位数、活跃点位数、数据量与首末时间。
func (l *QueryTypeStatsLogic) QueryTypeStats(in *iecscope.QueryTypeStatsReq) (*iecscope.QueryTypeStatsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	types, err := typesFromList(in.GetPointTypes())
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
	activeWindow, err := parseDurationParam("activeWindow", in.GetActiveWindow(), defaultActiveWindow)
	if err != nil {
		return nil, err
	}
	// 活跃窗口边界必须用业务时区当前时间，裸 time.Now() 在 UTC 容器里会把边界平移 8 小时。
	activeSince := carbonx.NowAdd(-activeWindow)

	items := make([]*iecscope.TypeStat, 0, len(types))
	for _, info := range types {
		pointCount, err := l.countPoints(info, filter, time.Time{})
		if err != nil {
			return nil, err
		}
		activeCount, err := l.countPoints(info, filter, activeSince)
		if err != nil {
			return nil, err
		}

		query := l.svcCtx.DB.From(info.stable).
			Select(
				goqu.L("COUNT(*)").As("data_count"),
				goqu.L("FIRST(ts)").As("first_ts"),
				goqu.L("LAST(ts)").As("last_ts"),
			)
		query = filter.apply(query)
		query = applyTimeRange(query, start, end)
		var rows []statRow
		if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
			return nil, dbError(err)
		}

		item := &iecscope.TypeStat{
			PointType:        info.pointType,
			PointCount:       pointCount,
			ActivePointCount: activeCount,
		}
		if len(rows) > 0 {
			row := rows[0]
			item.DataCount = valueInt64(row.DataCount)
			item.FirstTs = formatSecondTime(valueTime(row.FirstTs))
			item.LastTs = formatSecondTime(valueTime(row.LastTs))
		}
		items = append(items, item)
	}
	return &iecscope.QueryTypeStatsRes{Items: items}, nil
}

// countPoints 统计满足范围与活跃窗口的点位数量，since 为零表示不限制时间。
func (l *QueryTypeStatsLogic) countPoints(info pointTypeInfo, filter scopeFilter, since time.Time) (int64, error) {
	inner := l.svcCtx.DB.From(info.stable).
		Select(tsdbx.TBName()).
		Distinct()
	inner = filter.apply(inner)
	if !since.IsZero() {
		inner = inner.Where(goqu.C("ts").Gte(formatMicroTime(since)))
	}
	query := l.svcCtx.DB.FromSub(inner, "t").
		Select(goqu.L("COUNT(*)").As("point_count"))
	var rows []statRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return 0, dbError(err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return valueInt64(rows[0].PointCount), nil
}
