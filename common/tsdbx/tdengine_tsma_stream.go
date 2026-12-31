package tsdbx

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/doug-martin/goqu/v9"
)

// TsmaInfo 物化聚合（TSMA）定义元数据（information_schema.ins_tsmas）。
//
// TDengine 当前版本系统表实际名为 ins_tsmas（复数），文档中部分示例写作 ins_tsma。
type TsmaInfo struct {
	// TsmaName TSMA 名称。
	TsmaName string
	// DBName 所属数据库名。
	DBName string
	// TableName 定义 TSMA 的源表名（超级表或递归 TSMA 的基 TSMA）。
	TableName string
	// TargetDB 预聚合结果所在数据库。
	TargetDB string
	// TargetStable 预聚合结果隐藏超表名。
	TargetStable string
	// StreamName 后台计算关联的流名称。
	StreamName string
	// CreateTime 创建时间。
	CreateTime time.Time
	// Interval 聚合窗口定义。
	Interval string
	// CreateSQL 创建 SQL 原文。
	CreateSQL string
	// FuncList 聚合函数列表原文。
	FuncList string
}

// StreamInfo 流式计算定义与运行状态（information_schema.ins_streams）。
type StreamInfo struct {
	// StreamName 流名称。
	StreamName string
	// DBName 所属数据库名。
	DBName string
	// CreateTime 创建时间。
	CreateTime time.Time
	// StreamID 流 ID（系统表以字符串返回）。
	StreamID string
	// SQL 创建流 SQL 原文。
	SQL string
	// Status 当前状态，例如 Running / Stopped。
	Status string
	// SnodeLeader SNode Leader ID。
	SnodeLeader int32
	// SnodeReplica SNode 副本数。
	SnodeReplica int32
	// Message 最近状态/错误信息。
	Message string
	// ExternalSources 外部数据源数量。
	ExternalSources int32
	// RealtimeLagMs 实时处理延迟（毫秒）。
	RealtimeLagMs int64
	// InputRowsPerSec1m 近 1 分钟输入行速率（行/秒）。
	InputRowsPerSec1m float64
	// OutputRowsPerSec1m 近 1 分钟输出行速率（行/秒）。
	OutputRowsPerSec1m float64
	// RunnerResultLatencyAvg1mMs 近 1 分钟结果输出平均延迟（毫秒）。
	RunnerResultLatencyAvg1mMs float64
	// HistoryProgressPct 历史数据处理进度百分比（0~100）。
	HistoryProgressPct int32
	// Timezone 流计算时区。
	Timezone string
	// FirstDayOfWeek 每周第一天（1~7）。
	FirstDayOfWeek int32
}

// tsmaRow ins_tsmas 扫描行；全部用 any 承接，避免系统表 NULL 列扫描失败。
type tsmaRow struct {
	TsmaName     any `db:"tsma_name"`
	DBName       any `db:"db_name"`
	TableName    any `db:"table_name"`
	TargetDB     any `db:"target_db"`
	TargetStable any `db:"target_stb"`
	StreamName   any `db:"stream_name"`
	CreateTime   any `db:"create_time"`
	Interval     any `db:"interval"`
	CreateSQL    any `db:"create_sql"`
	FuncList     any `db:"func_list"`
}

// streamRow ins_streams 扫描行；全部用 any 承接，避免系统表 NULL 列扫描失败。
type streamRow struct {
	StreamName                 any `db:"stream_name"`
	DBName                     any `db:"db_name"`
	CreateTime                 any `db:"create_time"`
	StreamID                   any `db:"stream_id"`
	SQL                        any `db:"sql"`
	Status                     any `db:"status"`
	SnodeLeader                any `db:"snodeLeader"`
	SnodeReplica               any `db:"snodeReplica"`
	Message                    any `db:"message"`
	ExternalSources            any `db:"external_sources"`
	RealtimeLagMs              any `db:"realtime_lag_ms"`
	InputRowsPerSec1m          any `db:"input_rows_per_sec_1m"`
	OutputRowsPerSec1m         any `db:"output_rows_per_sec_1m"`
	RunnerResultLatencyAvg1mMs any `db:"runner_result_latency_avg_1m_ms"`
	HistoryProgressPct         any `db:"history_progress_pct"`
	Timezone                   any `db:"timezone"`
	FirstDayOfWeek             any `db:"first_day_of_week"`
}

// tsmaQuery 构造当前库 TSMA 元数据基础查询，按 tsma_name 升序。
func (d *DB) tsmaQuery() *goqu.SelectDataset {
	return d.SelectFrom("information_schema.ins_tsmas").
		Select(
			goqu.C("tsma_name"),
			goqu.C("db_name"),
			goqu.C("table_name"),
			goqu.C("target_db"),
			goqu.C("target_stb"),
			goqu.C("stream_name"),
			goqu.C("create_time"),
			goqu.C("interval"),
			goqu.C("create_sql"),
			goqu.C("func_list"),
		).
		Where(goqu.C("db_name").Eq(d.dbName)).
		Order(goqu.C("tsma_name").Asc())
}

