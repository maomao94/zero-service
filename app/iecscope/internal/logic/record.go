package logic

import (
	"zero-service/app/iecscope/iecscope"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
)

// pointTags 返回点位标签选择列。
func pointTags() []any {
	return []any{
		tsdbx.TBName().As("table_name"),
		goqu.C("tag_point_id").As("point_id"),
		goqu.C("tag_station").As("station_id"),
		goqu.C("tag_link_id").As("link_id"),
		goqu.C("tag_coa").As("coa"),
		goqu.C("tag_ioa").As("ioa"),
		goqu.C("tag_device_id").As("device_id"),
		goqu.C("tag_business_type").As("business_type"),
	}
}

// pointColumns 返回稳定表数据列选择表达式。
func pointColumns(info pointTypeInfo, lastRow, includeBodyRaw bool) []any {
	schema, ok := schemaByStable[info.stable]
	if !ok {
		return nil
	}
	columns := make([]any, 0, len(schema.Columns))
	for _, column := range schema.Columns {
		if column.Name == "body_raw" && !includeBodyRaw {
			continue
		}
		if lastRow {
			columns = append(columns, tsdbx.LastRow(column.Name).As(column.Name))
			continue
		}
		columns = append(columns, goqu.C(column.Name))
	}
	return columns
}

// toPointItem 把标签行转换为点位元数据。
func toPointItem(row tsdbx.Row, info pointTypeInfo) *iecscope.PointItem {
	return &iecscope.PointItem{
		PointId:      pointIDOfRow(row),
		StationId:    tagString(row, "station_id", "tag_station"),
		LinkId:       tagString(row, "link_id", "tag_link_id"),
		PointType:    info.pointType,
		ValueType:    info.valueType,
		Coa:          rowUint32(row, "coa"),
		Ioa:          rowUint32(row, "ioa"),
		DeviceId:     rowString(row, "device_id"),
		DeviceName:   rowString(row, "device_name"),
		BusinessType: rowString(row, "business_type"),
	}
}

// toPointRecord 把一行查询结果转换为点位记录。
func toPointRecord(row tsdbx.Row, info pointTypeInfo, includeBodyRaw bool) *iecscope.PointRecord {
	record := &iecscope.PointRecord{
		Ts:           formatMicroTime(rowTime(row, "ts")),
		PointId:      pointIDOfRow(row),
		StationId:    tagString(row, "station_id", "tag_station"),
		LinkId:       tagString(row, "link_id", "tag_link_id"),
		DeviceId:     rowString(row, "device_id"),
		DeviceName:   rowString(row, "device_name"),
		ValueType:    info.valueType,
		PointType:    info.pointType,
		Asdu:         rowString(row, "asdu"),
		AsduTypeId:   rowInt32(row, "asdu_type_id"),
		BodyTime:     rowString(row, "body_time"),
		Coa:          rowUint32(row, "coa"),
		Ioa:          rowUint32(row, "ioa"),
		BusinessType: rowString(row, "business_type"),
	}
	if info.valueColumn != "" {
		record.Value = rowFloat(row, info.valueColumn)
	}
	if info.hasColumn("qds") {
		record.Qds = rowUint32(row, "qds")
	}
	if info.hasColumn("ov") {
		record.Ov = rowBool(row, "ov")
	}
	if info.hasColumn("bl") {
		record.Bl = rowBool(row, "bl")
	}
	if info.hasColumn("sb") {
		record.Sb = rowBool(row, "sb")
	}
	if info.hasColumn("nt") {
		record.Nt = rowBool(row, "nt")
	}
	switch {
	case info.hasColumn("iv"):
		record.Iv = rowBool(row, "iv")
	case info.hasColumn("is_invalid"):
		record.Iv = rowBool(row, "is_invalid")
	}
	if includeBodyRaw && info.hasColumn("body_raw") {
		record.BodyRaw = rowString(row, "body_raw")
	}
	return record
}

// pointIDOfRow 兼容原始查询的 tag_point_id 与聚合查询的 point_id 别名。
func pointIDOfRow(row tsdbx.Row) string {
	if value := rowString(row, "point_id"); value != "" {
		return value
	}
	return rowString(row, "tag_point_id")
}

// tagString 依次读取别名列与原始标签列。
func tagString(row tsdbx.Row, alias, column string) string {
	if value := rowString(row, alias); value != "" {
		return value
	}
	return rowString(row, column)
}
