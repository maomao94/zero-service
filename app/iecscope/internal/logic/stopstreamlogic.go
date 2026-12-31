package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// StopStreamLogic 流式计算停止。
type StopStreamLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewStopStreamLogic 创建流式计算停止。
func NewStopStreamLogic(ctx context.Context, svcCtx *svc.ServiceContext) *StopStreamLogic {
	return &StopStreamLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// StopStream 停止流式计算，保留流定义、处理进度与已写入结果。
func (l *StopStreamLogic) StopStream(in *iecscope.StopStreamReq) (*iecscope.StopStreamRes, error) {
	name, err := normalizeStorageObjectName("streamName", in.GetStreamName())
	if err != nil {
		return nil, err
	}
	existed, err := l.svcCtx.DB.StreamExists(l.ctx, name)
	if err != nil {
		return nil, dbError(err)
	}
	if existed {
		if err := l.svcCtx.DB.StopStream(l.ctx, name); err != nil {
			return nil, dbMutationError(err)
		}
	}
	l.Infof("stop stream | stream=%s existed=%v", name, existed)
	return &iecscope.StopStreamRes{}, nil
}
