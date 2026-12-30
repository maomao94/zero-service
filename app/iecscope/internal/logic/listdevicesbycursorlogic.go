package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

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
