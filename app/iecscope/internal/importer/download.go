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

// Downloader 将台账文件流式下载归档到共享卷挂载目录。
type Downloader struct {
	maxBytes int64
	client   *netx.Client
}

// NewDownloader 按配置构造下载器，底层统一使用 netx.Client。
func NewDownloader(cfg config.ImportConfig) (*Downloader, error) {
	maxBytes := cfg.EffectiveMaxFileBytes()
	client := netx.NewClient(
		netx.WithDownloadBytesLimit(maxBytes),
		netx.WithHTTPClientOption(func(httpClient *http.Client) {
			httpClient.Timeout = cfg.EffectiveDownloadTimeout()
			httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
				return errors.New("不允许重定向")
			}
		}),
	)
	return &Downloader{
		maxBytes: maxBytes,
		client:   client,
	}, nil
}

// ResolveURL 校验台账文件下载地址，仅支持 http/https 绝对地址且不携带用户信息。
func (d *Downloader) ResolveURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("下载地址不能为空")
	}
	target, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("下载地址格式不合法")
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("下载地址必须为 http/https 绝对地址: %s", redactedURL(target))
	}
	if target.Host == "" {
		return nil, errors.New("下载地址缺少主机名")
	}
	if target.User != nil {
		return nil, errors.New("下载地址不能包含用户信息")
	}
	return target, nil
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
	return d.writeStreamToFile(destPath, reader, func(err error) error {
		return d.mapBodyError(ctx, err)
	})
}

func (d *Downloader) writeStreamToFile(destPath string, reader io.Reader, mapReadError func(error) error) error {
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
			return mapReadError(readErr)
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
