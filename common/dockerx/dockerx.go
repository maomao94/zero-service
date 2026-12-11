package dockerx

import (
	"fmt"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/duke-git/lancet/v2/mathutil"
	"go.opentelemetry.io/otel"
)

func MustNewClient(ops ...client.Opt) *client.Client {
	cli, err := NewClient(ops...)
	if err != nil {
		panic(err)
	}
	return cli
}

// NewClient 创建 Docker 客户端；地址非法等配置问题以 error 返回，避免进程启动时 panic。
func NewClient(ops ...client.Opt) (*client.Client, error) {
	ops = append(ops, client.WithTraceProvider(otel.GetTracerProvider()))
	return client.NewClientWithOpts(ops...)
}

func ParseContainerEnv(env []string) map[string]string {
	envMap := make(map[string]string)
	for _, e := range env {
		for i := 0; i < len(e); i++ {
			if e[i] == '=' {
				key := e[:i]
				value := e[i+1:]
				envMap[key] = value
				break
			}
		}
	}
	return envMap
}

func ExtractContainerPorts(networkSettings *container.NetworkSettings) []string {
	var ports []string
	for port, bindings := range networkSettings.Ports {
		for _, binding := range bindings {
			ports = append(ports, fmt.Sprintf("%s:%s->%s/%s", binding.HostIP, binding.HostPort, port.Port(), port.Proto()))
		}
	}
	return ports
}

func ExtractContainerVolumeMounts(mounts []container.MountPoint) []string {
	var volumeMounts []string
	for _, mount := range mounts {
		mode := "rw"
		if !mount.RW {
			mode = "ro"
		}
		volumeMount := fmt.Sprintf("%s:%s:%s", mount.Source, mount.Destination, mode)
		volumeMounts = append(volumeMounts, volumeMount)
	}
	return volumeMounts
}

func ParseContainerResources(resources container.Resources) map[string]string {
	resourceMap := make(map[string]string)

	// CPU 限制/预留统一保留两位小数；内存限制/预留保持原始字节，由前端做人类可读展示。
	// 注意单位差异：CPUQuota 是「每个 CPUPeriod 内的微秒数」，除以 period 才是核数；
	// CPUShares 是相对权重，1024 约等于 1 核，这里按创建接口的约定换算回核数。

	// Parse CPU limit
	if resources.CPUQuota > 0 {
		period := resources.CPUPeriod
		if period == 0 {
			period = 100000 // Docker 默认 100ms
		}
		cpuLimit := float64(resources.CPUQuota) / float64(period)
		resourceMap["cpu"] = mathutil.RoundToString(cpuLimit, 2)
	}

	// Parse memory limit
	if resources.Memory > 0 {
		memoryLimit := resources.Memory
		resourceMap["memory"] = fmt.Sprintf("%d", memoryLimit)
	}

	// Parse CPU shares (request)
	if resources.CPUShares > 0 {
		cpuRequest := float64(resources.CPUShares) / 1024
		resourceMap["cpuRequest"] = mathutil.RoundToString(cpuRequest, 2)
	}

	// Parse memory reservation (request)
	if resources.MemoryReservation > 0 {
		memoryRequest := resources.MemoryReservation
		resourceMap["memoryRequest"] = fmt.Sprintf("%d", memoryRequest)
	}

	return resourceMap
}

func BuildEnvList(envMap map[string]string) []string {
	var envList []string
	for key, value := range envMap {
		envList = append(envList, fmt.Sprintf("%s=%s", key, value))
	}
	return envList
}
