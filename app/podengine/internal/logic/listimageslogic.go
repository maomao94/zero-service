package logic

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListImagesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListImagesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListImagesLogic {
	return &ListImagesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListImagesLogic) ListImages(in *podengine.ListImagesReq) (*podengine.ListImagesRes, error) {
	err := in.Validate()
	if err != nil {
		return nil, err
	}

	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	filter := filters.NewArgs()

	if len(in.References) > 0 {
		for _, reference := range in.References {
			filter.Add("reference", reference)
		}
	}

	images, err := dockerClient.ImageList(l.ctx, image.ListOptions{
		All:     true,
		Filters: filter,
	})
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to list images")
	}

	// 列表默认按创建时间倒序，最新构建的镜像排在最前面。
	slices.SortFunc(images, func(a, b image.Summary) int {
		return cmp.Compare(b.Created, a.Created)
	})

	keyword := strings.ToLower(strings.TrimSpace(in.Keyword))
	items := make([]*podengine.ImagePb, 0, len(images))
	for _, img := range images {
		references := repoReferences(img.RepoTags)
		digests := repoDigests(img.RepoDigests)
		if keyword != "" &&
			!strings.Contains(strings.ToLower(img.ID), keyword) &&
			!stringsContain(references, keyword) &&
			!stringsContain(digests, keyword) &&
			!labelsContain(img.Labels, keyword) {
			continue
		}

		imagePb := &podengine.ImagePb{
			Id:         img.ID,
			References: references,
			Digests:    digests,
			Size:       img.Size,
			Containers: img.Containers,
			Dangling:   len(references) == 0,
			CreatedAt:  formatUnixTime(img.Created),
		}
		if img.Labels != nil {
			imagePb.Labels = img.Labels
		}
		items = append(items, imagePb)
	}

	pageSize, pageNum := normalizePage(in.PageSize, in.PageNum, 100)
	return &podengine.ListImagesRes{
		Items: pageItems(items, pageSize, pageNum),
		Total: int64(len(items)),
	}, nil
}

// repoReferences 过滤掉悬空镜像的伪标签，避免前端展示 "<none>:<none>"。
func repoReferences(tags []string) []string {
	references := make([]string, 0, len(tags))
	for _, tag := range tags {
		if tag == "" || tag == "<none>:<none>" {
			continue
		}
		references = append(references, tag)
	}
	return references
}

// repoDigests 过滤空摘要，保持原始 docker.io/...@sha256:... 形式。
func repoDigests(digests []string) []string {
	items := make([]string, 0, len(digests))
	for _, digest := range digests {
		if digest == "" || digest == "<none>@<none>" {
			continue
		}
		items = append(items, digest)
	}
	return items
}

func stringsContain(values []string, keyword string) bool {
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), keyword) {
			return true
		}
	}
	return false
}

func labelsContain(labels map[string]string, keyword string) bool {
	for key, value := range labels {
		if strings.Contains(strings.ToLower(key), keyword) || strings.Contains(strings.ToLower(value), keyword) {
			return true
		}
	}
	return false
}
