package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/iec104/client"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListCotChLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListCotChLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCotChLogic {
	return &ListCotChLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCotCh 返回全部 104 传送原因（COT）的中英文映射，业务侧拉取一次缓存即可。
func (l *ListCotChLogic) ListCotCh(in *ieccaller.ListCotChReq) (*ieccaller.ListCotChRes, error) {
	items := client.GetAllCOTCh()
	res := &ieccaller.ListCotChRes{
		Items: make([]*ieccaller.CotChItem, 0, len(items)),
	}
	for _, item := range items {
		res.Items = append(res.Items, &ieccaller.CotChItem{
			Cause:  int32(item.Cause),
			Name:   item.Name,
			NameZh: item.NameZh,
		})
	}
	l.Infof("list cot ch | 获取传送原因中文映射, count: %d", len(res.Items))
	return res, nil
}
