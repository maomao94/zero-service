package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateBusinessTypeStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateBusinessTypeStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateBusinessTypeStatusLogic {
	return &UpdateBusinessTypeStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateBusinessTypeStatus 更新业务类型启用状态；仅允许修改 enabled 字段。
func (l *UpdateBusinessTypeStatusLogic) UpdateBusinessTypeStatus(in *ieccaller.UpdateBusinessTypeStatusReq) (*ieccaller.UpdateBusinessTypeStatusRes, error) {
	store := l.svcCtx.BusinessTypeStore
	if store == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "业务类型存储未初始化")
	}

	// 参数校验
	code := strings.TrimSpace(in.GetCode())
	if code == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "code 不能为空")
	}

	// 调用 model 层更新
	updated, err := store.UpdateEnabled(l.ctx, code, in.GetEnabled())
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "更新业务类型启用状态失败")
	}

	// 构造响应
	return &ieccaller.UpdateBusinessTypeStatusRes{
		Item: &ieccaller.BusinessTypeItem{
			Code:    updated.Code,
			Name:    updated.Name,
			Sort:    int32(updated.Sort),
			Enabled: updated.Enabled == 1,
		},
	}, nil
}
