package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

const (
	// 数据指标统计以最新版 TDengine 为唯一基线（当前 3.4.4.2）。不实现旧版本系统表缺失时的兼容/降级路径，
	// 数据指标查询失败会让对应超表返回 ERROR。
	// defaultMetricsTimeout 单张超表数据指标默认超时。
	// 实测 1.1 万子表、3000 万行冷扫描约 22s（数据块未命中缓存），
	// 须大于该耗时且小于服务端总体 30s Timeout，否则 COUNT(*) 结果会被判超时。
	defaultMetricsTimeout = 25 * time.Second
	// maxMetricsTimeout 单张超表数据指标最大超时，必须小于服务端总体 Timeout。
	maxMetricsTimeout = 25 * time.Second
	// metricsConcurrency 数据指标并发上限：COUNT/FIRST/LAST 会扫描数据块，
	// 并发过高会同时给多个 vgroup 施压；8 路可让 13 张超表两批跑完，
	// 同时保留连接池余量（taos 默认 MaxOpenConns=16）。
	metricsConcurrency = 8
)

// GetStableDataMetricsLogic 超表数据指标（行数、首末时间）。
//
// 单表 SQL 已封装在 common/tsdbx.DB.StableDataMetrics：COUNT(*) / FIRST(ts) / LAST(ts)；
// 本层负责对象枚举、并发/超时控制与状态映射。
type GetStableDataMetricsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetStableDataMetricsLogic 创建超表数据指标查询。
func NewGetStableDataMetricsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetStableDataMetricsLogic {
	return &GetStableDataMetricsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetStableDataMetrics 按需统计各超表数据行数与首末时间。
//
// COUNT(*) / FIRST(ts) / LAST(ts) 会逐子表扫描数据块；stable 为空统计全部超表，
// 单表失败或超时只影响该行并置 partial=true，不影响其他超表返回。
func (l *GetStableDataMetricsLogic) GetStableDataMetrics(in *iecscope.GetStableDataMetricsReq) (*iecscope.GetStableDataMetricsRes, error) {
	stable := strings.TrimSpace(in.GetStable())
	if stable != "" && !stableNamePattern.MatchString(stable) {
		return nil, paramInvalid("stable 不合法")
	}
	timeout := defaultMetricsTimeout
	if in.GetMetricsTimeoutMs() > 0 {
		timeout = time.Duration(in.GetMetricsTimeoutMs()) * time.Millisecond
	}
	if timeout > maxMetricsTimeout {
		return nil, paramRange("metricsTimeoutMs 最大为 %d", maxMetricsTimeout.Milliseconds())
	}

	names, err := l.svcCtx.DB.StableNames(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	items := make([]*iecscope.StableDataMetrics, 0, len(names))
	for _, name := range names {
		if stable != "" && name != stable {
			continue
		}
		items = append(items, &iecscope.StableDataMetrics{
			Stable:        name,
			MetricsStatus: iecscope.DataMetricsStatus_DATA_METRICS_STATUS_SKIPPED,
		})
	}
	res := &iecscope.GetStableDataMetricsRes{Items: items}
	if len(items) > 0 {
		res.Partial = l.fillDataMetrics(items, timeout)
	}
	l.Infof("stable data metrics | stable=%q stables=%d partial=%v",
		stable, len(items), res.GetPartial())
	return res, nil
}

// fillDataMetrics 并行统计各超表的行数与首末时间。
//
// 单表失败或超时只影响该行，返回 true 表示结果不完整。
// 每张超表使用独立超时，并用总预算 maxMetricsTimeout 约束多批并发，
// 避免分批累计耗时超过服务端总体 Timeout 导致整个请求被取消而无法返回 partial 结果。
func (l *GetStableDataMetricsLogic) fillDataMetrics(items []*iecscope.StableDataMetrics, timeout time.Duration) bool {
	parentCtx, cancel := context.WithTimeout(l.ctx, maxMetricsTimeout)
	defer cancel()
	g, gctx := errgroup.WithContext(parentCtx)
	g.SetLimit(metricsConcurrency)
	failed := make([]bool, len(items))

	for i, item := range items {
		i, item := i, item
		g.Go(func() error {
			if !stableNamePattern.MatchString(item.GetStable()) {
				item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_ERROR
				item.MetricsError = "超表名不合法"
				failed[i] = true
				return nil
			}

			ctx, cancel := context.WithTimeout(gctx, timeout)
			defer cancel()
			metrics, err := l.svcCtx.DB.StableDataMetrics(ctx, item.GetStable())
			if err != nil {
				if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
					item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_TIMEOUT
					item.MetricsError = "数据指标统计超时"
				} else {
					item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_ERROR
					item.MetricsError = err.Error()
				}
				failed[i] = true
				return nil
			}
			item.RowCount = metrics.RowCount
			item.FirstTs = formatSecondTime(metrics.FirstTs)
			item.LastTs = formatSecondTime(metrics.LastTs)
			item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_OK
			return nil
		})
	}
	_ = g.Wait()

	for _, fail := range failed {
		if fail {
			return true
		}
	}
	return false
}
