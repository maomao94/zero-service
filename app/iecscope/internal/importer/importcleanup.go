package importer

import (
	"context"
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
		if err := m.removeImportTaskFiles(ctx, task, cutoff); err != nil {
			logx.WithContext(taskCtx).Errorf("remove expired import file failed: %v", err)
			continue
		}
		if err := m.store.ClearFilePaths(ctx, task.Id); err != nil {
			logx.WithContext(taskCtx).Errorf("clear expired import file paths failed: %v", err)
		}
	}
}

// removeImportTaskFiles 删除已归任务所有的文件；多实例并发清理时删除按不存在幂等处理，
// 共享源文件仍被其他未过期任务引用时只解绑本任务路径，由最后一个引用过期时删除。
func (m *Manager) removeImportTaskFiles(ctx context.Context, task *model.IecImportTask, cutoff time.Time) error {
	if task == nil {
		return nil
	}
	if task.ErrorFilePath.Valid {
		if path := strings.TrimSpace(task.ErrorFilePath.String); path != "" {
			if err := removeImportStoredFile(m.cfg.EffectiveErrorFileRootPath(), path); err != nil {
				return err
			}
		}
	}
	if task.SourceFilePath.Valid {
		if path := strings.TrimSpace(task.SourceFilePath.String); path != "" {
			referenced, err := m.store.SourceFileReferencedByOtherTask(ctx, task.Id, path, cutoff)
			if err != nil {
				return err
			}
			if !referenced {
				if err := removeImportStoredFile(m.cfg.EffectiveSourceFileRootPath(), path); err != nil {
					return err
				}
			}
		}
	}
	return nil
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
