package svc

import (
	"context"
	"sort"
	"sync"
	"time"
	"zero-service/app/podengine/internal/config"
	"zero-service/common/dockerx"
	"zero-service/common/gormx"
	"zero-service/model"

	"github.com/docker/docker/client"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
)

// nodeSyncInterval 是 pod_node 节点表的刷新间隔。
// 节点增删改最迟在下一次刷新后生效，无需重启服务。
const nodeSyncInterval = 30 * time.Second

// NodeConfig 描述一个可用的 Docker 运行节点。
type NodeConfig struct {
	Name  string
	Host  string
	Local bool
}

type ServiceContext struct {
	Config    config.Config
	nodeStore *model.PodNodeStore

	mu           sync.RWMutex
	hosts        map[string]string
	clients      map[string]*client.Client
	clientErrors map[string]string
	order        []string
	lastSync     time.Time
}

func NewServiceContext(c config.Config) *ServiceContext {
	localClient := dockerx.MustNewClient(
		client.FromEnv,
		client.WithAPIVersionNegotiation())

	svcCtx := &ServiceContext{
		Config:       c,
		hosts:        map[string]string{"local": localClient.DaemonHost()},
		clients:      map[string]*client.Client{"local": localClient},
		clientErrors: map[string]string{},
	}

	if len(c.DB.DataSource) > 0 {
		db := gormx.MustOpenWithConf(c.DB)
		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			db.MustAutoMigrate(&model.PodNode{})
		}
		svcCtx.nodeStore = model.NewPodNodeStore(db)
		svcCtx.reloadNodes()
	}
	return svcCtx
}

// GetDockerClient 按节点名取 Docker 客户端；未知节点返回 false。
func (svc *ServiceContext) GetDockerClient(name string) (*client.Client, bool) {
	if len(name) == 0 {
		name = "local"
	}
	svc.refreshNodesIfNeeded()
	svc.mu.RLock()
	defer svc.mu.RUnlock()
	cli, ok := svc.clients[name]
	return cli, ok
}

// NodeConfigs 返回全部已配置节点：local 固定第一，其余按节点名升序。
func (svc *ServiceContext) NodeConfigs() []NodeConfig {
	svc.refreshNodesIfNeeded()
	svc.mu.RLock()
	defer svc.mu.RUnlock()

	names := make([]string, 0, len(svc.hosts))
	seen := make(map[string]struct{}, len(svc.hosts))
	for _, name := range svc.order {
		seen[name] = struct{}{}
		names = append(names, name)
	}
	// 兜底：数据库之外新增的节点（理论不存在）按名称补齐。
	extra := make([]string, 0, len(svc.hosts))
	for name := range svc.hosts {
		if name == "local" {
			continue
		}
		if _, ok := seen[name]; !ok {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	names = append(names, extra...)

	configs := make([]NodeConfig, 0, len(names)+1)
	if host, ok := svc.hosts["local"]; ok {
		configs = append(configs, NodeConfig{Name: "local", Host: host, Local: true})
	}
	for _, name := range names {
		configs = append(configs, NodeConfig{Name: name, Host: svc.hosts[name]})
	}
	return configs
}

// NodeClientError 返回节点客户端创建失败原因（如 host 格式非法）。
func (svc *ServiceContext) NodeClientError(name string) string {
	svc.mu.RLock()
	defer svc.mu.RUnlock()
	return svc.clientErrors[name]
}

func (svc *ServiceContext) refreshNodesIfNeeded() {
	if svc.nodeStore == nil {
		return
	}
	svc.mu.RLock()
	stale := time.Since(svc.lastSync) >= nodeSyncInterval
	svc.mu.RUnlock()
	if !stale {
		return
	}

	svc.mu.Lock()
	defer svc.mu.Unlock()
	if time.Since(svc.lastSync) < nodeSyncInterval {
		return
	}
	svc.reloadNodes()
}

// reloadNodes 从 pod_node 表重建节点与客户端缓存，调用方必须持有写锁
// （构造函数初始化阶段除外，此时尚无并发访问）。
func (svc *ServiceContext) reloadNodes() {
	if svc.nodeStore == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	nodes, err := svc.nodeStore.ListEnabled(ctx)
	if err != nil {
		// 查询失败时保留上一份缓存，避免数据库抖动导致节点全部消失。
		logx.Errorf("[podengine] 加载 pod_node 失败: %v", err)
		svc.lastSync = time.Now()
		return
	}

	nextHosts := map[string]string{"local": svc.hosts["local"]}
	nextClients := map[string]*client.Client{"local": svc.clients["local"]}
	nextErrors := make(map[string]string, len(nodes))
	nextOrder := make([]string, 0, len(nodes))
	for _, node := range nodes {
		node.Normalize()
		if node.Name == "" {
			logx.Error("[podengine] 忽略 pod_node 中 name 为空的记录")
			continue
		}
		if node.Name == "local" {
			logx.Error("[podengine] 忽略 pod_node 中的 local 记录，local 由运行环境提供")
			continue
		}
		nextOrder = append(nextOrder, node.Name)
		nextHosts[node.Name] = node.Host
		if node.Host == "" {
			nextErrors[node.Name] = "host 为空"
			continue
		}
		if existing := svc.clients[node.Name]; existing != nil && svc.hosts[node.Name] == node.Host {
			nextClients[node.Name] = existing
			continue
		}
		cli, err := dockerx.NewClient(
			client.WithHost(node.Host),
			client.WithAPIVersionNegotiation())
		if err != nil {
			nextErrors[node.Name] = err.Error()
			logx.Errorf("[podengine] 节点 %s 的 Docker 地址非法: %v", node.Name, err)
			continue
		}
		nextClients[node.Name] = cli
	}

	svc.hosts = nextHosts
	svc.clients = nextClients
	svc.clientErrors = nextErrors
	svc.order = nextOrder
	svc.lastSync = time.Now()
	logx.Infof("[podengine] 已加载 %d 个 Docker 节点", len(nextHosts))
}
