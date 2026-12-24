package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// maxFilterIDs 设备下拉链路/点位过滤的最大数量，与 iecscope ListDevices 保持一致。
const maxFilterIDs = 200

// maxDeviceFilterIDs 设备下拉设备 ID 过滤的最大数量，与 iecscope ListDevices 保持一致。
const maxDeviceFilterIDs = 100

type ListDevicesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListDevicesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDevicesLogic {
	return &ListDevicesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDevices 分页返回设备项，供设备下拉与设备管理列表共用。
func (l *ListDevicesLogic) ListDevices(in *ieccaller.ListDevicesReq) (*ieccaller.ListDevicesRes, error) {
	pageNum, pageSize, err := normalizeDevicePage(in.GetPageNum(), in.GetPageSize())
	if err != nil {
		return nil, err
	}
	linkIDs, err := normalizeFilterLinkIDs(in.GetLinkIds())
	if err != nil {
		return nil, err
	}
	pointIDs, err := normalizeFilterPointIDs(in.GetPointIds())
	if err != nil {
		return nil, err
	}
	deviceIDs, err := normalizeFilterDeviceIDs(in.GetDeviceIds())
	if err != nil {
		return nil, err
	}
	deviceType, err := util.NormalizeDeviceType(in.GetDeviceType())
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "deviceType 不合法: %s", err.Error())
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
	res := &ieccaller.ListDevicesRes{Items: make([]*ieccaller.DeviceItem, 0, len(items)), Total: total, PageNum: pageNum, PageSize: pageSize}
	for i := range items {
		res.Items = append(res.Items, &ieccaller.DeviceItem{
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
	return res, nil
}

func normalizeDevicePage(page, size int64) (int64, int64, error) {
	const defaultSize, maxSize = 50, 200
	if page <= 0 {
		page = 1
	}
	if size < 0 {
		return 0, 0, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "pageSize 不能为负数")
	}
	if size == 0 {
		size = defaultSize
	}
	if size > maxSize {
		return 0, 0, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "pageSize 最大为 %d", maxSize)
	}
	return page, size, nil
}

// normalizeFilterDeviceIDs 与 iecscope 口径一致：去空白、去重、校验长度，最多 100 个。
func normalizeFilterDeviceIDs(values []string) ([]string, error) {
	if len(values) > maxDeviceFilterIDs {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "deviceIds 最多 %d 个", maxDeviceFilterIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if len(value) > util.DeviceIDMaxBytes {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "deviceIds 单项长度不能超过 %d", util.DeviceIDMaxBytes)
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// normalizeFilterLinkIDs 与 iecscope 口径一致：去空白、去重、校验格式，最多 200 个。
func normalizeFilterLinkIDs(values []string) ([]string, error) {
	if len(values) > maxFilterIDs {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "linkIds 最多 %d 个", maxFilterIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !util.ValidLinkID(value) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "linkIds 包含非法 linkId")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// normalizeFilterPointIDs 与 iecscope 口径一致：去空白、去重、校验格式，最多 200 个。
func normalizeFilterPointIDs(values []string) ([]string, error) {
	if len(values) > maxFilterIDs {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "pointIds 最多 %d 个", maxFilterIDs)
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !util.ValidPointID(value) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointIds 包含非法 pointId")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// trimValues 已由 normalizeFilterLinkIDs / normalizeFilterPointIDs 取代。
