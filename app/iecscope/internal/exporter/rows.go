package exporter

import (
	"database/sql"
	"strconv"
	"strings"

	"zero-service/app/iecscope/internal/importer"
	"zero-service/common/iec104/dictionary"
	"zero-service/model"
)

// maxXLSXDataRows Excel 工作表最大数据行数（扣除表头行后的上限）。
const maxXLSXDataRows = 1048575

func exportHeaders(ledgerType string) ([]string, bool) {
	switch ledgerType {
	case model.ImportLedgerTypeDevice:
		return importer.DeviceLedgerHeaders(), true
	case model.ImportLedgerTypePoint:
		return pointExportHeaders(), true
	default:
		return nil, false
	}
}

// pointExportHeaders 点表台账导出列：在导入列基础上增加设备名称、设备类型展示列。
func pointExportHeaders() []string {
	return []string{
		"场站",
		"链路业务键",
		"COA",
		"IOA",
		"点位名称",
		"设备ID",
		"设备名称",
		"设备类型",
		"业务类型编码",
		"点位类型",
		"允许推送",
		"备注",
		"扩展1",
		"扩展2",
		"扩展3",
		"扩展4",
		"扩展5",
		"机构编码",
	}
}

func deviceExportRow(device model.IecDevice) []string {
	return []string{
		device.Station,
		device.DeviceId,
		device.DeviceName,
		device.DeviceType,
		device.DeptCode,
	}
}

func pointExportRow(mapping model.IecDevicePointMapping) []string {
	return []string{
		mapping.Station,
		mapping.LinkKey,
		strconv.Itoa(mapping.Coa),
		strconv.Itoa(mapping.Ioa),
		mapping.PointName.String,
		mapping.DeviceId,
		deviceNameForExport(mapping),
		deviceTypeForExport(mapping),
		mapping.BusinessType,
		pointTypeExportText(mapping.PointType),
		enablePushExportText(mapping.EnablePush),
		nullableText(mapping.Description),
		nullableText(mapping.Ext1),
		nullableText(mapping.Ext2),
		nullableText(mapping.Ext3),
		nullableText(mapping.Ext4),
		nullableText(mapping.Ext5),
		mapping.DeptCode,
	}
}

func deviceNameForExport(mapping model.IecDevicePointMapping) string {
	if !mapping.HasDeviceConfigured() || mapping.Device == nil {
		return ""
	}
	return strings.TrimSpace(mapping.Device.DeviceName)
}

func deviceTypeForExport(mapping model.IecDevicePointMapping) string {
	if !mapping.HasDeviceConfigured() || mapping.Device == nil {
		return ""
	}
	return strings.TrimSpace(mapping.Device.DeviceType)
}

func nullableText(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func enablePushExportText(value int) string {
	if value == 1 {
		return "是"
	}
	return "否"
}

// pointTypeExportText 导出导入模板可识别的点位类型中文名称；0 或非台账枚举值留空。
func pointTypeExportText(pointType int) string {
	if pointType < 1 || pointType > 12 {
		return ""
	}
	return dictionary.PointTypeNameZh(pointType)
}
