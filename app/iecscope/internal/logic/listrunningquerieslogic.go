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

// ListRunningQueriesLogic 当前正在执行的 SQL/操作列表。
type ListRunningQueriesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListRunningQueriesLogic 创建当前正在执行的 SQL/操作列表查询。
func NewListRunningQueriesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRunningQueriesLogic {
	return &ListRunningQueriesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListRunningQueries 按 create_time 升序游标分页返回当前正在执行的 SQL/操作（含写入、查询、删除等）。
func (l *ListRunningQueriesLogic) ListRunningQueries(in *iecscope.ListRunningQueriesReq) (*iecscope.ListRunningQueriesRes, error) {
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultStorageListPageSize, maxStorageListPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeRunningQueryCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	var (
		rows    []tsdbx.RunningQuery
		summary tsdbx.RunningQuerySummary
	)
	g, gctx := errgroup.WithContext(l.ctx)
	g.Go(func() error {
		var err error
		// 多取 1 行判断是否还有下一页，next_page_token 由本页最后一条编码生成。
		rows, err = l.svcCtx.DB.RunningQueriesAfter(gctx, cursor.CreateTime, cursor.QueryID, pageSize+1)
		return err
	})
	g.Go(func() error {
		var err error
		summary, err = l.svcCtx.DB.RunningQuerySummary(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, dbError(err)
	}
	hasMore := len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}

	items := make([]*iecscope.StorageRunningQuery, 0, len(rows))
	for _, row := range rows {
		items = append(items, buildStorageRunningQuery(row))
	}
	nextPageToken := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextPageToken, err = encodeRunningQueryCursor(last.CreateTime, last.QueryID)
		if err != nil {
			return nil, err
		}
	}
	return &iecscope.ListRunningQueriesRes{
		Items:         items,
		Total:         valueInt32(summary.Count),
		SampledAt:     carbonx.NowDateTimeMicro(),
		NextPageToken: nextPageToken,
	}, nil
}
