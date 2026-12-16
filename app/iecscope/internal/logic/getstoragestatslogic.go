package logic

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

const (
	// 存储统计以最新版 TDengine 为唯一基线（当前 3.4.4.2；3.3.8.8 起已提供
	// information_schema.ins_disk_usage）。不实现旧版本系统表缺失时的兼容/降级路径，
	// 磁盘统计查询失败会让整个请求失败。
	// defaultMetricsTimeout 单张超表数据指标默认超时。
	// 实测 1.1 万子表、3000 万行冷扫描约 22s（数据块未命中缓存），
	// 须大于该耗时且小于服务端总体 30s Timeout，否则 COUNT(*) 结果会被判超时。
	defaultMetricsTimeout = 25 * time.Second
	// maxMetricsTimeout 单张超表数据指标最大超时，必须小于服务端总体 Timeout。
	maxMetricsTimeout = 25 * time.Second
	// metricsConcurrency 数据指标并发上限：COUNT/FIRST/LAST 会扫描数据块，
	// 并发过高会同时给多个 vgroup 施压；8 路可让 13 张超表两批跑完，
	// 同时保留连接池余量（taos 默认 MaxOpenConns=16）。
	metricsConcurrency = 8
)

// stableNamePattern 校验超表名，只允许字母、数字与下划线，且不能以数字开头。
// 超表名来自 information_schema，仍做一次校验，避免异常名称进入 SQL 构造。
var stableNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// GetStorageStatsLogic 时序库存储与运维统计。
type GetStorageStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetStorageStatsLogic 创建存储统计。
func NewGetStorageStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetStorageStatsLogic {
	return &GetStorageStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// storageDatabaseRow information_schema.ins_databases 查询结果。
type storageDatabaseRow struct {
	// Name 数据库名。
	Name string `db:"name"`
	// Status 数据库状态。
	Status string `db:"status"`
	// CreateTime 创建时间。
	CreateTime any `db:"create_time"`
	// Vgroups 虚拟节点组数量。
	Vgroups any `db:"vgroups"`
	// NTables 子表总数。
	NTables any `db:"ntables"`
	// Replica 副本数。
	Replica any `db:"replica"`
	// Precision 时间戳精度。
	Precision string `db:"precision"`
	// Keep 数据文件保留周期。
	Keep string `db:"keep"`
	// Duration 数据文件切分跨度。
	Duration string `db:"duration"`
	// Comp 压缩级别。
	Comp any `db:"comp"`
	// WalLevel WAL 级别。
	WalLevel any `db:"wal_level"`
	// SingleStable 是否单列模式。
	SingleStable any `db:"single_stable"`
}

// stableSchemaRow information_schema.ins_stables 查询结果。
type stableSchemaRow struct {
	// StableName 超表名。
	StableName string `db:"stable_name"`
	// ColumnCount 普通列数量。
	ColumnCount any `db:"columns"`
	// TagCount 标签数量。
	TagCount any `db:"tags"`
	// LastUpdate 结构最后变更时间。
	LastUpdate any `db:"last_update"`
}

// stableTableCountRow information_schema.ins_tables 按超表聚合的子表数量。
type stableTableCountRow struct {
	// StableName 超表名。
	StableName string `db:"stable_name"`
	// TableCount 子表数量。
	TableCount any `db:"table_count"`
}

// diskUsageRow information_schema.ins_disk_usage 按库汇总的磁盘占用。
type diskUsageRow struct {
	// WalBytes WAL 占用。
	WalBytes any `db:"wal_bytes"`
	// DataBytes TSDB 数据文件占用。
	DataBytes any `db:"data_bytes"`
	// TableMetaBytes 表元数据占用。
	TableMetaBytes any `db:"table_meta_bytes"`
	// CacheBytes 缓存占用。
	CacheBytes any `db:"cache_bytes"`
	// SsBytes 预计算/流计算存储占用。
	SsBytes any `db:"ss_bytes"`
	// RawDataBytes 原始数据占用。
	RawDataBytes any `db:"raw_data_bytes"`
}

// stableMetricsRow 单张超表的数据指标查询结果。
type stableMetricsRow struct {
	// RowCount 数据行数。
	RowCount any `db:"row_count"`
	// FirstTs 最早数据时间。
	FirstTs any `db:"first_ts"`
	// LastTs 最新数据时间。
	LastTs any `db:"last_ts"`
}

// GetStorageStats 返回数据库概览、各超表子表数量与磁盘占用；
// include_data_metrics=true 时额外统计每张超表的行数与首末时间。
func (l *GetStorageStatsLogic) GetStorageStats(in *iecscope.GetStorageStatsReq) (*iecscope.GetStorageStatsRes, error) {
	started := time.Now()
	stable := strings.TrimSpace(in.GetStable())
	if stable != "" && !stableNamePattern.MatchString(stable) {
		return nil, paramInvalid("stable 不合法")
	}
	timeout := defaultMetricsTimeout
	if in.GetMetricsTimeoutMs() > 0 {
		timeout = time.Duration(in.GetMetricsTimeoutMs()) * time.Millisecond
	}
	if timeout > maxMetricsTimeout {
		return nil, paramRange("metricsTimeoutMs 最大为 %d", maxMetricsTimeout.Milliseconds())
	}

	database, err := l.loadDatabase()
	if err != nil {
		return nil, dbError(err)
	}
	schemas, err := l.loadStableSchemas()
	if err != nil {
		return nil, dbError(err)
	}
	tableCounts, err := l.loadTableCounts()
	if err != nil {
		return nil, dbError(err)
	}

	// stable_count 始终是数据库真实超表总数，不随 stable 过滤变化；
	// 过滤只影响 stables 列表的返回内容。
	database.StableCount = int64(len(schemas))
	items := make([]*iecscope.StableStats, 0, len(schemas))
	for _, row := range schemas {
		if stable != "" && row.StableName != stable {
			continue
		}
		// 业务说明与超表目录共用 rawpoint 定义，避免两处注释漂移；
		// 未在 rawpoint 注册的库表（例如历史遗留表）只返回空说明。
		comment := ""
		if schema, ok := rawpoint.SchemaOf(row.StableName); ok {
			comment = schema.Comment
		}
		items = append(items, &iecscope.StableStats{
			Stable:      row.StableName,
			Comment:     comment,
			ColumnCount: valueInt32(row.ColumnCount),
			TagCount:    valueInt32(row.TagCount),
			TableCount:  tableCounts[row.StableName],
			LastUpdate:  formatSecondTime(valueTime(row.LastUpdate)),
		})
	}

	res := &iecscope.GetStorageStatsRes{Database: database, Stables: items}
	if in.GetIncludeDataMetrics() && len(items) > 0 {
		res.Partial = l.fillDataMetrics(items, timeout)
	} else {
		for _, item := range items {
			item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_SKIPPED
		}
	}
	res.ElapsedMs = time.Since(started).Milliseconds()

	l.Infof("storage stats | db=%s stable=%q stables=%d tables=%d metrics=%v partial=%v elapsed=%dms",
		database.GetName(), stable, len(items), database.GetTableCount(),
		in.GetIncludeDataMetrics(), res.GetPartial(), res.GetElapsedMs())
	return res, nil
}

// loadDatabase 读取数据库配置、磁盘占用与节点状态。
func (l *GetStorageStatsLogic) loadDatabase() (*iecscope.StorageDatabase, error) {
	db := l.svcCtx.DB
	query := db.SelectFrom("information_schema.ins_databases").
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
		Where(goqu.C("name").Eq(db.DBName())).
		Limit(1)
	var rows []storageDatabaseRow
	if err := db.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("数据库 %s 不存在", db.DBName())
	}
	row := rows[0]
	database := &iecscope.StorageDatabase{
		Name:         row.Name,
		Status:       row.Status,
		CreateTime:   formatSecondTime(valueTime(row.CreateTime)),
		TableCount:   valueInt64(row.NTables),
		VgroupCount:  valueInt32(row.Vgroups),
		Replica:      valueInt32(row.Replica),
		Precision:    row.Precision,
		Keep:         row.Keep,
		Duration:     row.Duration,
		Comp:         valueInt32(row.Comp),
		WalLevel:     valueInt32(row.WalLevel),
		SingleStable: valueBool(row.SingleStable),
	}

	// 版本为辅助信息，查询失败只记录日志，不影响存储统计主流程。
	if versionRows, err := db.QuerySQL(l.ctx, "SELECT SERVER_VERSION() AS version"); err == nil && len(versionRows) > 0 {
		database.Version = valueString(versionRows[0]["version"])
	} else if err != nil {
		l.Errorf("storage stats | 查询 TDengine 版本失败: %v", err)
	}

	disk, err := l.loadDiskUsage()
	if err != nil {
		return nil, err
	}
	database.RawDataBytes = valueInt64(disk.RawDataBytes)
	database.DataBytes = valueInt64(disk.DataBytes)
	database.WalBytes = valueInt64(disk.WalBytes)
	database.TableMetaBytes = valueInt64(disk.TableMetaBytes)
	database.CacheBytes = valueInt64(disk.CacheBytes)
	database.SsBytes = valueInt64(disk.SsBytes)
	// raw_data 是压缩前的原始数据量，data1~data3 才是落盘的数据文件占用，
	// 两者相加会重复计算，因此磁盘合计只统计真实落盘项。
	database.TotalBytes = database.DataBytes + database.WalBytes +
		database.TableMetaBytes + database.CacheBytes + database.SsBytes

	// 节点状态为辅助信息，查询失败只记录日志，不影响存储统计主流程。
	dnodeRows, err := db.QuerySQL(l.ctx, "SELECT status FROM information_schema.ins_dnodes")
	if err != nil {
		l.Errorf("storage stats | 查询数据节点失败: %v", err)
	} else {
		database.DnodeCount = int32(len(dnodeRows))
		var ready int32
		for _, dnode := range dnodeRows {
			if strings.EqualFold(valueString(dnode["status"]), "ready") {
				ready++
			}
		}
		database.DnodeReadyCount = ready
	}
	return database, nil
}

