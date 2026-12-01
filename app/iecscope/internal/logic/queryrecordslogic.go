package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type QueryRecordsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryRecordsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryRecordsLogic {
	return &QueryRecordsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryRecords 查询单点位原始记录，用于排查、审计与回放。
func (l *QueryRecordsLogic) QueryRecords(in *iecscope.QueryRecordsReq) (*iecscope.QueryRecordsRes, error) {
	if err := validateSelector(in.GetPoint()); err != nil {
		return nil, err
	}
	if err := validateTimeRange(in.GetStartTime(), in.GetEndTime()); err != nil {
		return nil, err
	}

	pageSize := int(in.GetPageSize())
	if pageSize < 0 || pageSize > maxRecordsPageSize {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE,
			"pageSize 必须在 0-%d 之间", maxRecordsPageSize)
	}
	if pageSize == 0 {
		pageSize = defaultRecordsPageSize
	}

	cursor, err := decodePageToken(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	table, _, filters, err := resolveQuery(in.GetPoint())
	if err != nil {
		return nil, err
	}

	start, end := pageRange(in.GetStartTime(), in.GetEndTime(), cursor, in.GetDesc())
	rows, err := l.svcCtx.Reader.Query(l.ctx, tsdbx.Query{
		Table:   table,
		Filters: filters,
		Start:   start,
		End:     end,
		// 多取一条用于判断是否还有下一页。
		Limit: pageSize + 1,
		Desc:  in.GetDesc(),
	})
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询时序数据失败")
	}
	hasMore := len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}

	records := make([]*iecscope.PointRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, toPointRecord(row, in.GetPoint()))
	}

	nextPageToken := ""
	if hasMore && len(records) > 0 {
		nextPageToken = encodePageToken(records[len(records)-1].GetTs())
	}

	return &iecscope.QueryRecordsRes{
		Records:       records,
		NextPageToken: nextPageToken,
	}, nil
}