// streamQuery 构造当前库流元数据基础查询，按 stream_name 升序。
func (d *DB) streamQuery() *goqu.SelectDataset {
	return d.SelectFrom("information_schema.ins_streams").
		Select(
			goqu.C("stream_name"),
			goqu.C("db_name"),
			goqu.C("create_time"),
			goqu.C("stream_id"),
			goqu.C("sql"),
			goqu.C("status"),
			goqu.C("snodeLeader"),
			goqu.C("snodeReplica"),
			goqu.C("message"),
			goqu.C("external_sources"),
			goqu.C("realtime_lag_ms"),
			goqu.C("input_rows_per_sec_1m"),
			goqu.C("output_rows_per_sec_1m"),
			goqu.C("runner_result_latency_avg_1m_ms"),
			goqu.C("history_progress_pct"),
			goqu.C("timezone"),
			goqu.C("first_day_of_week"),
		).
		Where(goqu.C("db_name").Eq(d.dbName)).
		Order(goqu.C("stream_name").Asc())
}

// ListTsmas 读取当前库全部 TSMA 定义元数据，按 tsma_name 升序。
func (d *DB) ListTsmas(ctx context.Context) ([]TsmaInfo, error) {
	return d.queryTsmas(ctx, d.tsmaQuery())
}

// TsmasPage 按 tsma_name 升序分页读取当前库 TSMA 定义元数据。
// offset 从 0 开始，limit 必须大于 0。
func (d *DB) TsmasPage(ctx context.Context, offset, limit int) ([]TsmaInfo, error) {
	if offset < 0 || limit <= 0 {
		return nil, fmt.Errorf("tsdbx tsma page: invalid offset=%d limit=%d", offset, limit)
	}
	query := d.tsmaQuery().Limit(uint(limit))
	if offset > 0 {
		query = query.Offset(uint(offset))
	}
	return d.queryTsmas(ctx, query)
}

func (d *DB) queryTsmas(ctx context.Context, query *goqu.SelectDataset) ([]TsmaInfo, error) {
	var rows []tsmaRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx tsma list: %w", err)
	}
	items := make([]TsmaInfo, 0, len(rows))
	for _, row := range rows {
		items = append(items, TsmaInfo{
			TsmaName:     anyString(row.TsmaName),
			DBName:       anyString(row.DBName),
			TableName:    anyString(row.TableName),
			TargetDB:     anyString(row.TargetDB),
			TargetStable: anyString(row.TargetStable),
			StreamName:   anyString(row.StreamName),
			CreateTime:   anyTime(row.CreateTime),
			Interval:     anyString(row.Interval),
			CreateSQL:    anyString(row.CreateSQL),
			FuncList:     anyString(row.FuncList),
		})
	}
	return items, nil
}

// ListStreams 读取当前库全部流式计算定义与运行状态，按 stream_name 升序。
func (d *DB) ListStreams(ctx context.Context) ([]StreamInfo, error) {
	return d.queryStreams(ctx, d.streamQuery())
}

// StreamsPage 按 stream_name 升序分页读取当前库流式计算元数据。
// offset 从 0 开始，limit 必须大于 0。
func (d *DB) StreamsPage(ctx context.Context, offset, limit int) ([]StreamInfo, error) {
	if offset < 0 || limit <= 0 {
		return nil, fmt.Errorf("tsdbx stream page: invalid offset=%d limit=%d", offset, limit)
	}
	query := d.streamQuery().Limit(uint(limit))
	if offset > 0 {
		query = query.Offset(uint(offset))
	}
	return d.queryStreams(ctx, query)
}

func (d *DB) queryStreams(ctx context.Context, query *goqu.SelectDataset) ([]StreamInfo, error) {
	var rows []streamRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx stream list: %w", err)
	}
	items := make([]StreamInfo, 0, len(rows))
	for _, row := range rows {
		items = append(items, StreamInfo{
			StreamName:                 anyString(row.StreamName),
			DBName:                     anyString(row.DBName),
			CreateTime:                 anyTime(row.CreateTime),
			StreamID:                   anyString(row.StreamID),
			SQL:                        anyString(row.SQL),
			Status:                     anyString(row.Status),
			SnodeLeader:                anyInt32(row.SnodeLeader),
			SnodeReplica:               anyInt32(row.SnodeReplica),
			Message:                    anyString(row.Message),
			ExternalSources:            anyInt32(row.ExternalSources),
			RealtimeLagMs:              anyInt64(row.RealtimeLagMs),
			InputRowsPerSec1m:          anyFloat64(row.InputRowsPerSec1m),
			OutputRowsPerSec1m:         anyFloat64(row.OutputRowsPerSec1m),
			RunnerResultLatencyAvg1mMs: anyFloat64(row.RunnerResultLatencyAvg1mMs),
			HistoryProgressPct:         anyInt32(row.HistoryProgressPct),
			Timezone:                   anyString(row.Timezone),
			FirstDayOfWeek:             anyInt32(row.FirstDayOfWeek),
		})
	}
	return items, nil
}

