// Package tsdbx 提供业务统一的 TDengine 写入与只读查询入口。
//
// 写入侧按「超表 + 子表」分组合并多行 INSERT、按行数与 SQL 字节数切分、
// 同子表串行执行，避免逐条 INSERT 带来的 SQL 解析与网络往返开销。
// 查询侧只支持 TDengine：用 goqu 组织标准 SQL，TBNAME、_wstart、LAST_ROW、
// INTERVAL、PARTITION BY 等专有语法通过本包的表达式与后缀拼接。
package tsdbx

import (
	"context"
	"fmt"
	"strings"

	"zero-service/common/dbx"
)

// Type 时序库类型。
type Type string

const (
	// TypeTDengine TDengine（taosAdapter WebSocket 协议）。
	TypeTDengine Type = "tdengine"
)

// ColumnKind 列值类型，决定 SQL 字面量的渲染方式。
type ColumnKind string

const (
	// KindTimestamp 时间戳列，值支持 time.Time、字符串或毫秒/纳秒整数。
	KindTimestamp ColumnKind = "timestamp"
	// KindInt 整型列，渲染为整数字面量。
	KindInt ColumnKind = "int"
	// KindFloat 浮点列，渲染为浮点字面量。
	KindFloat ColumnKind = "float"
	// KindBool 布尔列，渲染为 true/false。
	KindBool ColumnKind = "bool"
	// KindString 字符串列。
	KindString ColumnKind = "string"
)

// Column 列或标签定义。
type Column struct {
	Name string
	Kind ColumnKind
	// Comment 业务含义说明，用于 SQL 管理器与文档展示，不参与 SQL 渲染。
	Comment string
}

// Schema 超表（stable）结构定义，Database 由 Config.DBName 提供。
type Schema struct {
	// Stable 超表名。
	Stable string
	// Comment 超表业务说明，例如「短浮点测量值」。
	Comment string
	// ValueColumn 主值列名；无主值列的兜底表为空。
	ValueColumn string
	// Columns 普通列，顺序即 INSERT 的列顺序，首列必须是时间戳列。
	Columns []Column
	// Tags 标签列，顺序即 TAGS 的取值顺序。
	Tags []Column
}

// Point 一条待写入记录，Tags/Values 的长度和顺序必须与目标超表的 Schema 一致。
type Point struct {
	// Stable 目标超表名；只注册一张超表时可省略，多张超表时必须指定。
	Stable string
	// Table 子表名（不含库名），由业务按标签生成。
	Table string
	// Tags 标签值，与 Schema.Tags 一一对应。
	Tags []any
	// Values 列值，与 Schema.Columns 一一对应（首列为时间戳）。
	Values []any
}

// Writer 时序库批量写入器，实现必须保证同一子表内的写入顺序。
type Writer interface {
	// Write 批量写入，返回成功写入的行数；中途失败时返回已写入行数与错误。
	Write(ctx context.Context, points []Point) (int, error)
	// Close 释放底层连接。
	Close() error
}

// Config 时序库通用配置，Type 选择具体实现。
type Config struct {
	// Type 时序库类型，目前支持 tdengine。
	Type string `json:",default=tdengine,options=tdengine"`
	// TaosConf 连接配置平铺到当前层级，Type=tdengine 时 DataSource 必填。
	dbx.TaosConf
	// DBName 业务库名。
	DBName string `json:",default=default"`
	// TraceSQL 是否打印 TDengine SQL 日志（语句、参数、耗时），默认 false。
	// 仅建议测试/排查环境开启，避免高频查询产生大量日志。
	TraceSQL bool `json:",optional,default=false"`
	// MaxRowsPerStmt 单条 INSERT 的最大行数，默认 800。
	MaxRowsPerStmt int `json:",default=800"`
	// MaxSQLBytes 单条 INSERT 的最大字节数，默认 1MB，需不超过服务端 maxSQLLength。
	MaxSQLBytes int `json:",default=1048576"`
	// WriteConcurrency 跨子表并发写入度，默认 8；同一子表内部始终串行以保序。
	WriteConcurrency int `json:",default=8"`
}

// New 按配置创建时序库写入器。至少注册一张超表；注册多张时由 Point.Stable 选择。
func New(cfg Config, schemas ...Schema) (Writer, error) {
	if len(schemas) == 0 {
		return nil, fmt.Errorf("tsdb: at least one schema is required")
	}
	byStable := make(map[string]Schema, len(schemas))
	for _, schema := range schemas {
		if err := schema.validate(); err != nil {
			return nil, err
		}
		if _, ok := byStable[schema.Stable]; ok {
			return nil, fmt.Errorf("tsdb schema: duplicate stable %q", schema.Stable)
		}
		byStable[schema.Stable] = schema
	}

	if cfg.Type == "" {
		cfg.Type = string(TypeTDengine)
	}
	if cfg.DBName == "" {
		cfg.DBName = "default"
	}
	if cfg.MaxRowsPerStmt <= 0 {
		cfg.MaxRowsPerStmt = 800
	}
	if cfg.MaxSQLBytes <= 0 {
		cfg.MaxSQLBytes = 1048576
	}
	if cfg.WriteConcurrency <= 0 {
		cfg.WriteConcurrency = 8
	}

	switch Type(strings.ToLower(cfg.Type)) {
	case TypeTDengine:
		return newTDengine(cfg, byStable)
	default:
		return nil, fmt.Errorf("unsupported tsdb type %q", cfg.Type)
	}
}

// newTDengine 创建 TDengine 批量写入器。
func newTDengine(cfg Config, schemas map[string]Schema) (Writer, error) {
	if _, err := dbx.ParseTaosDSN(cfg.DataSource); err != nil {
		return nil, fmt.Errorf("invalid tdengine data source: %w", err)
	}

	return newTDengineWriter(cfg, schemas, dbx.NewTaosWithConf(cfg.TaosConf)), nil
}

func (s Schema) validate() error {
	if strings.TrimSpace(s.Stable) == "" {
		return fmt.Errorf("tsdb schema: stable name is required")
	}
	if len(s.Columns) == 0 {
		return fmt.Errorf("tsdb schema %q: at least one column is required", s.Stable)
	}
	if s.Columns[0].Kind != KindTimestamp {
		return fmt.Errorf("tsdb schema %q: first column %q must be timestamp", s.Stable, s.Columns[0].Name)
	}
	return nil
}
