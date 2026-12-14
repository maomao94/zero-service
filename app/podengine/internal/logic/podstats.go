package logic

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"zero-service/app/podengine/podengine"
	"zero-service/common/carbonx"

	"github.com/zeromicro/go-zero/core/mr"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

// containerStatsSample 是一次统计采样：current 为当前值，preCPU 为上一次 CPU 采样。
type containerStatsSample struct {
	current container.StatsResponse
	preCPU  container.CPUStats
}

// collectContainerStats 读取容器统计并换算为统一的资源统计。
// 调用方负责容器存在性与运行状态校验；这里只处理 stats 数据本身。
func collectContainerStats(ctx context.Context, cli *client.Client, id, name string) (*podengine.ContainerStatsPb, error) {
	sample, err := readContainerStatsSample(ctx, cli, id)
	if err != nil {
		return nil, err
	}
	return buildContainerStats(sample, id, name), nil
}

// readContainerStatsSample 优先使用两帧流式采样。
// 非流式接口返回的 preCPUStats 可能是数秒前的采样，CPU 百分比会变成较长窗口的平均值，
// 与 docker stats 约 1 秒窗口的结果存在偏差；流式读取相邻两帧可以对齐这一口径。
func readContainerStatsSample(ctx context.Context, cli *client.Client, id string) (containerStatsSample, error) {
	current, preCPU, err := readStreamedStats(ctx, cli, id)
	if err == nil {
		return containerStatsSample{current: current, preCPU: preCPU}, nil
	}
	if ctx.Err() != nil {
		return containerStatsSample{}, err
	}
	// 流式读取快速失败时退回非流式接口，优先保证统计可用。
	response, fallbackErr := readOnceStats(ctx, cli, id)
	if fallbackErr != nil {
		return containerStatsSample{}, fallbackErr
	}
	return containerStatsSample{current: response, preCPU: response.PreCPUStats}, nil
}

// readStreamedStats 读取两帧统计：第一帧作为 CPU 基线，第二帧作为当前值。
// 两帧间隔约 1 秒，CPU 使用率按两帧差值计算，和 docker stats 的口径一致。
func readStreamedStats(ctx context.Context, cli *client.Client, id string) (container.StatsResponse, container.CPUStats, error) {
	stats, err := cli.ContainerStats(ctx, id, true)
	if err != nil {
		return container.StatsResponse{}, container.CPUStats{}, err
	}
	defer stats.Body.Close()

	decoder := json.NewDecoder(stats.Body)
	var baseline container.StatsResponse
	if err := decoder.Decode(&baseline); err != nil {
		return container.StatsResponse{}, container.CPUStats{}, err
	}
	var response container.StatsResponse
	if err := decoder.Decode(&response); err != nil {
		return container.StatsResponse{}, container.CPUStats{}, err
	}
	// 显式使用第一帧作为 preCPU，不依赖 daemon 是否回填第二帧的 precpu_stats。
	return response, baseline.CPUStats, nil
}

// readOnceStats 读取一次非流式统计，作为流式读取失败时的兜底。
func readOnceStats(ctx context.Context, cli *client.Client, id string) (container.StatsResponse, error) {
	stats, err := cli.ContainerStats(ctx, id, false)
	if err != nil {
		return container.StatsResponse{}, err
	}
	defer stats.Body.Close()

	var response container.StatsResponse
	if err := json.NewDecoder(stats.Body).Decode(&response); err != nil {
		return container.StatsResponse{}, err
	}
	return response, nil
}

