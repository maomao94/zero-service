package logic

import (
	"context"
	"math"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListTsmasLogic 物化聚合（TSMA）列表。
type ListTsmasLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListTsmasLogic 创建物化聚合（TSMA）列表查询。
func NewListTsmasLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListTsmasLogic {
	return &ListTsmasLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListTsmas 常规分页查询当前库 TSMA 定义，并关联后台流状态与实时延迟。
//
// 只读 information_schema 元数据，不扫描原始超表，也不查询预聚合结果表数据。
func (l *ListTsmasLogic) ListTsmas(in *iecscope.ListTsmasReq) (*iecscope.ListTsmasRes, error) {
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), defaultTsmaStreamPageSize, maxStorageListPageSize)
	if err != nil {
		return nil, err
	}
	if pageNum-1 > math.MaxInt/int64(pageSize) {
		return nil, paramRange("pageNum 超出范围")
	}
	offset := int((pageNum - 1) * int64(pageSize))

	total, err := l.svcCtx.DB.CountTsmas(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	if total == 0 || int64(offset) >= total {
		return &iecscope.ListTsmasRes{
			Items:     []*iecscope.StorageTsma{},
			Total:     total,
			SampledAt: carbonx.NowDateTimeMicro(),
		}, nil
	}
	tsmas, err := l.svcCtx.DB.TsmasPage(l.ctx, offset, int(pageSize))
	if err != nil {
		return nil, dbError(err)
	}
	streams, err := l.svcCtx.DB.ListStreams(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	streamByName := make(map[string]tsdbx.StreamInfo, len(streams))
	for _, stream := range streams {
		streamByName[stream.StreamName] = stream
	}

	items := make([]*iecscope.StorageTsma, 0, len(tsmas))
	for _, item := range tsmas {
		items = append(items, buildStorageTsma(item, streamByName))
	}
	return &iecscope.ListTsmasRes{
		Items:     items,
		Total:     total,
		SampledAt: carbonx.NowDateTimeMicro(),
	}, nil
}
