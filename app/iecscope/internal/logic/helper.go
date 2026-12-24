package logic

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/authctx"
	"zero-service/common/carbonx"
	"zero-service/common/iec104/util"
	"zero-service/model"
)

// currentOperator 返回关系库写操作审计使用的操作者标识。
// 优先用户身份，其次开放平台应用身份；均不存在时返回空串。
func currentOperator(ctx context.Context) string {
	if userID := strings.TrimSpace(authctx.GetUserId(ctx)); userID != "" {
		return userID
	}
	return strings.TrimSpace(authctx.GetAppID(ctx))
}

func ledgerTypeFromPb(value iecscope.LedgerType) (string, bool) {
	switch value {
	case iecscope.LedgerType_LEDGER_TYPE_DEVICE:
		return model.ImportLedgerTypeDevice, true
	case iecscope.LedgerType_LEDGER_TYPE_POINT:
		return model.ImportLedgerTypePoint, true
	default:
		return "", false
	}
}

func ledgerTypeToPb(value string) iecscope.LedgerType {
	switch value {
	case model.ImportLedgerTypeDevice:
		return iecscope.LedgerType_LEDGER_TYPE_DEVICE
	case model.ImportLedgerTypePoint:
		return iecscope.LedgerType_LEDGER_TYPE_POINT
	default:
		return iecscope.LedgerType_LEDGER_TYPE_UNSPECIFIED
	}
}

func importStatusFromPb(value iecscope.ImportTaskStatus) (string, bool) {
	switch value {
	case iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_PENDING:
		return model.ImportTaskStatusPending, true
	case iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_RUNNING:
		return model.ImportTaskStatusRunning, true
	case iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_SUCCEEDED:
		return model.ImportTaskStatusSucceeded, true
	case iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_FAILED:
		return model.ImportTaskStatusFailed, true
	default:
		return "", false
	}
}

func importStatusToPb(value string) iecscope.ImportTaskStatus {
	switch value {
	case model.ImportTaskStatusPending:
		return iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_PENDING
	case model.ImportTaskStatusRunning:
		return iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_RUNNING
	case model.ImportTaskStatusSucceeded:
		return iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_SUCCEEDED
	case model.ImportTaskStatusFailed:
		return iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_FAILED
	default:
		return iecscope.ImportTaskStatus_IMPORT_TASK_STATUS_UNSPECIFIED
	}
}

func toPbImportTask(task *model.IecImportTask) *iecscope.ImportTaskItem {
	if task == nil {
		return nil
	}
	item := &iecscope.ImportTaskItem{
		Id:             task.Id,
		CreateTime:     carbonx.FormatDateTimeMicro(task.CreateTime),
		UpdateTime:     carbonx.FormatDateTimeMicro(task.UpdateTime),
		CreateUser:     task.CreateUser,
		LedgerType:     ledgerTypeToPb(task.LedgerType),
		FileName:       task.FileName,
		Status:         importStatusToPb(task.Status),
		Total:          task.Total,
		Created:        task.Created,
		Updated:        task.Updated,
		Skipped:        task.Skipped,
		Ignored:        task.Ignored,
		ErrorMessage:   task.ErrorMessage.String,
		ErrorFilePath:  task.ErrorFilePath.String,
		SourceFilePath: task.SourceFilePath.String,
	}
	if task.StartedAt.Valid {
		item.StartTime = carbonx.FormatDateTimeMicro(task.StartedAt.Time)
	}
	if task.FinishedAt.Valid {
		item.FinishTime = carbonx.FormatDateTimeMicro(task.FinishedAt.Time)
	}
	item.DurationMs = taskDurationMs(task.CreateTime, task.StartedAt, task.FinishedAt)
	return item
}

func normalizeImportFileName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "\\", "/")
	if idx := strings.LastIndex(value, "/"); idx >= 0 {
		value = value[idx+1:]
	}
	return strings.TrimSpace(value)
}

// deriveImportFileName 尽力从下载地址中解析文件名：优先取 path 查询参数（网关下载地址常见形态），
// 其次取 URL 路径最后一段；无法解析时返回空串。
func deriveImportFileName(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	if queryPath := strings.TrimSpace(parsed.Query().Get("path")); queryPath != "" {
		if name := importFileNameFromPath(queryPath); name != "" {
			return name
		}
	}
	return importFileNameFromPath(parsed.Path)
}

func importFileNameFromPath(rawPath string) string {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return ""
	}
	rawPath = strings.TrimRight(rawPath, "/\\")
	name := normalizeImportFileName(rawPath)
	if name == "" || name == "." || name == ".." {
		return ""
	}
	return name
}

