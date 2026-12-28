package logic

import (
	"context"
	"math"
	"regexp"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

// stableNamePattern 校验超表名，只允许字母、数字与下划线，且不能以数字开头。
// 超表名来自 information_schema，仍做一次校验，避免异常名称进入 SQL 构造。
var stableNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// normalizeStableNames 去空白、去重并校验超表名集合。
func normalizeStableNames(values []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !stableNamePattern.MatchString(value) {
			return nil, paramInvalid("stables 包含非法超表名")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

// ListStableStatsLogic 超表元数据明细。
//
// SQL 已封装在 common/tsdbx.DB.ListStableMetadata：
// ins_stables 读取列数/标签数/结构更新时间，ins_tables 按 stable_name 分组 COUNT(*) 取每张超表的子表数；
// 本层只做 stable 过滤、业务注释回填与协议映射。
type ListStableStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListStableStatsLogic 创建超表明细查询。
func NewListStableStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListStableStatsLogic {
	return &ListStableStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListStableStats 返回超表列/标签数、子表数量与结构更新时间，支持 stables 精确过滤。
func (l *ListStableStatsLogic) ListStableStats(in *iecscope.ListStableStatsReq) (*iecscope.ListStableStatsRes, error) {
	stableNames, err := normalizeStableNames(in.GetStables())
	if err != nil {
		return nil, err
	}
	stableFilter := make(map[string]struct{}, len(stableNames))
	for _, name := range stableNames {
		stableFilter[name] = struct{}{}
	}

	metas, err := l.svcCtx.DB.ListStableMetadata(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}

	// stable_count 始终是数据库真实超表总数，不随 stables 过滤变化；
	// 过滤只影响 items 列表。
	items := make([]*iecscope.StableStats, 0, len(metas))
	for _, meta := range metas {
		if len(stableFilter) > 0 {
			if _, ok := stableFilter[meta.StableName]; !ok {
				continue
			}
		}
		// 业务说明与超表目录共用 rawpoint 定义，避免两处注释漂移；
		// 未在 rawpoint 注册的库表（例如历史遗留表）只返回空说明。
		comment := ""
		if schema, ok := rawpoint.SchemaOf(meta.StableName); ok {
			comment = schema.Comment
		}
		items = append(items, &iecscope.StableStats{
			Stable:      meta.StableName,
			Comment:     comment,
			ColumnCount: meta.ColumnCount,
			TagCount:    meta.TagCount,
			TableCount:  meta.TableCount,
			LastUpdate:  formatSecondTime(meta.LastUpdate),
		})
	}

	// 逐张超表读取数据块占用与压缩统计；ins_table_fixed_distributed 仅支持
	// db_name + table_name 等值单表查询，适度并发以降低多超表场景的等待时间。
	g, gctx := errgroup.WithContext(l.ctx)
	g.SetLimit(4)
	for _, item := range items {
		item := item
		g.Go(func() error {
			stats, err := l.svcCtx.DB.StableStorageStats(gctx, item.GetStable())
			if err != nil {
				return err
			}
			item.DataSizeBytes = stats.DataSizeBytes
			item.CompressionRatio = stats.CompressionRatio
			if stats.CompressionRatio > 0 {
				item.RawDataSizeBytes = int64(math.Round(float64(stats.DataSizeBytes) * 100 / stats.CompressionRatio))
			}
			item.TotalBlocks = stats.TotalBlocks
			item.AverageBlockSizeBytes = stats.AverageBlockSizeBytes
			item.BlockRows = stats.BlockRows
			item.AvgRowsPerBlock = stats.AvgRowsPerBlock
			item.InMemRows = stats.InMemRows
			item.SttRows = stats.SttRows
			item.TotalFilesets = stats.TotalFilesets
			item.TotalVgroups = stats.TotalVgroups
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, dbError(err)
	}

	return &iecscope.ListStableStatsRes{
		Items:       items,
		StableCount: int64(len(metas)),
	}, nil
}
