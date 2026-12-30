package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// DropTsmaLogic 物化聚合（TSMA）删除。
type DropTsmaLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDropTsmaLogic 创建物化聚合（TSMA）删除。
func NewDropTsmaLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DropTsmaLogic {
	return &DropTsmaLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DropTsma 按名称删除 TSMA，同时删除对应隐藏结果超表及预聚合结果。
// 不存在时按幂等成功返回；存在递归子 TSMA 时由 TDengine 返回错误。
func (l *DropTsmaLogic) DropTsma(in *iecscope.DropTsmaReq) (*iecscope.DropTsmaRes, error) {
	name, err := normalizeStorageObjectName("tsmaName", in.GetTsmaName())
	if err != nil {
		return nil, err
	}
	existed, err := l.svcCtx.DB.TsmaExists(l.ctx, name)
	if err != nil {
		return nil, dbError(err)
	}
	if existed {
		if err := l.svcCtx.DB.DropTsma(l.ctx, name); err != nil {
			return nil, dbMutationError(err)
		}
	}
	l.Infof("drop tsma | tsma=%s existed=%v", name, existed)
	return &iecscope.DropTsmaRes{}, nil
}
