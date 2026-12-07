package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListDevicesLogic 设备下拉查询。
type ListDevicesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListDevicesLogic 创建设备下拉查询。
func NewListDevicesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDevicesLogic {
	return &ListDevicesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDevices 分页返回设备下拉项，数据来自点位映射表。
func (l *ListDevicesLogic) ListDevices(in *iecscope.ListDevicesReq) (*iecscope.ListDevicesRes, error) {
	if l.svcCtx.IecDeviceStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "未配置关系库，无法查询设备下拉")
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeToken(in.GetPageToken())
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
	items, next, err := l.svcCtx.IecDeviceStore.ListDevices(l.ctx,
		strings.TrimSpace(in.GetDeptCode()),
		strings.TrimSpace(in.GetStationId()),
		linkIDs,
		pointIDs,
		strings.TrimSpace(in.GetKeyword()),
		pageSize, cursor,
	)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备下拉失败")
	}
	res := &iecscope.ListDevicesRes{Items: make([]*iecscope.DeviceItem, 0, len(items))}
	for i := range items {
		res.Items = append(res.Items, &iecscope.DeviceItem{
			StationId:  items[i].Station,
			DeviceId:   items[i].DeviceId,
			DeviceName: items[i].DeviceName,
			PointCount: items[i].PointCount,
		})
	}
	if next != "" {
		res.NextPageToken = encodeToken(next)
	}
	return res, nil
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
