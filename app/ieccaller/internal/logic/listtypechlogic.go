package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/iec104/client"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListTypeChLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListTypeChLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListTypeChLogic {
	return &ListTypeChLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListTypeCh 返回全部 ASDU 类型在两个维度上的名称映射，业务侧拉取一次缓存即可。
func (l *ListTypeChLogic) ListTypeCh(in *ieccaller.ListTypeChReq) (*ieccaller.ListTypeChRes, error) {
	items := client.GetAllTypeCh()
	res := &ieccaller.ListTypeChRes{
		Items: make([]*ieccaller.TypeChItem, 0, len(items)),
	}
	for _, item := range items {
		res.Items = append(res.Items, &ieccaller.TypeChItem{
			AsduTypeId:    int32(item.AsduTypeId),
			Asdu:          item.Asdu,
			AsduTypeCh:    item.AsduTypeCh,
			PointType:     int32(item.PointType),
			PointTypeName: item.PointTypeName,
			PointTypeCh:   item.PointTypeCh,
		})
	}
	l.Infof("list type ch | 获取类型中文映射, count: %d", len(res.Items))
	return res, nil
}
