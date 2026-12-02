package tsdbx

import (
	"context"
	"fmt"
	"strings"
)

// AggFunc 窗口聚合函数，取值需为时序库支持的标准聚合函数。
type AggFunc string

const (
	AggAvg   AggFunc = "avg"
	AggMax   AggFunc = "max"
	AggMin   AggFunc = "min"
	AggFirst AggFunc = "first"
	AggLast  AggFunc = "last"
	AggSum   AggFunc = "sum"
	AggCount AggFunc = "count"
)

// Reader 时序库查询器，实现必须保证只读，不修改数据。
type Reader interface {
	// Query 按条件查询单张表，返回列名到值的映射，顺序与排序条件一致。
	Query(ctx context.Context, q Query) ([]Row, error)
	// Close 释放底层连接。
	Close() error
}

// Filter 等值过滤条件，用于按标签裁剪子表。
type Filter struct {
	// Column 列名，必须是合法的 SQL 标识符。
	Column string
	// Value 等值比较的值，支持字符串、整数、布尔。
	Value any
}

// Query 单表查询条件。
type Query struct {
	// Table 目标表名（不含库名）。传超表名时配合 Filters 按标签裁剪子表，
	// 避免点位子表不存在时直接报错。
	Table string
	// Filters 等值过滤条件，多个条件之间是 AND。
	Filters []Filter
	// Start 起始时间，Unix 微秒，包含；0 表示不限制。
	Start int64
	// End 结束时间，Unix 微秒，包含；0 表示到当前时间。
	End int64
	// Limit 最大返回行数，<=0 时由实现取默认值。
	Limit int
	// Desc 是否按时间倒序。
	Desc bool
	// Agg 聚合配置，为空时返回原始行。
	Agg *Aggregate
}

// Aggregate 窗口降采样配置。
type Aggregate struct {
	// Interval 窗口宽度，Unix 微秒，必须大于 0。
	Interval int64
	// Func 聚合函数。
	Func AggFunc
	// ValueColumn 被聚合的数值列。
	ValueColumn string
}

// AggValueColumn 聚合查询结果中值列的列名。
// 不能直接用 value：VALUE 是 TDengine 保留字，作为别名会触发语法错误。
const AggValueColumn = "agg_value"

// Row 一行查询结果，键为列名，值为驱动返回的原始类型。
type Row map[string]any

// NewReader 按配置创建时序库查询器。
func NewReader(cfg Config) (Reader, error) {
	if cfg.Type == "" {
		cfg.Type = string(TypeTDengine)
	}
	if cfg.DBName == "" {
		cfg.DBName = "default"
	}

	switch Type(strings.ToLower(cfg.Type)) {
	case TypeTDengine:
		return newTDengineReader(cfg)
	default:
		return nil, fmt.Errorf("unsupported tsdb type %q", cfg.Type)
	}
}
