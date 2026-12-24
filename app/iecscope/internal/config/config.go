package config

import (
	"strings"
	"time"

	"zero-service/common/filex"
	"zero-service/common/gormx"
	"zero-service/common/mqttx"
	"zero-service/common/nacosx"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	NacosConfig nacosx.ServiceConfig `json:",optional"`
	// Tsdb 时序库只读连接配置。
	// 复用 tsdbx.Config 的连接参数；写入相关参数（MaxRowsPerStmt、
	// MaxSQLBytes、WriteConcurrency）本服务不使用。
	Tsdb tsdbx.Config `json:",optional"`
	// DB 关系库连接配置，必填；设备、点位映射、目录和业务类型字典都依赖关系库。
	DB gormx.Config
	// RootPath 文件共享卷根目录，导入导出共用，需与文件下载服务存储根目录指向同一映射卷，默认 /opt/nfs。
	RootPath string `json:",default=/opt/nfs"`
	// RawQueryEnabled 是否允许自定义只读 SQL 查询。
	// 默认关闭；开启后也仅限内部使用，禁止通过开放网关暴露。
	RawQueryEnabled bool `json:",default=false"`
	// Import 导入中心配置：异步下载网关台账文件并刷新关系库。
	Import ImportConfig `json:",optional"`
	// Export 下载中心配置：异步行分批查询并流式写出台账文件。
	Export ExportConfig `json:",optional"`
	// MqttConfig MQTT 配置，必填：用于导入/导出任务跨实例广播停止（MQTT 广播 + ack）。
	MqttConfig mqttx.MqttConfig
	// IecCallerConf IEC 104 下游 ieccaller 连接配置，用于点位映射变更代理与导入后清理内存缓存。
	// 省略时跳过远程缓存清理并记录错误日志。
	IecCallerConf *zrpc.RpcClientConf `json:",optional"`
	// GracePeriod 进程退出前的最大等待时间。
	GracePeriod time.Duration `json:",default=10s"`
}

// EffectiveRootPath 返回文件共享卷根目录，空配置时回落到 /opt/nfs。
func (c Config) EffectiveRootPath() string {
	if strings.TrimSpace(c.RootPath) == "" {
		return filex.DefaultRootPath
	}
	return strings.TrimSpace(c.RootPath)
}

// ImportConfig 台账异步导入中心配置。
type ImportConfig struct {
	// PathPrefix 导入源文件与问题明细文件相对目录前缀，默认 iecscope/tmp/imports。
	PathPrefix string `json:",default=iecscope/tmp/imports"`
	// MaxFileBytes 单个台账文件下载大小上限（字节），默认 100 MiB。
	MaxFileBytes int64 `json:",default=104857600"`
	// DownloadTimeout 下载台账文件的超时时间，覆盖建连到响应体读取完成，默认 5 分钟。
	DownloadTimeout time.Duration `json:",default=5m"`
	// MaxRows 单个台账文件允许的最大数据行数。
	MaxRows int `json:",default=200000"`
	// MaxConcurrent 单实例允许同时执行的导入任务数量，默认 5；达到上限时创建任务直接返回失败。
	MaxConcurrent int `json:",default=5"`
	// StaleAfter 任务超过该时长未更新（pending/running）则扫描置为失败，默认 24 小时。
	StaleAfter time.Duration `json:",default=24h"`
	// SweepInterval 扫描超时导入任务的间隔，默认 10 分钟。
	SweepInterval time.Duration `json:",default=10m"`
	// FileRetention 导入问题明细文件与源文件保留时长，超过后后台清理并清空任务文件路径，默认 7 天。
	FileRetention time.Duration `json:",default=168h"`
}

// EffectivePathPrefix 返回导入文件相对目录前缀。
func (c ImportConfig) EffectivePathPrefix() string {
	if strings.TrimSpace(c.PathPrefix) == "" {
		return "iecscope/tmp/imports"
	}
	return strings.TrimSpace(c.PathPrefix)
}

// EffectiveMaxFileBytes 返回导入文件大小上限，非法值回落到 100 MiB。
func (c ImportConfig) EffectiveMaxFileBytes() int64 {
	if c.MaxFileBytes <= 0 {
		return 100 * 1024 * 1024
	}
	return c.MaxFileBytes
}

// EffectiveDownloadTimeout 返回下载超时，非法值回落到 5 分钟。
func (c ImportConfig) EffectiveDownloadTimeout() time.Duration {
	if c.DownloadTimeout <= 0 {
		return 5 * time.Minute
	}
	return c.DownloadTimeout
}

