package logic

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"

	"github.com/docker/docker/api/types/container"
	"github.com/zeromicro/go-zero/core/logx"
)

// nodeProbeTimeout 限制单个节点探测耗时，避免不可达节点拖慢整页加载。
const nodeProbeTimeout = 3 * time.Second

type ListNodesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListNodesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListNodesLogic {
	return &ListNodesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListNodes 列出 podengine 已配置的 Docker 运行节点（local 为必选项）。
func (l *ListNodesLogic) ListNodes(in *podengine.ListNodesReq) (*podengine.ListNodesRes, error) {
	configs := l.svcCtx.NodeConfigs()
	items := make([]*podengine.NodePb, len(configs))

	// 节点探测并发执行，多个不可达节点不会线性累加等待时间。
	var wg sync.WaitGroup
	for i, cfg := range configs {
		wg.Add(1)
		go func(index int, node svc.NodeConfig) {
			defer wg.Done()
			items[index] = l.probeNode(node, in.IncludeStats)
		}(i, cfg)
	}
	wg.Wait()

	return &podengine.ListNodesRes{Items: items}, nil
}

func (l *ListNodesLogic) probeNode(cfg svc.NodeConfig, includeStats bool) *podengine.NodePb {
	node := &podengine.NodePb{
		Name:    cfg.Name,
		Host:    maskDockerHost(cfg.Host),
		IsLocal: cfg.Local,
	}

	dockerClient, ok := l.svcCtx.GetDockerClient(cfg.Name)
	if !ok {
		node.Error = l.svcCtx.NodeClientError(cfg.Name)
		if node.Error == "" {
			node.Error = "节点未就绪"
		}
		return node
	}

	ctx, cancel := context.WithTimeout(l.ctx, nodeProbeTimeout)
	defer cancel()
	if _, err := dockerClient.Ping(ctx); err != nil {
		node.Error = cleanNodeError(err)
		return node
	}

	node.Available = true
	if !includeStats {
		return node
	}

	containers, err := dockerClient.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		node.Error = cleanNodeError(err)
		return node
	}

	node.Available = true
	node.ContainerCount = int32(len(containers))
	for _, item := range containers {
		if string(item.State) == "running" {
			node.RunningCount++
		}
	}
	return node
}

// maskDockerHost 去掉 Docker 地址中的用户凭据，避免回显到前端。
func maskDockerHost(host string) string {
	parsed, err := url.Parse(host)
	if err != nil || parsed.User == nil {
		return host
	}
	parsed.User = nil
	return parsed.String()
}

// cleanNodeError 压缩探测错误信息，避免多行错误撑爆响应。
func cleanNodeError(err error) string {
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len(message) > 200 {
		message = message[:200]
	}
	return message
}
