package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/iec104/client"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPointTypeChLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPointTypeChLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPointTypeChLogic {
	return &ListPointTypeChLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPointTypeCh 返回全部业务汇总分类的中英文映射，前端类型下拉/多选直接用。
// point_type 与消息体 pointType、iecscope 查询参数同一套编号，拿到即可直接回传。
func (l *ListPointTypeChLogic) ListPointTypeCh(in *ieccaller.ListPointTypeChReq) (*ieccaller.ListPointTypeChRes, error) {
	items := client.GetAllPointTypeCh()
	res := &ieccaller.ListPointTypeChRes{
		Items: make([]*ieccaller.PointTypeChItem, 0, len(items)),
	}
	for _, item := range items {
		res.Items = append(res.Items, &ieccaller.PointTypeChItem{
			PointType:     int32(item.PointType),
			PointTypeName: item.Name,
			PointTypeCh:   item.NameZh,
			Monitoring:    item.Monitoring,
			AsduTypeCount: int32(item.AsduTypeCount),
		})
	}
	l.Infof("list point type ch | 获取业务汇总分类中文映射, count: %d", len(res.Items))
	return res, nil
}
