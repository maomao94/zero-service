package importer

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"time"

	"zero-service/common/filex"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/logx"
)

// cleanupExpiredFiles 清理超过保留期的导入问题明细文件与归档源文件，并清空任务表路径。
func (m *Manager) cleanupExpiredFiles(ctx context.Context) {
	cutoff := time.Now().Add(-m.cfg.EffectiveFileRetention())
	tasks, err := m.store.ListFileRetentionExpired(ctx, cutoff, 100)
	if err != nil {
		if m.ctx.Err() == nil {
			logx.WithContext(ctx).Errorf("list expired import files failed: %v", err)
		}
		return
	}
	for i := range tasks {
		task := &tasks[i]
		taskCtx := logx.ContextWithFields(ctx, logx.Field("task_id", task.Id))
		if err := m.removeImportTaskFiles(task); err != nil {
			logx.WithContext(taskCtx).Errorf("remove expired import file failed: %v", err)
			continue
		}
		if err := m.store.ClearFilePaths(ctx, task.Id); err != nil {
			logx.WithContext(taskCtx).Errorf("clear expired import file paths failed: %v", err)
		}
	}
}

// removeImportTaskFiles 删除任务归档的问题明细文件与源文件；多实例并发清理时删除按不存在幂等处理。
func (m *Manager) removeImportTaskFiles(task *model.IecImportTask) error {
	if task == nil {
		return nil
	}
	for _, path := range []string{
		nullableFilePath(task.ErrorFilePath),
		nullableFilePath(task.SourceFilePath),
	} {
		if path == "" {
			continue
		}
		if err := removeImportStoredFile(m.cfg.EffectiveRootPath(), path); err != nil {
			return err
		}
	}
	return nil
}

func nullableFilePath(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return strings.TrimSpace(value.String)
}

func removeImportStoredFile(rootPath, relPath string) error {
	_, fullPath, err := filex.ResolveStoredPath(rootPath, relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
