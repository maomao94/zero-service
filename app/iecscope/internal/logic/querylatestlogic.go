package logic

import (
	"context"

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
		BindingHashes: filter.bindingHashes,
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

	hashes := make([]string, 0, len(mappingRows))
	for i := range mappingRows {
		hashes = append(hashes, mappingRows[i].BindingHash)
	}
	mappingByID := make(map[string]*model.IecDevicePointMapping, len(mappingRows))
	for i := range mappingRows {
		mappingByID[mappingRows[i].PointId] = &mappingRows[i]
	}
	records := make(map[string]*iecscope.PointRecord, len(mappingRows))
	selects := append(pointTags(), pointColumnsForLatest(info)...)
	query := l.svcCtx.DB.From(info.stable).
		Select(selects...).
		Where(goqu.C("tag_binding_hash").In(hashes))

	var rows []pointRecordRow
	if err := l.svcCtx.DB.ScanStructsSuffix(l.ctx, query, tsdbx.PartitionByTBNameClause, &rows); err != nil {
		return nil, dbError(err)
	}
	for _, row := range rows {
		mapping := mappingByID[row.PointID]
		record := toPointRecord(row, info, mapping)
		if mapping != nil {
			record.DeviceId = mapping.DeviceId
			if record.DeviceId == "" {
				record.DeviceId = util.Unassigned
			}
			record.BusinessType = mapping.BusinessType
			if record.BusinessType == "" {
				record.BusinessType = util.Unassigned
			}
		}
		records[row.PointID] = record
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
		BindingHash:  mapping.BindingHash,
	}
}
