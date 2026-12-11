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

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListPodsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPodsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPodsLogic {
	return &ListPodsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPodsLogic) ListPods(in *podengine.ListPodsReq) (*podengine.ListPodsRes, error) {
	err := in.Validate()
	if err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	filter := filters.NewArgs()

	// Add id filter if provided (exact match)
	if len(in.Ids) > 0 {
		for _, id := range in.Ids {
			filter.Add("id", id)
		}
	}

	// Add name filter if provided (exact match)
	if len(in.Names) > 0 {
		for _, name := range in.Names {
			filter.Add("name", name)
		}
	}

	// Add label filters if provided
	for key, value := range in.Labels {
		filter.Add("label", key+"="+value)
	}

	// Add state filters if provided
	for _, state := range in.States {
		state = strings.ToLower(strings.TrimSpace(state))
		if state == "" {
			continue
		}
		if _, ok := validContainerStates[state]; !ok {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "不支持的容器状态: %s", state)
		}
		filter.Add("status", state)
	}

	containers, err := dockerClient.ContainerList(l.ctx, container.ListOptions{
		All:     true,
		Filters: filter,
	})
	if err != nil {
		l.Errorf("Failed to list containers: %v", err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to list containers")
	}

	// 列表默认按创建时间倒序，最新创建的容器排在最前面。
	slices.SortFunc(containers, func(a, b container.Summary) int {
		return cmp.Compare(b.Created, a.Created)
	})

	node := resolveNodeName(in.Node)
	keyword := strings.ToLower(strings.TrimSpace(in.Keyword))
	items := make([]*podengine.ListPodItemPb, 0, len(containers))
	for _, item := range containers {
		name := containerName(item.Names, item.ID)
		if keyword != "" &&
			!strings.Contains(strings.ToLower(name), keyword) &&
			!strings.Contains(strings.ToLower(item.Image), keyword) &&
			!strings.Contains(strings.ToLower(item.ID), keyword) {
			continue
		}

		networkMode := ""
		if item.HostConfig.NetworkMode != "" {
			networkMode = item.HostConfig.NetworkMode
		}

		exitCode := int32(0)
		if item.State == container.StateExited {
			if code, ok := parseExitCodeFromStatus(item.Status); ok {
				exitCode = code
			}
		}

		items = append(items, &podengine.ListPodItemPb{
			Id:          item.ID,
			Name:        name,
			Node:        node,
			Phase:       podPhaseFromSummary(item.State, item.Status),
			CreateTime:  formatUnixTime(item.Created),
			Image:       item.Image,
			ImageId:     item.ImageID,
			Command:     item.Command,
			Ports:       portBindingsFromSummary(item.Ports),
			Labels:      item.Labels,
			State:       string(item.State),
			Status:      item.Status,
			NetworkMode: networkMode,
			Mounts:      mountsFromContainer(item.Mounts),
			ExitCode:    exitCode,
		})
	}

	pageSize, pageNum := normalizePage(in.PageSize, in.PageNum, 100)
	paged := pageItems(items, pageSize, pageNum)
	if in.IncludeStats {
		enrichPodStats(l.ctx, dockerClient, paged)
	}
	return &podengine.ListPodsRes{
		Items: paged,
		Total: int64(len(items)),
	}, nil
}
