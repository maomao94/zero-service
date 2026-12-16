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
	"github.com/zeromicro/go-zero/core/mr"
)

// QueryTypeStatsLogic 点位类型统计。
type QueryTypeStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryTypeStatsLogic 创建类型统计。
func NewQueryTypeStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryTypeStatsLogic {
	return &QueryTypeStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// typeStatQueryKind 单条类型统计查询的任务类型。
type typeStatQueryKind uint8

const (
	typeStatQueryPointCount typeStatQueryKind = iota
	typeStatQueryActiveCount
	typeStatQueryDataCount
)

// typeStatTask 类型统计任务：每种点位类型拆分出三条独立查询。
type typeStatTask struct {
	index int
	kind  typeStatQueryKind
}

// typeStatTaskResult 单条类型统计查询的结果，由 reducer 按类型下标汇总。
type typeStatTaskResult struct {
	index     int
	kind      typeStatQueryKind
	count     int64
	dataCount int64
	firstTs   string
	lastTs    string
}

// typeStatsConcurrency 类型统计单任务池的并发度。
//
// 13 种点位类型 × 3 条查询展开为 39 个独立任务，统一进入同一个 worker 池，
// 峰值并发不超过该值（8），小于 TDengine 连接池 MaxOpenConns=16 的一半，
// 为并发请求与其他接口预留连接，避免嵌套并行造成并发不可控。
const typeStatsConcurrency = 8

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

	// 每种点位类型的三条统计互相独立，类型之间也互不依赖；扁平化为任务池，
	// 结果按原始类型下标汇总以保持输出顺序。
	tasks := make([]typeStatTask, 0, len(types)*3)
	for i := range types {
		tasks = append(tasks,
			typeStatTask{index: i, kind: typeStatQueryPointCount},
			typeStatTask{index: i, kind: typeStatQueryActiveCount},
			typeStatTask{index: i, kind: typeStatQueryDataCount},
		)
	}
	items, err := mr.MapReduce(
		func(source chan<- typeStatTask) {
			for _, task := range tasks {
				source <- task
			}
		},
		func(task typeStatTask, writer mr.Writer[typeStatTaskResult], cancel func(error)) {
			result, err := l.collectTypeStatTask(types[task.index], task, filter, start, end, activeSince)
			if err != nil {
				cancel(err)
				return
			}
			writer.Write(result)
		},
		func(pipe <-chan typeStatTaskResult, writer mr.Writer[[]*iecscope.TypeStat], cancel func(error)) {
			out := make([]*iecscope.TypeStat, len(types))
			for i := range types {
				out[i] = &iecscope.TypeStat{PointType: types[i].pointType}
			}
			for result := range pipe {
				item := out[result.index]
				switch result.kind {
				case typeStatQueryPointCount:
					item.PointCount = result.count
				case typeStatQueryActiveCount:
					item.ActivePointCount = result.count
				case typeStatQueryDataCount:
					item.DataCount = result.dataCount
					item.FirstTs = result.firstTs
					item.LastTs = result.lastTs
				}
			}
			writer.Write(out)
		},
		mr.WithWorkers(typeStatsConcurrency),
		mr.WithContext(l.ctx),
	)
	if err != nil {
		return nil, err
	}
	return &iecscope.QueryTypeStatsRes{Items: items}, nil
}

// collectTypeStatTask 执行单条类型统计查询：点位数量、活跃点位数量或数据量及首末时间。
func (l *QueryTypeStatsLogic) collectTypeStatTask(info pointTypeInfo, task typeStatTask, filter scopeFilter, start, end, activeSince time.Time) (typeStatTaskResult, error) {
	result := typeStatTaskResult{index: task.index, kind: task.kind}
	switch task.kind {
	case typeStatQueryPointCount:
		count, err := l.countPoints(info, filter, time.Time{})
		if err != nil {
			return result, err
		}
		result.count = count
	case typeStatQueryActiveCount:
		count, err := l.countPoints(info, filter, activeSince)
		if err != nil {
			return result, err
		}
		result.count = count
	case typeStatQueryDataCount:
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
			return result, dbError(err)
		}
		if len(rows) > 0 {
			row := rows[0]
			result.dataCount = valueInt64(row.DataCount)
			result.firstTs = formatSecondTime(valueTime(row.FirstTs))
			result.lastTs = formatSecondTime(valueTime(row.LastTs))
		}
	}
	return result, nil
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
