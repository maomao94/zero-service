package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdatePointMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdatePointMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePointMappingLogic {
	return &UpdatePointMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位映射维护：更新（可更新 device_id/business_type/enable_push/description/ext*）
func (l *UpdatePointMappingLogic) UpdatePointMapping(in *ieccaller.UpdatePointMappingReq) (*ieccaller.UpdatePointMappingRes, error) {
	store := l.svcCtx.DevicePointMappingStore

	// 参数验证
	id := strings.TrimSpace(in.GetId())
	if id == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}

	// 采集侧整条表单提交：所有可编辑字段（device_id/business_type/point_name/
	// description/ext1~ext5）都整字段覆盖，留空即清空/恢复未分配默认值。
	updates := make(map[string]any)

	// 从站地址/端口允许编辑；未传（空串/0）保持原值，传入时必须合法。
	if in.GetHost() != "" {
		host := strings.TrimSpace(in.GetHost())
		if host == "" {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "host 不能为空")
		}
		if len(host) > util.HostMaxBytes {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "host 长度不能超过 %d 字节", util.HostMaxBytes)
		}
		updates["host"] = host
	}
	if in.GetPort() != 0 {
		if in.GetPort() < 1 || in.GetPort() > 65535 {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "port 超出范围 [1, 65535]")
		}
		updates["port"] = int(in.GetPort())
	}

	// 设备留空时恢复 __unassigned__（取消设备绑定），支持未配置点位直接推送。
	deviceID := strings.TrimSpace(in.GetDeviceId())
	if deviceID == "" {
		deviceID = util.Unassigned
	}
	if err := util.ValidateTopicSegment("deviceId", deviceID, util.DeviceIDMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	// 非未分配设备时验证设备是否属于对应场站（禁止跨站绑定）。
	if deviceID != util.Unassigned {
		// 先查询出原有记录，获取其 station
		existing, err := store.FindOne(l.ctx, id)
		if err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
		}
		devices, err := l.svcCtx.IecDeviceStore.FindByStationDeviceIDs(l.ctx, existing.Station, []string{deviceID})
		if err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备失败")
		}
		if _, exists := devices[deviceID]; !exists {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
				"设备 "+deviceID+" 在场站 "+existing.Station+" 中不存在，不允许跨站绑定设备")
		}
	}
	updates["device_id"] = deviceID

	// 业务类型留空时恢复 __unassigned__。
	businessType := strings.TrimSpace(in.GetBusinessType())
	if businessType == "" {
		businessType = util.Unassigned
	}
	updates["business_type"] = businessType

	// 点位名称、备注与扩展字段整字段覆盖，留空即清空。
	updates["point_name"] = strings.TrimSpace(in.GetPointName())
	if in.EnablePush != nil {
		updates["enable_push"] = int(in.GetEnablePush())
	}
	updates["description"] = strings.TrimSpace(in.GetDescription())
	updates["ext_1"] = strings.TrimSpace(in.GetExt1())
	updates["ext_2"] = strings.TrimSpace(in.GetExt2())
	updates["ext_3"] = strings.TrimSpace(in.GetExt3())
	updates["ext_4"] = strings.TrimSpace(in.GetExt4())
	updates["ext_5"] = strings.TrimSpace(in.GetExt5())
	// 更新人取自调用上下文（用户或开放平台应用），不接受客户端入参。
	if updateUser := currentOperator(l.ctx); updateUser != "" {
		updates["update_user"] = updateUser
	}

	// 调用 model 层更新
	updated, err := store.Update(l.ctx, id, updates)
	if err != nil {
		l.Errorf("更新点位映射失败 | Update point mapping failed, id: %s, updates: %+v, error: %v", id, updates, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "更新点位映射失败")
	}

	// 清除该点位的缓存（本地）
	if updated.PointId.Valid && updated.PointId.String != "" {
		store.RemoveCache(l.ctx, updated.PointId.String)
	}

	// 广播清除缓存（通知其他实例）
	if updated.PointId.Valid && updated.PointId.String != "" {
		if err := l.svcCtx.PushPbBroadcast(l.ctx, ieccaller.IecCaller_ClearPointMappingCache_FullMethodName, &ieccaller.ClearPointMappingCacheReq{
			Keys: []string{updated.PointId.String},
		}); err != nil {
			l.Errorf("broadcast clear point mapping cache failed | 广播清除点位映射缓存失败, pointId: %s, error: %v", updated.PointId.String, err)
		}
	}

	return &ieccaller.UpdatePointMappingRes{
		Mapping: toPbDevicePointMapping(updated),
	}, nil
}
