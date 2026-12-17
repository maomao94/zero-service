package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

// GetClusterStatsLogic 集群与节点状态。
type GetClusterStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetClusterStatsLogic 创建集群状态查询。
func NewGetClusterStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetClusterStatsLogic {
	return &GetClusterStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetClusterStats 返回集群信息、DNode/MNode 列表和当前业务库 VGroup 状态。
func (l *GetClusterStatsLogic) GetClusterStats(_ *iecscope.GetClusterStatsReq) (*iecscope.GetClusterStatsRes, error) {
	var (
		status  *tsdbx.ClusterStatus
		vgroups []tsdbx.VGroupInfo
	)
	g, gctx := errgroup.WithContext(l.ctx)
	g.Go(func() error {
		var err error
		status, err = l.svcCtx.DB.ClusterStatus(gctx)
		return err
	})
	g.Go(func() error {
		var err error
		vgroups, err = l.svcCtx.DB.VGroups(gctx)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, dbError(err)
	}
	// 采集时间在全部查询完成后记录，避免多查询耗时导致时间基准偏移。
	return &iecscope.GetClusterStatsRes{
		Cluster:   buildStorageCluster(status),
		Vgroups:   buildStorageVGroups(vgroups),
		SampledAt: carbonx.NowDateTimeMicro(),
	}, nil
}
