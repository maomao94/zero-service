package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

type QueryLatestLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryLatestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryLatestLogic {
	return &QueryLatestLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryLatest 批量查询点位的最新一条记录，用于实时监视与首页概览。
func (l *QueryLatestLogic) QueryLatest(in *iecscope.QueryLatestReq) (*iecscope.QueryLatestRes, error) {
	if err := validateSelectors(in.GetPoints(), maxLatestPoints); err != nil {
		return nil, err
	}

	points := in.GetPoints()
	result := make([]*iecscope.LatestPoint, len(points))
	g, gctx := errgroup.WithContext(l.ctx)
	g.SetLimit(queryConcurrency)

	for i, point := range points {
		i, point := i, point
		result[i] = &iecscope.LatestPoint{Point: point}
		g.Go(func() error {
			table, _, filters, err := resolveQuery(point)
			if err != nil {
				return err
			}
			rows, err := l.svcCtx.Reader.Query(gctx, tsdbx.Query{
				Table:   table,
				Filters: filters,
				Limit:   1,
				Desc:    true,
			})
			if err != nil {
				return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询时序数据失败")
			}
			if len(rows) == 0 {
				return nil
			}

			result[i].Found = true
			result[i].Record = toPointRecord(rows[0], point)
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	return &iecscope.QueryLatestRes{Points: result}, nil
}
