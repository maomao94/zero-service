package tsdbx

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"zero-service/common/carbonx"

	"github.com/doug-martin/goqu/v9"
)

// TDengine 系统运维信息 SDK。
//
// 本文件封装 TDengine 3.x 内置系统库的只读查询，供运维接口复用，不包含任何业务协议或 proto 映射：
//   - information_schema.ins_cluster / ins_dnodes / ins_mnodes / ins_vgroups：集群、节点与 VGroup 元数据；
//   - performance_schema.perf_apps / perf_connections / perf_queries：应用累计统计、当前连接与当前正在执行的 SQL/操作。
//
// 所有 perf_apps 字段都是自客户端应用启动以来的累计值，TDengine 不提供“最近每秒速率”列；
// SDK 只返回累计值，速率由调用方用两次采样做差计算，不在进程内保存状态，避免多实例部署负载不一致。

// ClusterInfo 集群基本信息（information_schema.ins_cluster）。
type ClusterInfo struct {
	// ID 集群 ID。
	ID string
	// Name 集群名称。
	Name string
	// UptimeSeconds 集群运行时长，秒。
	UptimeSeconds int64
	// CreateTime 集群创建时间。
	CreateTime time.Time
	// Version ins_cluster.version 原始值，社区版通常为 community。
	Version string
	// ExpireTime 授权到期时间，社区版为零值。
	ExpireTime time.Time
}

// DnodeInfo 数据节点（DNode）状态（information_schema.ins_dnodes）。
type DnodeInfo struct {
	// ID 节点 ID。
	ID int32
	// Endpoint 节点端点，例如 tdengine:6030。
	Endpoint string
	// Status 节点状态，例如 ready / offline。
	Status string
	// Vnodes 当前承载的 vnode 数。
	Vnodes int32
	// SupportVnodes 支持的 vnode 上限。
	SupportVnodes int32
	// CreateTime 节点创建时间。
	CreateTime time.Time
	// RebootTime 最近启动/重启时间。
	RebootTime time.Time
	// Note 备注信息。
	Note string
}

// MnodeInfo 管理节点（MNode）状态（information_schema.ins_mnodes）。
type MnodeInfo struct {
	// ID 节点 ID。
	ID int32
	// Endpoint 节点端点。
	Endpoint string
	// Role 角色，例如 leader / follower / candidate。
	Role string
	// Status 节点状态，例如 ready / offline。
	Status string
	// CreateTime 节点创建时间。
	CreateTime time.Time
	// RoleTime 最近一次成为当前角色的时间。
	RoleTime time.Time
}

// ClusterStatus 集群概要及节点列表。
type ClusterStatus struct {
	// Cluster 集群基本信息；查询不到时为空指针。
	Cluster *ClusterInfo
	// Dnodes 数据节点列表，按 id 升序。
	Dnodes []DnodeInfo
	// Mnodes 管理节点列表，按 id 升序。
	Mnodes []MnodeInfo
}

// VGroupInfo 当前业务库的虚拟节点组状态（information_schema.ins_vgroups）。
type VGroupInfo struct {
	// VGroupID VGroup ID。
	VGroupID int32
	// TableCount 该 VGroup 承载的表数量。
	TableCount int64
	// Ready 是否就绪。
	Ready bool
	// VnodeCount 参与该 VGroup 的 vnode 数量（副本节点数，按 v1~v4 dnode 非空统计）。
	VnodeCount int32
	// LeaderDnode 当前 leader vnode 所在 dnode ID；未识别时为 0。
	LeaderDnode int32
}

// AppStat 单个接入应用（客户端进程）的累计运行统计（performance_schema.perf_apps 一行）。
//
// 所有计数自 StartTime 起累计，客户端进程重启后清零。
type AppStat struct {
	// AppID 应用 ID（UBIGINT 以十进制字符串返回）。
	AppID string
	// IP 应用所在 IP。
	IP string
	// PID 应用进程号。
	PID int32
	// Name 应用/客户端名称，例如 taosadapter。
	Name string
	// StartTime 应用启动时间，也是累计计数起点。
	StartTime time.Time
	// LastAccess 最近访问时间。
	LastAccess time.Time
	// InsertReq 累计 INSERT 请求数（insert_req）。
	InsertReq int64
	// InsertRow 累计写入行数（insert_row）。
	InsertRow int64
	// InsertTime 累计 INSERT 处理耗时（insert_time，原始单位微秒）。
	InsertTime time.Duration
	// InsertBytes 累计 INSERT 请求消息字节数（insert_bytes）。
	InsertBytes int64
	// FetchBytes 累计查询返回结果字节数（fetch_bytes）。
	FetchBytes int64
	// QueryTime 累计查询处理耗时（query_time，原始单位微秒）。
	QueryTime time.Duration
	// SlowQuery 累计慢查询数（处理耗时 ≥ 3 秒，slow_query）。
	SlowQuery int64
	// TotalReq 累计请求总数（total_req，包含写入与查询等所有请求）。
	TotalReq int64
	// CurrentReq 当前正在处理的请求数（current_req）。
	CurrentReq int32
}

// QueryRequestCount 估算非 INSERT 请求数 = total_req - insert_req，保留带符号差值以与汇总口径一致。
func (a AppStat) QueryRequestCount() int64 {
	return a.TotalReq - a.InsertReq
}

// RunningQuery 当前正在执行的 SQL/操作（performance_schema.perf_queries 一行；含写入、查询、删除等，TDengine 内部统称 QUERIES）。
type RunningQuery struct {
	// KillID KILL QUERY 可使用的 ID。
	KillID string
	// QueryID 执行/查询 ID。
	QueryID string
	// ConnID 连接 ID。
	ConnID int64
	// App 发起查询的应用名。
	App string
	// PID 应用进程号。
	PID int32
	// User 用户名。
	User string
	// EndPoint 客户端端点地址。
	EndPoint string
	// CreateTime 查询创建时间；排序与游标键使用该不可变时间。
	CreateTime time.Time
	// ExecTime 已执行时长（exec_usec，原始单位微秒）。
	ExecTime time.Duration
	// StableQuery 是否为超级表查询。
	StableQuery bool
	// SubQuery 是否为子查询。
	SubQuery bool
	// SQL 正在执行的 SQL 文本。
	SQL string
	// UserApp 用户侧应用名。
	UserApp string
	// UserIP 用户侧 IP。
	UserIP string
	// PhaseState 当前阶段状态描述。
	PhaseState string
}

// RunningQuerySummary 当前正在执行的 SQL/操作汇总信息。
type RunningQuerySummary struct {
	// Count 当前正在执行的 SQL/操作总数。
	Count int64
	// MaxExec 当前正在执行的 SQL/操作最大已执行时长。
	MaxExec time.Duration
}

