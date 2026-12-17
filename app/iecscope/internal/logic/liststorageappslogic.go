package logic

import (
	"context"
	"math"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListStorageAppsLogic 接入应用明细。
type ListStorageAppsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListStorageAppsLogic 创建接入应用明细查询。
func NewListStorageAppsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListStorageAppsLogic {
	return &ListStorageAppsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListStorageApps 按 app_id 升序常规分页返回 performance_schema.perf_apps 应用明细。
// 先查询总数，再按需查询当前页数据。
func (l *ListStorageAppsLogic) ListStorageApps(in *iecscope.ListStorageAppsReq) (*iecscope.ListStorageAppsRes, error) {
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), defaultStorageListPageSize, maxStorageListPageSize)
	if err != nil {
		return nil, err
	}
	if pageNum-1 > math.MaxInt/int64(pageSize) {
		return nil, paramRange("pageNum 超出范围")
	}
	offset := int((pageNum - 1) * int64(pageSize))

	total, err := l.svcCtx.DB.CountApps(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	if total == 0 || int64(offset) >= total {
		return &iecscope.ListStorageAppsRes{
			Items:     buildStorageApps(nil),
			Total:     total,
			SampledAt: carbonx.NowDateTimeMicro(),
		}, nil
	}
	rows, err := l.svcCtx.DB.AppStatsPage(l.ctx, offset, int(pageSize))
	if err != nil {
		return nil, dbError(err)
	}
	return &iecscope.ListStorageAppsRes{
		Items:     buildStorageApps(rows),
		Total:     total,
		SampledAt: carbonx.NowDateTimeMicro(),
	}, nil
}
