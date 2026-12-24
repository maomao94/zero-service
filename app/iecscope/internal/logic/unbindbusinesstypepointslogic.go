package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type UnbindBusinessTypePointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnbindBusinessTypePointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnbindBusinessTypePointsLogic {
	return &UnbindBusinessTypePointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位维护：批量解绑业务类型，经 iecscope 调用 ieccaller 落关系库后自动同步已落库子表标签。
func (l *UnbindBusinessTypePointsLogic) UnbindBusinessTypePoints(in *iecscope.UnbindBusinessTypePointsReq) (*iecscope.UnbindBusinessTypePointsRes, error) {
	client, err := requireIecCallerClient(l.svcCtx)
	if err != nil {
		return nil, err
	}
	if _, err := client.UnbindBusinessTypePoints(l.ctx, &ieccaller.UnbindBusinessTypePointsReq{
		Station:      in.GetStation(),
		BusinessType: in.GetBusinessType(),
		PointIds:     in.GetPointIds(),
	}); err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "批量解绑业务类型点位失败")
	}
	synced, skipped := syncPointTagsAfterMutation(l.ctx, l.svcCtx, in.GetPointIds())
	return &iecscope.UnbindBusinessTypePointsRes{Synced: synced, Skipped: skipped}, nil
}
