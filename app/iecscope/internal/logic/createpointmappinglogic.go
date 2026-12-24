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

type CreatePointMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePointMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePointMappingLogic {
	return &CreatePointMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位维护：创建点位映射，经 iecscope 调用 ieccaller 落关系库后自动同步已落库子表标签。
func (l *CreatePointMappingLogic) CreatePointMapping(in *iecscope.CreatePointMappingReq) (*iecscope.CreatePointMappingRes, error) {
	client, err := requireIecCallerClient(l.svcCtx)
	if err != nil {
		return nil, err
	}
	res, err := client.CreatePointMapping(l.ctx, &ieccaller.CreatePointMappingReq{
		Station:      in.GetStation(),
		LinkKey:      in.GetLinkKey(),
		Coa:          in.GetCoa(),
		Ioa:          in.GetIoa(),
		DeviceId:     in.GetDeviceId(),
		PointName:    in.GetPointName(),
		BusinessType: in.GetBusinessType(),
		PointType:    in.GetPointType(),
		EnablePush:   in.GetEnablePush(),
		Description:  in.GetDescription(),
		DeptCode:     in.GetDeptCode(),
		Ext1:         in.GetExt1(),
		Ext2:         in.GetExt2(),
		Ext3:         in.GetExt3(),
		Ext4:         in.GetExt4(),
		Ext5:         in.GetExt5(),
	})
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "创建点位映射失败")
	}
	pointID := res.GetMapping().GetPointId()
	synced, skipped := syncPointTagsAfterMutation(l.ctx, l.svcCtx, []string{pointID})
	return &iecscope.CreatePointMappingRes{PointId: pointID, Synced: synced, Skipped: skipped}, nil
}
