package model

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"zero-service/common/gormx"
)

const (
	// ExportTaskStatusPending 任务等待 worker 领取。
	ExportTaskStatusPending = "pending"
	// ExportTaskStatusRunning 任务正在分批查询并写入导出文件。
	ExportTaskStatusRunning = "running"
	// ExportTaskStatusSucceeded 任务导出成功，文件可下载。
	ExportTaskStatusSucceeded = "succeeded"
	// ExportTaskStatusFailed 任务失败，error_message 记录原因。
	ExportTaskStatusFailed = "failed"
	// ExportTaskStatusExpired 导出文件超过保留期已被清理。
	ExportTaskStatusExpired = "expired"
	// ExportTaskStatusStopped 导出任务已被停止，临时文件已清理。
	ExportTaskStatusStopped = "stopped"

	// ExportFormatXLSX Excel 工作簿。
	ExportFormatXLSX = "xlsx"
	// ExportFormatCSV CSV 文件。
	ExportFormatCSV = "csv"
)

// IecExportTask 台账异步导出任务（下载中心）。
//
// 导出任务不绑定 app_id，导出文件写入共享卷内的公共目录，任务表只保留相对路径供调用方下载。
type IecExportTask struct {
	gormx.LegacyStringBaseModel

	CreateUser string `gorm:"column:create_user;size:64;comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;comment:更新人" json:"update_user"`

	LedgerType string `gorm:"column:ledger_type;size:16;index:idx_iec_export_task_type;comment:台账类型 device/point" json:"ledger_type"`
	Format     string `gorm:"column:format;size:16;comment:导出格式 xlsx/csv" json:"format"`
	FileName   string `gorm:"column:file_name;size:255;comment:导出文件名" json:"file_name"`
	FilterJSON string `gorm:"column:filter_json;type:text;comment:导出筛选条件JSON" json:"-"`
	Status     string `gorm:"column:status;size:16;not null;default:'pending';index:idx_iec_export_task_status;comment:任务状态 pending/running/succeeded/failed/expired/stopped" json:"status"`

	Total    int64 `gorm:"column:total;not null;default:0;comment:待导出总行数" json:"total"`
	Exported int64 `gorm:"column:exported;not null;default:0;comment:已导出行数" json:"exported"`
	FileSize int64 `gorm:"column:file_size;not null;default:0;comment:导出文件大小（字节）" json:"file_size"`

	ErrorMessage sql.NullString `gorm:"column:error_message;size:2048;comment:失败原因" json:"error_message"`
	FilePath     sql.NullString `gorm:"column:file_path;size:512;comment:导出文件相对路径" json:"-"`
	StartedAt    sql.NullTime   `gorm:"column:started_at;comment:开始处理时间" json:"started_at"`
	FinishedAt   sql.NullTime   `gorm:"column:finished_at;comment:完成时间" json:"finished_at"`
	ExpiresAt    sql.NullTime   `gorm:"column:expires_at;comment:文件过期时间" json:"expires_at"`
}

func (IecExportTask) TableName() string { return "iec_export_task" }

// ExportTaskFilter 导出任务列表筛选条件。
type ExportTaskFilter struct {
	LedgerType string
	Status     string
	Statuses   []string
}

// ExportFilter 台账导出的数据筛选条件，与点位管理/设备管理列表筛选口径一致。
type ExportFilter struct {
	Station      string
	DeviceType   string
	LinkIDs      []string
	DeviceIDs    []string
	PointIDs     []string
	DeviceID     string
	BusinessType string
	PointTypes   []int
	Keyword      string
	DeptCode     string
}

// Encode 将导出筛选条件序列化为任务表存储的 JSON 文本。
func (f ExportFilter) Encode() (string, error) {
	data, err := json.Marshal(f)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// DecodeExportFilter 解析任务表中的导出筛选条件 JSON；空字符串表示无筛选条件。
func DecodeExportFilter(raw string) (ExportFilter, error) {
	var filter ExportFilter
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return filter, nil
	}
	if err := json.Unmarshal([]byte(raw), &filter); err != nil {
		return ExportFilter{}, err
	}
	return filter, nil
}

// ExportProgress 导出任务处理进度。
type ExportProgress struct {
	Total    int64
	Exported int64
}

// ExportTaskResult 导出任务完成时的最终状态与文件信息。
type ExportTaskResult struct {
	Status       string
	UpdateUser   string
	Total        int64
	Exported     int64
	FileSize     int64
	ErrorMessage string
	FilePath     string
	ExpiresAt    time.Time
}

// IecExportTaskStore 导出任务持久化存储。
type IecExportTaskStore struct {
	db *gormx.DB
}

func NewIecExportTaskStore(db *gormx.DB) *IecExportTaskStore {
	return &IecExportTaskStore{db: db}
}

// Create 创建任务，默认补齐待处理状态。
func (s *IecExportTaskStore) Create(ctx context.Context, task *IecExportTask) error {
	if task.Status == "" {
		task.Status = ExportTaskStatusPending
	}
	return s.db.WithContext(ctx).Create(task).Error
}

