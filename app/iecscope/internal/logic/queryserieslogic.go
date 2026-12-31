package logic

import (
	"context"
	"fmt"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/zeromicro/go-zero/core/logx"
)

// QuerySeriesLogic 单点位曲线查询。
type QuerySeriesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQuerySeriesLogic 创建单点位曲线查询。
func NewQuerySeriesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuerySeriesLogic {
	return &QuerySeriesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QuerySeries 查询单点位原始曲线或窗口降采样曲线。
func (l *QuerySeriesLogic) QuerySeries(in *iecscope.QuerySeriesReq) (*iecscope.QuerySeriesRes, error) {
	pointID := in.GetPointId()
	if !util.ValidPointID(pointID) {
		return nil, paramInvalid("pointId 格式不合法")
	}
	info, err := parsePointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	// 类型由调用方显式指定，直接定位超表与主值列，不再反查点位所属超表。
	// 点位未落库或类型选错时，按空结果返回。
	if info.valueColumn == "" {
		return nil, paramInvalid("pointType 不支持 UNKNOWN，无法确定主值列")
	}
	bindingHashes, err := normalizeBindingHashes(in.GetBindingHashes())
	if err != nil {
		return nil, err
	}
	start, err := parseStartTimeParam("startTime", in.GetStartTime())
	if err != nil {
		return nil, err
	}
	end, err := parseEndTimeParam("endTime", in.GetEndTime())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultSeriesPageSize, maxSeriesPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeTimeToken(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	var (
		rows      []seriesRow
		valueType = info.valueType
	)

	if in.GetDownsample() == nil {
		start, end = applyRawCursor(start, end, cursor, in.GetDesc())
		query := l.svcCtx.DB.From(info.stable).
			Select(goqu.C("ts"), seriesValueExpression(info).As("point_value")).
			Where(goqu.C("tag_point_id").Eq(pointID)).
			Order(goqu.C("ts").Asc()).
			Limit(uint(pageSize + 1))
		if in.GetDesc() {
			query = l.svcCtx.DB.From(info.stable).
				Select(goqu.C("ts"), seriesValueExpression(info).As("point_value")).
				Where(goqu.C("tag_point_id").Eq(pointID)).
				Order(goqu.C("ts").Desc()).
				Limit(uint(pageSize + 1))
		}
		query = applySeriesBindingHashes(query, bindingHashes)
		query = applyTimeRange(query, start, end)
		if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
			return nil, dbError(err)
		}
	} else {
		interval, err := parseDurationParam("downsample.interval", in.GetDownsample().GetInterval(), 0)
		if err != nil {
			return nil, err
		}
		if interval <= 0 {
			return nil, paramInvalid("downsample.interval 必须大于 0")
		}
		if start.IsZero() || end.IsZero() {
			return nil, paramMissing("设置 downsample 时必须提供 startTime 与 endTime")
		}
		if interval < minDownsampleInterval {
			return nil, paramRange("downsample.interval 不能小于 1s")
		}
		// 降采样不限制总窗口数，仅限制单页 pageSize；前端通过 nextPageToken 游标分页拉取全部窗口。
		start, end = applyWindowCursor(start, end, cursor, interval, in.GetDesc())
		if info.valueColumn == "" {
			return &iecscope.QuerySeriesRes{PointId: pointID}, nil
		}
		fn, err := aggFuncSQL(in.GetDownsample().GetFunc())
		if err != nil {
			return nil, err
		}
		alias := "point_value"
		fnExpr := fmt.Sprintf("COUNT(%s)", info.valueColumn)
		if fn != "COUNT" {
			// 模拟量原始列直接聚合，避免 CAST 阻断 TSMA 命中；非模拟量保持 CAST
			// 兼容 BOOL 等类型在不同聚合函数下的输入转换。
			if isAnalogPointType(info.pointType) {
				fnExpr = fmt.Sprintf("%s(%s)", fn, info.valueColumn)
			} else {
				fnExpr = fmt.Sprintf("%s(CAST(%s AS DOUBLE))", fn, info.valueColumn)
			}
		}
		valueExpr := goqu.L(fmt.Sprintf("%s AS %s", fnExpr, alias))
		query := l.svcCtx.DB.From(info.stable).
			Select(tsdbx.WStart().As("ts"), valueExpr).
			Where(goqu.C("tag_point_id").Eq(pointID))
		query = applySeriesBindingHashes(query, bindingHashes)
		query = applyTimeRange(query, start, end)
		suffix := energyIntervalClause(interval)
		if in.GetDesc() {
			suffix += " ORDER BY _wstart DESC LIMIT " + itoa(pageSize+1)
		} else {
			suffix += " ORDER BY _wstart ASC LIMIT " + itoa(pageSize+1)
		}
		if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, suffix, &rows); err != nil {
			return nil, dbError(err)
		}
		if in.GetDownsample().GetFunc() == AggregateFunc_AGG_FUNC_COUNT {
			valueType = PointValueType_POINT_VALUE_TYPE_INT
		}
	}

	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	points := make([]*iecscope.SeriesPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, &iecscope.SeriesPoint{
			Ts:        formatMicroTime(row.Ts),
			Value:     valueFloat(row.PointValue),
			ValueType: valueType,
		})
	}
	nextPageToken := ""
	if hasMore && len(points) > 0 {
		nextPageToken = encodeTimeToken(rows[len(rows)-1].Ts.UnixMicro())
	}
	return &iecscope.QuerySeriesRes{
		PointId:       pointID,
		Points:        points,
		NextPageToken: nextPageToken,
	}, nil
}

// applySeriesBindingHashes 按绑定指纹多选过滤曲线查询。
func applySeriesBindingHashes(query *goqu.SelectDataset, bindingHashes []string) *goqu.SelectDataset {
	if len(bindingHashes) > 0 {
		query = query.Where(goqu.C("tag_binding_hash").In(bindingHashes))
	}
	return query
}

// seriesValueExpression 返回主值表达式，未知类型固定为 0。
func seriesValueExpression(info pointTypeInfo) exp.Aliaseable {
	if info.valueColumn == "" {
		return goqu.L("0")
	}
	return goqu.C(info.valueColumn)
}

// applyRawCursor 把原始点游标并入时间范围。
func applyRawCursor(start, end time.Time, cursor int64, desc bool) (time.Time, time.Time) {
	if cursor <= 0 {
		return start, end
	}
	boundary := time.UnixMicro(cursor)
	if desc {
		boundary = boundary.Add(-time.Microsecond)
		if end.IsZero() || end.After(boundary) {
			end = boundary
		}
		return start, end
	}
	boundary = boundary.Add(time.Microsecond)
	if start.IsZero() || start.Before(boundary) {
		start = boundary
	}
	return start, end
}

// applyWindowCursor 把窗口游标并入时间范围，按窗口宽度跳窗。
func applyWindowCursor(start, end time.Time, cursor int64, interval time.Duration, desc bool) (time.Time, time.Time) {
	if cursor <= 0 {
		return start, end
	}
	boundary := time.UnixMicro(cursor)
	if desc {
		// 上一页最后一个窗口起点是 boundary，该窗口本身已经完整返回；
		// 下一页必须取 boundary 之前的数据，不能用 boundary-interval，
		// 否则会跳过紧邻的上一窗口或把该窗口截断成只有起点一条记录。
		boundary = boundary.Add(-time.Microsecond)
		if end.IsZero() || end.After(boundary) {
			end = boundary
		}
		return start, end
	}
	boundary = boundary.Add(interval)
	if start.IsZero() || start.Before(boundary) {
		start = boundary
	}
	return start, end
}
