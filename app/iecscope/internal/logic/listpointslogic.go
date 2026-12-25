package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListPointsLogic 点位管理查询（关系库映射表，常规分页）。
type ListPointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPointsLogic 创建点位管理查询。
func NewListPointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPointsLogic {
	return &ListPointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPoints 关系库点位映射表常规分页（COUNT + OFFSET），只返回映射元数据。
//
// 数据来自关系库 iec_device_point_mapping，支持页码分页；与时序库解耦。
// 时序最新值依赖 point_type 定位超表，属于后续独立能力，这里不返回。
func (l *ListPointsLogic) ListPoints(in *iecscope.ListPointsReq) (*iecscope.ListPointsRes, error) {
	pageSize, err := normalizePageSize(in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}
	pageNum := int(in.GetPageNum())
	if pageNum <= 0 {
		pageNum = 1
	}
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	linkIDs, err := normalizeLinkIDs(in.GetLinkIds())
	if err != nil {
		return nil, err
	}
	filter, err := parsePointMappingFilter(pointMappingFilterInput{
		Station:      station,
		LinkIds:      linkIDs,
		DeviceId:     in.GetDeviceId(),
		BusinessType: in.GetBusinessType(),
		Keyword:      in.GetKeyword(),
		DeviceIds:    in.GetDeviceIds(),
		PointIds:     in.GetPointIds(),
		PointTypes:   in.GetPointTypes(),
	})
	if err != nil {
		return nil, err
	}
	rows, total, err := l.svcCtx.DevicePointMappingStore.FindPage(l.ctx, filter, int64(pageNum), int64(pageSize))
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
	}

	return &iecscope.ListPointsRes{
		Items:    buildPointMappingItems(rows),
		Total:    total,
		PageNum:  int64(pageNum),
		PageSize: int64(pageSize),
	}, nil
}

// pointMappingFilterInput ListPoints 与 ListPointsByCursor 共用的筛选参数。
type pointMappingFilterInput struct {
	Station      string
	LinkIds      []string
	DeviceIds    []string
	PointIds     []string
	DeviceId     string
	BusinessType string
	Keyword      string
	PointTypes   []PointType
}

// parsePointMappingFilter 校验并构造点位映射查询筛选条件。
func parsePointMappingFilter(in pointMappingFilterInput) (model.DevicePointMappingFilter, error) {
	station := strings.TrimSpace(in.Station)
	if station != "" && !validStation(station) {
		return model.DevicePointMappingFilter{}, paramInvalid("stationId 不合法")
	}
	linkIDs, err := normalizeLinkIDs(in.LinkIds)
	if err != nil {
		return model.DevicePointMappingFilter{}, err
	}
	deviceIds := in.DeviceIds
	if len(deviceIds) > 100 {
		return model.DevicePointMappingFilter{}, paramInvalid("deviceIds 最多 100 个")
	}
	pointIds := in.PointIds
	if len(pointIds) > 200 {
		return model.DevicePointMappingFilter{}, paramInvalid("pointIds 最多 200 个")
	}
	if len(in.PointTypes) > 20 {
		return model.DevicePointMappingFilter{}, paramInvalid("pointTypes 最多 20 个")
	}
	var pointTypes []int
	if len(in.PointTypes) > 0 {
		infos, typeErr := typesFromList(in.PointTypes)
		if typeErr != nil {
			return model.DevicePointMappingFilter{}, typeErr
		}
		pointTypes = make([]int, 0, len(infos))
		for _, info := range infos {
			pointTypes = append(pointTypes, int(info.pointType))
		}
	}
	return model.DevicePointMappingFilter{
		Station:      station,
		LinkIds:      linkIDs,
		DeviceId:     strings.TrimSpace(in.DeviceId),
		BusinessType: strings.TrimSpace(in.BusinessType),
		Keyword:      strings.TrimSpace(in.Keyword),
		DeviceIds:    deviceIds,
		PointIds:     pointIds,
		PointTypes:   pointTypes,
	}, nil
}

// buildPointMappingItems 把关系库点位映射转换为前端点位映射项。
func buildPointMappingItems(rows []model.IecDevicePointMapping) []*iecscope.PointMappingItem {
	items := make([]*iecscope.PointMappingItem, 0, len(rows))
	for i := range rows {
		m := &rows[i]
		pm := m.ToPointMapping()
		deviceType := ""
		if m.Device != nil {
			deviceType = m.Device.DeviceType
		}
		items = append(items, &iecscope.PointMappingItem{
			Id:           m.Id,
			CreateTime:   carbonx.FormatDateTimeMicro(m.CreateTime),
			UpdateTime:   carbonx.FormatDateTimeMicro(m.UpdateTime),
			CreateUser:   m.CreateUser,
			UpdateUser:   m.UpdateUser,
			DeptCode:     m.DeptCode,
			StationId:    m.Station,
			LinkKey:      m.LinkKey,
			LinkId:       m.LinkId,
			PointId:      m.PointId,
			Coa:          int32(m.Coa),
			Ioa:          int32(m.Ioa),
			DeviceId:     pm.DeviceId,
			DeviceName:   pm.DeviceName,
			PointName:    pm.PointName,
			BusinessType: pm.BusinessType,
			PointType:    PointType(m.PointType),
			EnablePush:   int32(m.EnablePush),
			Description:  m.Description.String,
			Ext1:         pm.Ext1,
			Ext2:         pm.Ext2,
			Ext3:         pm.Ext3,
			Ext4:         pm.Ext4,
			Ext5:         pm.Ext5,
			DeviceType:   deviceType,
		})
	}
	return items
}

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
