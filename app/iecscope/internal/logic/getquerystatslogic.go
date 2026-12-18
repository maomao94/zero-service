package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

// GetQueryStatsLogic 查询统计。
type GetQueryStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetQueryStatsLogic 创建查询统计查询。
func NewGetQueryStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetQueryStatsLogic {
	return &GetQueryStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetQueryStats 返回连接数、请求量、慢查询与当前正在执行的 SQL/操作汇总。
func (l *GetQueryStatsLogic) GetQueryStats(_ *iecscope.GetQueryStatsReq) (*iecscope.GetQueryStatsRes, error) {
	var (
		rows        []tsdbx.AppStat
		connections int64
		running     tsdbx.RunningQuerySummary
	)
	g, gctx := errgroup.WithContext(l.ctx)
	g.Go(func() error {
		var err error
		rows, err = l.svcCtx.DB.AppStats(gctx)
		return err
	})
	g.Go(func() error {
		var err error
		connections, err = l.svcCtx.DB.ConnectionCount(gctx)
		return err
	})
	g.Go(func() error {
		var err error
		running, err = l.svcCtx.DB.RunningQuerySummary(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, dbError(err)
	}

	// 采集时间在全部查询完成后记录，作为调用方计算窗口速率的时间基准。
	query := buildStorageQuery(rows)
	query.ConnectionCount = valueInt32(connections)
	query.RunningQueryCount = valueInt32(running.Count)
	query.MaxRunningQueryMs = durationMs(running.MaxExec)

	return &iecscope.GetQueryStatsRes{
		Query:     query,
		SampledAt: carbonx.NowDateTimeMicro(),
	}, nil
}
