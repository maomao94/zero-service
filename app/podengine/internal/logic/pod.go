package logic

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"zero-service/app/podengine/podengine"
	"zero-service/common/carbonx"
	"zero-service/common/dockerx"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

// maskedEnvValue 是敏感环境变量值的统一替换文本。
const maskedEnvValue = "***"

// sensitiveEnvKeys 是需要整体匹配的敏感环境变量名。
var sensitiveEnvKeys = map[string]struct{}{
	"PASSWORD":    {},
	"PASSWD":      {},
	"SECRET":      {},
	"SECRET_KEY":  {},
	"TOKEN":       {},
	"API_KEY":     {},
	"APIKEY":      {},
	"ACCESS_KEY":  {},
	"PRIVATE_KEY": {},
	"CREDENTIAL":  {},
}

// sensitiveEnvSuffixes 按 _后缀 匹配敏感变量名，避免误伤 TOKENIZERS_PARALLELISM、PWD 等普通变量。
var sensitiveEnvSuffixes = []string{
	"_PASSWORD",
	"_PASSWD",
	"_SECRET",
	"_SECRET_KEY",
	"_TOKEN",
	"_API_KEY",
	"_APIKEY",
	"_ACCESS_KEY",
	"_PRIVATE_KEY",
	"_CREDENTIAL",
	"_PWD",
}

// exitStatusPattern 匹配 Docker 列表接口的状态描述，如 "Exited (137) 2 minutes ago"。
var exitStatusPattern = regexp.MustCompile(`^Exited \((\d+)\)`)

// formatDockerTime 将 Docker 返回的 RFC3339Nano 时间统一为项目时间格式。
// Docker 的零值时间（0001-01-01）返回空串，便于前端直接展示。
func formatDockerTime(value string) string {
	if value == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || t.IsZero() || t.Year() <= 1 {
		return ""
	}
	return carbonx.FormatDateTime(t)
}

// formatUnixTime 将 Unix 秒级时间戳统一为项目时间格式。
func formatUnixTime(value int64) string {
	if value <= 0 {
		return ""
	}
	return carbonx.FormatDateTime(time.Unix(value, 0))
}

// podPhaseFromInspectState 根据 inspect 结果推导 Pod 阶段。
// 非零退出码映射为 FAILED，与枚举语义保持一致。
func podPhaseFromInspectState(state *container.State) podengine.PodPhasePb {
	if state == nil {
		return podengine.PodPhasePb_POD_PHASE_UNKNOWN
	}
	switch {
	case state.Paused:
		return podengine.PodPhasePb_POD_PHASE_PAUSED
	case state.Restarting:
		return podengine.PodPhasePb_POD_PHASE_PENDING
	case state.Running:
		return podengine.PodPhasePb_POD_PHASE_RUNNING
	case state.Dead:
		return podengine.PodPhasePb_POD_PHASE_FAILED
	case state.Status == "created":
		return podengine.PodPhasePb_POD_PHASE_PENDING
	case state.Status == "removing":
		return podengine.PodPhasePb_POD_PHASE_UNKNOWN
	case state.Status == "exited":
		if !isNormalStopExitCode(state.ExitCode) {
			return podengine.PodPhasePb_POD_PHASE_FAILED
		}
		return podengine.PodPhasePb_POD_PHASE_STOPPED
	default:
		return podengine.PodPhasePb_POD_PHASE_UNKNOWN
	}
}

// podPhaseFromSummary 根据列表摘要推导 Pod 阶段。
// 列表接口没有退出码字段，只能从 "Exited (0) 2 minutes ago" 这类状态文本中解析。
func podPhaseFromSummary(state container.ContainerState, status string) podengine.PodPhasePb {
	switch string(state) {
	case "running":
		return podengine.PodPhasePb_POD_PHASE_RUNNING
	case "paused":
		return podengine.PodPhasePb_POD_PHASE_PAUSED
	case "created", "restarting":
		return podengine.PodPhasePb_POD_PHASE_PENDING
	case "dead":
		return podengine.PodPhasePb_POD_PHASE_FAILED
	case "exited":
		if code, ok := parseExitCodeFromStatus(status); ok && !isNormalStopExitCode(int(code)) {
			return podengine.PodPhasePb_POD_PHASE_FAILED
		}
		return podengine.PodPhasePb_POD_PHASE_STOPPED
	default:
		return podengine.PodPhasePb_POD_PHASE_UNKNOWN
	}
}

// isNormalStopExitCode 将 0、SIGKILL(137)、SIGTERM(143) 视为正常停止。
// 手动 stop / force stop 通常产生 143 / 137，不应在页面上显示为异常。
// OOM 也会产生 137，详情中的 oomKilled 字段会单独标记。
func isNormalStopExitCode(code int) bool {
	return code == 0 || code == 137 || code == 143
}

