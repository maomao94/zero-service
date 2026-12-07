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
	if store == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "point mapping store is not initialized")
	}

	// 参数验证
	id := strings.TrimSpace(in.GetId())
	if id == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}

	// 验证 device_id 不能是保留值
	deviceID := strings.TrimSpace(in.GetDeviceId())
	if deviceID == util.Unassigned {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "deviceId 不能使用保留值 %s", util.Unassigned)
	}

	// 构造更新字段 map（只包含非空字段）
	updates := make(map[string]interface{})
	
	if deviceID != "" {
		updates["device_id"] = deviceID
	}
	if businessType := strings.TrimSpace(in.GetBusinessType()); businessType != "" {
		updates["business_type"] = businessType
	}
	if in.EnablePush != nil {
		updates["enable_push"] = int(in.GetEnablePush())
	}
	if description := strings.TrimSpace(in.GetDescription()); description != "" {
		updates["description"] = description
	}
	if ext1 := strings.TrimSpace(in.GetExt1()); ext1 != "" {
		updates["ext1"] = ext1
	}
	if ext2 := strings.TrimSpace(in.GetExt2()); ext2 != "" {
		updates["ext2"] = ext2
	}
	if ext3 := strings.TrimSpace(in.GetExt3()); ext3 != "" {
		updates["ext3"] = ext3
	}
	if ext4 := strings.TrimSpace(in.GetExt4()); ext4 != "" {
		updates["ext4"] = ext4
	}
	if ext5 := strings.TrimSpace(in.GetExt5()); ext5 != "" {
		updates["ext5"] = ext5
	}
	if updateUser := strings.TrimSpace(in.GetUpdateUser()); updateUser != "" {
		updates["update_user"] = updateUser
	}

	// 调用 model 层更新
	updated, err := store.Update(l.ctx, id, updates)
	if err != nil {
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
