package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListPointsLogic 点位目录查询。
type ListPointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPointsLogic 创建点位目录查询。
func NewListPointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPointsLogic {
	return &ListPointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPoints 按站点/装置在单一点位类型下列出点位元数据。
func (l *ListPointsLogic) ListPoints(in *iecscope.ListPointsReq) (*iecscope.ListPointsRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	if in.PointType == nil {
		return nil, paramMissing("pointType 不能为空")
	}
	info, err := parsePointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeToken(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	points, nextPageToken, err := listPointPage(l.ctx, l.svcCtx.DB, filter, info, pageSize, cursor)
	if err != nil {
		return nil, dbError(err)
	}
	return &iecscope.ListPointsRes{
		Points:        points,
		NextPageToken: nextPageToken,
	}, nil
}
