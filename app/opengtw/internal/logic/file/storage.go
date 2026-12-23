package file

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"

	"zero-service/app/opengtw/internal/config"
	"zero-service/common/filex"
)

var errFileTooLarge = errors.New("file too large")

// normalizeBizType 校验业务类型目录名，只允许字母、数字、下划线和短横线。
func normalizeBizType(raw string) (string, error) {
	bizType := strings.TrimSpace(raw)
	if bizType == "" {
		return "file", nil
	}
	if len(bizType) > 32 {
		return "", fmt.Errorf("bizType 长度不能超过 32")
	}
	for _, r := range bizType {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return "", fmt.Errorf("bizType 仅允许字母、数字、下划线和短横线")
	}
	return bizType, nil
}

// resolveUploadTicketTTL 解析上传接口自定义票据有效期（秒）；为空时使用默认值。
func resolveUploadTicketTTL(raw string, defaultTTL int64) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultTTL, nil
	}
	ttl, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ttl <= 0 {
		return 0, fmt.Errorf("ticketTTL 必须为正整数秒")
	}
	const maxDurationTTLSeconds = int64((1<<63 - 1) / int64(time.Second))
	if ttl > maxDurationTTLSeconds {
		return 0, fmt.Errorf("ticketTTL 过大")
	}
	return ttl, nil
}

func validSegment(segment string) bool {
	if segment == "" || len(segment) > 64 {
		return false
	}
	for _, r := range segment {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func sanitizeOriginalFileName(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	raw = path.Base(strings.TrimSpace(raw))
	raw = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	if raw == "" || raw == "." || raw == "/" {
		return ""
	}
	return raw
}

func safeExtension(fileName string) string {
	ext := path.Ext(fileName)
	if ext == "" || len(ext) > 16 {
		return ""
	}
	for i, r := range ext {
		if i == 0 {
			if r != '.' {
				return ""
			}
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			continue
		}
		return ""
	}
	return ext
}

// resolveDownloadFileName 优先使用调用方指定的下载文件名，清理路径与控制字符后生效；
// 为空或超过 255 字节时回退存储文件名，避免异常响应头。
func resolveDownloadFileName(raw, fallback string) string {
	name := sanitizeOriginalFileName(raw)
	if name == "" || len(name) > 255 {
		return fallback
	}
	return name
}

// resolveStoredPath 把相对路径映射到网关卷内，确保不会通过 .. 或绝对路径逃逸根目录。
func resolveStoredPath(rootPath, raw string) (string, string, error) {
	if strings.TrimSpace(rootPath) == "" {
		rootPath = config.DefaultFileRootPath
	}
	return filex.ResolveStoredPath(rootPath, raw)
}

func copyWithLimit(dst io.Writer, src io.Reader, maxSize int64) (int64, error) {
	written, err := io.Copy(dst, io.LimitReader(src, maxSize+1))
	if err != nil {
		return written, err
	}
	if written > maxSize {
		return written, errFileTooLarge
	}
	return written, nil
}

func isMaxBytesError(err error) bool {
	if err == nil {
		return false
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return true
	}
	return strings.Contains(err.Error(), "request body too large")
}

func buildDownloadUrl(base, relPath, ticket string) (string, error) {
	if strings.TrimSpace(base) == "" {
		base = config.DefaultFileDownloadUrl
	}
	return filex.BuildDownloadURL(base, relPath, ticket)
}