// parseExitCodeFromStatus 从 Docker 列表状态文本中解析退出码。
func parseExitCodeFromStatus(status string) (int32, bool) {
	matches := exitStatusPattern.FindStringSubmatch(strings.TrimSpace(status))
	if len(matches) != 2 {
		return 0, false
	}
	code, err := strconv.Atoi(matches[1])
	// Docker 退出码范围为 0~255，先做边界校验再转换为 int32。
	if err != nil || code < 0 || code > 255 {
		return 0, false
	}
	return int32(code), true
}

// containerStateFromInspect 构建单容器状态。
func containerStateFromInspect(state *container.State) *podengine.ContainerStatePb {
	if state == nil {
		return &podengine.ContainerStatePb{}
	}
	return &podengine.ContainerStatePb{
		Running:      state.Running,
		Terminated:   state.Status == "exited" || state.Dead,
		Waiting:      state.Status == "created" || state.Restarting,
		OomKilled:    state.OOMKilled,
		Reason:       state.Status,
		Message:      state.Error,
		StartedTime:  formatDockerTime(state.StartedAt),
		FinishedTime: containerFinishedTime(state),
		ExitCode:     int32(state.ExitCode),
	}
}

// containerFinishedTime 只在容器真正退出后返回结束时间。
// Docker 在容器重启后会保留上一次的 FinishedAt，运行中展示会造成“结束时间早于启动时间”的误导。
func containerFinishedTime(state *container.State) string {
	if state == nil || (state.Status != "exited" && !state.Dead) {
		return ""
	}
	return formatDockerTime(state.FinishedAt)
}

// buildPodFromInspect 将 Docker inspect 结果转换为统一的 Pod 模型。
// 生命周期类接口（Get/Start/Stop/Restart/Pause/Unpause）共用，避免各 Logic 重复拼装。
func buildPodFromInspect(info container.InspectResponse, node string) *podengine.PodPb {
	name := strings.TrimPrefix(info.Name, "/")
	pod := &podengine.PodPb{
		Id:           info.ID,
		Name:         name,
		Node:         node,
		Phase:        podengine.PodPhasePb_POD_PHASE_UNKNOWN,
		Labels:       map[string]string{},
		ImageId:      info.Image,
		CreationTime: formatDockerTime(info.Created),
	}
	if info.Config != nil {
		pod.Image = info.Config.Image
		if info.Config.Labels != nil {
			pod.Labels = info.Config.Labels
		}
	}
	if info.HostConfig != nil {
		pod.NetworkMode = string(info.HostConfig.NetworkMode)
		if isCustomNetworkName(pod.NetworkMode) {
			pod.NetworkName = pod.NetworkMode
		}
		pod.RestartPolicy = string(info.HostConfig.RestartPolicy.Name)
	}
	if info.State != nil {
		pod.Phase = podPhaseFromInspectState(info.State)
		pod.State = info.State.Status
		pod.Status = info.State.Status
		pod.StartTime = formatDockerTime(info.State.StartedAt)
		pod.FinishedTime = containerFinishedTime(info.State)
	}

	pod.Containers = []*podengine.ContainerPb{buildContainerFromInspect(info, pod.NetworkMode)}
	return pod
}

// buildContainerFromInspect 将 inspect 中的容器信息转换为统一的容器模型。
func buildContainerFromInspect(info container.InspectResponse, networkMode string) *podengine.ContainerPb {
	containerPb := &podengine.ContainerPb{
		Id:           info.ID,
		Name:         strings.TrimPrefix(info.Name, "/"),
		ImageId:      info.Image,
		RestartCount: int32(info.RestartCount),
	}
	command := make([]string, 0, 1+len(info.Args))
	if info.Path != "" {
		command = append(command, info.Path)
	}
	command = append(command, info.Args...)
	containerPb.Command = strings.Join(command, " ")

	if info.Config != nil {
		containerPb.Image = info.Config.Image
		containerPb.Entrypoint = info.Config.Entrypoint
		containerPb.Args = info.Config.Cmd
		containerPb.Env = maskSensitiveEnv(dockerx.ParseContainerEnv(info.Config.Env))
		if containerPb.Command == "" {
			fallback := make([]string, 0, len(info.Config.Entrypoint)+len(info.Config.Cmd))
			fallback = append(fallback, info.Config.Entrypoint...)
			fallback = append(fallback, info.Config.Cmd...)
			containerPb.Command = strings.Join(fallback, " ")
		}
	}
	if info.HostConfig != nil {
		containerPb.Resources = dockerx.ParseContainerResources(info.HostConfig.Resources)
	}
	if info.NetworkSettings != nil {
		containerPb.Ports = portBindingsFromPortMap(info.NetworkSettings.Ports)
		containerPb.IpAddress, containerPb.Gateway = networkEndpointAddress(networkMode, info.NetworkSettings.Networks)
	}
	// 未启动的容器 NetworkSettings.Ports 为空，回退到 HostConfig 中配置的端口映射。
	if len(containerPb.Ports) == 0 && info.HostConfig != nil {
		containerPb.Ports = portBindingsFromPortMap(info.HostConfig.PortBindings)
	}
	containerPb.Ports = collapseIPv6Wildcards(containerPb.Ports)
	containerPb.Mounts = mountsFromContainer(info.Mounts)
	containerPb.State = containerStateFromInspect(info.State)
	return containerPb
}

