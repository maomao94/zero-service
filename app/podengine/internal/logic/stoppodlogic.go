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

type StopPodLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewStopPodLogic(ctx context.Context, svcCtx *svc.ServiceContext) *StopPodLogic {
	return &StopPodLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *StopPodLogic) StopPod(in *podengine.StopPodReq) (*podengine.StopPodRes, error) {
	err := in.Validate()
	if err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	options := container.StopOptions{}
	timeout := int(in.TimeoutSeconds)
	if in.Force {
		timeout = 0
		options.Timeout = &timeout
	} else if in.TimeoutSeconds > 0 {
		options.Timeout = &timeout
	}

	err = dockerClient.ContainerStop(l.ctx, in.Id, options)
	if err != nil && !errdefs.IsNotModified(err) {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "container: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to stop container")
	}

	containerInfo, err := dockerClient.ContainerInspect(l.ctx, in.Id)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect container after stop")
	}
	return &podengine.StopPodRes{
		Pod: buildPodFromInspect(containerInfo, resolveNodeName(in.Node)),
	}, nil
}