// DatabaseStorageStats 当前数据库的配置、容量与表规模概览。
//
// 只读取 information_schema 元数据，不枚举超表明细、不扫描子表数据；
// 来源：ins_databases / ins_stables COUNT(*) / ins_disk_usage。
type DatabaseStorageStats struct {
	// Name 数据库名（ins_databases.name）。
	Name string
	// Status 数据库状态（ins_databases.status），例如 ready。
	Status string
	// CreateTime 数据库创建时间（ins_databases.create_time）。
	CreateTime time.Time
	// StableCount 超表数量（ins_stables 按 db_name COUNT(*)）。
	StableCount int64
	// TableCount 子表总数（ins_databases.ntables，元数据维护值，无需扫描 ins_tables）。
	TableCount int64
	// VGroupCount 虚拟节点组数量（ins_databases.vgroups）。
	VGroupCount int32
	// Replica 副本数（ins_databases.replica）。
	Replica int32
	// Precision 时间戳精度（ins_databases.precision），例如 us。
	Precision string
	// Keep 数据文件保留周期（ins_databases.keep），例如 3650d。
	Keep string
	// Duration 数据文件切分跨度（ins_databases.duration），例如 10d。
	Duration string
	// Comp 压缩级别（ins_databases.comp）。
	Comp int32
	// WalLevel WAL 级别（ins_databases.wal_level）。
	WalLevel int32
	// SingleStable 是否单列模式建库（ins_databases.single_stable）。
	SingleStable bool
	// RawDataBytes 原始数据占用字节数（ins_disk_usage.raw_data 汇总，压缩前逻辑数据量）。
	RawDataBytes int64
	// DataBytes TSDB 数据文件占用字节数（data1+data2+data3 汇总）。
	DataBytes int64
	// WalBytes WAL 占用字节数（ins_disk_usage.wal_size 汇总）。
	WalBytes int64
	// TableMetaBytes 表元数据占用字节数（ins_disk_usage.table_meta 汇总）。
	TableMetaBytes int64
	// CacheBytes 缓存占用字节数（ins_disk_usage.cache_rdb 汇总）。
	CacheBytes int64
	// SsBytes 预计算/流计算存储占用字节数（ins_disk_usage.ss 汇总）。
	SsBytes int64
	// TotalBytes 磁盘合计字节数（data + wal + table_meta + cache + ss，不含压缩前的 raw_data）。
	TotalBytes int64
}

// StableMetadata 单张超表的元数据统计（不扫描数据块）。
type StableMetadata struct {
	// StableName 超表名（ins_stables.stable_name）。
	StableName string
	// ColumnCount 普通列数量（ins_stables.columns）。
	ColumnCount int32
	// TagCount 标签列数量（ins_stables.tags）。
	TagCount int32
	// TableCount 子表数量（ins_tables 按 db_name + stable_name 聚合 COUNT(*)）。
	TableCount int64
	// LastUpdate 超表结构最后变更时间（ins_stables.last_update）。
	LastUpdate time.Time
}

// StableDataMetrics 单张超表的数据指标（需要扫描数据块）。
type StableDataMetrics struct {
	// Stable 超表名。
	Stable string
	// RowCount COUNT(*) 统计的数据行数。
	RowCount int64
	// FirstTs FIRST(ts) 最早数据时间；无数据时为零值。
	FirstTs time.Time
	// LastTs LAST(ts) 最新数据时间；无数据时为零值。
	LastTs time.Time
}

// databaseInfoRow ins_databases 扫描行。
//
// 对应 information_schema.ins_databases 的列：
// name / status / create_time / vgroups（虚拟节点组数）/ ntables（子表总数，含子表与普通表，不含超表）/
// replica（副本数）/ precision（时间戳精度）/ keep（保留周期）/ duration（数据文件切分跨度）/
// comp（压缩级别）/ wal_level（WAL 级别）/ single_stable（是否单列模式）。
type databaseInfoRow struct {
	// Name ins_databases.name，数据库名。
	Name any `db:"name"`
	// Status ins_databases.status，数据库状态。
	Status any `db:"status"`
	// CreateTime ins_databases.create_time，创建时间。
	CreateTime any `db:"create_time"`
	// Vgroups ins_databases.vgroups，虚拟节点组数量。
	Vgroups any `db:"vgroups"`
	// NTables ins_databases.ntables，子表总数（元数据维护值，不扫描 ins_tables）。
	NTables any `db:"ntables"`
	// Replica ins_databases.replica，副本数。
	Replica any `db:"replica"`
	// Precision ins_databases.precision，时间戳精度。
	Precision any `db:"precision"`
	// Keep ins_databases.keep，数据保留周期。
	Keep any `db:"keep"`
	// Duration ins_databases.duration，数据文件切分跨度。
	Duration any `db:"duration"`
	// Comp ins_databases.comp，压缩级别。
	Comp any `db:"comp"`
	// WalLevel ins_databases.wal_level，WAL 级别。
	WalLevel any `db:"wal_level"`
	// SingleStable ins_databases.single_stable，是否单列模式。
	SingleStable any `db:"single_stable"`
}

// stableCountRow ins_stables COUNT(*) 聚合结果。
type stableCountRow struct {
	// StableCount 当前库超表总数（COUNT(*)）。
	StableCount any `db:"stable_count"`
}

// diskUsageRow ins_disk_usage 按库汇总的磁盘占用（各字段单位为 KB，写入 DatabaseStorageStats 前统一转为字节）。
type diskUsageRow struct {
	// WalBytes WAL 占用（wal_size 汇总）。
	WalBytes any `db:"wal_bytes"`
	// DataBytes TSDB 数据文件占用（data1+data2+data3 汇总）。
	DataBytes any `db:"data_bytes"`
	// TableMetaBytes 表元数据占用（table_meta 汇总）。
	TableMetaBytes any `db:"table_meta_bytes"`
	// CacheBytes 缓存占用（cache_rdb 汇总）。
	CacheBytes any `db:"cache_bytes"`
	// SsBytes 预计算/流计算存储占用（ss 汇总）。
	SsBytes any `db:"ss_bytes"`
	// RawDataBytes 原始数据占用（raw_data 汇总，压缩前逻辑数据量）。
	RawDataBytes any `db:"raw_data_bytes"`
}

// stableSchemaRow ins_stables 结构扫描行。
//
// 对应列：stable_name（超表名）/ columns（普通列数）/ tags（标签数）/ last_update（结构最后变更时间）。
// 说明：TDengine 3.4.4.2 的 ins_stables 没有按超表维护的子表数字段，
// 子表数需要额外聚合 ins_tables 得到（见 stableTableCountRow）。
type stableSchemaRow struct {
	// StableName ins_stables.stable_name，超表名。
	StableName any `db:"stable_name"`
	// Columns ins_stables.columns，普通列数量。
	Columns any `db:"columns"`
	// Tags ins_stables.tags，标签列数量。
	Tags any `db:"tags"`
	// LastUpdate ins_stables.last_update，结构最后变更时间。
	LastUpdate any `db:"last_update"`
}

