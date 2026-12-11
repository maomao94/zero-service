package logic

import (
	"context"
	"strings"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/containerd/errdefs"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetPodStatsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPodStatsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPodStatsLogic {
	return &GetPodStatsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPodStatsLogic) GetPodStats(in *podengine.GetPodStatsReq) (*podengine.GetPodStatsRes, error) {
	err := in.Validate()
	if err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	containerInfo, err := dockerClient.ContainerInspect(l.ctx, in.Id)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "container: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect container")
	}
	if containerInfo.State == nil || !containerInfo.State.Running {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM, "容器未运行，无法获取资源统计")
	}

	containerStats, err := collectContainerStats(
		l.ctx,
		dockerClient,
		containerInfo.ID,
		strings.TrimPrefix(containerInfo.Name, "/"),
	)
	if err != nil {
		if errdefs.IsConflict(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM, "容器未运行，无法获取资源统计")
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to get container stats")
	}

	return &podengine.GetPodStatsRes{
		Stats: containerStats,
	}, nil
}
