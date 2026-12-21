package model

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"zero-service/common/gormx"
)

const (
	// ImportTaskStatusPending 任务等待 worker 领取。
	ImportTaskStatusPending = "pending"
	// ImportTaskStatusRunning 任务正在下载、解析或写入关系库。
	ImportTaskStatusRunning = "running"
	// ImportTaskStatusSucceeded 任务已成功完成。
	ImportTaskStatusSucceeded = "succeeded"
	// ImportTaskStatusFailed 任务失败，error_message 记录原因。
	ImportTaskStatusFailed = "failed"

	// ImportLedgerTypeDevice 设备表台账。
	ImportLedgerTypeDevice = "device"
	// ImportLedgerTypePoint 点表台账。
	ImportLedgerTypePoint = "point"
)

// IecImportTask 台账异步导入任务。
//
// 源文件只在任务执行期间通过网关临时票据下载，任务表保留源文件地址与相对路径用于审计下载。
type IecImportTask struct {
	gormx.LegacyStringBaseModel

	CreateUser string `gorm:"column:create_user;size:64;comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;comment:更新人" json:"update_user"`
	// AppID 应用标识，用于将问题明细文件放到该应用可申请下载的相对目录下。
	AppID string `gorm:"column:app_id;size:64;comment:创建应用ID" json:"-"`

	LedgerType string `gorm:"column:ledger_type;size:16;index:idx_iec_import_task_type;comment:台账类型 device/point" json:"ledger_type"`
	FileName   string `gorm:"column:file_name;size:255;comment:原始文件名" json:"file_name"`
	FileUrl    string `gorm:"column:file_url;size:2048;comment:内部下载地址，保留用于审计" json:"-"`
	// SourceFilePath 网关上传源文件相对路径，前端凭此向 opengtw 申请临时下载地址用于审计。
	SourceFilePath sql.NullString `gorm:"column:source_file_path;size:512;comment:上传源文件相对路径" json:"-"`
	Status         string         `gorm:"column:status;size:16;not null;default:'pending';index:idx_iec_import_task_status;comment:任务状态 pending/running/succeeded/failed" json:"status"`

	Total   int64 `gorm:"column:total;not null;default:0;comment:已处理数据总行数" json:"total"`
	Created int64 `gorm:"column:created;not null;default:0;comment:新增记录数" json:"created"`
	Updated int64 `gorm:"column:updated;not null;default:0;comment:更新记录数" json:"updated"`
	Skipped int64 `gorm:"column:skipped;not null;default:0;comment:重复跳过行数" json:"skipped"`
	Ignored int64 `gorm:"column:ignored;not null;default:0;comment:校验忽略行数" json:"ignored"`

	ErrorMessage sql.NullString `gorm:"column:error_message;size:2048;comment:失败原因" json:"error_message"`
	// ErrorFilePath 问题明细文件相对路径。
	ErrorFilePath sql.NullString `gorm:"column:error_file_path;size:512;comment:问题明细文件相对路径" json:"-"`
	StartedAt     sql.NullTime   `gorm:"column:started_at;comment:开始处理时间" json:"started_at"`
	FinishedAt    sql.NullTime   `gorm:"column:finished_at;index:idx_iec_import_task_finished_at;comment:完成时间" json:"finished_at"`
}

func (IecImportTask) TableName() string { return "iec_import_task" }

// ImportTaskFilter 导入任务列表筛选条件。
type ImportTaskFilter struct {
	LedgerType string
	Status     string
}

// ImportTaskResult 任务完成时的最终状态与统计。
type ImportTaskResult struct {
	Status        string
	UpdateUser    string
	Total         int64
	Created       int64
	Updated       int64
	Skipped       int64
	Ignored       int64
	ErrorMessage  string
	ErrorFilePath string
}

// NullableString 将空字符串转为 SQL NULL，非空值保持有效。
func NullableString(value string) sql.NullString {
	value = strings.TrimSpace(value)
	return sql.NullString{String: value, Valid: value != ""}
}

// IecImportTaskStore 导入任务持久化存储。
type IecImportTaskStore struct {
	db *gormx.DB
}

func NewIecImportTaskStore(db *gormx.DB) *IecImportTaskStore {
	return &IecImportTaskStore{db: db}
}

// Create 创建任务，默认补齐待处理状态。
func (s *IecImportTaskStore) Create(ctx context.Context, task *IecImportTask) error {
	if task.Status == "" {
		task.Status = ImportTaskStatusPending
	}
	return s.db.WithContext(ctx).Create(task).Error
}