// buildContainerStats 将 Docker 原始统计换算为页面展示字段。
func buildContainerStats(sample containerStatsSample, id, name string) *podengine.ContainerStatsPb {
	response := sample.current
	// Calculate CPU usage percent
	cpuCores := float64(response.CPUStats.OnlineCPUs)
	if cpuCores == 0 {
		cpuCores = float64(len(response.CPUStats.CPUUsage.PercpuUsage))
	}
	if cpuCores == 0 {
		cpuCores = 1
	}
	var cpuUsagePercent float64
	cpuDelta := float64(response.CPUStats.CPUUsage.TotalUsage - sample.preCPU.CPUUsage.TotalUsage)
	systemDelta := float64(response.CPUStats.SystemUsage - sample.preCPU.SystemUsage)
	if cpuDelta > 0 && systemDelta > 0 {
		cpuUsagePercent = (cpuDelta / systemDelta) * cpuCores * 100
	}

	// Calculate memory usage percent：扣除 page cache，和 docker stats 口径保持一致。
	memoryUsage := response.MemoryStats.Usage
	if inactive := response.MemoryStats.Stats["inactive_file"]; inactive > 0 && inactive <= memoryUsage {
		memoryUsage -= inactive
	} else if inactive := response.MemoryStats.Stats["total_inactive_file"]; inactive > 0 && inactive <= memoryUsage {
		memoryUsage -= inactive
	}
	var memoryUsagePercent float64
	if response.MemoryStats.Limit > 0 {
		memoryUsagePercent = float64(memoryUsage) / float64(response.MemoryStats.Limit) * 100
	}

	// Get network stats
	var networkRxBytes, networkTxBytes uint64
	for _, netStats := range response.Networks {
		networkRxBytes += netStats.RxBytes
		networkTxBytes += netStats.TxBytes
	}

	storageReadBytes, storageWriteBytes := sumBlockIO(response.BlkioStats.IoServiceBytesRecursive)

	return &podengine.ContainerStatsPb{
		ContainerId:        id,
		ContainerName:      name,
		CpuUsagePercent:    cpuUsagePercent,
		CpuUsageTotal:      int64(response.CPUStats.CPUUsage.TotalUsage),
		MemoryUsage:        int64(memoryUsage),
		MemoryLimit:        int64(response.MemoryStats.Limit),
		MemoryUsagePercent: memoryUsagePercent,
		NetworkRxBytes:     int64(networkRxBytes),
		NetworkTxBytes:     int64(networkTxBytes),
		StorageReadBytes:   int64(storageReadBytes),
		StorageWriteBytes:  int64(storageWriteBytes),
		Timestamp:          carbonx.NowDateTime(),
	}
}

// podStatsResult 是 mapreduce 单个容器统计结果，关联到对应的列表项。
type podStatsResult struct {
	item  *podengine.ListPodItemPb
	stats *podengine.ContainerStatsPb
}

// enrichPodStats 为列表当前页的运行中容器并发补充资源统计。
// 使用 go-zero mapreduce 控制并发；统计失败不影响列表主体返回，对应项保持空统计。
func enrichPodStats(ctx context.Context, cli *client.Client, items []*podengine.ListPodItemPb) {
	const (
		concurrency = 32
		timeout     = 3 * time.Second
	)
	_ = mr.MapReduceVoid(func(source chan<- *podengine.ListPodItemPb) {
		for _, item := range items {
			if item.State == "running" {
				source <- item
			}
		}
	}, func(item *podengine.ListPodItemPb, writer mr.Writer[*podStatsResult], cancel func(error)) {
		statsCtx, cancelStats := context.WithTimeout(ctx, timeout)
		defer cancelStats()
		stats, err := collectContainerStats(statsCtx, cli, item.Id, item.Name)
		if err != nil {
			// 单个容器统计失败只影响自身，不取消整批任务。
			return
		}
		writer.Write(&podStatsResult{item: item, stats: stats})
	}, func(pipe <-chan *podStatsResult, cancel func(error)) {
		for result := range pipe {
			result.item.Stats = result.stats
		}
	}, mr.WithWorkers(concurrency))
}

// sumBlockIO 汇总 Docker 块设备读写字节数。
// Docker 返回的 op 可能是首字母大写的 "Read"/"Write"，必须忽略大小写，
// 否则磁盘 I/O 会一直显示 0；多设备条目全部累加，与 docker stats 口径一致。
func sumBlockIO(entries []container.BlkioStatEntry) (read, write uint64) {
	for _, entry := range entries {
		switch strings.ToLower(entry.Op) {
		case "read":
			read += entry.Value
		case "write":
			write += entry.Value
		}
	}
	return read, write
}