// loadDiskUsage 汇总当前库全部 vgroup 的磁盘占用。
func (l *GetStorageStatsLogic) loadDiskUsage() (diskUsageRow, error) {
	query := l.svcCtx.DB.SelectFrom("information_schema.ins_disk_usage").
		Select(
			goqu.L("COALESCE(SUM(wal_size), 0)").As("wal_bytes"),
			// 分段值理论上非 NULL，但任一列为 NULL 会让整行求和变 NULL 并被 SUM 丢弃，
			// 这里逐列兜底，避免磁盘占用被低估。
			goqu.L("COALESCE(SUM(COALESCE(data1, 0) + COALESCE(data2, 0) + COALESCE(data3, 0)), 0)").As("data_bytes"),
			goqu.L("COALESCE(SUM(table_meta), 0)").As("table_meta_bytes"),
			goqu.L("COALESCE(SUM(cache_rdb), 0)").As("cache_bytes"),
			goqu.L("COALESCE(SUM(ss), 0)").As("ss_bytes"),
			goqu.L("COALESCE(SUM(raw_data), 0)").As("raw_data_bytes"),
		).
		Where(goqu.C("db_name").Eq(l.svcCtx.DB.DBName()))
	var rows []diskUsageRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return diskUsageRow{}, err
	}
	if len(rows) == 0 {
		return diskUsageRow{}, nil
	}
	return rows[0], nil
}

