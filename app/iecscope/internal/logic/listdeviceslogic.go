package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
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
	if l.svcCtx.DevicePointMappingStore == nil {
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
	items, next, err := l.svcCtx.DevicePointMappingStore.ListDevices(l.ctx,
		strings.TrimSpace(in.GetDeptCode()),
		strings.TrimSpace(in.GetStationId()),
		strings.TrimSpace(in.GetLinkId()),
		strings.TrimSpace(in.GetKeyword()),
		pageSize, cursor,
	)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备下拉失败")
	}
	res := &iecscope.ListDevicesRes{Items: make([]*iecscope.DeviceItem, 0, len(items))}
	for i := range items {
		res.Items = append(res.Items, &iecscope.DeviceItem{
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