// stableTableCountRow ins_tables 按超表聚合的子表数量扫描行。
//
// 对应列：stable_name（所属超表）/ table_count（按 stable_name 分组的 COUNT(*)）。
type stableTableCountRow struct {
	// StableName ins_tables.stable_name，所属超表名。
	StableName any `db:"stable_name"`
	// TableCount ins_tables 按 stable_name 分组的 COUNT(*)。
	TableCount any `db:"table_count"`
}

// StableStorageStats 单张超表的磁盘数据块统计（information_schema.ins_table_fixed_distributed）。
//
// 指标仅统计 data 文件中的数据块，不包含 WAL、表元数据、缓存与 STT 文件。
type StableStorageStats struct {
	// DataSizeBytes 压缩后数据块占用字节数（total_size）。
	DataSizeBytes int64
	// CompressionRatio 压缩后大小占未压缩估算值的百分比（compression_ratio，0 表示无数据）。
	CompressionRatio float64
	// TotalBlocks 数据块总数（total_blocks）。
	TotalBlocks int64
	// AverageBlockSizeBytes 平均每个数据块字节数（average_size）。
	AverageBlockSizeBytes int64
	// BlockRows data 文件中数据块的总行数估算（block_rows）。
	BlockRows int64
	// AvgRowsPerBlock 平均每个数据块行数（avg_rows）。
	AvgRowsPerBlock float64
	// InMemRows 当前仍在内存中未落盘的行数（in_mem_rows）。
	InMemRows int64
	// SttRows STT 文件中的行数（stt_rows）。
	SttRows int64
	// TotalFilesets 数据文件集数量（total_filesets）。
	TotalFilesets int64
	// TotalVgroups 涉及的数据 VGroup 数量（total_vgroups）。
	TotalVgroups int32
	// RowSizeBytes 单行估算宽度，字节（row_size，TDengine 3.4.x 返回）。
	RowSizeBytes int32
}

// parseStableStorageStats 从 ins_table_fixed_distributed 结果行解析超表磁盘统计。
func parseStableStorageStats(row Row) StableStorageStats {
	if row == nil {
		return StableStorageStats{}
	}
	return StableStorageStats{
		DataSizeBytes:         anyInt64(row["total_size"]),
		CompressionRatio:      anyFloat64(row["compression_ratio"]),
		TotalBlocks:           anyInt64(row["total_blocks"]),
		AverageBlockSizeBytes: anyInt64(row["average_size"]),
		BlockRows:             anyInt64(row["block_rows"]),
		AvgRowsPerBlock:       anyFloat64(row["avg_rows"]),
		InMemRows:             anyInt64(row["in_mem_rows"]),
		SttRows:               anyInt64(row["stt_rows"]),
		TotalFilesets:         anyInt64(row["total_filesets"]),
		TotalVgroups:          anyInt32(row["total_vgroups"]),
		RowSizeBytes:          anyInt32(row["row_size"]),
	}
}

// stableDataMetricsRow 单张超表数据指标扫描行。
type stableDataMetricsRow struct {
	// RowCount COUNT(*) 统计的数据行数。
	RowCount any `db:"row_count"`
	// FirstTs FIRST(ts) 最早数据时间。
	FirstTs any `db:"first_ts"`
	// LastTs LAST(ts) 最新数据时间。
	LastTs any `db:"last_ts"`
}

// ServerVersion 返回 TDengine 服务端版本号（SELECT SERVER_VERSION()）。
func (d *DB) ServerVersion(ctx context.Context) (string, error) {
	rows, err := d.QuerySQL(ctx, "SELECT SERVER_VERSION() AS version")
	if err != nil {
		return "", fmt.Errorf("tsdbx server version: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}
	return anyString(rows[0]["version"]), nil
}

// DatabaseStorageStats 读取当前数据库的配置、磁盘占用与表规模概览。
//
// 执行三条元数据查询：
//  1. ins_databases 单行：数据库配置与 ntables、vgroups 等；
//  2. ins_stables COUNT(*)：超表总数（只读元数据，不枚举子表）；
//  3. ins_disk_usage 按 db_name 汇总：WAL / 数据文件 / 元数据 / 缓存 / 预计算 / 压缩前原始数据占用。
//
// 磁盘合计只统计真实落盘项（data + wal + table_meta + cache + ss），不叠加 raw_data。
func (d *DB) DatabaseStorageStats(ctx context.Context) (*DatabaseStorageStats, error) {
	// 1) 数据库配置概览。
	query := d.SelectFrom("information_schema.ins_databases").
		Select(
			goqu.C("name"),
			goqu.C("status"),
			goqu.C("create_time"),
			goqu.C("vgroups"),
			goqu.C("ntables"),
			goqu.C("replica"),
			goqu.C("precision"),
			goqu.C("keep"),
			goqu.C("duration"),
			goqu.C("comp"),
			goqu.C("wal_level"),
			goqu.C("single_stable"),
		).
		Where(goqu.C("name").Eq(d.dbName)).
		Limit(1)
	var rows []databaseInfoRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx database storage stats: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("tsdbx database storage stats: database %s not found", d.dbName)
	}
	row := rows[0]
	stats := &DatabaseStorageStats{
		Name:         anyString(row.Name),
		Status:       anyString(row.Status),
		CreateTime:   anyTime(row.CreateTime),
		TableCount:   anyInt64(row.NTables),
		VGroupCount:  anyInt32(row.Vgroups),
		Replica:      anyInt32(row.Replica),
		Precision:    anyString(row.Precision),
		Keep:         anyString(row.Keep),
		Duration:     anyString(row.Duration),
		Comp:         anyInt32(row.Comp),
		WalLevel:     anyInt32(row.WalLevel),
		SingleStable: anyBool(row.SingleStable),
	}

	// 2) 超表总数：ins_stables 每个超表一行，COUNT(*) 只走元数据。
	stableQuery := d.SelectFrom("information_schema.ins_stables").
		Select(goqu.L("COUNT(*)").As("stable_count")).
		Where(goqu.C("db_name").Eq(d.dbName))
	var stableRows []stableCountRow
	if err := d.ScanStructs(ctx, stableQuery, &stableRows); err != nil {
		return nil, fmt.Errorf("tsdbx database storage stats: count stables: %w", err)
	}
	if len(stableRows) > 0 {
		stats.StableCount = anyInt64(stableRows[0].StableCount)
	}

	// 3) 磁盘占用：ins_disk_usage 每个 vgroup 一行，按 db_name 汇总各占用项。
	// 逐列 COALESCE 兜底，避免任一 vgroup 的 NULL 导致 SUM 结果被低估。
	// 注意 TDengine ins_disk_usage 各占用列单位均为 KB，对外统一转换为字节。
	diskQuery := d.SelectFrom("information_schema.ins_disk_usage").
		Select(
			goqu.L("COALESCE(SUM(wal_size), 0)").As("wal_bytes"),
			goqu.L("COALESCE(SUM(COALESCE(data1, 0) + COALESCE(data2, 0) + COALESCE(data3, 0)), 0)").As("data_bytes"),
			goqu.L("COALESCE(SUM(table_meta), 0)").As("table_meta_bytes"),
			goqu.L("COALESCE(SUM(cache_rdb), 0)").As("cache_bytes"),
			goqu.L("COALESCE(SUM(ss), 0)").As("ss_bytes"),
			goqu.L("COALESCE(SUM(raw_data), 0)").As("raw_data_bytes"),
		).
		Where(goqu.C("db_name").Eq(d.dbName))
	var diskRows []diskUsageRow
	if err := d.ScanStructs(ctx, diskQuery, &diskRows); err != nil {
		return nil, fmt.Errorf("tsdbx database storage stats: disk usage: %w", err)
	}
	if len(diskRows) > 0 {
		applyDiskUsage(stats, diskRows[0])
	}
	return stats, nil
}

// applyDiskUsage 把 ins_disk_usage 汇总行（KB）转换并写入 DatabaseStorageStats（字节）。
func applyDiskUsage(stats *DatabaseStorageStats, row diskUsageRow) {
	stats.RawDataBytes = kbToBytes(row.RawDataBytes)
	stats.DataBytes = kbToBytes(row.DataBytes)
	stats.WalBytes = kbToBytes(row.WalBytes)
	stats.TableMetaBytes = kbToBytes(row.TableMetaBytes)
	stats.CacheBytes = kbToBytes(row.CacheBytes)
	stats.SsBytes = kbToBytes(row.SsBytes)
	stats.TotalBytes = stats.DataBytes + stats.WalBytes +
		stats.TableMetaBytes + stats.CacheBytes + stats.SsBytes
}

// StableNames 读取当前库全部超表名，按超表名升序。
//
// 查询 information_schema.ins_stables.stable_name，只读元数据；用于按超表执行数据指标统计前的对象枚举。
func (d *DB) StableNames(ctx context.Context) ([]string, error) {
	query := d.SelectFrom("information_schema.ins_stables").
		Select(goqu.C("stable_name")).
		Where(goqu.C("db_name").Eq(d.dbName)).
		Order(goqu.C("stable_name").Asc())
	var rows []stableSchemaRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx stable names: %w", err)
	}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, anyString(row.StableName))
	}
	return names, nil
}

