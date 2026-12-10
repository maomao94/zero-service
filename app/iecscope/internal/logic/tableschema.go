package logic

import (
	"strings"

	"zero-service/common/iec104/rawpoint"
	"zero-service/common/tsdbx"

	"zero-service/app/iecscope/iecscope"
)

// tableSummaryOf 生成超表摘要，目录与详情共用同一份口径。
func tableSummaryOf(schema tsdbx.Schema) *iecscope.TableSummary {
	return &iecscope.TableSummary{
		Stable:      schema.Stable,
		Comment:     schema.Comment,
		ValueColumn: schema.ValueColumn,
		ColumnCount: int32(len(schema.Columns)),
		TagCount:    int32(len(schema.Tags)),
	}
}

// tableColumnOf 把写入侧列定义转换为契约列定义。
func tableColumnOf(column tsdbx.Column, valueColumn string) *iecscope.TableColumn {
	return &iecscope.TableColumn{
		Name:     column.Name,
		Kind:     string(column.Kind),
		TypeName: typeNameOfKind(column.Kind),
		Comment:  column.Comment,
		IsValue:  valueColumn != "" && column.Name == valueColumn,
	}
}

// tableColumnsOf 批量转换列定义，并标记主值列。
func tableColumnsOf(columns []tsdbx.Column, valueColumn string) []*iecscope.TableColumn {
	items := make([]*iecscope.TableColumn, 0, len(columns))
	for _, column := range columns {
		items = append(items, tableColumnOf(column, valueColumn))
	}
	return items
}

// typeNameOfKind 把逻辑类型映射为 TDengine 类型名，供前端展示。
// 这里不区分位宽（INT/SMALLINT/TINYINT），精确类型以 DescribeTable 返回的 DDL 为准。
func typeNameOfKind(kind tsdbx.ColumnKind) string {
	switch kind {
	case tsdbx.KindTimestamp:
		return "TIMESTAMP"
	case tsdbx.KindInt:
		return "INT"
	case tsdbx.KindFloat:
		return "FLOAT"
	case tsdbx.KindBool:
		return "BOOL"
	case tsdbx.KindString:
		return "VARCHAR"
	default:
		return "UNKNOWN"
	}
}

// schemaMatchKeyword 判断超表是否命中关键字：表名、注释、列名、标签名与列注释。
func schemaMatchKeyword(schema tsdbx.Schema, keyword string) bool {
	keyword = strings.ToLower(keyword)
	if strings.Contains(strings.ToLower(schema.Stable), keyword) ||
		strings.Contains(strings.ToLower(schema.Comment), keyword) {
		return true
	}
	return columnMatchKeyword(schema.Columns, keyword) || columnMatchKeyword(schema.Tags, keyword)
}

// columnMatchKeyword 判断列/标签是否命中关键字。
func columnMatchKeyword(columns []tsdbx.Column, keyword string) bool {
	for _, column := range columns {
		if strings.Contains(strings.ToLower(column.Name), keyword) ||
			strings.Contains(strings.ToLower(column.Comment), keyword) {
			return true
		}
	}
	return false
}

// findSchema 按超表名查找结构定义，未知名称返回参数错误。
func findSchema(stable string) (tsdbx.Schema, error) {
	schema, ok := rawpoint.SchemaOf(stable)
	if !ok {
		return tsdbx.Schema{}, paramInvalid("未知超表 %s", stable)
	}
	return schema, nil
}
