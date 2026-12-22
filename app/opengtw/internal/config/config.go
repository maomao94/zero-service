package config

import (
	"zero-service/common/gormx"
	"zero-service/common/gtwx"
	"zero-service/common/nacosx"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

const (
	DefaultFileRootPath    = "/opt/nfs"
	DefaultFileMaxSize     = 100 << 20
	DefaultFileTicketTTL   = 3600
	DefaultFileDownloadUrl = "/v1/file/download"
	// FileMultipartOverhead 是上传 multipart 请求体除文件内容外的预留大小（1 MiB）。
	FileMultipartOverhead = 1 << 20
	// FileUploadRequestMaxBytes 是上传路由允许的请求体上限（1 GiB），需与 opengtw.api 的 maxBytes 保持一致。
	FileUploadRequestMaxBytes = 1 << 30
	// MaxFileUploadSize 是 File.MaxSize 可生效的最大值。
	MaxFileUploadSize = FileUploadRequestMaxBytes - FileMultipartOverhead
)

// FileConfig 控制开放面文件上传/下载。文件落在网关映射的卷内，
// 目录结构固定为 <appId>/<bizType>/<yyyymmdd>/<uuid><ext>。
type FileConfig struct {
	// RootPath 是网关容器内映射的卷根目录。
	RootPath string `json:",default=/opt/nfs"`
	// MaxSize 是单个文件大小上限（字节），默认 100 MiB，最大 1023 MiB（上传路由请求体上限 1 GiB 预留 1 MiB multipart 开销）。
	MaxSize int64 `json:",default=104857600"`
	// TicketTTL 是下载临时票据有效期（秒），上传接口可通过 ticketTTL 参数自定义。
	TicketTTL int64 `json:",default=3600"`
	// TicketSecret 是票据 AES-256-GCM 加密密钥；不配置时从 JwtAuth.AccessSecret 按用途派生，生产建议独立配置。
	TicketSecret string `json:",optional"`
	// DownloadUrl 是下载地址前缀，可配置为相对路径或完整外网 URL。
	DownloadUrl string `json:",default=/v1/file/download"`
	// SharedDownloadPrefixes 允许跨应用申请下载地址的公共目录前缀；
	// 为空时默认允许 iecscope/tmp/exports（台账导出临时目录）与 iecscope/import-sources（外部导入源文件归档目录）。
	SharedDownloadPrefixes []string `json:",optional"`
}

func (c FileConfig) EffectiveRootPath() string {
	if c.RootPath == "" {
		return DefaultFileRootPath
	}
	return c.RootPath
}

func (c FileConfig) EffectiveMaxSize() int64 {
	if c.MaxSize <= 0 {
		return DefaultFileMaxSize
	}
	if c.MaxSize > MaxFileUploadSize {
		return MaxFileUploadSize
	}
	return c.MaxSize
}

func (c FileConfig) EffectiveTicketTTL() int64 {
	if c.TicketTTL <= 0 {
		return DefaultFileTicketTTL
	}
	return c.TicketTTL
}

func (c FileConfig) EffectiveTicketSecret(jwtSecret string) string {
	if c.TicketSecret != "" {
		return c.TicketSecret
	}
	return jwtSecret
}

func (c FileConfig) EffectiveDownloadUrl() string {
	if c.DownloadUrl == "" {
		return DefaultFileDownloadUrl
	}
	return c.DownloadUrl
}

// DefaultSharedDownloadPrefixes 是默认允许跨应用申请下载的公共目录前缀。
var defaultSharedDownloadPrefixes = []string{"iecscope/tmp/exports", "iecscope/import-sources"}

// EffectiveSharedDownloadPrefixes 返回允许跨应用申请下载的公共目录前缀。
func (c FileConfig) EffectiveSharedDownloadPrefixes() []string {
	if len(c.SharedDownloadPrefixes) == 0 {
		return defaultSharedDownloadPrefixes
	}
	return c.SharedDownloadPrefixes
}

type Config struct {
	rest.RestConf
	NacosConfig nacosx.ServiceConfig `json:",optional"`
	// JwtAuth 管理面鉴权配置，复用 gtw 的配置形态。
	JwtAuth struct {
		AccessSecret     string
		PrevAccessSecret string            `json:",optional"`
		ClaimMapping     map[string]string `json:",optional"`
	}
	// DB 存放 open_app / open_app_secret；本地默认 zero 库，生产建议独立 resource 库。
	DB gormx.Config `json:",optional"`
	// SignKeyEncryptionKey 用于加密保存的应用签名密钥。
	SignKeyEncryptionKey string `json:",optional"`
	// SignKeyRevealEnabled 是否允许管理面查看应用当前签名密钥；默认关闭，按需开启。
	SignKeyRevealEnabled bool `json:",optional,default=false"`
	// Redis 用于签名 nonce 防重放；仅签名应用启用时需要配置。
	Redis redis.RedisConf `json:",optional"`
	// OpenApiConf app/openapi 转发服务。
	OpenApiConf zrpc.RpcClientConf
	// File 文件上传/下载配置。
	File FileConfig `json:",optional"`
	// Error 控制网关错误折叠。默认 Enabled=false，统一透传。
	Error struct {
		Fold gtwx.FoldConfig `json:",optional"`
	} `json:",optional"`
}
