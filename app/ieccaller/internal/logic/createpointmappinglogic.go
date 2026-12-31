package logic

import (
	"context"
	"database/sql"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/util"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreatePointMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePointMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePointMappingLogic {
	return &CreatePointMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位映射维护：创建（station + link_key + coa + ioa 唯一，link_id 由 link_key 自动推导）
func (l *CreatePointMappingLogic) CreatePointMapping(in *ieccaller.CreatePointMappingReq) (*ieccaller.CreatePointMappingRes, error) {
	store := l.svcCtx.DevicePointMappingStore

	// 参数验证
	// 验证必填参数
	deptCode := strings.TrimSpace(in.GetDeptCode())
	if err := validateDeptCode(deptCode); err != nil {
		return nil, err
	}
	station := strings.TrimSpace(in.GetStation())
	linkKey := strings.TrimSpace(in.GetLinkKey())
	coa := in.GetCoa()
	ioa := in.GetIoa()

	if station == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "station 不能为空")
	}
	if err := util.ValidateTopicSegment("station", station, util.StationMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	if linkKey == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "linkKey 不能为空")
	}
	if coa < 1 || coa > 65535 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "coa 超出范围 [1, 65535]")
	}
	if ioa < 0 || ioa > 0xFFFFFF {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "ioa 超出范围 [0, 16777215]")
	}

	// 处理 device_id：为空时自动设置为 __unassigned__，支持显式传入 __unassigned__
	deviceID := strings.TrimSpace(in.GetDeviceId())
	if deviceID == "" {
		deviceID = util.Unassigned
	}
	if err := util.ValidateTopicSegment("deviceId", deviceID, util.DeviceIDMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}

	// 处理 business_type：为空时自动设置为 __unassigned__
	businessType := strings.TrimSpace(in.GetBusinessType())
	if businessType == "" {
		businessType = util.Unassigned
	}
	if err := validateBusinessTypeForPointMapping(l.ctx, l.svcCtx, businessType); err != nil {
		return nil, err
	}

	// 点位类型为必填项，仅接受监视方向类型。
	pointType := int(in.GetPointType())
	if !asdutype.IsMonitoring(asdutype.DataType(pointType)) {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointType 必须为监视方向点位类型（1~12）")
	}

	// 验证设备是否属于对应场站（禁止跨站绑定）
	if deviceID != util.Unassigned {
		devices, err := l.svcCtx.IecDeviceStore.FindByStationDeviceIDs(l.ctx, station, []string{deviceID})
		if err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备失败")
		}
		if _, exists := devices[deviceID]; !exists {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
				"设备 "+deviceID+" 在场站 "+station+" 中不存在，不允许跨站绑定设备")
		}
	}

	// 创建人/更新人取自调用上下文（用户或开放平台应用），不接受客户端伪造。
	operator := currentOperator(l.ctx)

	// 链路必须先配置存在，点位映射只关联链路；host/port 由链路表统一维护。
	linkID := util.LinkIDFromKey(linkKey)
	link, err := l.svcCtx.IecLinkStore.FindByLinkID(l.ctx, linkID)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_PARAM_INVALID, err, "链路不存在，请先配置链路")
	}
	if link.Station != station {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"链路 "+linkKey+" 不属于场站 "+station+"（当前场站 "+link.Station+"）")
	}

	// 构造点位映射对象
	mapping := &model.IecDevicePointMapping{
		CreateUser:   operator,
		UpdateUser:   operator,
		Station:      station,
		LinkKey:      linkKey,
		LinkId:       linkID,
		Coa:          int(coa),
		Ioa:          int(ioa),
		DeviceId:     deviceID,
		BusinessType: businessType,
		PointType:    pointType,
		PointName:    model.NullableString(strings.TrimSpace(in.GetPointName())),
		EnablePush:   int(in.GetEnablePush()), // 直接使用用户传入的值，前端必传
		Description:  sql.NullString{String: strings.TrimSpace(in.GetDescription()), Valid: in.GetDescription() != ""},
		Ext1:         sql.NullString{String: strings.TrimSpace(in.GetExt1()), Valid: in.GetExt1() != ""},
		Ext2:         sql.NullString{String: strings.TrimSpace(in.GetExt2()), Valid: in.GetExt2() != ""},
		Ext3:         sql.NullString{String: strings.TrimSpace(in.GetExt3()), Valid: in.GetExt3() != ""},
		Ext4:         sql.NullString{String: strings.TrimSpace(in.GetExt4()), Valid: in.GetExt4() != ""},
		Ext5:         sql.NullString{String: strings.TrimSpace(in.GetExt5()), Valid: in.GetExt5() != ""},
		DeptCode:     deptCode,
	}

	// 调用 model 层创建
	created, err := store.Create(l.ctx, mapping)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "创建点位映射失败，(station, link_id, coa, ioa) 可能已存在")
	}

	// 清除该点位的缓存（本地）
	if created.PointId != "" {
		store.RemoveCache(l.ctx, created.PointId)
	}

	// 广播清除缓存（通知其他实例）
	if created.PointId != "" {
		if err := l.svcCtx.PushPbBroadcast(l.ctx, ieccaller.IecCaller_ClearPointMappingCache_FullMethodName, &ieccaller.ClearPointMappingCacheReq{
			Keys: []string{created.PointId},
		}); err != nil {
			l.Errorf("broadcast clear point mapping cache failed | 广播清除点位映射缓存失败, pointId: %s, error: %v", created.PointId, err)
		}
	}

	return &ieccaller.CreatePointMappingRes{
		Mapping: toPbDevicePointMapping(created),
	}, nil
}
