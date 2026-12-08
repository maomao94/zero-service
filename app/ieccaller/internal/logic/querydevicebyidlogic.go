package logic

import (
	"context"
	"errors"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type QueryDeviceByIdLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryDeviceByIdLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryDeviceByIdLogic {
	return &QueryDeviceByIdLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 设备详情
func (l *QueryDeviceByIdLogic) QueryDeviceById(in *ieccaller.QueryDeviceByIdReq) (*ieccaller.QueryDeviceByIdRes, error) {
	store := l.svcCtx.IecDeviceStore
	if store == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "device store is not initialized")
	}
	id := strings.TrimSpace(in.GetId())
	if id == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}

	device, err := store.FindOneByID(l.ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "设备不存在")
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备失败")
	}
	pointCount, countErr := store.CountPoints(l.ctx, device.Station, device.DeviceId)
	if countErr != nil {
		l.Errorf("count device points failed | 统计设备点位数失败, error: %v, station: %s, deviceId: %s", countErr, device.Station, device.DeviceId)
	}
	return &ieccaller.QueryDeviceByIdRes{Device: toPbDevice(device, pointCount)}, nil
}
