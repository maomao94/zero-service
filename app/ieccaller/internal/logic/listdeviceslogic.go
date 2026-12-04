package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/dbx"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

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

// ListDevices 分页返回设备下拉项，数据来自点位映射表。
func (l *ListDevicesLogic) ListDevices(in *ieccaller.ListDevicesReq) (*ieccaller.ListDevicesRes, error) {
	if l.svcCtx.DevicePointMappingStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "device point mapping model is not initialized")
	}
	pageSize, err := normalizeDevicePageSize(in.GetPageSize())
	if err != nil {
		return nil, err
	}
	cursor, err := dbx.DecodeCursor(in.GetPageToken())
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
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
	res := &ieccaller.ListDevicesRes{Items: make([]*ieccaller.DeviceItem, 0, len(items))}
	for i := range items {
		res.Items = append(res.Items, &ieccaller.DeviceItem{
			DeviceId:   items[i].DeviceId,
			DeviceName: items[i].DeviceName,
			PointCount: items[i].PointCount,
		})
	}
	if next != "" {
		res.NextPageToken = dbx.EncodeCursor(next)
	}
	return res, nil
}

func normalizeDevicePageSize(size int32) (int, error) {
	const defaultSize, maxSize = 50, 200
	if size < 0 {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "pageSize 不能为负数")
	}
	if size == 0 {
		return defaultSize, nil
	}
	if int(size) > maxSize {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "pageSize 最大为 %d", maxSize)
	}
	return int(size), nil
}
