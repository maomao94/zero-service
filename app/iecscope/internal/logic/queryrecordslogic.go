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
	"github.com/zeromicro/go-zero/core/mr"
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

	// 原始记录与点位名称互不依赖，并发查询减少一次串行往返。
	var (
		rows         []pointRecordRow
		scanErr      error
		pointNames   map[string]string
		pointNameErr error
	)
	mr.FinishVoid(
		func() {
			scanErr = l.svcCtx.DB.ScanStructs(l.ctx, query, &rows)
		},
		func() {
			pointNames, pointNameErr = l.svcCtx.DevicePointMappingStore.FindPointNamesByPointIDs(l.ctx, []string{pointID})
			if pointNameErr != nil {
				// 名称只是展示增强，查询失败不阻断主流程。
				logx.WithContext(l.ctx).Errorf("load point names failed | 查询点位名称失败, error: %v", pointNameErr)
			}
		},
	)
	if scanErr != nil {
		return nil, dbError(scanErr)
	}
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	records := make([]*iecscope.PointRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, toPointRecord(row, info))
	}
	if len(records) > 0 {
		deviceKeys := make([]model.DeviceKey, 0, len(records))
		for _, record := range records {
			deviceKeys = append(deviceKeys, model.DeviceKey{Station: record.GetStationId(), DeviceId: record.GetDeviceId()})
		}
		devices, deviceErr := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
		if deviceErr != nil {
			// 名称只是展示增强，查询失败不阻断主流程。
			logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
		}
		pointName := pointNames[pointID]
		for _, record := range records {
			record.PointName = pointName
			key := model.DeviceKey{Station: record.GetStationId(), DeviceId: record.GetDeviceId()}
			if device, ok := devices[key]; ok {
				record.DeviceName = device.DeviceName
			}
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
