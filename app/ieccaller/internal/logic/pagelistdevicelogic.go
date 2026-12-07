package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	defaultDevicePageSize = 50
	maxDevicePageSize     = 200
)

type PageListDeviceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPageListDeviceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PageListDeviceLogic {
	return &PageListDeviceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 设备维护分页
func (l *PageListDeviceLogic) PageListDevice(in *ieccaller.PageListDeviceReq) (*ieccaller.PageListDeviceRes, error) {
	store := l.svcCtx.IecDeviceStore
	if store == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "device store is not initialized")
	}
	page := in.GetPage()
	if page <= 0 {
		page = 1
	}
	pageSize := in.GetPageSize()
	if pageSize <= 0 {
		pageSize = defaultDevicePageSize
	}
	if pageSize > maxDevicePageSize {
		pageSize = maxDevicePageSize
	}

	records, total, err := store.PageList(l.ctx, model.DeviceListFilter{
		Station:  strings.TrimSpace(in.GetStation()),
		DeptCode: strings.TrimSpace(in.GetDeptCode()),
		DeviceId: strings.TrimSpace(in.GetDeviceId()),
		Keyword:  strings.TrimSpace(in.GetKeyword()),
	}, page, pageSize)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备列表失败")
	}

	devices := make([]*ieccaller.PbDevice, 0, len(records))
	for i := range records {
		devices = append(devices, toPbDevice(&records[i].IecDevice, records[i].PointCount))
	}
	return &ieccaller.PageListDeviceRes{Total: total, Devices: devices}, nil
}
