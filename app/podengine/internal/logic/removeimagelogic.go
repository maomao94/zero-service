package logic

import (
	"context"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/image"
	"github.com/zeromicro/go-zero/core/logx"
)

type RemoveImageLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRemoveImageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RemoveImageLogic {
	return &RemoveImageLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RemoveImage 删除镜像。
func (l *RemoveImageLogic) RemoveImage(in *podengine.RemoveImageReq) (*podengine.RemoveImageRes, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	_, err := dockerClient.ImageRemove(l.ctx, in.Id, image.RemoveOptions{
		Force:         in.Force,
		PruneChildren: in.PruneChildren,
	})
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "image: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to remove image")
	}

	return &podengine.RemoveImageRes{}, nil
}
