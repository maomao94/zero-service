package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// GetStorageStatsLogic 时序库容量与配置概览。
//
// SQL 已封装在 common/tsdbx.DB.DatabaseStorageStats（ins_databases / ins_stables / ins_disk_usage），
// 本层只做协议字段映射；不枚举超表明细、不扫描子表数据。
// 逐表元数据由 ListStableStats 提供，逐表数据行数与首末时间由 GetStableDataMetrics 提供。
type GetStorageStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetStorageStatsLogic 创建容量概览查询。
func NewGetStorageStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetStorageStatsLogic {
	return &GetStorageStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetStorageStats 返回数据库配置、磁盘占用、超表总数与子表总数。
func (l *GetStorageStatsLogic) GetStorageStats(_ *iecscope.GetStorageStatsReq) (*iecscope.GetStorageStatsRes, error) {
	stats, err := l.svcCtx.DB.DatabaseStorageStats(l.ctx)
	if err != nil {
		return nil, dbError(err)
	}
	database := &iecscope.StorageDatabase{
		Name:           stats.Name,
		Status:         stats.Status,
		CreateTime:     formatSecondTime(stats.CreateTime),
		StableCount:    stats.StableCount,
		TableCount:     stats.TableCount,
		VgroupCount:    stats.VGroupCount,
		Replica:        stats.Replica,
		Precision:      stats.Precision,
		Keep:           stats.Keep,
		Duration:       stats.Duration,
		Comp:           stats.Comp,
		WalLevel:       stats.WalLevel,
		SingleStable:   stats.SingleStable,
		RawDataBytes:   stats.RawDataBytes,
		DataBytes:      stats.DataBytes,
		WalBytes:       stats.WalBytes,
		TableMetaBytes: stats.TableMetaBytes,
		CacheBytes:     stats.CacheBytes,
		SsBytes:        stats.SsBytes,
		TotalBytes:     stats.TotalBytes,
	}

	// 版本为辅助信息，查询失败只记录日志，不影响容量统计主流程。
	if version, err := l.svcCtx.DB.ServerVersion(l.ctx); err == nil {
		database.Version = version
	} else {
		l.Errorf("storage stats | 查询 TDengine 版本失败: %v", err)
	}
	return &iecscope.GetStorageStatsRes{Database: database}, nil
}
