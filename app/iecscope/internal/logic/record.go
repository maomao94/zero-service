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

// pointColumnsForLatest 返回查询最新记录的列（使用 LAST_ROW() 函数）。
// 配合 PARTITION BY TBNAME 子句，可一次查询获取多个点位的最新记录。
func pointColumnsForLatest(info pointTypeInfo, includeBodyRaw bool) []any {
	return buildPointColumns(info, true, includeBodyRaw)
}

// pointColumnsForRecords 返回查询历史记录的列（不使用 LAST_ROW()）。
func pointColumnsForRecords(info pointTypeInfo, includeBodyRaw bool) []any {
	return buildPointColumns(info, false, includeBodyRaw)
}

// buildPointColumns 内部实现：生成数据列选择表达式。
func buildPointColumns(info pointTypeInfo, useLastRow, includeBodyRaw bool) []any {
	schema, ok := schemaByStable[info.stable]
	if !ok {
		return nil
	}
	columns := make([]any, 0, len(schema.Columns))
	for _, column := range schema.Columns {
		if column.Name == "body_raw" && !includeBodyRaw {
			continue
		}
		if useLastRow {
			// 生成 LAST_ROW(column) AS column
			// 示例：LAST_ROW(ts) AS ts, LAST_ROW(value) AS value
			columns = append(columns, tsdbx.LastRow(column.Name).As(column.Name))
		} else {
			columns = append(columns, goqu.C(column.Name))
		}
	}
	return columns
}

// pointColumns 兼容旧代码的包装函数，建议使用 pointColumnsForLatest 或 pointColumnsForRecords。
// Deprecated: 使用 pointColumnsForLatest() 或 pointColumnsForRecords() 替代。
func pointColumns(info pointTypeInfo, lastRow, includeBodyRaw bool) []any {
	return buildPointColumns(info, lastRow, includeBodyRaw)
}

// toPointRecord 把一条记录行转换为点位记录。
func toPointRecord(row pointRecordRow, info pointTypeInfo, includeBodyRaw bool) *iecscope.PointRecord {
	record := &iecscope.PointRecord{
		Ts:           formatMicroTime(row.Ts),
		PointId:      row.PointID,
		StationId:    row.StationID,
		LinkId:       row.LinkID,
		DeviceId:     row.DeviceID,
		DeviceName:   valueString(row.DeviceName),
		ValueType:    info.valueType,
		PointType:    info.pointType,
		Asdu:         valueString(row.Asdu),
		AsduTypeId:   valueInt32(row.AsduTypeID),
		Cot:          valueInt32(row.Cot),
		BodyTime:     valueString(row.BodyTime),
		Coa:          valueUint32(row.Coa),
		Ioa:          valueUint32(row.Ioa),
		BusinessType: row.BusinessType,
	}
	if info.valueColumn != "" {
		record.Value = valueFloat(row.value(info.valueColumn))
	}
	if info.hasColumn("qds") {
		record.Qds = valueUint32(row.Qds)
	}
	if info.hasColumn("ov") {
		record.Ov = valueBool(row.Ov)
	}
	if info.hasColumn("bl") {
		record.Bl = valueBool(row.Bl)
	}
	if info.hasColumn("sb") {
		record.Sb = valueBool(row.Sb)
	}
	if info.hasColumn("nt") {
		record.Nt = valueBool(row.Nt)
	}
	switch {
	case info.hasColumn("iv"):
		record.Iv = valueBool(row.Iv)
	case info.hasColumn("is_invalid"):
		record.Iv = valueBool(row.IsInvalid)
	}
	if includeBodyRaw && info.hasColumn("body_raw") {
		record.BodyRaw = valueString(row.BodyRaw)
	}
	return record
}
