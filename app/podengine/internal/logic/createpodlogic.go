package logic

import (
	"context"
	"fmt"
	"strings"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/dockerx"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/zeromicro/go-zero/core/logx"
)

type CreatePodLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePodLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePodLogic {
	return &CreatePodLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreatePodLogic) CreatePod(in *podengine.CreatePodReq) (*podengine.CreatePodRes, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	if len(in.Spec.Containers) == 0 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM, "pod spec must have at least one container")
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	containerSpec := in.Spec.Containers[0]

	restartPolicy := strings.ToLower(strings.TrimSpace(in.Spec.RestartPolicy))
	if restartPolicy == "" {
		restartPolicy = "no"
	}
	if _, ok := validRestartPolicies[restartPolicy]; !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "不支持的重启策略: %s", in.Spec.RestartPolicy)
	}

	networkMode := strings.ToLower(strings.TrimSpace(in.Spec.NetworkMode))
	if networkMode == "" {
		networkMode = "bridge"
	}
	if _, ok := validNetworkModes[networkMode]; !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "不支持的网络模式: %s", in.Spec.NetworkMode)
	}

	// 自定义网络名优先于 network_mode。
	actualNetworkMode := networkMode
	if name := strings.TrimSpace(in.Spec.NetworkName); name != "" {
		actualNetworkMode = name
	}
	if (actualNetworkMode == "host" || actualNetworkMode == "none") && len(containerSpec.Ports) > 0 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "host/none 网络模式不支持端口映射")
	}

	terminationGracePeriodSeconds := int(in.Spec.TerminationGracePeriodSeconds)
	if terminationGracePeriodSeconds <= 0 {
		terminationGracePeriodSeconds = 60
	}

	config := &container.Config{
		Image:        containerSpec.Image,
		Env:          dockerx.BuildEnvList(containerSpec.Env),
		Cmd:          containerSpec.Args,
		Entrypoint:   containerSpec.Entrypoint,
		WorkingDir:   containerSpec.WorkingDir,
		User:         containerSpec.User,
		Hostname:     containerSpec.Hostname,
		Tty:          containerSpec.Tty,
		Labels:       in.Spec.Labels,
		AttachStdin:  false,
		AttachStdout: false,
		AttachStderr: false,
		OpenStdin:    false,
		StdinOnce:    false,
	}
	config.StopTimeout = &terminationGracePeriodSeconds

	hostConfig := &container.HostConfig{
		PortBindings:  buildPortBindings(containerSpec.Ports),
		RestartPolicy: parseRestartPolicy(restartPolicy),
		AutoRemove:    false,
		NetworkMode:   container.NetworkMode(actualNetworkMode),
		Privileged:    false,
		Resources:     parseResources(containerSpec.Resources),
		Mounts:        buildMounts(containerSpec.Mounts),
	}

	containerName := fmt.Sprintf("%s-%s", in.Name, strings.ToLower(containerSpec.Name))
	resp, err := dockerClient.ContainerCreate(l.ctx, config, hostConfig, &network.NetworkingConfig{}, nil, containerName)
	if err != nil {
		l.Errorf("Failed to create container: %v", err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to create container")
	}

	containerInfo, err := dockerClient.ContainerInspect(l.ctx, resp.ID)
	if err != nil {
		l.Errorf("Failed to inspect container %s: %v", resp.ID, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect container")
	}

	return &podengine.CreatePodRes{
		Pod: buildPodFromInspect(containerInfo, resolveNodeName(in.Node)),
	}, nil
}

func parseRestartPolicy(policy string) container.RestartPolicy {
	switch strings.ToLower(policy) {
	case "always":
		return container.RestartPolicy{Name: "always"}
	case "onfailure":
		return container.RestartPolicy{Name: "on-failure"}
	default:
		return container.RestartPolicy{Name: "no"}
	}
}

func parseResources(resourceMap map[string]string) container.Resources {
	resources := container.Resources{}

	if cpuLimit, ok := resourceMap["cpu"]; ok {
		cpuQuota := parseCpuLimit(cpuLimit)
		if cpuQuota > 0 {
			resources.CPUQuota = cpuQuota
			resources.CPUPeriod = 100000 // 100ms period
		}
	}

	if memoryLimit, ok := resourceMap["memory"]; ok {
		memoryBytes := parseMemoryLimit(memoryLimit)
		if memoryBytes > 0 {
			resources.Memory = memoryBytes
		}
	}

	if cpuRequest, ok := resourceMap["cpuRequest"]; ok {
		cpuShares := parseCpuShares(cpuRequest)
		if cpuShares > 0 {
			resources.CPUShares = cpuShares
		}
	}

	if memoryRequest, ok := resourceMap["memoryRequest"]; ok {
		memoryBytes := parseMemoryLimit(memoryRequest)
		if memoryBytes > 0 {
			resources.MemoryReservation = memoryBytes
		}
	}

	return resources
}

func parseCpuLimit(cpuLimit string) int64 {
	var cpu float64
	_, err := fmt.Sscanf(cpuLimit, "%f", &cpu)
	if err != nil {
		return 0
	}
	return int64(cpu * 100000)
}

func parseMemoryLimit(memoryLimit string) int64 {
	var value int64
	var unit string
	_, err := fmt.Sscanf(memoryLimit, "%d%s", &value, &unit)
	if err != nil {
		_, err = fmt.Sscanf(memoryLimit, "%d", &value)
		if err != nil {
			return 0
		}
		return value
	}
	switch strings.ToLower(unit) {
	case "k", "kb":
		return value * 1024
	case "m", "mb":
		return value * 1024 * 1024
	case "g", "gb":
		return value * 1024 * 1024 * 1024
	case "t", "tb":
		return value * 1024 * 1024 * 1024 * 1024
	default:
		return value
	}
}

func parseCpuShares(cpuRequest string) int64 {
	var cpu float64
	_, err := fmt.Sscanf(cpuRequest, "%f", &cpu)
	if err != nil {
		return 0
	}
	return int64(cpu * 1024)
}
