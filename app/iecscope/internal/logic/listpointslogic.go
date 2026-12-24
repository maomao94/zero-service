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

	// 设备 ID 数组验证（最多 100 个）
	deviceIds := in.GetDeviceIds()
	if len(deviceIds) > 100 {
		return nil, paramInvalid("deviceIds 最多 100 个")
	}
	// 点位 ID 数组验证（最多 200 个）
	pointIds := in.GetPointIds()
	if len(pointIds) > 200 {
		return nil, paramInvalid("pointIds 最多 200 个")
	}
	// 点位类型多选验证（最多 20 个）
	if len(in.GetPointTypes()) > 20 {
		return nil, paramInvalid("pointTypes 最多 20 个")
	}
	var pointTypes []int
	if len(in.GetPointTypes()) > 0 {
		infos, typeErr := typesFromList(in.GetPointTypes())
		if typeErr != nil {
			return nil, typeErr
		}
		pointTypes = make([]int, 0, len(infos))
		for _, info := range infos {
			pointTypes = append(pointTypes, int(info.pointType))
		}
	}

	filter := model.DevicePointMappingFilter{
		Station:      station,
		LinkIds:      linkIDs,
		DeviceId:     strings.TrimSpace(in.GetDeviceId()),
		BusinessType: strings.TrimSpace(in.GetBusinessType()),
		Keyword:      strings.TrimSpace(in.GetKeyword()),
		DeviceIds:    deviceIds,
		PointIds:     pointIds,
		PointTypes:   pointTypes,
	}
	rows, total, err := l.svcCtx.DevicePointMappingStore.FindPage(l.ctx, filter, int64(pageNum), int64(pageSize))
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
	}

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
			PointType:    iecscope.PointType(m.PointType),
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
	return &iecscope.ListPointsRes{
		Items:    items,
		Total:    total,
		PageNum:  int64(pageNum),
		PageSize: int64(pageSize),
	}, nil
}
