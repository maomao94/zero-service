package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type QuerySeriesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQuerySeriesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuerySeriesLogic {
	return &QuerySeriesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QuerySeries 查询单点位时间序列，支持原始点与窗口降采样，用于曲线与报表。
func (l *QuerySeriesLogic) QuerySeries(in *iecscope.QuerySeriesReq) (*iecscope.QuerySeriesRes, error) {
	if err := validateSelector(in.GetPoint()); err != nil {
		return nil, err
	}
	if err := validateTimeRange(in.GetStartTime(), in.GetEndTime()); err != nil {
		return nil, err
	}

	pageSize := int(in.GetPageSize())
	if pageSize < 0 || pageSize > maxSeriesPageSize {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE,
			"pageSize 必须在 0-%d 之间", maxSeriesPageSize)
	}
	if pageSize == 0 {
		pageSize = defaultSeriesPageSize
	}

	cursor, err := decodePageToken(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	downsample := in.GetDownsample()
	if downsample != nil {
		if downsample.GetInterval() <= 0 {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "downsample.interval 必须大于 0")
		}
		// 窗口聚合没有时间范围会扫描整表，必须显式给出起止时间。
		if in.GetStartTime() <= 0 || in.GetEndTime() <= 0 {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING,
				"设置 downsample 时必须提供 startTime 与 endTime")
		}
	}

	table, valueColumn, filters, err := resolveQuery(in.GetPoint())
	if err != nil {
		return nil, err
	}

	start, end := pageRange(in.GetStartTime(), in.GetEndTime(), cursor, in.GetDesc())
	// 聚合查询的游标是窗口起点，翻页要跳过整个窗口；
	// 只跳过 1 微秒时 TDengine 会重新对齐到同一窗口，导致重复返回。
	if downsample != nil && cursor > 0 {
		if in.GetDesc() {
			next := cursor - downsample.GetInterval()
			if next <= 0 {
				next = cursor - 1
			}
			if end == 0 || next < end {
				end = next
			}
		} else {
			next := cursor + downsample.GetInterval()
			if next > start {
				start = next
			}
		}
	}
	query := tsdbx.Query{
		Table:   table,
		Filters: filters,
		Start:   start,
		End:     end,
		// 多取一条用于判断是否还有下一页。
		Limit: pageSize + 1,
		Desc:  in.GetDesc(),
	}
	valueKey := valueColumn
	valueType := valueTypeOf(in.GetPoint().GetPointType())
	if downsample != nil {
		query.Agg = &tsdbx.Aggregate{
			Interval:    downsample.GetInterval(),
			Func:        aggFuncOf(downsample.GetFunc()),
			ValueColumn: valueColumn,
		}
		valueKey = tsdbx.AggValueColumn
		if downsample.GetFunc() == iecscope.AggregateFunc_AGG_FUNC_COUNT {
			valueType = iecscope.PointValueType_POINT_VALUE_TYPE_INT
		}
	}

	rows, err := l.svcCtx.Reader.Query(l.ctx, query)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询时序数据失败")
	}
	hasMore := len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}

	points := make([]*iecscope.SeriesPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, &iecscope.SeriesPoint{
			Ts:        rowTimeMicro(row, "ts"),
			Value:     primaryValue(row, valueKey),
			ValueType: valueType,
		})
	}

	nextPageToken := ""
	if hasMore && len(points) > 0 {
		nextPageToken = encodePageToken(points[len(points)-1].GetTs())
	}

	return &iecscope.QuerySeriesRes{
		Point:         in.GetPoint(),
		Points:        points,
		NextPageToken: nextPageToken,
	}, nil
}

// pageRange 把分页游标合并进时间范围：
// 正序下一页从游标之后开始，倒序下一页到游标之前结束。
func pageRange(start, end, cursor int64, desc bool) (int64, int64) {
	if cursor <= 0 {
		return start, end
	}
	if desc {
		if end == 0 || cursor-1 < end {
			end = cursor - 1
		}
		return start, end
	}
	if cursor+1 > start {
		start = cursor + 1
	}
	return start, end
}

// aggFuncOf 把契约枚举映射为时序库聚合函数，未指定时按 AVG 处理。
func aggFuncOf(fn iecscope.AggregateFunc) tsdbx.AggFunc {
	switch fn {
	case iecscope.AggregateFunc_AGG_FUNC_MAX:
		return tsdbx.AggMax
	case iecscope.AggregateFunc_AGG_FUNC_MIN:
		return tsdbx.AggMin
	case iecscope.AggregateFunc_AGG_FUNC_FIRST:
		return tsdbx.AggFirst
	case iecscope.AggregateFunc_AGG_FUNC_LAST:
		return tsdbx.AggLast
	case iecscope.AggregateFunc_AGG_FUNC_SUM:
		return tsdbx.AggSum
	case iecscope.AggregateFunc_AGG_FUNC_COUNT:
		return tsdbx.AggCount
	default:
		return tsdbx.AggAvg
	}
}
