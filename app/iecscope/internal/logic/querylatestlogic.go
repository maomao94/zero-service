package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryLatestLogic 最新快照查询。
type QueryLatestLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryLatestLogic 创建最新快照查询。
func NewQueryLatestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryLatestLogic {
	return &QueryLatestLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryLatest 在单一点位类型下按点位集合或站点/装置范围返回最新记录。
func (l *QueryLatestLogic) QueryLatest(in *iecscope.QueryLatestReq) (*iecscope.QueryLatestRes, error) {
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
	if len(points) == 0 {
		return &iecscope.QueryLatestRes{NextPageToken: nextPageToken}, nil
	}

	ids := make([]string, 0, len(points))
	for _, point := range points {
		ids = append(ids, point.GetPointId())
	}
	selects := append(pointTags(), pointColumns(info, true, in.GetIncludeBodyRaw())...)
	query := l.svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_point_id").In(ids))
	var rows []pointRecordRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, tsdbx.PartitionByTBNameClause, &rows); err != nil {
		return nil, dbError(err)
	}
	records := make(map[string]*iecscope.PointRecord, len(rows))
	for _, row := range rows {
		records[row.PointID] = toPointRecord(row, info, in.GetIncludeBodyRaw())
	}

	items := make([]*iecscope.LatestItem, 0, len(points))
	for _, point := range points {
		record, found := records[point.GetPointId()]
		items = append(items, &iecscope.LatestItem{
			Point:  point,
			Found:  found,
			Record: record,
		})
	}
	return &iecscope.QueryLatestRes{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}