// ListStableMetadata 读取当前库全部超表的元数据与子表数量，按超表名升序。
//
// 执行两条元数据查询并内存合并：
//  1. ins_stables 读取 stable_name / columns / tags / last_update；
//  2. ins_tables 按 db_name + stable_name 分组 COUNT(*) 获取每张超表的子表数。
//
// 注意：ins_stables 没有按超表缓存的子表数字段，ins_databases.ntables 只有整库总数，
// 因此每张超表子表数只能通过对 ins_tables 做一次 GROUP BY 聚合得到；本方法避免逐表查询。
func (d *DB) ListStableMetadata(ctx context.Context) ([]StableMetadata, error) {
	// 1) 超表结构元数据。
	schemaQuery := d.SelectFrom("information_schema.ins_stables").
		Select(
			goqu.C("stable_name"),
			goqu.C("columns"),
			goqu.C("tags"),
			goqu.C("last_update"),
		).
		Where(goqu.C("db_name").Eq(d.dbName)).
		Order(goqu.C("stable_name").Asc())
	var schemas []stableSchemaRow
	if err := d.ScanStructs(ctx, schemaQuery, &schemas); err != nil {
		return nil, fmt.Errorf("tsdbx stable metadata: schemas: %w", err)
	}

	// 2) 各超表子表数：ins_tables 每个子表/普通表一行，按 stable_name 聚合一次取全。
	countQuery := d.SelectFrom("information_schema.ins_tables").
		Select(
			goqu.C("stable_name"),
			goqu.L("COUNT(*)").As("table_count"),
		).
		Where(goqu.C("db_name").Eq(d.dbName)).
		GroupBy(goqu.C("stable_name"))
	var counts []stableTableCountRow
	if err := d.ScanStructs(ctx, countQuery, &counts); err != nil {
		return nil, fmt.Errorf("tsdbx stable metadata: table counts: %w", err)
	}
	countByStable := make(map[string]int64, len(counts))
	for _, row := range counts {
		countByStable[anyString(row.StableName)] = anyInt64(row.TableCount)
	}

	items := make([]StableMetadata, 0, len(schemas))
	for _, row := range schemas {
		name := anyString(row.StableName)
		items = append(items, StableMetadata{
			StableName:  name,
			ColumnCount: anyInt32(row.Columns),
			TagCount:    anyInt32(row.Tags),
			TableCount:  countByStable[name],
			LastUpdate:  anyTime(row.LastUpdate),
		})
	}
	return items, nil
}

// StableStorageStats 查询单张超表的数据块占用与压缩统计。
//
// SQL：SELECT * FROM information_schema.ins_table_fixed_distributed
// WHERE db_name = ? AND table_name = ?；
// TDengine 该表要求 db_name、table_name 等值条件且仅支持 SELECT *，
// 指定超表时会自动汇总其全部子表及各 vnode 的数据块统计。
func (d *DB) StableStorageStats(ctx context.Context, stable string) (StableStorageStats, error) {
	if !validIdentifier(stable) {
		return StableStorageStats{}, fmt.Errorf("tsdbx stable storage stats: invalid stable %q", stable)
	}
	ds := d.SelectFrom("information_schema.ins_table_fixed_distributed").
		Select(goqu.Star()).
		Where(
			goqu.C("db_name").Eq(d.dbName),
			goqu.C("table_name").Eq(stable),
		)
	statement, args, err := ds.ToSQL()
	if err != nil {
		return StableStorageStats{}, fmt.Errorf("tsdbx stable storage stats: %w", err)
	}
	rows, err := d.QuerySQL(ctx, statement, args...)
	if err != nil {
		return StableStorageStats{}, fmt.Errorf("tsdbx stable storage stats: %w", err)
	}
	if len(rows) == 0 {
		return StableStorageStats{}, nil
	}
	return parseStableStorageStats(rows[0]), nil
}

