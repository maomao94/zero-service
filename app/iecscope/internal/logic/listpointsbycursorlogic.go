package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// listPointsByCursorPrefix ListPointsByCursor 点位列表游标前缀。
const listPointsByCursorPrefix = "pl:"

// ListPointsByCursorLogic 点位管理查询（关系库映射表，游标分页）。
type ListPointsByCursorLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPointsByCursorLogic 创建点位管理游标分页查询。
func NewListPointsByCursorLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPointsByCursorLogic {
	return &ListPointsByCursorLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPointsByCursor 关系库点位映射表游标分页，筛选与排序口径同 ListPoints。
//
// 按 (station, link_key, coa, ioa, business_type, id) keyset 翻页，
// 不执行全表 COUNT 与深 OFFSET，适合下拉滚动加载。
func (l *ListPointsByCursorLogic) ListPointsByCursor(in *iecscope.ListPointsByCursorReq) (*iecscope.ListPointsByCursorRes, error) {
	pageSize, err := normalizePageSize(in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}
	filter, err := parsePointMappingFilter(pointMappingFilterInput{
		Station:      in.GetStationId(),
		LinkIds:      in.GetLinkIds(),
		DeviceIds:    in.GetDeviceIds(),
		PointIds:     in.GetPointIds(),
		DeviceId:     in.GetDeviceId(),
		BusinessType: in.GetBusinessType(),
		Keyword:      in.GetKeyword(),
		PointTypes:   in.GetPointTypes(),
	})
	if err != nil {
		return nil, err
	}
	cursor, err := model.DecodePointPageCursor(in.GetPageToken(), listPointsByCursorPrefix)
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	rows, nextPageToken, err := l.svcCtx.DevicePointMappingStore.ListPointMappingsByCursor(
		l.ctx, filter, pageSize, cursor, listPointsByCursorPrefix,
	)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
	}
	return &iecscope.ListPointsByCursorRes{
		Items:         buildPointMappingItems(rows),
		NextPageToken: nextPageToken,
	}, nil
}
