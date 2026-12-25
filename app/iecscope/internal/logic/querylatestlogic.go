package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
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

// QueryLatest 在单一点位类型下按点位集合或站点/链路范围返回最新记录。
func (l *QueryLatestLogic) QueryLatest(in *iecscope.QueryLatestReq) (*iecscope.QueryLatestRes, error) {
	filter, err := parseScope(in.GetScope())
	if err != nil {
		return nil, err
	}
	info, err := parsePointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodePointPageCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}

	// 点位目录来自关系库映射表：先按自然顺序元组游标分页定位当页点位，
	// 再用 point_id IN 批量回查时序库最新记录，避免扫描超表全部子表 tag。
	points, nextPageToken, err := listPointPage(l.ctx, l.svcCtx.DevicePointMappingStore, filter, info, pageSize, cursor)
	if err != nil {
		return nil, dbError(err)
	}
	if len(points) == 0 {
		return &iecscope.QueryLatestRes{NextPageToken: nextPageToken}, nil
	}

	ids := make([]string, 0, len(points))
	deviceKeys := make([]model.DeviceKey, 0, len(points))
	for _, point := range points {
		ids = append(ids, point.GetPointId())
		deviceKeys = append(deviceKeys, model.DeviceKey{Station: point.GetStationId(), DeviceId: point.GetDeviceId()})
	}
	selects := append(pointTags(), pointColumnsForLatest(info)...)
	query := l.svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_point_id").In(ids))

	// 时序最新记录与关系库名称互不依赖，并发拉取减少串行往返。
	var (
		rows         []pointRecordRow
		scanErr      error
		pointNames   map[string]string
		pointNameErr error
		devices      map[model.DeviceKey]model.IecDevice
		deviceErr    error
	)
	mr.FinishVoid(
		func() {
			scanErr = l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, tsdbx.PartitionByTBNameClause, &rows)
		},
		func() {
			pointNames, pointNameErr = l.svcCtx.DevicePointMappingStore.FindPointNamesByPointIDs(l.ctx, ids)
			if pointNameErr != nil {
				// 名称只是展示增强，查询失败不阻断主流程。
				logx.WithContext(l.ctx).Errorf("load point names failed | 查询点位名称失败, error: %v", pointNameErr)
			}
		},
		func() {
			devices, deviceErr = l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
			if deviceErr != nil {
				// 名称只是展示增强，查询失败不阻断主流程。
				logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
			}
		},
	)
	if scanErr != nil {
		return nil, dbError(scanErr)
	}
	records := make(map[string]*iecscope.PointRecord, len(rows))
	for _, row := range rows {
		records[row.PointID] = toPointRecord(row, info)
	}

	items := make([]*iecscope.LatestItem, 0, len(points))
	for _, point := range points {
		record, found := records[point.GetPointId()]
		if !found {
			continue // 跳过时序库中无数据的点位
		}
		// 点位元数据和设备名称统一按关系库点位映射口径回填，保证与 DeviceId 同源；
		// 点位名称只存关系库，按 point_id 回填。
		key := model.DeviceKey{Station: point.GetStationId(), DeviceId: point.GetDeviceId()}
		if device, ok := devices[key]; ok {
			point.DeviceName = device.DeviceName
			record.DeviceName = device.DeviceName
		}
		pointName := pointNames[point.GetPointId()]
		point.PointName = pointName
		record.PointName = pointName
		items = append(items, &iecscope.LatestItem{
			Point:  point,
			Record: record,
		})
	}
	return &iecscope.QueryLatestRes{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}
