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

type GetPodLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPodLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPodLogic {
	return &GetPodLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPodLogic) GetPod(in *podengine.GetPodReq) (*podengine.GetPodRes, error) {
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

	return &podengine.GetPodRes{
		Pod: buildPodFromInspect(containerInfo, resolveNodeName(in.Node)),
	}, nil
}
