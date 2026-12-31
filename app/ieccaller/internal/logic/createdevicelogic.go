package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateDeviceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateDeviceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateDeviceLogic {
	return &CreateDeviceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 设备维护：创建（station + device_id 站点内唯一）
func (l *CreateDeviceLogic) CreateDevice(in *ieccaller.CreateDeviceReq) (*ieccaller.CreateDeviceRes, error) {
	store := l.svcCtx.IecDeviceStore
	deptCode := strings.TrimSpace(in.GetDeptCode())
	if err := validateDeptCode(deptCode); err != nil {
		return nil, err
	}
	station := strings.TrimSpace(in.GetStation())
	deviceID := strings.TrimSpace(in.GetDeviceId())
	if station == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "station 不能为空")
	}
	if err := util.ValidateTopicSegment("station", station, util.StationMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	if deviceID == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "deviceId 不能为空")
	}
	if deviceID == util.Unassigned {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "deviceId 不能使用保留值 %s", util.Unassigned)
	}
	if err := util.ValidateTopicSegment("deviceId", deviceID, util.DeviceIDMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	if strings.TrimSpace(in.GetDeviceType()) == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "deviceType 不能为空")
	}
	deviceType, err := util.NormalizeDeviceType(in.GetDeviceType())
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}

	// 创建人/更新人取自调用上下文（用户或开放平台应用）。
	operator := currentOperator(l.ctx)
	device, err := store.Create(l.ctx, &model.IecDevice{
		CreateUser: operator,
		UpdateUser: operator,
		Station:    station,
		DeviceId:   deviceID,
		DeviceName: strings.TrimSpace(in.GetDeviceName()),
		DeviceType: deviceType,
		DeptCode:   deptCode,
	})
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "创建设备失败，station 下 deviceId 可能已存在")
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

	return &ieccaller.CreateDeviceRes{Device: toPbDevice(device, 0)}, nil
}