// StableDataMetrics 统计单张超表的数据行数与首末时间。
//
// SQL：SELECT COUNT(*) AS row_count, FIRST(ts) AS first_ts, LAST(ts) AS last_ts FROM <db>.<stable>。
// 该查询会逐子表扫描数据块，耗时与子表数量、留存数据量正相关；超时控制由调用方通过 ctx 传入。
func (d *DB) StableDataMetrics(ctx context.Context, stable string) (StableDataMetrics, error) {
	if !validIdentifier(stable) {
		return StableDataMetrics{}, fmt.Errorf("tsdbx stable data metrics: invalid stable %q", stable)
	}
	query := d.From(stable).
		Select(
			goqu.L("COUNT(*)").As("row_count"),
			goqu.L("FIRST(ts)").As("first_ts"),
			goqu.L("LAST(ts)").As("last_ts"),
		)
	var rows []stableDataMetricsRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return StableDataMetrics{}, fmt.Errorf("tsdbx stable data metrics: %w", err)
	}
	metrics := StableDataMetrics{Stable: stable}
	if len(rows) > 0 {
		metrics.RowCount = anyInt64(rows[0].RowCount)
		metrics.FirstTs = anyTime(rows[0].FirstTs)
		metrics.LastTs = anyTime(rows[0].LastTs)
	}
	return metrics, nil
}

// clusterRow ins_cluster 扫描行。
//
// 对应 information_schema.ins_cluster 的列：
// id / name / uptime（秒）/ create_time / version（版本类型原始值）/ expire_time。
type clusterRow struct {
	// ID ins_cluster.id，集群 ID。
	ID any `db:"id"`
	// Name ins_cluster.name，集群名称。
	Name any `db:"name"`
	// Uptime ins_cluster.uptime，运行时长（秒）。
	Uptime any `db:"uptime"`
	// CreateTime ins_cluster.create_time，集群创建时间。
	CreateTime any `db:"create_time"`
	// Version ins_cluster.version，3.4 社区版返回 community。
	Version any `db:"version"`
	// ExpireTime ins_cluster.expire_time，授权到期时间（社区版为 NULL）。
	ExpireTime any `db:"expire_time"`
}

// dnodeRow ins_dnodes 扫描行。
//
// 对应 information_schema.ins_dnodes 的列：
// id / endpoint / vnodes（当前承载 vnode 数）/ support_vnodes（上限）/
// status（ready、offline 等）/ create_time / reboot_time / note。
type dnodeRow struct {
	// ID ins_dnodes.id，数据节点 ID。
	ID any `db:"id"`
	// Endpoint ins_dnodes.endpoint，节点端点，如 tdengine:6030。
	Endpoint any `db:"endpoint"`
	// Vnodes ins_dnodes.vnodes，当前承载的 vnode 数。
	Vnodes any `db:"vnodes"`
	// SupportVnodes ins_dnodes.support_vnodes，支持的 vnode 上限。
	SupportVnodes any `db:"support_vnodes"`
	// Status ins_dnodes.status，节点状态。
	Status any `db:"status"`
	// CreateTime ins_dnodes.create_time，节点创建时间。
	CreateTime any `db:"create_time"`
	// RebootTime ins_dnodes.reboot_time，最近启动/重启时间。
	RebootTime any `db:"reboot_time"`
	// Note ins_dnodes.note，节点备注。
	Note any `db:"note"`
}

// mnodeRow ins_mnodes 扫描行。
//
// 对应 information_schema.ins_mnodes 的列：
// id / endpoint / role（leader/follower 等）/ status / create_time / role_time（最近成为当前角色的时间）。
type mnodeRow struct {
	// ID ins_mnodes.id，管理节点 ID。
	ID any `db:"id"`
	// Endpoint ins_mnodes.endpoint，节点端点。
	Endpoint any `db:"endpoint"`
	// Role ins_mnodes.role，当前角色。
	Role any `db:"role"`
	// Status ins_mnodes.status，节点状态。
	Status any `db:"status"`
	// CreateTime ins_mnodes.create_time，节点创建时间。
	CreateTime any `db:"create_time"`
	// RoleTime ins_mnodes.role_time，最近一次成为当前角色的时间。
	RoleTime any `db:"role_time"`
}

// vgroupRow ins_vgroups 扫描行。
//
// 对应 information_schema.ins_vgroups 的列（仅取不包含斜杠的普通列，避免关键字/特殊列名问题）：
// vgroup_id / tables（该 VGroup 承载表数）/ is_ready（就绪标记）/
// v1_dnode~v4_dnode（副本所在 dnode ID，无副本为 NULL）/
// v1_status~v4_status（副本状态，leader/follower 等）。
type vgroupRow struct {
	// VgroupID ins_vgroups.vgroup_id。
	VgroupID any `db:"vgroup_id"`
	// Tables ins_vgroups.tables，VGroup 承载表数。
	Tables any `db:"tables"`
	// IsReady ins_vgroups.is_ready，是否就绪。
	IsReady any `db:"is_ready"`
	// V1Dnode 第一个副本所在 dnode ID。
	V1Dnode any `db:"v1_dnode"`
	// V1Status 第一个副本状态。
	V1Status any `db:"v1_status"`
	// V2Dnode 第二个副本所在 dnode ID。
	V2Dnode any `db:"v2_dnode"`
	// V2Status 第二个副本状态。
	V2Status any `db:"v2_status"`
	// V3Dnode 第三个副本所在 dnode ID。
	V3Dnode any `db:"v3_dnode"`
	// V3Status 第三个副本状态。
	V3Status any `db:"v3_status"`
	// V4Dnode 第四个副本所在 dnode ID。
	V4Dnode any `db:"v4_dnode"`
	// V4Status 第四个副本状态。
	V4Status any `db:"v4_status"`
}

