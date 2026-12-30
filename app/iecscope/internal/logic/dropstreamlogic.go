package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// DropStreamLogic 流式计算删除。
type DropStreamLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDropStreamLogic 创建流式计算删除。
func NewDropStreamLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DropStreamLogic {
	return &DropStreamLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DropStream 删除流式计算定义与处理任务；输出表和已写入历史保留。
func (l *DropStreamLogic) DropStream(in *iecscope.DropStreamReq) (*iecscope.DropStreamRes, error) {
	name, err := normalizeStorageObjectName("streamName", in.GetStreamName())
	if err != nil {
		return nil, err
	}
	existed, err := l.svcCtx.DB.StreamExists(l.ctx, name)
	if err != nil {
		return nil, dbError(err)
	}
	if existed {
		if err := l.svcCtx.DB.DropStream(l.ctx, name); err != nil {
			return nil, dbMutationError(err)
		}
	}
	l.Infof("drop stream | stream=%s existed=%v", name, existed)
	return &iecscope.DropStreamRes{}, nil
}
