package importer

import (
	"context"
	"path/filepath"
	"strings"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/carbonx"
	"zero-service/common/filex"
	"zero-service/model"
)

// importSourceTarget 计算导入源文件归档到共享卷的相对路径与绝对路径。
// 路径规则：<Import.PathPrefix>/<yyyymmdd>/<taskId>-source.<ext>。
func importSourceTarget(rootPath string, cfg config.ImportConfig, task *model.IecImportTask) (string, string, error) {
	extension := importSourceExtension(task.FileName)
	relPath, err := filex.JoinStoredPath(
		cfg.EffectivePathPrefix(),
		carbonx.NowDateCompact(),
		task.Id+"-source"+extension,
	)
	if err != nil {
		return "", "", err
	}
	_, fullPath, err := filex.ResolveStoredPath(rootPath, relPath)
	if err != nil {
		return "", "", err
	}
	return relPath, fullPath, nil
}

// archiveImportSource 将台账文件流式下载到共享卷归档目录，返回相对路径与本地绝对路径。
// 底层先写临时文件再原子重命名，不将文件整体读入内存；调用方负责回写 source_file_path 并作为解析源文件。
func (m *Manager) archiveImportSource(ctx context.Context, task *model.IecImportTask) (string, string, error) {
	relPath, fullPath, err := importSourceTarget(m.rootPath, m.cfg, task)
	if err != nil {
		return "", "", &fileWriteError{err: err}
	}
	if err := m.downloader.DownloadToFile(ctx, task.FileUrl, fullPath); err != nil {
		return "", "", err
	}
	return relPath, fullPath, nil
}

func importSourceExtension(fileName string) string {
	switch ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName))); ext {
	case ".xlsx", ".csv", ".txt":
		return ext
	default:
		return ".dat"
	}
}
