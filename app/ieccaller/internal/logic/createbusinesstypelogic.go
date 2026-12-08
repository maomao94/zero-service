package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateBusinessTypeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateBusinessTypeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateBusinessTypeLogic {
	return &CreateBusinessTypeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 业务类型维护：创建（code 唯一，一旦创建不允许修改或删除）
func (l *CreateBusinessTypeLogic) CreateBusinessType(in *ieccaller.CreateBusinessTypeReq) (*ieccaller.CreateBusinessTypeRes, error) {
	store := l.svcCtx.BusinessTypeStore
	if store == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "业务类型存储未初始化")
	}

	// 参数校验
	code := strings.TrimSpace(in.GetCode())
	if code == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "code 不能为空")
	}
	name := strings.TrimSpace(in.GetName())
	if name == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "name 不能为空")
	}

	// 构造业务类型对象
	bt := &model.IecBusinessType{
		Code: code,
		Name: name,
		Sort: int(in.GetSort()),
		// Enabled 由 model.Create 设置默认值为 1
	}

	// 调用 model 层创建
	created, err := store.Create(l.ctx, bt)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "创建业务类型失败，code 可能已存在")
	}

	// 构造响应
	return &ieccaller.CreateBusinessTypeRes{
		Item: &ieccaller.BusinessTypeItem{
			Code:    created.Code,
			Name:    created.Name,
			Sort:    int32(created.Sort),
			Enabled: created.Enabled == 1,
		},
	}, nil
}
