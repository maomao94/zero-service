package exporter

import (
	"database/sql"
	"strconv"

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
		return importer.PointLedgerHeaders(), true
	default:
		return nil, false
	}
}

func deviceExportRow(device model.IecDevice) []string {
	return []string{
		device.Station,
		device.DeviceId,
		device.DeviceName,
		device.DeptCode,
	}
}

func pointExportRow(mapping model.IecDevicePointMapping) []string {
	return []string{
		mapping.Station,
		mapping.LinkKey,
		mapping.Host,
		strconv.Itoa(mapping.Port),
		strconv.Itoa(mapping.Coa),
		strconv.Itoa(mapping.Ioa),
		mapping.DeviceId,
		mapping.PointName.String,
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
