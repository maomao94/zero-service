package logic

import (
	"context"
	"fmt"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// queryLatestPointCursorPrefix QueryLatest 点位目录游标前缀。
const queryLatestPointCursorPrefix = "ql:"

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
	cursor, err := model.DecodePointPageCursor(in.GetPageToken(), queryLatestPointCursorPrefix)
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}

	// 点位目录来自关系库映射表：先按自然顺序元组游标分页定位当页点位，
	// 再用 point_id IN 批量回查时序库最新记录，避免扫描超表全部子表 tag。
	// 游标与列表排序复用 ListPointsByCursor 的同一套实现，映射行已带点位/设备名称。
	mappingRows, nextPageToken, err := l.svcCtx.DevicePointMappingStore.ListPointMappingsByCursor(l.ctx, model.DevicePointMappingFilter{
		Station:       filter.stationID,
		LinkIds:       filter.linkIDs,
		PointIds:      filter.pointIDs,
		DeviceIds:     filter.deviceIDs,
		BusinessTypes: filter.businessTypes,
		PointTypes:    []int{int(info.pointType)},
	}, pageSize, cursor, queryLatestPointCursorPrefix)
	if err != nil {
		return nil, dbError(err)
	}
	points := make([]*iecscope.PointItem, 0, len(mappingRows))
	for i := range mappingRows {
		points = append(points, pointItemFromMapping(&mappingRows[i], info))
	}
	if len(points) == 0 {
		return &iecscope.QueryLatestRes{NextPageToken: nextPageToken}, nil
	}

	ids := make([]string, 0, len(points))
	for _, point := range points {
		ids = append(ids, point.GetPointId())
	}
	selects := append(pointTags(), pointColumnsForLatest(info)...)
	query := l.svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_point_id").In(ids))

	var rows []pointRecordRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, tsdbx.PartitionByTBNameClause, &rows); err != nil {
		return nil, dbError(err)
	}
	mappingByID := make(map[string]*model.IecDevicePointMapping, len(mappingRows))
	for i := range mappingRows {
		mappingByID[mappingRows[i].PointId] = &mappingRows[i]
	}
	records := make(map[string]*iecscope.PointRecord, len(rows))
	for _, row := range rows {
		records[row.PointID] = toPointRecord(row, info, mappingByID[row.PointID])
	}

	items := make([]*iecscope.LatestItem, 0, len(points))
	for _, point := range points {
		item := &iecscope.LatestItem{Point: point}
		if record, found := records[point.GetPointId()]; found {
			// 点位/设备名称随关系库映射行返回，与 PointItem 同源。
			record.PointName = point.GetPointName()
			record.DeviceName = point.GetDeviceName()
			item.Record = record
		}
		items = append(items, item)
	}
	return &iecscope.QueryLatestRes{
		Items:         items,
		NextPageToken: nextPageToken,
	}, nil
}

// pointItemFromMapping 把关系库点位映射转换为点位元数据（含点位名称与设备名称）。
func pointItemFromMapping(mapping *model.IecDevicePointMapping, info pointTypeInfo) *iecscope.PointItem {
	deviceID := mapping.DeviceId
	if deviceID == "" {
		deviceID = util.Unassigned
	}
	businessType := mapping.BusinessType
	if businessType == "" {
		businessType = util.Unassigned
	}
	deviceName := ""
	if mapping.Device != nil {
		deviceName = mapping.Device.DeviceName
	}
	return &iecscope.PointItem{
		PointId:      mapping.PointId,
		PointName:    mapping.PointName.String,
		StationId:    mapping.Station,
		LinkId:       mapping.LinkId,
		PointType:    info.pointType,
		ValueType:    info.valueType,
		Coa:          uint32(mapping.Coa),
		Ioa:          uint32(mapping.Ioa),
		DeviceId:     deviceID,
		DeviceName:   deviceName,
		BusinessType: businessType,
	}
}

// resolvePointInfo 根据 point_id 反查所属点位类型。
//
// 点位元数据存在于落库标签中，通过 information_schema 定位一次，
// 避免对 13 张稳定表逐个探测。未落库过的点位返回 ok=false。
func resolvePointInfo(ctx context.Context, db *tsdbx.DB, pointID string) (pointTypeInfo, bool, error) {
	query := db.SelectFrom("information_schema.ins_tags").
		Select(goqu.C("stable_name")).
		Where(
			goqu.C("db_name").Eq(db.DBName()),
			goqu.C("tag_name").Eq("tag_point_id"),
			goqu.C("tag_value").Eq(pointID),
		).
		Limit(2)
	var rows []stableRow
	if err := db.ScanStructs(ctx, query, &rows); err != nil {
		return pointTypeInfo{}, false, err
	}
	if len(rows) == 0 {
		return pointTypeInfo{}, false, nil
	}
	if len(rows) > 1 {
		// point_id 不含类型信息，同一 (linkId, coa, ioa) 变更业务类型会在多张超表出现同一
		// tag_point_id；静默取首行会导致曲线在两张表间翻转，显式报错优于静默错数据。
		return pointTypeInfo{}, false, fmt.Errorf("pointId %s 命中多张超表，点位类型存在歧义，请检查点位配置", pointID)
	}
	info, ok := pointTypeInfoByStable[rows[0].StableName]
	return info, ok, nil
}