// FindOne 按主键读取任务。
func (s *IecExportTaskStore) FindOne(ctx context.Context, id string) (*IecExportTask, error) {
	var task IecExportTask
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// Claim 原子领取待处理任务并置为导出中；仅一个 worker 能领取成功。
func (s *IecExportTaskStore) Claim(ctx context.Context, id string) (bool, error) {
	now := time.Now()
	res := s.db.WithContext(ctx).Model(&IecExportTask{}).
		Where("id = ? AND status = ?", id, ExportTaskStatusPending).
		Updates(map[string]any{
			"status":        ExportTaskStatusRunning,
			"started_at":    now,
			"finished_at":   nil,
			"expires_at":    nil,
			"error_message": nil,
			"file_path":     nil,
			"file_size":     0,
			"exported":      0,
		})
	return res.RowsAffected > 0, res.Error
}

// UpdateProgress 刷新运行中任务的导出进度。
func (s *IecExportTaskStore) UpdateProgress(ctx context.Context, id string, progress ExportProgress) error {
	return s.db.WithContext(ctx).Model(&IecExportTask{}).
		Where("id = ? AND status = ?", id, ExportTaskStatusRunning).
		Updates(map[string]any{
			"total":    progress.Total,
			"exported": progress.Exported,
		}).Error
}

// Finish 写入最终状态、导出统计与文件信息。
func (s *IecExportTaskStore) Finish(ctx context.Context, id string, result ExportTaskResult) error {
	now := time.Now()
	if result.Status == "" {
		result.Status = ExportTaskStatusSucceeded
	}
	var expiresAt any
	if !result.ExpiresAt.IsZero() {
		expiresAt = result.ExpiresAt
	}
	updates := map[string]any{
		"status":        result.Status,
		"total":         result.Total,
		"exported":      result.Exported,
		"file_size":     result.FileSize,
		"error_message": NullableString(result.ErrorMessage),
		"file_path":     NullableString(result.FilePath),
		"expires_at":    expiresAt,
		"finished_at":   now,
	}
	if result.Status != ExportTaskStatusSucceeded {
		updates["file_path"] = nil
		updates["file_size"] = 0
		updates["expires_at"] = nil
	}
	if user := strings.TrimSpace(result.UpdateUser); user != "" {
		updates["update_user"] = user
	}
	return s.db.WithContext(ctx).Model(&IecExportTask{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// FailStaleActive 将超过 cutoff 仍处于待处理/运行中的导出任务置为失败。
func (s *IecExportTaskStore) FailStaleActive(ctx context.Context, cutoff time.Time) (int64, error) {
	res := s.db.WithContext(ctx).Model(&IecExportTask{}).
		Where("status IN ? AND update_time < ?", []string{ExportTaskStatusPending, ExportTaskStatusRunning}, cutoff).
		Updates(map[string]any{
			"status":        ExportTaskStatusFailed,
			"error_message": NullableString("任务长时间未完成，已自动标记失败，请重新发起导出"),
			"finished_at":   time.Now(),
			"file_path":     nil,
			"file_size":     0,
			"expires_at":    nil,
		})
	return res.RowsAffected, res.Error
}

// ListExpired 查询超过保留期的成功任务，供后台清理导出文件。
func (s *IecExportTaskStore) ListExpired(ctx context.Context, now time.Time, limit int) ([]IecExportTask, error) {
	if limit <= 0 {
		limit = 100
	}
	var tasks []IecExportTask
	err := s.db.WithContext(ctx).
		Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", ExportTaskStatusSucceeded, now).
		Order("expires_at ASC, id ASC").
		Limit(limit).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// MarkExpired 清理导出文件后标记任务已过期；条件更新保证多实例并发清理幂等。
func (s *IecExportTaskStore) MarkExpired(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Model(&IecExportTask{}).
		Where("id = ? AND status = ?", id, ExportTaskStatusSucceeded).
		Updates(map[string]any{
			"status":    ExportTaskStatusExpired,
			"file_path": nil,
			"file_size": 0,
		}).Error
}

// List 分页查询导出任务，按创建时间倒序。
func (s *IecExportTaskStore) List(ctx context.Context, filter ExportTaskFilter, pageNum, pageSize int64) ([]IecExportTask, int64, error) {
	db := s.db.WithContext(ctx).Model(&IecExportTask{})
	if filter.LedgerType != "" {
		db = db.Where("ledger_type = ?", filter.LedgerType)
	}
	if len(filter.Statuses) > 0 {
		db = db.Where("status IN ?", filter.Statuses)
	} else if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	var tasks []IecExportTask
	result, err := gormx.QueryPage(db.Order("create_time DESC, id DESC"), pageNum, pageSize, &tasks)
	if err != nil {
		return nil, 0, err
	}
	return tasks, result.Total, nil
}
