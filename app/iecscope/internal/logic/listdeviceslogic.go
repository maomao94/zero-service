package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListDevicesLogic 设备下拉与设备管理分页查询。
type ListDevicesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListDevicesLogic 创建设备下拉与设备管理分页查询。
func NewListDevicesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDevicesLogic {
	return &ListDevicesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDevices 分页返回设备项，供设备下拉与设备管理列表共用；支持按设备、链路、点位、站点与关键字筛选。
func (l *ListDevicesLogic) ListDevices(in *iecscope.ListDevicesReq) (*iecscope.ListDevicesRes, error) {
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}
	deviceIDs, err := normalizeDeviceIDs(in.GetDeviceIds())
	if err != nil {
		return nil, err
	}
	linkIDs, err := normalizeLinkIDs(in.GetLinkIds())
	if err != nil {
		return nil, err
	}
	pointIDs, err := normalizePointIDs(in.GetPointIds())
	if err != nil {
		return nil, err
	}
	deviceType, err := util.NormalizeDeviceType(in.GetDeviceType())
	if err != nil {
		return nil, paramInvalid("deviceType 不合法: %s", err.Error())
	}
	items, total, err := l.svcCtx.IecDeviceStore.ListDevices(l.ctx,
		strings.TrimSpace(in.GetDeptCode()),
		strings.TrimSpace(in.GetStationId()),
		deviceType,
		deviceIDs,
		linkIDs,
		pointIDs,
		strings.TrimSpace(in.GetKeyword()),
		pageNum, pageSize,
	)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备下拉失败")
	}
	return &iecscope.ListDevicesRes{
		Items:    buildDeviceItems(items),
		Total:    total,
		PageNum:  pageNum,
		PageSize: pageSize,
	}, nil
}

// buildDeviceItems 把关系库设备查询结果转换为前端设备项。
func buildDeviceItems(items []model.DeviceOption) []*iecscope.DeviceItem {
	out := make([]*iecscope.DeviceItem, 0, len(items))
	for i := range items {
		out = append(out, &iecscope.DeviceItem{
			Id:         items[i].Id,
			CreateTime: carbonx.FormatDateTimeMicro(items[i].CreateTime),
			UpdateTime: carbonx.FormatDateTimeMicro(items[i].UpdateTime),
			DeptCode:   items[i].DeptCode,
			StationId:  items[i].Station,
			DeviceId:   items[i].DeviceId,
			DeviceName: items[i].DeviceName,
			DeviceType: items[i].DeviceType,
			PointCount: items[i].PointCount,
		})
	}
	return out
}

// normalizeDeviceIDs 去空白、去重并校验 deviceId，最多 maxDeviceIDs 个。
func normalizeDeviceIDs(values []string) ([]string, error) {
	if len(values) > maxDeviceIDs {
		return nil, paramRange("deviceIds 最多 %d 个", maxDeviceIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if len(value) > util.DeviceIDMaxBytes {
			return nil, paramInvalid("deviceIds 单项长度不能超过 %d", util.DeviceIDMaxBytes)
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// normalizeLinkIDs 去空白、去重并校验链路 ID，最多 maxPointIDs 个。
func normalizeLinkIDs(values []string) ([]string, error) {
	if len(values) > maxPointIDs {
		return nil, paramRange("linkIds 最多 %d 个", maxPointIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !util.ValidLinkID(value) {
			return nil, paramInvalid("linkIds 包含非法 linkId")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// normalizePointIDs 去空白、去重并校验 pointId，最多 maxPointIDs 个。
func normalizePointIDs(values []string) ([]string, error) {
	if len(values) > maxPointIDs {
		return nil, paramRange("pointIds 最多 %d 个", maxPointIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !util.ValidPointID(value) {
			return nil, paramInvalid("pointIds 包含非法 pointId")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// listDevicesByCursorPrefix ListDevicesByCursor 设备列表游标前缀。
const listDevicesByCursorPrefix = "dl:"

// ListDevicesByCursorLogic 设备下拉与设备管理查询（游标分页）。
type ListDevicesByCursorLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListDevicesByCursorLogic 创建设备游标分页查询。
func NewListDevicesByCursorLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDevicesByCursorLogic {
	return &ListDevicesByCursorLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDevicesByCursor 设备游标分页，筛选口径同 ListDevices。
//
// 按 (station, device_id) keyset 翻页，不执行全表 COUNT 与深 OFFSET，适合下拉滚动加载。
func (l *ListDevicesByCursorLogic) ListDevicesByCursor(in *iecscope.ListDevicesByCursorReq) (*iecscope.ListDevicesByCursorRes, error) {
	pageSize, err := normalizePageSize(in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}
	deviceIDs, err := normalizeDeviceIDs(in.GetDeviceIds())
	if err != nil {
		return nil, err
	}
	linkIDs, err := normalizeLinkIDs(in.GetLinkIds())
	if err != nil {
		return nil, err
	}
	pointIDs, err := normalizePointIDs(in.GetPointIds())
	if err != nil {
		return nil, err
	}
	deviceType, err := util.NormalizeDeviceType(in.GetDeviceType())
	if err != nil {
		return nil, paramInvalid("deviceType 不合法: %s", err.Error())
	}
	cursor, err := model.DecodeDevicePageCursor(in.GetPageToken(), listDevicesByCursorPrefix)
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	items, nextPageToken, err := l.svcCtx.IecDeviceStore.ListDevicesByCursor(l.ctx, model.DeviceOptionFilter{
		DeptCode:   strings.TrimSpace(in.GetDeptCode()),
		Station:    strings.TrimSpace(in.GetStationId()),
		DeviceType: deviceType,
		DeviceIds:  deviceIDs,
		LinkIds:    linkIDs,
		PointIds:   pointIDs,
		Keyword:    strings.TrimSpace(in.GetKeyword()),
	}, pageSize, cursor, listDevicesByCursorPrefix)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备列表失败")
	}
	return &iecscope.ListDevicesByCursorRes{
		Items:         buildDeviceItems(items),
		NextPageToken: nextPageToken,
	}, nil
}