// CountTsmas 返回当前库 TSMA 总数。
func (d *DB) CountTsmas(ctx context.Context) (int64, error) {
	query := d.SelectFrom("information_schema.ins_tsmas").
		Select(goqu.L("COUNT(*)").As("row_count")).
		Where(goqu.C("db_name").Eq(d.dbName))
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return 0, fmt.Errorf("tsdbx tsma count: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return anyInt64(rows[0].Count), nil
}

// CountStreams 返回当前库流总数。
func (d *DB) CountStreams(ctx context.Context) (int64, error) {
	query := d.SelectFrom("information_schema.ins_streams").
		Select(goqu.L("COUNT(*)").As("row_count")).
		Where(goqu.C("db_name").Eq(d.dbName))
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return 0, fmt.Errorf("tsdbx stream count: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return anyInt64(rows[0].Count), nil
}

// TsmaExists 判断当前库是否存在指定 TSMA。
func (d *DB) TsmaExists(ctx context.Context, name string) (bool, error) {
	if !validIdentifier(name) {
		return false, fmt.Errorf("tsdbx tsma exists: invalid tsma %q", name)
	}
	query := d.SelectFrom("information_schema.ins_tsmas").
		Select(goqu.L("COUNT(*)").As("row_count")).
		Where(
			goqu.C("db_name").Eq(d.dbName),
			goqu.C("tsma_name").Eq(name),
		)
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return false, fmt.Errorf("tsdbx tsma exists: %w", err)
	}
	return len(rows) > 0 && anyInt64(rows[0].Count) > 0, nil
}

// StreamExists 判断当前库是否存在指定流。
func (d *DB) StreamExists(ctx context.Context, name string) (bool, error) {
	if !validIdentifier(name) {
		return false, fmt.Errorf("tsdbx stream exists: invalid stream %q", name)
	}
	query := d.SelectFrom("information_schema.ins_streams").
		Select(goqu.L("COUNT(*)").As("row_count")).
		Where(
			goqu.C("db_name").Eq(d.dbName),
			goqu.C("stream_name").Eq(name),
		)
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return false, fmt.Errorf("tsdbx stream exists: %w", err)
	}
	return len(rows) > 0 && anyInt64(rows[0].Count) > 0, nil
}

// DropTsma 删除指定 TSMA；隐藏结果超表及预聚合结果随 TSMA 一并删除。
func (d *DB) DropTsma(ctx context.Context, name string) error {
	statement, err := buildDropTsmaSQL(d.dbName, name)
	if err != nil {
		return err
	}
	_, err = d.ExecSQL(ctx, statement)
	return err
}

// StopStream 停止指定流；保留流定义、处理进度与已写入结果。
func (d *DB) StopStream(ctx context.Context, name string) error {
	return d.execStreamCommand(ctx, "STOP STREAM", name)
}

// StartStream 启动指定流；从保存的进度继续消费。
func (d *DB) StartStream(ctx context.Context, name string) error {
	return d.execStreamCommand(ctx, "START STREAM", name)
}

// DropStream 删除指定流定义与处理任务；输出表及已写入历史保留。
func (d *DB) DropStream(ctx context.Context, name string) error {
	return d.execStreamCommand(ctx, "DROP STREAM", name)
}

// execStreamCommand 执行流生命周期命令，统一使用 IF EXISTS 保持幂等。
func (d *DB) execStreamCommand(ctx context.Context, command, name string) error {
	statement, err := buildStreamCommandSQL(d.dbName, command, name)
	if err != nil {
		return err
	}
	_, err = d.ExecSQL(ctx, statement)
	return err
}

// buildDropTsmaSQL 生成删除 TSMA 的 SQL。
func buildDropTsmaSQL(dbName, name string) (string, error) {
	if !validIdentifier(dbName) {
		return "", fmt.Errorf("tdengine drop tsma: invalid database %q", dbName)
	}
	if !validIdentifier(name) {
		return "", fmt.Errorf("tdengine drop tsma: invalid tsma %q", name)
	}
	return fmt.Sprintf("DROP TSMA `%s`.`%s`", dbName, name), nil
}

// buildStreamCommandSQL 生成流生命周期命令 SQL。
// command 只允许内部固定常量；名称统一加反引号并通过标识符白名单校验。
func buildStreamCommandSQL(dbName, command, name string) (string, error) {
	switch strings.TrimSpace(command) {
	case "STOP STREAM", "START STREAM", "DROP STREAM":
	default:
		return "", fmt.Errorf("tdengine stream command: unsupported command %q", command)
	}
	if !validIdentifier(dbName) {
		return "", fmt.Errorf("tdengine stream command: invalid database %q", dbName)
	}
	if !validIdentifier(name) {
		return "", fmt.Errorf("tdengine stream command: invalid stream %q", name)
	}
	return fmt.Sprintf("%s IF EXISTS `%s`.`%s`", command, dbName, name), nil
}