// EffectiveMaxRows 返回最大行数，非法值回落到 200000。
func (c ImportConfig) EffectiveMaxRows() int {
	if c.MaxRows <= 0 {
		return 200000
	}
	return c.MaxRows
}

// EffectiveMaxConcurrent 返回导入任务并发上限，非法值回落到 5。
func (c ImportConfig) EffectiveMaxConcurrent() int {
	if c.MaxConcurrent <= 0 {
		return 5
	}
	return c.MaxConcurrent
}

// EffectiveStaleAfter 返回任务超时阈值，非法值回落到 24 小时。
func (c ImportConfig) EffectiveStaleAfter() time.Duration {
	if c.StaleAfter <= 0 {
		return 24 * time.Hour
	}
	return c.StaleAfter
}

// EffectiveSweepInterval 返回超时任务扫描间隔，非法值回落到 10 分钟。
func (c ImportConfig) EffectiveSweepInterval() time.Duration {
	if c.SweepInterval <= 0 {
		return 10 * time.Minute
	}
	return c.SweepInterval
}

// EffectiveFileRetention 返回导入文件保留时长，非法值回落到 7 天。
func (c ImportConfig) EffectiveFileRetention() time.Duration {
	if c.FileRetention <= 0 {
		return 7 * 24 * time.Hour
	}
	return c.FileRetention
}

// ExportConfig 台账异步导出（下载中心）配置。
type ExportConfig struct {
	// PathPrefix 导出文件相对目录前缀，默认 iecscope/tmp/exports。
	PathPrefix string `json:",default=iecscope/tmp/exports"`
	// MaxRows 单个导出任务允许的最大导出行数，默认 1000000。
	MaxRows int `json:",default=1000000"`
	// BatchSize 分批查询数据库的单批行数，默认 1000。
	BatchSize int `json:",default=1000"`
	// MaxConcurrent 单实例允许同时执行的导出任务数量，默认 5；达到上限时创建任务直接返回失败。
	MaxConcurrent int `json:",default=5"`
	// StaleAfter 任务超过该时长未更新（pending/running）则扫描置为失败，默认 24 小时。
	StaleAfter time.Duration `json:",default=24h"`
	// SweepInterval 扫描超时任务与过期导出文件的间隔，默认 10 分钟。
	SweepInterval time.Duration `json:",default=10m"`
	// FileRetention 导出文件保留时长，超过后后台删除文件并将任务置为 expired，默认 7 天。
	FileRetention time.Duration `json:",default=168h"`
}

// EffectivePathPrefix 返回导出文件相对目录前缀。
func (c ExportConfig) EffectivePathPrefix() string {
	if strings.TrimSpace(c.PathPrefix) == "" {
		return "iecscope/tmp/exports"
	}
	return strings.TrimSpace(c.PathPrefix)
}

// EffectiveMaxRows 返回最大导出行数，非法值回落到 1000000。
func (c ExportConfig) EffectiveMaxRows() int {
	if c.MaxRows <= 0 {
		return 1000000
	}
	return c.MaxRows
}

// EffectiveBatchSize 返回分批查询行数，非法值回落到 1000。
func (c ExportConfig) EffectiveBatchSize() int {
	if c.BatchSize <= 0 {
		return 1000
	}
	return c.BatchSize
}

// EffectiveMaxConcurrent 返回导出任务并发上限，非法值回落到 5。
func (c ExportConfig) EffectiveMaxConcurrent() int {
	if c.MaxConcurrent <= 0 {
		return 5
	}
	return c.MaxConcurrent
}

// EffectiveStaleAfter 返回任务超时阈值，非法值回落到 24 小时。
func (c ExportConfig) EffectiveStaleAfter() time.Duration {
	if c.StaleAfter <= 0 {
		return 24 * time.Hour
	}
	return c.StaleAfter
}

// EffectiveSweepInterval 返回扫描间隔，非法值回落到 10 分钟。
func (c ExportConfig) EffectiveSweepInterval() time.Duration {
	if c.SweepInterval <= 0 {
		return 10 * time.Minute
	}
	return c.SweepInterval
}

// EffectiveFileRetention 返回导出文件保留时长，非法值回落到 7 天。
func (c ExportConfig) EffectiveFileRetention() time.Duration {
	if c.FileRetention <= 0 {
		return 7 * 24 * time.Hour
	}
	return c.FileRetention
}