// appStatRow perf_apps 扫描行。
//
// 对应 performance_schema.perf_apps 的列：
// app_id（UBIGINT）/ ip / pid / name / start_time（累计计数起点，应用重启后清零）/
// insert_req（INSERT 请求数）/ insert_row（INSERT 行数）/ insert_time（INSERT 处理耗时，微秒）/
// insert_bytes（INSERT 消息字节数）/ fetch_bytes（查询结果字节数）/
// query_time（查询处理耗时，微秒）/ slow_query（耗时 ≥3 秒的慢查询数）/
// total_req（总请求数）/ current_req（当前处理中请求数）/ last_access（最近访问时间）。
type appStatRow struct {
	// AppID perf_apps.app_id，客户端应用 ID（UBIGINT）。
	AppID any `db:"app_id"`
	// IP perf_apps.ip，应用所在 IP。
	IP any `db:"ip"`
	// PID perf_apps.pid，应用进程号。
	PID any `db:"pid"`
	// Name perf_apps.name，应用/客户端名称，如 taosadapter。
	Name any `db:"name"`
	// StartTime perf_apps.start_time，应用启动时间，也是累计计数起点。
	StartTime any `db:"start_time"`
	// InsertReq perf_apps.insert_req，累计 INSERT 请求数。
	InsertReq any `db:"insert_req"`
	// InsertRow perf_apps.insert_row，累计写入行数。
	InsertRow any `db:"insert_row"`
	// InsertTimeUs perf_apps.insert_time，累计 INSERT 处理耗时（微秒）。
	InsertTimeUs any `db:"insert_time"`
	// InsertBytes perf_apps.insert_bytes，累计 INSERT 请求消息字节数。
	InsertBytes any `db:"insert_bytes"`
	// FetchBytes perf_apps.fetch_bytes，累计查询结果字节数。
	FetchBytes any `db:"fetch_bytes"`
	// QueryTimeUs perf_apps.query_time，累计查询处理耗时（微秒）。
	QueryTimeUs any `db:"query_time"`
	// SlowQuery perf_apps.slow_query，累计慢查询数（处理耗时 ≥3 秒）。
	SlowQuery any `db:"slow_query"`
	// TotalReq perf_apps.total_req，累计总请求数。
	TotalReq any `db:"total_req"`
	// CurrentReq perf_apps.current_req，当前正在处理的请求数。
	CurrentReq any `db:"current_req"`
	// LastAccess perf_apps.last_access，最近访问时间。
	LastAccess any `db:"last_access"`
}

// runningQueryRow perf_queries 扫描行。
//
// 对应 performance_schema.perf_queries 的列：
// kill_id（KILL QUERY 用）/ query_id（执行/查询 ID）/ conn_id（连接 ID）/ app / pid /
// user（用户名）/ end_point（客户端端点）/ create_time（创建时间，不可变，用作游标排序键）/
// exec_usec（已执行时长，微秒）/ stable_query（是否超级表查询）/ sub_query（是否子查询）/
// sql（SQL 文本）/ user_app / user_ip / phase_state（当前阶段状态）。
type runningQueryRow struct {
	// KillID perf_queries.kill_id，KILL QUERY 可使用的 ID。
	KillID any `db:"kill_id"`
	// QueryID perf_queries.query_id，执行/查询 ID。
	QueryID any `db:"query_id"`
	// ConnID perf_queries.conn_id，连接 ID。
	ConnID any `db:"conn_id"`
	// App perf_queries.app，应用名。
	App any `db:"app"`
	// PID perf_queries.pid，应用进程号。
	PID any `db:"pid"`
	// User perf_queries.user，用户名。
	User any `db:"user"`
	// EndPoint perf_queries.end_point，客户端端点地址。
	EndPoint any `db:"end_point"`
	// CreateTime perf_queries.create_time，查询创建时间。
	CreateTime any `db:"create_time"`
	// ExecUsec perf_queries.exec_usec，已执行时长（微秒）。
	ExecUsec any `db:"exec_usec"`
	// StableQuery perf_queries.stable_query，是否超级表查询。
	StableQuery any `db:"stable_query"`
	// SubQuery perf_queries.sub_query，是否子查询。
	SubQuery any `db:"sub_query"`
	// SQL perf_queries.sql，正在执行的 SQL 文本。
	SQL any `db:"sql"`
	// UserApp perf_queries.user_app，用户侧应用名。
	UserApp any `db:"user_app"`
	// UserIP perf_queries.user_ip，用户侧 IP。
	UserIP any `db:"user_ip"`
	// PhaseState perf_queries.phase_state，当前阶段状态描述。
	PhaseState any `db:"phase_state"`
}

// countRow 聚合查询扫描行。
type countRow struct {
	// Count COUNT(*) 聚合结果。
	Count any `db:"row_count"`
	// MaxExecUsec MAX(exec_usec) 聚合结果，无执行中查询时为 0（SQL 中 COALESCE 兜底）。
	MaxExecUsec any `db:"max_exec_usec"`
}

// ClusterStatus 读取集群信息、DNode 与 MNode 列表。
func (d *DB) ClusterStatus(ctx context.Context) (*ClusterStatus, error) {
	status := &ClusterStatus{}

	// 1) 集群概要：ins_cluster 只取最新一行，字段含义见 clusterRow。
	clusterQuery := d.SelectFrom("information_schema.ins_cluster").
		Select(
			goqu.C("id"),
			goqu.C("name"),
			goqu.C("uptime"),
			goqu.C("create_time"),
			goqu.C("version"),
			goqu.C("expire_time"),
		).
		Limit(1)
	var clusterRows []clusterRow
	if err := d.ScanStructs(ctx, clusterQuery, &clusterRows); err != nil {
		return nil, fmt.Errorf("tsdbx cluster status: %w", err)
	}
	if len(clusterRows) > 0 {
		row := clusterRows[0]
		status.Cluster = &ClusterInfo{
			ID:            anyString(row.ID),
			Name:          anyString(row.Name),
			UptimeSeconds: anyInt64(row.Uptime),
			CreateTime:    anyTime(row.CreateTime),
			Version:       anyString(row.Version),
			ExpireTime:    anyTime(row.ExpireTime),
		}
	}

	// 2) 数据节点列表：按 id 升序返回全部 DNode，包含离线节点（status 由调用方展示）。
	dnodeQuery := d.SelectFrom("information_schema.ins_dnodes").
		Select(
			goqu.C("id"),
			goqu.C("endpoint"),
			goqu.C("vnodes"),
			goqu.C("support_vnodes"),
			goqu.C("status"),
			goqu.C("create_time"),
			goqu.C("reboot_time"),
			goqu.C("note"),
		).
		Order(goqu.C("id").Asc())
	var dnodeRows []dnodeRow
	if err := d.ScanStructs(ctx, dnodeQuery, &dnodeRows); err != nil {
		return nil, fmt.Errorf("tsdbx cluster status: list dnodes: %w", err)
	}
	status.Dnodes = make([]DnodeInfo, 0, len(dnodeRows))
	for _, row := range dnodeRows {
		status.Dnodes = append(status.Dnodes, DnodeInfo{
			ID:            anyInt32(row.ID),
			Endpoint:      anyString(row.Endpoint),
			Status:        anyString(row.Status),
			Vnodes:        anyInt32(row.Vnodes),
			SupportVnodes: anyInt32(row.SupportVnodes),
			CreateTime:    anyTime(row.CreateTime),
			RebootTime:    anyTime(row.RebootTime),
			Note:          anyString(row.Note),
		})
	}

	// 3) 管理节点列表：按 id 升序，role=leader 的即当前 master MNode。
	mnodeQuery := d.SelectFrom("information_schema.ins_mnodes").
		Select(
			goqu.C("id"),
			goqu.C("endpoint"),
			goqu.C("role"),
			goqu.C("status"),
			goqu.C("create_time"),
			goqu.C("role_time"),
		).
		Order(goqu.C("id").Asc())
	var mnodeRows []mnodeRow
	if err := d.ScanStructs(ctx, mnodeQuery, &mnodeRows); err != nil {
		return nil, fmt.Errorf("tsdbx cluster status: list mnodes: %w", err)
	}
	status.Mnodes = make([]MnodeInfo, 0, len(mnodeRows))
	for _, row := range mnodeRows {
		status.Mnodes = append(status.Mnodes, MnodeInfo{
			ID:         anyInt32(row.ID),
			Endpoint:   anyString(row.Endpoint),
			Role:       anyString(row.Role),
			Status:     anyString(row.Status),
			CreateTime: anyTime(row.CreateTime),
			RoleTime:   anyTime(row.RoleTime),
		})
	}
	return status, nil
}