func exportFilterFromPb(in *iecscope.ExportFilter) (model.ExportFilter, error) {
	if in == nil {
		return model.ExportFilter{}, nil
	}
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return model.ExportFilter{}, paramInvalid("filter.stationId 不合法")
	}
	linkIDs, err := normalizeLinkIDs(in.GetLinkIds())
	if err != nil {
		return model.ExportFilter{}, err
	}
	deviceIDs, err := normalizeDeviceIDs(in.GetDeviceIds())
	if err != nil {
		return model.ExportFilter{}, err
	}
	pointIDs, err := normalizePointIDs(in.GetPointIds())
	if err != nil {
		return model.ExportFilter{}, err
	}
	deviceID := strings.TrimSpace(in.GetDeviceId())
	if deviceID != "" {
		normalized, normalizeErr := normalizeDeviceIDs([]string{deviceID})
		if normalizeErr != nil {
			return model.ExportFilter{}, normalizeErr
		}
		deviceID = normalized[0]
	}
	if len(in.GetPointTypes()) > 20 {
		return model.ExportFilter{}, paramRange("pointTypes 最多 20 个")
	}
	var pointTypes []int
	if len(in.GetPointTypes()) > 0 {
		infos, typesErr := typesFromList(in.GetPointTypes())
		if typesErr != nil {
			return model.ExportFilter{}, typesErr
		}
		pointTypes = make([]int, 0, len(infos))
		for _, info := range infos {
			pointTypes = append(pointTypes, int(info.pointType))
		}
	}
	deviceType, err := util.NormalizeDeviceType(in.GetDeviceType())
	if err != nil {
		return model.ExportFilter{}, paramInvalid("filter.deviceType 不合法: %s", err.Error())
	}
	return model.ExportFilter{
		Station:      station,
		DeviceType:   deviceType,
		LinkIDs:      linkIDs,
		DeviceIDs:    deviceIDs,
		PointIDs:     pointIDs,
		DeviceID:     deviceID,
		BusinessType: strings.TrimSpace(in.GetBusinessType()),
		PointTypes:   pointTypes,
		Keyword:      strings.TrimSpace(in.GetKeyword()),
		DeptCode:     strings.TrimSpace(in.GetDeptCode()),
	}, nil
}

func exportFormatFromPb(value iecscope.LedgerExportFormat) (string, bool) {
	switch value {
	case iecscope.LedgerExportFormat_LEDGER_EXPORT_FORMAT_UNSPECIFIED:
		return model.ExportFormatCSV, true
	case iecscope.LedgerExportFormat_LEDGER_EXPORT_FORMAT_XLSX:
		return model.ExportFormatXLSX, true
	case iecscope.LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV:
		return model.ExportFormatCSV, true
	default:
		return "", false
	}
}

func exportFormatToPb(value string) iecscope.LedgerExportFormat {
	switch value {
	case model.ExportFormatXLSX:
		return iecscope.LedgerExportFormat_LEDGER_EXPORT_FORMAT_XLSX
	case model.ExportFormatCSV:
		return iecscope.LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV
	default:
		return iecscope.LedgerExportFormat_LEDGER_EXPORT_FORMAT_UNSPECIFIED
	}
}

func exportStatusFromPb(value iecscope.ExportTaskStatus) (string, bool) {
	switch value {
	case iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_PENDING:
		return model.ExportTaskStatusPending, true
	case iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_RUNNING:
		return model.ExportTaskStatusRunning, true
	case iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_SUCCEEDED:
		return model.ExportTaskStatusSucceeded, true
	case iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_FAILED:
		return model.ExportTaskStatusFailed, true
	case iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_EXPIRED:
		return model.ExportTaskStatusExpired, true
	default:
		return "", false
	}
}

func exportStatusToPb(value string) iecscope.ExportTaskStatus {
	switch value {
	case model.ExportTaskStatusPending:
		return iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_PENDING
	case model.ExportTaskStatusRunning:
		return iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_RUNNING
	case model.ExportTaskStatusSucceeded:
		return iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_SUCCEEDED
	case model.ExportTaskStatusFailed:
		return iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_FAILED
	case model.ExportTaskStatusExpired:
		return iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_EXPIRED
	default:
		return iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_UNSPECIFIED
	}
}

func toPbExportTask(task *model.IecExportTask) *iecscope.ExportTaskItem {
	if task == nil {
		return nil
	}
	item := &iecscope.ExportTaskItem{
		Id:           task.Id,
		CreateTime:   carbonx.FormatDateTimeMicro(task.CreateTime),
		UpdateTime:   carbonx.FormatDateTimeMicro(task.UpdateTime),
		CreateUser:   task.CreateUser,
		LedgerType:   ledgerTypeToPb(task.LedgerType),
		Format:       exportFormatToPb(task.Format),
		FileName:     task.FileName,
		Status:       exportStatusToPb(task.Status),
		Total:        task.Total,
		Exported:     task.Exported,
		FileSize:     task.FileSize,
		ErrorMessage: task.ErrorMessage.String,
		FilePath:     task.FilePath.String,
	}
	if task.StartedAt.Valid {
		item.StartTime = carbonx.FormatDateTimeMicro(task.StartedAt.Time)
	}
	if task.FinishedAt.Valid {
		item.FinishTime = carbonx.FormatDateTimeMicro(task.FinishedAt.Time)
	}
	if task.ExpiresAt.Valid {
		item.ExpiresAt = carbonx.FormatDateTimeMicro(task.ExpiresAt.Time)
	}
	item.DurationMs = taskDurationMs(task.CreateTime, task.StartedAt, task.FinishedAt)
	return item
}

// taskDurationMs 计算任务处理耗时：优先开始处理时间到完成时间；未完成返回 0。
func taskDurationMs(created time.Time, started, finished sql.NullTime) int64 {
	if !finished.Valid || finished.Time.IsZero() {
		return 0
	}
	start := created
	if started.Valid && !started.Time.IsZero() {
		start = started.Time
	}
	if start.IsZero() || finished.Time.Before(start) {
		return 0
	}
	return finished.Time.Sub(start).Milliseconds()
}
