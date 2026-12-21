package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/netx"
)

// Downloader 解析并下载台账文件；支持相对网关地址、完整网关地址与 OSS 等外部 http/https 地址。
type Downloader struct {
	baseURL      *url.URL
	allowedHosts []string
	maxBytes     int64
	client       *netx.Client
}

// NewDownloader 按配置构造下载器，底层统一使用 netx.Client。
func NewDownloader(cfg config.ImportConfig) (*Downloader, error) {
	baseRaw := strings.TrimSpace(cfg.EffectiveDownloadBaseUrl())
	base, err := url.Parse(baseRaw)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("Import.DownloadBaseUrl 配置不合法: %q", baseRaw)
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, fmt.Errorf("Import.DownloadBaseUrl 仅支持 http/https: %q", baseRaw)
	}
	client := netx.NewClient(
		netx.WithDownloadBytesLimit(cfg.EffectiveMaxFileBytes()),
		netx.WithHTTPClientOption(func(httpClient *http.Client) {
			httpClient.Timeout = cfg.EffectiveDownloadTimeout()
			httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
				return errors.New("不允许重定向")
			}
		}),
	)
	return &Downloader{
		baseURL:      base,
		allowedHosts: cfg.AllowedDownloadHosts,
		maxBytes:     cfg.EffectiveMaxFileBytes(),
		client:       client,
	}, nil
}

// ResolveURL 解析台账下载地址。
//   - 相对地址（如上传接口返回的 /v1/file/download?...）按 DownloadBaseUrl 拼接；
//   - 默认仅允许下载 DownloadBaseUrl 主机；访问 OSS 等外部 http/https 地址需配置 AllowedDownloadHosts 白名单。
func (d *Downloader) ResolveURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("下载地址不能为空")
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("下载地址格式不合法")
	}
	var target *url.URL
	if ref.Scheme == "" && ref.Host == "" {
		target = d.baseURL.ResolveReference(ref)
	} else {
		target = ref
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("下载地址仅支持 http/https: %s", redactedURL(target))
	}
	if target.Host == "" {
		return nil, errors.New("下载地址缺少主机名")
	}
	if target.User != nil {
		return nil, errors.New("下载地址不能包含用户信息")
	}
	if !sameHost(target, d.baseURL) && !hostAllowed(target, d.allowedHosts) {
		if len(d.allowedHosts) == 0 {
			return nil, fmt.Errorf("下载地址仅允许网关主机或配置 Import.AllowedDownloadHosts: %s", target.Host)
		}
		return nil, fmt.Errorf("下载地址主机不在允许范围内: %s", target.Host)
	}
	return target, nil
}

func sameHost(target, base *url.URL) bool {
	return target != nil && base != nil && strings.EqualFold(target.Host, base.Host)
}

func hostAllowed(target *url.URL, allowed []string) bool {
	for _, entry := range allowed {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.EqualFold(entry, target.Host) {
			return true
		}
		// 白名单项不带端口时按主机名匹配，兼容 OSS 默认 80/443 与自定义端口切换。
		if !strings.Contains(entry, ":") && strings.EqualFold(strings.Trim(entry, "[]"), target.Hostname()) {
			return true
		}
	}
	return false
}

// IsGatewayURL 判断台账地址是否指向网关本机；相对地址按 DownloadBaseUrl 解析后归属网关。
func (d *Downloader) IsGatewayURL(raw string) (bool, error) {
	target, err := d.ResolveURL(raw)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(target.Host, d.baseURL.Host), nil
}

// Open 打开台账文件的流式响应体，底层复用 netx.Client.Download 的单流读取与大小限制能力。
// 调用方负责 Close；错误信息不包含下载票据。
func (d *Downloader) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	target, err := d.ResolveURL(rawURL)
	if err != nil {
		return nil, err
	}
	reader, err := d.client.Download(ctx, target.String())
	if err != nil {
		return nil, mapDownloadError(ctx, err)
	}
	return reader, nil
}

// Download 下载台账文件内容，限制最大字节数；仅用于小文件测试/兼容入口。
// 真实导入执行路径使用 Open/DownloadToFile，避免把大文件整体读入内存。
func (d *Downloader) Download(ctx context.Context, rawURL string) ([]byte, error) {
	reader, err := d.Open(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, d.mapBodyError(ctx, err)
	}
	if int64(len(data)) > d.maxBytes {
		return nil, fmt.Errorf("台账文件超过大小限制（%d 字节）", d.maxBytes)
	}
	if len(data) == 0 {
		return nil, errors.New("台账文件为空")
	}
	return data, nil
}

// fileWriteError 表示本地落盘失败（区别于网络下载/大小限制错误），便于调用方区分失败原因。
type fileWriteError struct {
	err error
}

func (e *fileWriteError) Error() string { return e.err.Error() }
func (e *fileWriteError) Unwrap() error { return e.err }

// DownloadToFile 以流式 reader 下载台账文件到目标文件：先写同目录临时文件，成功后原子重命名。
// 全程仅保留固定大小缓冲区，不将整个文件读入内存。
func (d *Downloader) DownloadToFile(ctx context.Context, rawURL, destPath string) error {
	reader, err := d.Open(ctx, rawURL)
	if err != nil {
		return err
	}
	defer reader.Close()

	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return &fileWriteError{err: fmt.Errorf("create directory: %w", err)}
	}
	tmpFile, err := os.CreateTemp(dir, "."+filepath.Base(destPath)+".*.tmp")
	if err != nil {
		return &fileWriteError{err: fmt.Errorf("create temp file: %w", err)}
	}
	tmpPath := tmpFile.Name()
	success := false
	defer func() {
		_ = tmpFile.Close()
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()

	buf := make([]byte, 64*1024)
	var total int64
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			if _, writeErr := tmpFile.Write(buf[:n]); writeErr != nil {
				return &fileWriteError{err: fmt.Errorf("write file: %w", writeErr)}
			}
			total += int64(n)
			if total > d.maxBytes {
				return fmt.Errorf("台账文件超过大小限制（%d 字节）", d.maxBytes)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return d.mapBodyError(ctx, readErr)
		}
	}
	if total == 0 {
		return errors.New("台账文件为空")
	}
	if err := tmpFile.Close(); err != nil {
		return &fileWriteError{err: fmt.Errorf("close file: %w", err)}
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return &fileWriteError{err: fmt.Errorf("chmod file: %w", err)}
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return &fileWriteError{err: fmt.Errorf("rename file: %w", err)}
	}
	success = true
	return nil
}

func (d *Downloader) mapBodyError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return errors.New("任务已取消")
	}
	if isDownloadTooLargeError(err) {
		return fmt.Errorf("台账文件超过大小限制（%d 字节）", d.maxBytes)
	}
	return errors.New("读取台账文件失败")
}

func mapDownloadError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return errors.New("任务已取消")
	}
	message := err.Error()
	if strings.HasPrefix(message, "download failed: status ") {
		status := strings.TrimSpace(strings.TrimPrefix(message, "download failed: status "))
		return fmt.Errorf("下载台账文件失败: HTTP %s", status)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return fmt.Errorf("下载台账文件失败: %v", urlErr.Err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("下载台账文件失败: 请求超时")
	}
	return errors.New("下载台账文件失败")
}

func isDownloadTooLargeError(err error) bool {
	if err == nil {
		return false
	}
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "too large")
}

// redactedURL 去掉查询参数与用户信息，避免临时票据进入错误信息或日志。
func redactedURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	copyURL := *u
	copyURL.User = nil
	copyURL.RawQuery = ""
	copyURL.Fragment = ""
	return copyURL.String()
}
