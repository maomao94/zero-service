package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListBusinessTypesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListBusinessTypesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBusinessTypesLogic {
	return &ListBusinessTypesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListBusinessTypes 返回业务类型字典，供前端下拉。
func (l *ListBusinessTypesLogic) ListBusinessTypes(in *ieccaller.ListBusinessTypesReq) (*ieccaller.ListBusinessTypesRes, error) {
	if l.svcCtx.BusinessTypeStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "business type model is not initialized")
	}
	items, err := l.svcCtx.BusinessTypeStore.List(l.ctx, in.GetIncludeDisabled())
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询业务类型字典失败")
	}
	res := &ieccaller.ListBusinessTypesRes{Items: make([]*ieccaller.BusinessTypeItem, 0, len(items))}
	for i := range items {
		res.Items = append(res.Items, &ieccaller.BusinessTypeItem{
			Code:    items[i].Code,
			Name:    items[i].Name,
			Sort:    int32(items[i].Sort),
			Enabled: items[i].Enabled == 1,
		})
	}
	return res, nil
}