// portBindingsFromPortMap 将 Docker 端口映射转换为结构化列表，并按容器端口排序。
func portBindingsFromPortMap(portMap nat.PortMap) []*podengine.PortBindingPb {
	if len(portMap) == 0 {
		return nil
	}
	items := make([]*podengine.PortBindingPb, 0, len(portMap))
	for port, bindings := range portMap {
		protocol := port.Proto()
		containerPort := uint32(port.Int())
		if len(bindings) == 0 {
			items = append(items, &podengine.PortBindingPb{
				ContainerPort: containerPort,
				Protocol:      protocol,
			})
			continue
		}
		for _, binding := range bindings {
			hostPort := uint32(0)
			// 宿主端口合法范围为 1~65535，避免超出 uint32 有效范围后再截断。
			if value, err := strconv.Atoi(binding.HostPort); err == nil && value > 0 && value <= 65535 {
				hostPort = uint32(value)
			}
			hostIP := binding.HostIP
			if hostIP == "" {
				hostIP = "0.0.0.0"
			}
			items = append(items, &podengine.PortBindingPb{
				HostIp:        hostIP,
				HostPort:      hostPort,
				ContainerPort: containerPort,
				Protocol:      protocol,
			})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ContainerPort != items[j].ContainerPort {
			return items[i].ContainerPort < items[j].ContainerPort
		}
		return items[i].HostPort < items[j].HostPort
	})
	return collapseIPv6Wildcards(items)
}

