package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// StartStreamLogic 流式计算启动。
type StartStreamLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewStartStreamLogic 创建流式计算启动。
func NewStartStreamLogic(ctx context.Context, svcCtx *svc.ServiceContext) *StartStreamLogic {
	return &StartStreamLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// StartStream 启动流式计算，从保存的进度继续消费。
func (l *StartStreamLogic) StartStream(in *iecscope.StartStreamReq) (*iecscope.StartStreamRes, error) {
	name, err := normalizeStorageObjectName("streamName", in.GetStreamName())
	if err != nil {
		return nil, err
	}
	existed, err := l.svcCtx.DB.StreamExists(l.ctx, name)
	if err != nil {
		return nil, dbError(err)
	}
	if existed {
		if err := l.svcCtx.DB.StartStream(l.ctx, name); err != nil {
			return nil, dbMutationError(err)
		}
	}
	l.Infof("start stream | stream=%s existed=%v", name, existed)
	return &iecscope.StartStreamRes{}, nil
}