// loadStableSchemas 读取当前库全部超表结构元数据。
// ins_stables 规模与超表数量同级（当前 13 行），全量读取后在内存过滤，
// 避免 stable_count 因过滤请求而失真。
func (l *GetStorageStatsLogic) loadStableSchemas() ([]stableSchemaRow, error) {
	query := l.svcCtx.DB.SelectFrom("information_schema.ins_stables").
		Select(
			goqu.C("stable_name"),
			goqu.C("columns"),
			goqu.C("tags"),
			goqu.C("last_update"),
		).
		Where(goqu.C("db_name").Eq(l.svcCtx.DB.DBName())).
		Order(goqu.C("stable_name").Asc())
	var rows []stableSchemaRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// loadTableCounts 单次聚合全部超表的子表数量，避免逐表查询 information_schema。
func (l *GetStorageStatsLogic) loadTableCounts() (map[string]int64, error) {
	query := l.svcCtx.DB.SelectFrom("information_schema.ins_tables").
		Select(
			goqu.C("stable_name"),
			goqu.L("COUNT(*)").As("table_count"),
		).
		Where(goqu.C("db_name").Eq(l.svcCtx.DB.DBName())).
		GroupBy(goqu.C("stable_name"))
	var rows []stableTableCountRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.StableName] = valueInt64(row.TableCount)
	}
	return counts, nil
}

// fillDataMetrics 并行统计各超表的行数与首末时间。
//
// 单表失败或超时只影响该行，返回 true 表示结果不完整。
// 每张超表使用独立超时，避免某一张大表拖垮整个请求。
func (l *GetStorageStatsLogic) fillDataMetrics(items []*iecscope.StableStats, timeout time.Duration) bool {
	g, gctx := errgroup.WithContext(l.ctx)
	g.SetLimit(metricsConcurrency)
	failed := make([]bool, len(items))

	for i, item := range items {
		i, item := i, item
		g.Go(func() error {
			if !stableNamePattern.MatchString(item.GetStable()) {
				item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_ERROR
				item.MetricsError = "超表名不合法"
				failed[i] = true
				return nil
			}

			started := time.Now()
			ctx, cancel := context.WithTimeout(gctx, timeout)
			defer cancel()
			query := l.svcCtx.DB.From(item.GetStable()).
				Select(
					goqu.L("COUNT(*)").As("row_count"),
					goqu.L("FIRST(ts)").As("first_ts"),
					goqu.L("LAST(ts)").As("last_ts"),
				)
			var rows []stableMetricsRow
			err := l.svcCtx.DB.ScanStructs(ctx, query, &rows)
			item.MetricsElapsedMs = time.Since(started).Milliseconds()
			if err != nil {
				if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
					item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_TIMEOUT
					item.MetricsError = "数据指标统计超时"
				} else {
					item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_ERROR
					item.MetricsError = err.Error()
				}
				failed[i] = true
				return nil
			}
			if len(rows) > 0 {
				item.RowCount = valueInt64(rows[0].RowCount)
				item.FirstTs = formatSecondTime(valueTime(rows[0].FirstTs))
				item.LastTs = formatSecondTime(valueTime(rows[0].LastTs))
			}
			item.MetricsStatus = iecscope.DataMetricsStatus_DATA_METRICS_STATUS_OK
			return nil
		})
	}
	_ = g.Wait()

	for _, fail := range failed {
		if fail {
			return true
		}
	}
	return false
}
