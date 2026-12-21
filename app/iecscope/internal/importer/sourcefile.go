package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"zero-service/common/carbonx"
	"zero-service/common/filex"
	"zero-service/model"
)

// resolveImportSourceFile 按任务 source_file_path 从共享卷挂载根目录直接解析已存在的源文件
// （网关上传文件与已归档第三方源文件均落在此卷，无需再次经网关下载）。
func (m *Manager) resolveImportSourceFile(task *model.IecImportTask) (string, bool, error) {
	if task == nil || !task.SourceFilePath.Valid {
		return "", false, nil
	}
	relPath := strings.TrimSpace(task.SourceFilePath.String)
	if relPath == "" {
		return "", false, nil
	}
	_, fullPath, err := filex.ResolveStoredPath(m.cfg.EffectiveSourceFileRootPath(), relPath)
	if err != nil {
		return "", false, err
	}
	stat, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if stat.IsDir() {
		return "", false, nil
	}
	return fullPath, true, nil
}

// importSourceTarget 计算第三方导入源文件归档到共享卷的相对路径与绝对路径。
func (m *Manager) importSourceTarget(task *model.IecImportTask) (string, string, error) {
	if task == nil {
		return "", "", fmt.Errorf("导入任务为空")
	}
	extension := importSourceExtension(task.FileName)
	relPath, err := filex.JoinStoredPath(
		m.cfg.EffectiveSourceFilePathPrefix(),
		carbonx.NowDateCompact(),
		task.Id+extension,
	)
	if err != nil {
		return "", "", err
	}
	_, fullPath, err := filex.ResolveStoredPath(m.cfg.EffectiveSourceFileRootPath(), relPath)
	if err != nil {
		return "", "", err
	}
	return relPath, fullPath, nil
}

// archiveImportSource 以流式方式将第三方下载的台账原文件保存到共享卷，返回相对路径与本地绝对路径。
// 底层先写临时文件再原子重命名，不将文件整体读入内存；调用方负责回写 source_file_path 并作为解析源文件。
func (m *Manager) archiveImportSource(ctx context.Context, task *model.IecImportTask) (string, string, error) {
	relPath, fullPath, err := m.importSourceTarget(task)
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