// FindOne 按主键读取任务。
func (s *IecImportTaskStore) FindOne(ctx context.Context, id string) (*IecImportTask, error) {
	var task IecImportTask
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// Claim 原子领取待处理任务并置为导入中；仅一个 worker 能领取成功。
func (s *IecImportTaskStore) Claim(ctx context.Context, id string) (bool, error) {
	now := time.Now()
	res := s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("id = ? AND status = ?", id, ImportTaskStatusPending).
		Updates(map[string]any{
			"status":        ImportTaskStatusRunning,
			"started_at":    now,
			"finished_at":   nil,
			"error_message": nil,
		})
	return res.RowsAffected > 0, res.Error
}

// UpdateProgress 刷新运行中任务按批累计的导入统计，使任务列表能实时展示进度。
func (s *IecImportTaskStore) UpdateProgress(ctx context.Context, id string, progress ImportProgress) error {
	return s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("id = ? AND status = ?", id, ImportTaskStatusRunning).
		Updates(map[string]any{
			"total":   progress.Total,
			"created": progress.Created,
			"updated": progress.Updated,
			"skipped": progress.Skipped,
			"ignored": progress.Ignored,
		}).Error
}

// UpdateSourceFilePath 更新第三方导入源文件归档后的相对路径，供前端审计下载。
func (s *IecImportTaskStore) UpdateSourceFilePath(ctx context.Context, id, sourceFilePath string) error {
	return s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("id = ?", id).
		Update("source_file_path", NullableString(sourceFilePath)).Error
}

// ListFileRetentionExpired 查询超过文件保留期且仍记录问题明细/源文件路径的任务，供后台清理文件。
func (s *IecImportTaskStore) ListFileRetentionExpired(ctx context.Context, cutoff time.Time, limit int) ([]IecImportTask, error) {
	if limit <= 0 {
		limit = 100
	}
	var tasks []IecImportTask
	err := s.db.WithContext(ctx).
		Where("finished_at <= ? AND (error_file_path IS NOT NULL OR source_file_path IS NOT NULL)", cutoff).
		Order("finished_at ASC, id ASC").
		Limit(limit).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// ClearFilePaths 文件清理完成后清空任务表中的问题明细与源文件相对路径。
// 多实例并发清理同一任务时条件更新保持幂等，已清空的任务不会重复写入。
func (s *IecImportTaskStore) ClearFilePaths(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("id = ? AND (error_file_path IS NOT NULL OR source_file_path IS NOT NULL)", id).
		Updates(map[string]any{
			"error_file_path":  nil,
			"source_file_path": nil,
		}).Error
}

// SourceFileReferencedByOtherTask 判断源文件是否仍被其他未过期任务引用，避免并发清理误删共享源文件。
func (s *IecImportTaskStore) SourceFileReferencedByOtherTask(ctx context.Context, id, path string, cutoff time.Time) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("id <> ? AND (source_file_path = ? OR error_file_path = ?) AND (finished_at IS NULL OR finished_at > ?)",
			id, path, path, cutoff).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Finish 写入最终状态与统计；保留源文件地址与相对路径用于审计下载。
func (s *IecImportTaskStore) Finish(ctx context.Context, id string, result ImportTaskResult) error {
	now := time.Now()
	if result.Status == "" {
		result.Status = ImportTaskStatusSucceeded
	}
	updates := map[string]any{
		"status":          result.Status,
		"total":           result.Total,
		"created":         result.Created,
		"updated":         result.Updated,
		"skipped":         result.Skipped,
		"ignored":         result.Ignored,
		"error_message":   NullableString(result.ErrorMessage),
		"error_file_path": NullableString(result.ErrorFilePath),
		"finished_at":     now,
	}
	if result.Status != ImportTaskStatusSucceeded {
		updates["file_url"] = ""
	}
	if user := strings.TrimSpace(result.UpdateUser); user != "" {
		updates["update_user"] = user
	}
	return s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// FailStaleActive 将超过 cutoff 仍处于待处理/运行中的任务置为失败。
// 仅按最后更新时间判断，不依赖实例或节点标识，分布式部署下各实例可安全并发扫描。
func (s *IecImportTaskStore) FailStaleActive(ctx context.Context, cutoff time.Time) (int64, error) {
	res := s.db.WithContext(ctx).Model(&IecImportTask{}).
		Where("status IN ? AND update_time < ?", []string{ImportTaskStatusPending, ImportTaskStatusRunning}, cutoff).
		Updates(map[string]any{
			"status":        ImportTaskStatusFailed,
			"error_message": NullableString("任务长时间未完成，已自动标记失败，请重新提交导入"),
			"finished_at":   time.Now(),
			"file_url":      "",
		})
	return res.RowsAffected, res.Error
}

// List 分页查询导入任务，按创建时间倒序。
func (s *IecImportTaskStore) List(ctx context.Context, filter ImportTaskFilter, pageNum, pageSize int64) ([]IecImportTask, int64, error) {
	db := s.db.WithContext(ctx).Model(&IecImportTask{})
	if filter.LedgerType != "" {
		db = db.Where("ledger_type = ?", filter.LedgerType)
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	var tasks []IecImportTask
	result, err := gormx.QueryPage(db.Order("create_time DESC, id DESC"), pageNum, pageSize, &tasks)
	if err != nil {
		return nil, 0, err
	}
	return tasks, result.Total, nil
}
