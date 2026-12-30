package logic

import (
	"context"
	"math"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListStreamsLogic 流式计算列表。
type ListStreamsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListStreamsLogic 创建流式计算列表查询。
func NewListStreamsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListStreamsLogic {
	return &ListStreamsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListStreams 常规分页查询当前库流式计算定义与运行状态。
//
// 只读 information_schema.ins_streams 元数据，不查询流输出表数据。
func (l *ListStreamsLogic) ListStreams(in *iecscope.ListStreamsReq) (*iecscope.ListStreamsRes, error) {
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), defaultTsmaStreamPageSize, maxStorageListPageSize)
	if err != nil {
		return nil, err
	}
	if pageNum-1 > math.MaxInt/int64(pageSize) {
		return nil, paramRange("pageNum 超出范围")
	}
	offset := int((pageNum - 1) * int64(pageSize))

	total, err := l.svcCtx.DB.CountStreams(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	if total == 0 || int64(offset) >= total {
		return &iecscope.ListStreamsRes{
			Items:     []*iecscope.StorageStream{},
			Total:     total,
			SampledAt: carbonx.NowDateTimeMicro(),
		}, nil
	}
	streams, err := l.svcCtx.DB.StreamsPage(l.ctx, offset, int(pageSize))
	if err != nil {
		return nil, dbError(err)
	}
	items := make([]*iecscope.StorageStream, 0, len(streams))
	for _, item := range streams {
		items = append(items, buildStorageStream(item))
	}
	return &iecscope.ListStreamsRes{
		Items:     items,
		Total:     total,
		SampledAt: carbonx.NowDateTimeMicro(),
	}, nil
}
