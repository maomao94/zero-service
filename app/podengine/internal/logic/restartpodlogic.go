package logic

import (
	"context"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/zeromicro/go-zero/core/logx"
)

type RestartPodLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRestartPodLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RestartPodLogic {
	return &RestartPodLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RestartPodLogic) RestartPod(in *podengine.RestartPodReq) (*podengine.RestartPodRes, error) {
	err := in.Validate()
	if err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	options := container.StopOptions{}
	if in.TimeoutSeconds > 0 {
		timeout := int(in.TimeoutSeconds)
		options.Timeout = &timeout
	}

	err = dockerClient.ContainerRestart(l.ctx, in.Id, options)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "container: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to restart container")
	}

	containerInfo, err := dockerClient.ContainerInspect(l.ctx, in.Id)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect container after restart")
	}

	return &podengine.RestartPodRes{
		Pod: buildPodFromInspect(containerInfo, resolveNodeName(in.Node)),
	}, nil
}
