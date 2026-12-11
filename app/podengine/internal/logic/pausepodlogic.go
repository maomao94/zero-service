package logic

import (
	"context"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/containerd/errdefs"
	"github.com/zeromicro/go-zero/core/logx"
)

type PausePodLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPausePodLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PausePodLogic {
	return &PausePodLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// PausePod 暂停运行中的容器。
func (l *PausePodLogic) PausePod(in *podengine.PausePodReq) (*podengine.PausePodRes, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	if err := dockerClient.ContainerPause(l.ctx, in.Id); err != nil {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "container: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to pause container")
	}

	containerInfo, err := dockerClient.ContainerInspect(l.ctx, in.Id)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect container after pause")
	}
	return &podengine.PausePodRes{
		Pod: buildPodFromInspect(containerInfo, resolveNodeName(in.Node)),
	}, nil
}