// VGroups 读取当前业务库的 VGroup 状态，按 vgroup_id 升序。
func (d *DB) VGroups(ctx context.Context) ([]VGroupInfo, error) {
	// 仅查询当前库的 VGroup；v1~v4 四组 dnode/status 用于统计副本数与识别 leader。
	// tables 是关键字列，goqu 会渲染为反引号标识符。
	query := d.SelectFrom("information_schema.ins_vgroups").
		Select(
			goqu.C("vgroup_id"),
			goqu.C("tables"),
			goqu.C("is_ready"),
			goqu.C("v1_dnode"),
			goqu.C("v1_status"),
			goqu.C("v2_dnode"),
			goqu.C("v2_status"),
			goqu.C("v3_dnode"),
			goqu.C("v3_status"),
			goqu.C("v4_dnode"),
			goqu.C("v4_status"),
		).
		Where(goqu.C("db_name").Eq(d.dbName)).
		Order(goqu.C("vgroup_id").Asc())
	var rows []vgroupRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx vgroups: %w", err)
	}
	items := make([]VGroupInfo, 0, len(rows))
	for _, row := range rows {
		item := VGroupInfo{
			VGroupID:   anyInt32(row.VgroupID),
			TableCount: anyInt64(row.Tables),
			Ready:      anyBool(row.IsReady),
		}
		for _, vnode := range [][2]any{
			{row.V1Dnode, row.V1Status},
			{row.V2Dnode, row.V2Status},
			{row.V3Dnode, row.V3Status},
			{row.V4Dnode, row.V4Status},
		} {
			dnode := anyInt32(vnode[0])
			status := anyString(vnode[1])
			if dnode > 0 {
				item.VnodeCount++
			}
			if strings.EqualFold(status, "leader") && dnode > 0 {
				item.LeaderDnode = dnode
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// AppStats 读取 performance_schema.perf_apps 全部应用，按 app_id 升序。
//
// 返回的是集群全局累计值，调用方做汇总统计时使用该全量接口；分页展示使用 AppStatsPage。
func (d *DB) AppStats(ctx context.Context) ([]AppStat, error) {
	return d.queryAppStats(ctx, 0, 0)
}

// AppStatsPage 按 app_id 升序做常规分页读取应用。
//
// offset 为从 0 开始的行偏移，limit 必须大于 0；返回顺序固定为 app_id ASC。
func (d *DB) AppStatsPage(ctx context.Context, offset, limit int) ([]AppStat, error) {
	if offset < 0 || limit <= 0 {
		return nil, fmt.Errorf("tsdbx app stats: invalid page offset=%d limit=%d", offset, limit)
	}
	return d.queryAppStats(ctx, offset, limit)
}

// queryAppStats 查询 perf_apps；limit<=0 表示不限行数，offset 仅在 limit>0 时生效。
func (d *DB) queryAppStats(ctx context.Context, offset, limit int) ([]AppStat, error) {
	// perf_apps 每个应用（客户端进程）一行，按主键 app_id 升序分页。
	ds := d.SelectFrom("performance_schema.perf_apps").
		Select(
			goqu.C("app_id"),
			goqu.C("ip"),
			goqu.C("pid"),
			goqu.C("name"),
			goqu.C("start_time"),
			goqu.C("insert_req"),
			goqu.C("insert_row"),
			goqu.C("insert_time"),
			goqu.C("insert_bytes"),
			goqu.C("fetch_bytes"),
			goqu.C("query_time"),
			goqu.C("slow_query"),
			goqu.C("total_req"),
			goqu.C("current_req"),
			goqu.C("last_access"),
		).
		Order(goqu.C("app_id").Asc())
	if limit > 0 {
		ds = ds.Limit(uint(limit))
		if offset > 0 {
			ds = ds.Offset(uint(offset))
		}
	}
	var rows []appStatRow
	if err := d.ScanStructs(ctx, ds, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx app stats: %w", err)
	}
	items := make([]AppStat, 0, len(rows))
	for _, row := range rows {
		items = append(items, AppStat{
			AppID:       anyString(row.AppID),
			IP:          anyString(row.IP),
			PID:         anyInt32(row.PID),
			Name:        anyString(row.Name),
			StartTime:   anyTime(row.StartTime),
			LastAccess:  anyTime(row.LastAccess),
			InsertReq:   anyInt64(row.InsertReq),
			InsertRow:   anyInt64(row.InsertRow),
			InsertTime:  anyMicroDuration(row.InsertTimeUs),
			InsertBytes: anyInt64(row.InsertBytes),
			FetchBytes:  anyInt64(row.FetchBytes),
			QueryTime:   anyMicroDuration(row.QueryTimeUs),
			SlowQuery:   anyInt64(row.SlowQuery),
			TotalReq:    anyInt64(row.TotalReq),
			CurrentReq:  anyInt32(row.CurrentReq),
		})
	}
	return items, nil
}

// CountApps 返回当前 perf_apps 应用（客户端进程）数量。
func (d *DB) CountApps(ctx context.Context) (int64, error) {
	// perf_apps 行数即当前接入应用（客户端进程）数。
	query := d.SelectFrom("performance_schema.perf_apps").
		Select(goqu.L("COUNT(*)").As("row_count"))
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return 0, fmt.Errorf("tsdbx app count: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return anyInt64(rows[0].Count), nil
}

// ConnectionCount 返回当前数据库连接数（performance_schema.perf_connections 行数）。
func (d *DB) ConnectionCount(ctx context.Context) (int64, error) {
	// perf_connections 每个当前连接一行（含 taosAdapter 连接池连接），行数即集群当前连接数。
	query := d.SelectFrom("performance_schema.perf_connections").
		Select(goqu.L("COUNT(*)").As("row_count"))
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return 0, fmt.Errorf("tsdbx connection count: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return anyInt64(rows[0].Count), nil
}

// RunningQuerySummary 返回当前正在执行的 SQL/操作总数与最大已执行时长。
func (d *DB) RunningQuerySummary(ctx context.Context) (RunningQuerySummary, error) {
	// perf_queries 含当前正在执行的写入、查询、删除等 SQL 操作；无操作时 COUNT=0、MAX 为 NULL，用 COALESCE 归零。
	query := d.SelectFrom("performance_schema.perf_queries").
		Select(
			goqu.L("COUNT(*)").As("row_count"),
			goqu.L("COALESCE(MAX(exec_usec), 0)").As("max_exec_usec"),
		)
	var rows []countRow
	if err := d.ScanStructs(ctx, query, &rows); err != nil {
		return RunningQuerySummary{}, fmt.Errorf("tsdbx running query summary: %w", err)
	}
	if len(rows) == 0 {
		return RunningQuerySummary{}, nil
	}
	return RunningQuerySummary{
		Count:   anyInt64(rows[0].Count),
		MaxExec: anyMicroDuration(rows[0].MaxExecUsec),
	}, nil
}

// RunningQueriesAfter 按 create_time 升序、query_id 升序做 keyset 分页读取当前正在执行的 SQL/操作。
//
// 使用不可变的 create_time 作为主排序键（同一时刻等价于已执行时长从长到短），
// 避免 exec_usec 随查询运行不断增长导致翻页游标漂移；afterCreateTime 为零值时表示第一页。
// limit 必须大于 0，由调用方额外多取 1 行自行判断是否还有下一页。
func (d *DB) RunningQueriesAfter(ctx context.Context, afterCreateTime time.Time, afterQueryID string, limit int) ([]RunningQuery, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("tsdbx running queries: limit must be positive")
	}
	// perf_queries 当前正在执行的 SQL/操作：按 (create_time ASC, query_id ASC) 游标翻页。
	// 游标条件 (create_time > 游标时间) OR (create_time = 游标时间 AND query_id > 游标ID)，
	// 时间使用微秒精度文本与库内 TIMESTAMP 比较，避免 exec_usec 增长导致游标漂移。
	ds := d.SelectFrom("performance_schema.perf_queries").
		Select(
			goqu.C("kill_id"),
			goqu.C("query_id"),
			goqu.C("conn_id"),
			goqu.C("app"),
			goqu.C("pid"),
			goqu.C("user"),
			goqu.C("end_point"),
			goqu.C("create_time"),
			goqu.C("exec_usec"),
			goqu.C("stable_query"),
			goqu.C("sub_query"),
			goqu.C("sql"),
			goqu.C("user_app"),
			goqu.C("user_ip"),
			goqu.C("phase_state"),
		).
		Order(goqu.C("create_time").Asc(), goqu.C("query_id").Asc()).
		Limit(uint(limit))
	if !afterCreateTime.IsZero() {
		// 游标保存的是 Unix 微秒，必须按业务时区（carbonx 默认 Asia/Shanghai）格式化，
		// 避免解码后的 time.Time 使用进程本地时区导致条件整体偏移。
		ts := carbonx.FormatUnixMicro(afterCreateTime.UnixMicro())
		ds = ds.Where(goqu.Or(
			goqu.C("create_time").Gt(ts),
			goqu.And(
				goqu.C("create_time").Eq(ts),
				goqu.C("query_id").Gt(afterQueryID),
			),
		))
	}
	var rows []runningQueryRow
	if err := d.ScanStructs(ctx, ds, &rows); err != nil {
		return nil, fmt.Errorf("tsdbx running queries: %w", err)
	}
	items := make([]RunningQuery, 0, len(rows))
	for _, row := range rows {
		items = append(items, RunningQuery{
			KillID:      anyString(row.KillID),
			QueryID:     anyString(row.QueryID),
			ConnID:      anyInt64(row.ConnID),
			App:         anyString(row.App),
			PID:         anyInt32(row.PID),
			User:        anyString(row.User),
			EndPoint:    anyString(row.EndPoint),
			CreateTime:  anyTime(row.CreateTime),
			ExecTime:    anyMicroDuration(row.ExecUsec),
			StableQuery: anyBool(row.StableQuery),
			SubQuery:    anyBool(row.SubQuery),
			SQL:         anyString(row.SQL),
			UserApp:     anyString(row.UserApp),
			UserIP:      anyString(row.UserIP),
			PhaseState:  anyString(row.PhaseState),
		})
	}
	return items, nil
}

// anyString 把驱动返回的任意列值转为字符串，NULL 返回空串。
func anyString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	case uint64:
		return strconv.FormatUint(v, 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case int:
		return strconv.Itoa(v)
	case time.Time:
		return carbonx.FormatDateTimeOrEmpty(v)
	default:
		return fmt.Sprint(v)
	}
}

// anyInt64 把驱动返回的任意列值转为 int64，NULL 返回 0。
func anyInt64(value any) int64 {
	n, _ := toInt64(value)
	return n
}

// anyFloat64 把驱动返回的任意列值转为 float64，NULL 返回 0。
func anyFloat64(value any) float64 {
	n, _ := toFloat64(value)
	return n
}

// diskUsageKBToBytes ins_disk_usage 各占用列单位为 KB，换算为字节使用的系数。
const diskUsageKBToBytes = int64(1024)

// kbToBytes 把 ins_disk_usage 返回的 KB 数值转换为字节，NULL 返回 0。
func kbToBytes(value any) int64 {
	return anyInt64(value) * diskUsageKBToBytes
}

// anyInt32 把驱动返回的任意列值转为 int32，并钳制到 int32 范围。
func anyInt32(value any) int32 {
	n := anyInt64(value)
	if n > int64(^uint32(0)>>1) {
		return int32(^uint32(0) >> 1)
	}
	if n < -int64(^uint32(0)>>1)-1 {
		return -int32(^uint32(0)>>1) - 1
	}
	return int32(n)
}

// anyBool 把驱动返回的任意列值转为 bool，NULL 返回 false。
func anyBool(value any) bool {
	b, _ := toBool(value)
	return b
}

// anyTime 把驱动返回的任意列值转为时间，NULL 返回零值。
func anyTime(value any) time.Time {
	switch v := value.(type) {
	case nil:
		return time.Time{}
	case time.Time:
		return v
	case string:
		return parseDBTime(v)
	case []byte:
		return parseDBTime(string(v))
	default:
		return time.Time{}
	}
}

// parseDBTime 解析数据库返回的时间文本。
// ws 驱动对 TIMESTAMP 直接返回 time.Time，字符串路径用于兼容 REST/文本通道。
func parseDBTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	if parsed, err := carbonx.ParseDateTime(value); err == nil {
		return parsed
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed
	}
	return time.Time{}
}

// anyMicroDuration 把微秒整数转为 time.Duration，NULL 返回 0。
func anyMicroDuration(value any) time.Duration {
	return time.Duration(anyInt64(value)) * time.Microsecond
}
