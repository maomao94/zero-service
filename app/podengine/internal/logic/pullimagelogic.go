package logic

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/docker/docker/api/types/image"
	"github.com/zeromicro/go-zero/core/logx"
)

type PullImageLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPullImageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PullImageLogic {
	return &PullImageLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// PullImage 从镜像仓库拉取镜像。
func (l *PullImageLogic) PullImage(in *podengine.PullImageReq) (*podengine.PullImageRes, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	reader, err := dockerClient.ImagePull(l.ctx, in.Reference, image.PullOptions{Platform: in.Platform})
	if err != nil {
		l.Errorf("Failed to pull image %s: %v", in.Reference, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to pull image")
	}
	defer reader.Close()

	// 拉取流必须在当前请求内读完，否则镜像不会完整落盘。
	if err := consumeImagePullStream(reader); err != nil {
		l.Errorf("Failed to consume pull stream %s: %v", in.Reference, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to pull image")
	}

	inspect, err := dockerClient.ImageInspect(l.ctx, in.Reference)
	if err != nil {
		l.Errorf("Failed to inspect image %s: %v", in.Reference, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect image")
	}

	return &podengine.PullImageRes{
		Reference: in.Reference,
		ImageId:   inspect.ID,
		Digests:   inspect.RepoDigests,
	}, nil
}

// consumeImagePullStream 读取 Docker 拉取进度流，并在流内出现错误时返回。
// 只解析 error/errorDetail 字段，避免引入额外的进度条依赖。
func consumeImagePullStream(reader io.Reader) error {
	decoder := json.NewDecoder(reader)
	for {
		var message struct {
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := decoder.Decode(&message); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if message.Error != "" {
			return errors.New(message.Error)
		}
		if message.ErrorDetail != nil && message.ErrorDetail.Message != "" {
			return errors.New(message.ErrorDetail.Message)
		}
	}
}
