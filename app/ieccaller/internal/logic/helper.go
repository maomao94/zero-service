package logic

import (
	"errors"
	"strconv"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/common/carbonx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

// resolvePointID 优先使用显式 pointId；未提供时由 linkId 或 host/port 计算。
// 查询和清缓存共用同一规则，避免两处生成的 key 不一致。
func resolvePointID(pointID, linkID, host string, port, coa, ioa int64) (string, error) {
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
		if host == "" || port <= 0 || port > 65535 {
			return "", errors.New("linkId 或 host/port 必填")
		}
		linkID = util.LinkID(host, int(port))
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
	id, _ := strconv.ParseInt(m.Id, 10, 64)
	return &ieccaller.PbDevicePointMapping{
		Id:           id,
		CreateTime:   carbonx.FormatDateTimeMicro(m.CreateTime),
		UpdateTime:   carbonx.FormatDateTimeMicro(m.UpdateTime),
		CreateUser:   m.CreateUser,
		UpdateUser:   m.UpdateUser,
		DeptCode:     m.DeptCode,
		Station:      m.Station,
		LinkId:       m.LinkId,
		Host:         m.Host,
		Port:         int64(m.Port),
		PointId:      m.PointId.String,
		Coa:          int64(m.Coa),
		Ioa:          int64(m.Ioa),
		DeviceId:     m.DeviceId,
		DeviceName:   m.DeviceName,
		BusinessType: m.BusinessType,
		EnablePush:   int32(m.EnablePush),
		Description:  m.Description.String,
		Ext1:         m.Ext1.String,
		Ext2:         m.Ext2.String,
		Ext3:         m.Ext3.String,
		Ext4:         m.Ext4.String,
		Ext5:         m.Ext5.String,
	}
}