// collapseIPv6Wildcards 在同端口已有 0.0.0.0 绑定时去掉重复的 :: 绑定，避免前端展示两份。
func collapseIPv6Wildcards(items []*podengine.PortBindingPb) []*podengine.PortBindingPb {
	if len(items) < 2 {
		return items
	}
	ipv4 := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item.HostIp == "0.0.0.0" {
			ipv4[portBindingKey(item)] = struct{}{}
		}
	}
	filtered := items[:0]
	for _, item := range items {
		if item.HostIp == "::" {
			if _, ok := ipv4[portBindingKey(item)]; ok {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func portBindingKey(item *podengine.PortBindingPb) string {
	return fmt.Sprintf("%d/%s/%d", item.ContainerPort, item.Protocol, item.HostPort)
}

// mountsFromContainer 将 Docker 挂载点转换为结构化列表，并按容器内路径排序。
func mountsFromContainer(points []container.MountPoint) []*podengine.MountPb {
	items := make([]*podengine.MountPb, 0, len(points))
	for _, point := range points {
		source := point.Source
		if point.Type == mount.TypeVolume && point.Name != "" {
			source = point.Name
		}
		items = append(items, &podengine.MountPb{
			Type:     string(point.Type),
			Source:   source,
			Target:   point.Destination,
			ReadOnly: !point.RW,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Target < items[j].Target })
	return items
}

// containerNetwork 取容器在指定网络（或首个可用网络）中的 IP 与网关。
func networkEndpointAddress(networkMode string, networks map[string]*network.EndpointSettings) (string, string) {
	if len(networks) == 0 {
		return "", ""
	}
	if endpoint := networks[networkMode]; endpoint != nil && endpoint.IPAddress != "" {
		return endpoint.IPAddress, endpoint.Gateway
	}
	names := make([]string, 0, len(networks))
	for name := range networks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		endpoint := networks[name]
		if endpoint != nil && endpoint.IPAddress != "" {
			return endpoint.IPAddress, endpoint.Gateway
		}
	}
	return "", ""
}

// portBindingsFromSummary 将容器列表摘要中的端口转换为结构化列表。
func portBindingsFromSummary(ports []container.Port) []*podengine.PortBindingPb {
	items := make([]*podengine.PortBindingPb, 0, len(ports))
	for _, port := range ports {
		hostIP := ""
		if port.PublicPort > 0 {
			hostIP = port.IP
			if hostIP == "" {
				hostIP = "0.0.0.0"
			}
		}
		items = append(items, &podengine.PortBindingPb{
			HostIp:        hostIP,
			HostPort:      uint32(port.PublicPort),
			ContainerPort: uint32(port.PrivatePort),
			Protocol:      port.Type,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ContainerPort != items[j].ContainerPort {
			return items[i].ContainerPort < items[j].ContainerPort
		}
		return items[i].HostPort < items[j].HostPort
	})
	return collapseIPv6Wildcards(items)
}

// buildPortBindings 将结构化端口映射转换为 Docker 类型。
func buildPortBindings(ports []*podengine.PortBindingPb) nat.PortMap {
	bindings := make(nat.PortMap)
	for _, port := range ports {
		if port == nil || port.ContainerPort == 0 || port.ContainerPort > 65535 {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(port.Protocol))
		if protocol == "" {
			protocol = "tcp"
		}
		hostIP := strings.TrimSpace(port.HostIp)
		if hostIP == "" {
			hostIP = "0.0.0.0"
		}
		hostPort := ""
		if port.HostPort > 0 {
			hostPort = strconv.FormatUint(uint64(port.HostPort), 10)
		}
		key := nat.Port(fmt.Sprintf("%d/%s", port.ContainerPort, protocol))
		bindings[key] = append(bindings[key], nat.PortBinding{
			HostIP:   hostIP,
			HostPort: hostPort,
		})
	}
	return bindings
}

// buildMounts 将结构化挂载转换为 Docker 类型。
func buildMounts(items []*podengine.MountPb) []mount.Mount {
	mounts := make([]mount.Mount, 0, len(items))
	for _, item := range items {
		if item == nil || item.Source == "" || item.Target == "" {
			continue
		}
		mountType := mount.Type(strings.ToLower(strings.TrimSpace(item.Type)))
		if mountType == "" {
			mountType = mount.TypeBind
		}
		mounts = append(mounts, mount.Mount{
			Type:     mountType,
			Source:   item.Source,
			Target:   item.Target,
			ReadOnly: item.ReadOnly,
		})
	}
	return mounts
}

// maskSensitiveEnv 将敏感环境变量的值替换为 ***，避免通过开放平台泄露密钥。
func maskSensitiveEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return env
	}
	masked := make(map[string]string, len(env))
	for key, value := range env {
		if isSensitiveEnvKey(key) {
			masked[key] = maskedEnvValue
			continue
		}
		masked[key] = value
	}
	return masked
}

func isSensitiveEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if _, ok := sensitiveEnvKeys[upper]; ok {
		return true
	}
	for _, suffix := range sensitiveEnvSuffixes {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	// 兼容 PGPASSWORD 这类没有下划线分隔的写法；PWD 单独出现不匹配。
	return strings.HasSuffix(upper, "PASSWORD") || strings.HasSuffix(upper, "PASSWD")
}

// isCustomNetworkName 判断 Docker NetworkMode 是否为用户自定义网络名。
func isCustomNetworkName(mode string) bool {
	switch mode {
	case "", "bridge", "host", "none", "default":
		return false
	}
	return !strings.HasPrefix(mode, "container:")
}

// resolveNodeName 将空节点名归一化为 local，与 GetDockerClient 的默认行为保持一致。
func resolveNodeName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "local"
	}
	return name
}

// containerName 安全地取容器主名称。
func containerName(names []string, id string) string {
	if len(names) > 0 {
		return strings.TrimPrefix(names[0], "/")
	}
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// normalizePage 兜底分页参数：pageSize <= 0 时使用默认值，pageNum 小于 1 时按第 1 页处理。
func normalizePage(pageSize, pageNum int64, defaultSize int64) (int64, int64) {
	if pageSize <= 0 {
		pageSize = defaultSize
	}
	if pageNum < 1 {
		pageNum = 1
	}
	return pageSize, pageNum
}

// pageItems 对已过滤的全量结果做内存分页。
func pageItems[T any](items []T, pageSize, pageNum int64) []T {
	total := int64(len(items))
	offset := (pageNum - 1) * pageSize
	if offset >= total {
		return []T{}
	}
	end := offset + pageSize
	if end > total {
		end = total
	}
	return items[offset:end]
}

// validContainerStates 是 Docker 列表接口支持的 status 过滤值。
var validContainerStates = map[string]struct{}{
	"created":    {},
	"running":    {},
	"paused":     {},
	"restarting": {},
	"exited":     {},
	"dead":       {},
}

// validRestartPolicies 是小写归一化后的重启策略白名单。
var validRestartPolicies = map[string]struct{}{
	"no":        {},
	"onfailure": {},
	"always":    {},
}

// validNetworkModes 是网络模式白名单。
var validNetworkModes = map[string]struct{}{
	"bridge": {},
	"host":   {},
	"none":   {},
}
