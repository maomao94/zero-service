package logic

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/authctx"
	"zero-service/common/carbonx"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// validateDeptCode 校验设备和点位共用的机构编码，调用前先去除首尾空白。
func validateDeptCode(code string) error {
	if code == "" {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "deptCode 机构编码不能为空")
	}
	if !utf8.ValidString(code) || utf8.RuneCountInString(code) > 64 {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "deptCode 机构编码必须为合法 UTF-8 文本且不超过 64 个字符")
	}
	return nil
}

// validateBusinessTypeForPointMapping 校验点位映射使用的业务类型编码。
// 留空或 __unassigned__ 表示未分配，允许直接通过；其余编码必须格式合法、
// 已在业务类型字典中配置且处于启用状态。
func validateBusinessTypeForPointMapping(ctx context.Context, svcCtx *svc.ServiceContext, businessType string) error {
	businessType = strings.TrimSpace(businessType)
	if businessType == "" || businessType == util.Unassigned {
		return nil
	}
	if err := util.ValidateTopicSegment("businessType", businessType, util.BusinessTypeMaxBytes); err != nil {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	bt, err := svcCtx.BusinessTypeStore.GetByCode(ctx, businessType)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "业务类型 %s 不存在", businessType)
		}
		return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询业务类型失败")
	}
	if bt.Enabled != 1 {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"业务类型 %s 已停用，请先启用后再绑定", businessType)
	}
	return nil
}

// currentOperator 返回关系库写操作（增/改/删）审计使用的操作者标识。
//
// 用户 Token 与设备 Token 都把身份写在 user-id；开放平台经 opengtw/openapi
// 调用时没有用户身份，只有 Basic 鉴权后的 app-id。两者都取不到时返回空串，
// 保留数据库原值，避免把无关请求写成匿名操作。
func currentOperator(ctx context.Context) string {
	if userID := strings.TrimSpace(authctx.GetUserId(ctx)); userID != "" {
		return userID
	}
	return strings.TrimSpace(authctx.GetAppID(ctx))
}

// resolvePointID 优先使用显式 pointId；未提供时由 linkId + coa/ioa 计算。
// link_id 由 link_key 派生，不再支持由 host/port 兜底计算。
// 查询和清缓存共用同一规则，避免两处生成的 key 不一致。
func resolvePointID(pointID, linkID string, coa, ioa int64) (string, error) {
	if pointID != "" {
		if !util.ValidPointID(pointID) {
			return "", errors.New("pointId 格式不合法")
		}
		return pointID, nil
	}
	if coa < 0 || ioa < 0 {
		return "", errors.New("coa 与 ioa 不能为负数")
	}
	if linkID == "" {
		return "", errors.New("linkId 必填（link_id 由 link_key 派生，不再支持 host/port 计算）")
	}
	if !util.ValidLinkID(linkID) {
		return "", errors.New("linkId 格式不合法")
	}
	id := util.PointID(linkID, uint32(coa), ioa)
	if !util.ValidPointID(id) {
		return "", errors.New("pointId 计算失败")
	}
	return id, nil
}

func toPbDevicePointMapping(m *model.IecDevicePointMapping) *ieccaller.PbDevicePointMapping {
	if m == nil {
		return nil
	}
	pm := m.ToPointMapping()
	return &ieccaller.PbDevicePointMapping{
		Id:           m.Id,
		CreateTime:   carbonx.FormatDateTimeMicro(m.CreateTime),
		UpdateTime:   carbonx.FormatDateTimeMicro(m.UpdateTime),
		CreateUser:   m.CreateUser,
		UpdateUser:   m.UpdateUser,
		DeptCode:     m.DeptCode,
		Station:      m.Station,
		LinkId:       m.LinkId,
		PointId:      m.PointId,
		Coa:          int64(m.Coa),
		Ioa:          int64(m.Ioa),
		DeviceId:     pm.DeviceId,
		DeviceName:   pm.DeviceName,
		PointName:    pm.PointName,
		BusinessType: pm.BusinessType,
		PointType:    int32(m.PointType),
		EnablePush:   int32(m.EnablePush),
		Description:  m.Description.String,
		Ext1:         m.Ext1.String,
		Ext2:         m.Ext2.String,
		Ext3:         m.Ext3.String,
		Ext4:         m.Ext4.String,
		Ext5:         m.Ext5.String,
		BindingHash:  m.BindingHash,
	}
}

// toPbDevice 把设备实体转换为协议对象。
func toPbDevice(d *model.IecDevice, pointCount int64) *ieccaller.PbDevice {
	if d == nil {
		return nil
	}
	return &ieccaller.PbDevice{
		Id:         d.Id,
		CreateTime: carbonx.FormatDateTimeMicro(d.CreateTime),
		UpdateTime: carbonx.FormatDateTimeMicro(d.UpdateTime),
		CreateUser: d.CreateUser,
		UpdateUser: d.UpdateUser,
		DeptCode:   d.DeptCode,
		Station:    d.Station,
		DeviceId:   d.DeviceId,
		DeviceName: d.DeviceName,
		DeviceType: d.DeviceType,
		PointCount: pointCount,
	}
}

// clearDeviceMappingCache 清除设备下所有点位的映射缓存。
// 设备名称变化后，推送链路需要立即读到新名称，失败只记录日志不阻断维护操作。
func clearDeviceMappingCache(ctx context.Context, svcCtx *svc.ServiceContext, device *model.IecDevice) {
	if device == nil {
		return
	}
	if _, err := svcCtx.DevicePointMappingStore.RemoveCacheByDevice(ctx, device.Station, device.DeviceId); err != nil {
		logx.WithContext(ctx).Errorf("clear device mapping cache failed | 清理设备点位缓存失败, error: %v, station: %s, deviceId: %s", err, device.Station, device.DeviceId)
	}
}
