package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"

	"github.com/zeromicro/go-zero/core/logx"
)

// GetWriteStatsLogic 写入统计。
type GetWriteStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetWriteStatsLogic 创建写入统计查询。
func NewGetWriteStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetWriteStatsLogic {
	return &GetWriteStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetWriteStats 返回全部接入应用汇总的原始写入累计计数与耗时。
func (l *GetWriteStatsLogic) GetWriteStats(_ *iecscope.GetWriteStatsReq) (*iecscope.GetWriteStatsRes, error) {
	rows, err := l.svcCtx.DB.AppStats(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	// 采集时间在数据读取完成后记录，作为调用方计算窗口速率的时间基准。
	return &iecscope.GetWriteStatsRes{
		Ingest:    buildStorageIngest(rows),
		SampledAt: carbonx.NowDateTimeMicro(),
	}, nil
}
