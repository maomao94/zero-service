package filex

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// DefaultRootPath 是网关映射卷默认根目录。
	DefaultRootPath = "/opt/nfs"
	// DefaultDownloadURL 是网关文件下载默认地址前缀。
	DefaultDownloadURL = "/v1/file/download"
)

// CleanStoredPath 规范化并拒绝绝对路径、上级目录等越界形式。
func CleanStoredPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsRune(raw, '\x00') {
		return "", errors.New("文件路径不合法")
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("文件路径不合法")
	}
	return cleaned, nil
}

// ResolveStoredPath 把相对路径映射到卷根目录内，确保不会通过 .. 或绝对路径逃逸根目录。
func ResolveStoredPath(rootPath, raw string) (string, string, error) {
	rel, err := CleanStoredPath(raw)
	if err != nil {
		return "", "", err
	}
	root := strings.TrimSpace(rootPath)
	if root == "" {
		root = DefaultRootPath
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	full := filepath.Join(rootAbs, filepath.FromSlash(rel))
	check, err := filepath.Rel(rootAbs, full)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(os.PathSeparator)) {
		return "", "", errors.New("文件路径不合法")
	}
	return rel, full, nil
}

// BuildDownloadURL 拼接带临时票据的文件下载地址。
func BuildDownloadURL(base, relPath, ticket string) (string, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultDownloadURL
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("path", relPath)
	query.Set("ticket", ticket)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// NormalizeDownloadURL 供需要统一地址格式的调用方复用。
func NormalizeDownloadURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return DefaultDownloadURL
	}
	return base
}

// JoinStoredPath 拼接并校验相对存储路径。
func JoinStoredPath(parts ...string) (string, error) {
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		rel, err := CleanStoredPath(part)
		if err != nil {
			return "", err
		}
		cleaned = append(cleaned, rel)
	}
	if len(cleaned) == 0 {
		return "", fmt.Errorf("文件路径不能为空")
	}
	joined, err := CleanStoredPath(path.Join(cleaned...))
	if err != nil {
		return "", err
	}
	return joined, nil
}
