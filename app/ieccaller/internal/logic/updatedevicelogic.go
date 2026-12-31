package logic

import (
	"context"
	"errors"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type UpdateDeviceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateDeviceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateDeviceLogic {
	return &UpdateDeviceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 设备维护：更新名称/设备类型/机构（station、device_id 为业务键，不允许修改）
func (l *UpdateDeviceLogic) UpdateDevice(in *ieccaller.UpdateDeviceReq) (*ieccaller.UpdateDeviceRes, error) {
	store := l.svcCtx.IecDeviceStore
	id := strings.TrimSpace(in.GetId())
	if id == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}
	if strings.TrimSpace(in.GetDeviceType()) == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "deviceType 不能为空")
	}
	deviceType, err := util.NormalizeDeviceType(in.GetDeviceType())
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}

	deptCode := strings.TrimSpace(in.GetDeptCode())
	if err := validateDeptCode(deptCode); err != nil {
		return nil, err
	}
	device, err := store.Update(l.ctx, id, in.GetDeviceName(), deviceType, deptCode, currentOperator(l.ctx))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "设备不存在")
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "更新设备失败")
	}

	// 清除本地缓存
	clearDeviceMappingCache(l.ctx, l.svcCtx, device)

	// 广播清除缓存（通知其他实例）
	if err := l.svcCtx.PushPbBroadcast(l.ctx, ieccaller.IecCaller_ClearPointMappingCache_FullMethodName, &ieccaller.ClearPointMappingCacheReq{
		DeviceInfos: []*ieccaller.DeviceInfo{
			{
				Station:  device.Station,
				DeviceId: device.DeviceId,
			},
		},
	}); err != nil {
		l.Errorf("broadcast clear device mapping cache failed | 广播清除设备点位缓存失败, station: %s, deviceId: %s, error: %v", device.Station, device.DeviceId, err)
	}

	pointCount, countErr := store.CountPoints(l.ctx, device.Station, device.DeviceId)
	if countErr != nil {
		l.Errorf("count device points failed | 统计设备点位数失败, error: %v, station: %s, deviceId: %s", countErr, device.Station, device.DeviceId)
	}
	return &ieccaller.UpdateDeviceRes{Device: toPbDevice(device, pointCount)}, nil
}
