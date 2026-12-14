package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/iec104/util"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// QueryRecordsLogic 单点位原始记录查询。
type QueryRecordsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryRecordsLogic 创建单点位原始记录查询。
func NewQueryRecordsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryRecordsLogic {
	return &QueryRecordsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryRecords 查询单点位原始记录，支持时间游标分页与正倒序。
func (l *QueryRecordsLogic) QueryRecords(in *iecscope.QueryRecordsReq) (*iecscope.QueryRecordsRes, error) {
	pointID := in.GetPointId()
	if !util.ValidPointID(pointID) {
		return nil, paramInvalid("pointId 格式不合法")
	}
	start, err := parseTimeParam("startTime", in.GetStartTime())
	if err != nil {
		return nil, err
	}
	end, err := parseTimeParam("endTime", in.GetEndTime())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultRecordsPageSize, maxRecordsPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeTimeToken(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	info, found, err := resolvePointInfo(l.ctx, l.svcCtx.DB, pointID)
	if err != nil {
		return nil, dbError(err)
	}
	if !found {
		return &iecscope.QueryRecordsRes{}, nil
	}

	start, end = applyRawCursor(start, end, cursor, in.GetDesc())
	selects := append(pointTags(), pointColumnsForRecords(info)...)
	query := l.svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_point_id").Eq(pointID)).
		Order(goqu.C("ts").Asc()).
		Limit(uint(pageSize + 1))
	if in.GetDesc() {
		query = l.svcCtx.DB.From(info.stable).
			Select(selects...).
			Where(goqu.C("tag_point_id").Eq(pointID)).
			Order(goqu.C("ts").Desc()).
			Limit(uint(pageSize + 1))
	}
	query = applyTimeRange(query, start, end)

	var rows []pointRecordRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, dbError(err)
	}
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	records := make([]*iecscope.PointRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, toPointRecord(row, info))
	}
	if len(records) > 0 {
		keys := make([]model.DeviceKey, 0, len(records))
		for _, record := range records {
			keys = append(keys, deviceKeyOf(record.GetStationId(), record.GetDeviceId()))
		}
		names := deviceNameMap(l.ctx, l.svcCtx, keys)
		pointName := pointNameMap(l.ctx, l.svcCtx, []string{pointID})[pointID]
		for _, record := range records {
			if name, ok := names[deviceKeyOf(record.GetStationId(), record.GetDeviceId())]; ok {
				record.DeviceName = name
			}
			record.PointName = pointName
		}
	}
	nextPageToken := ""
	if hasMore && len(rows) > 0 {
		nextPageToken = encodeTimeToken(rows[len(rows)-1].Ts.UnixMicro())
	}
	return &iecscope.QueryRecordsRes{
		Records:       records,
		NextPageToken: nextPageToken,
	}, nil
}
