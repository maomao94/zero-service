package exporter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/carbonx"
	"zero-service/common/exportx"
	"zero-service/common/filex"
	"zero-service/common/taskx"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// defaultExportBatchSize 单批查询行数兜底值。
	defaultExportBatchSize = 1000
	// stopMessageUser 用户调用停止接口主动停止任务时的错误信息。
	stopMessageUser = "用户手动停止任务"
	// stopMessageShutdown 进程优雅停服收尾任务时的错误信息，用于与用户手动停止区分。
	stopMessageShutdown = "服务停服，任务已中断"
)

var (
	errExportRowLimit = errors.New("导出行数超过上限")
	errExportWriteRow = errors.New("写入导出行失败")
)

// Manager 下载中心后台任务管理器：任务持久化在关系库，创建任务的实例按并发上限执行任务。
// 任务运行上下文按 taskID 登记，停止请求可在本实例直接取消，也可通过 MQTT 广播按 taskID 路由到所属实例取消。
type Manager struct {
	*taskx.Manager
	cfg          config.ExportConfig
	rootPath     string
	store        *model.IecExportTaskStore
	deviceStore  *model.IecDeviceStore
	mappingStore *model.DevicePointMappingStore
}

// NewManager 创建并启动导出任务 worker。
func NewManager(
	cfg config.ExportConfig,
	rootPath string,
	store *model.IecExportTaskStore,
	deviceStore *model.IecDeviceStore,
	mappingStore *model.DevicePointMappingStore,
) (*Manager, error) {
	if store == nil || deviceStore == nil || mappingStore == nil {
		return nil, errors.New("下载中心依赖未初始化")
	}
	m := &Manager{
		Manager:      taskx.New(taskx.WithMaxConcurrent(cfg.EffectiveMaxConcurrent())),
		cfg:          cfg,
		rootPath:     rootPath,
		store:        store,
		deviceStore:  deviceStore,
		mappingStore: mappingStore,
	}
	m.Go(m.sweepLoop)
	return m, nil
}

// Enqueue 将任务提交到当前实例执行；并发已达上限返回 taskx.ErrPoolFull，
// 管理器已停止或同一任务重复入队返回对应错误，不阻塞调用方。
func (m *Manager) Enqueue(taskID string) error {
	if m == nil || m.Manager == nil || strings.TrimSpace(taskID) == "" {
		return taskx.ErrInvalidTask
	}
	return m.Start(taskID, func(ctx context.Context) {
		m.processTask(ctx, taskID)
	})
}

// StopTask 取消本实例上指定任务并等待其收尾完成；任务不在本实例时返回 (false, nil)。
func (m *Manager) StopTask(ctx context.Context, taskID string) (bool, error) {
	if m == nil || m.Manager == nil {
		return false, nil
	}
	return m.Manager.StopTask(ctx, taskID)
}

// Stop 停止全部后台任务与扫描协程，并等待收尾完成。
func (m *Manager) Stop() {
	if m == nil || m.Manager == nil {
		return
	}
	m.Manager.Stop()
}

// BuildExportFileName 生成可读且唯一的导出文件名，例如 点表台账-S1-20261221131500-abcd1234.csv。
func BuildExportFileName(ledgerType, format, station, taskID string, now time.Time) string {
	label := "台账"
	switch ledgerType {
	case model.ImportLedgerTypeDevice:
		label = "设备表台账"
	case model.ImportLedgerTypePoint:
		label = "点表台账"
	}
	shortID := taskID
	if len(shortID) > 8 {
		shortID = shortID[len(shortID)-8:]
	}
	ext := "csv"
	if format == model.ExportFormatXLSX {
		ext = "xlsx"
	}
	parts := make([]string, 0, 4)
	parts = append(parts, label)
	if station = sanitizeExportFileNamePart(station); station != "" {
		parts = append(parts, station)
	}
	parts = append(parts, carbonx.FormatDateTimeCompact(now, "Asia/Shanghai"), shortID)
	return strings.Join(parts, "-") + "." + ext
}

// sanitizeExportFileNamePart 清理场站标识中的路径分隔符与控制字符，避免导出文件名越出目标目录。
func sanitizeExportFileNamePart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range value {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			if r < 0x20 || r == 0x7f {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	cleaned := strings.Trim(b.String(), ". ")
	if cleaned == "" {
		return ""
	}
	return cleaned
}

func (m *Manager) sweepLoop(ctx context.Context) {
	ticker := time.NewTicker(m.cfg.EffectiveSweepInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweepCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			m.failStaleTasks(sweepCtx)
			m.expireFiles(sweepCtx)
			cancel()
		}
	}
}

func (m *Manager) failStaleTasks(ctx context.Context) {
	cutoff := time.Now().Add(-m.cfg.EffectiveStaleAfter())
	rows, err := m.store.FailStaleActive(ctx, cutoff)
	if err != nil {
		if m.Context().Err() == nil {
			logx.WithContext(ctx).Errorf("fail stale export tasks failed: %v", err)
		}
		return
	}
	if rows > 0 {
		logx.WithContext(ctx).Infof("marked %d stale export tasks as failed", rows)
	}
}

func (m *Manager) expireFiles(ctx context.Context) {
	tasks, err := m.store.ListExpired(ctx, time.Now(), 100)
	if err != nil {
		if m.Context().Err() == nil {
			logx.WithContext(ctx).Errorf("list expired export tasks failed: %v", err)
		}
		return
	}
	for _, task := range tasks {
		taskCtx := logx.ContextWithFields(ctx, logx.Field("task_id", task.Id))
		if task.FilePath.Valid {
			if relPath := strings.TrimSpace(task.FilePath.String); relPath != "" {
				_, fullPath, resolveErr := filex.ResolveStoredPath(m.rootPath, relPath)
				if resolveErr != nil {
					logx.WithContext(taskCtx).Errorf("resolve expired export file failed: %v", resolveErr)
					continue
				}
				if removeErr := os.Remove(fullPath); removeErr != nil && !os.IsNotExist(removeErr) {
					logx.WithContext(taskCtx).Errorf("remove expired export file failed: %v", removeErr)
					continue
				}
			}
		}
		if markErr := m.store.MarkExpired(ctx, task.Id); markErr != nil {
			logx.WithContext(taskCtx).Errorf("mark export task expired failed: %v", markErr)
		}
	}
}

func (m *Manager) processTask(taskCtx context.Context, taskID string) {
	logCtx := taskCtx
	claimCtx, claimCancel := context.WithTimeout(context.WithoutCancel(logCtx), 5*time.Second)
	claimed, err := m.store.Claim(claimCtx, taskID)
	claimCancel()
	if err != nil {
		if m.Context().Err() == nil {
			logx.WithContext(logCtx).Errorf("claim export task failed: %v", err)
		}
		return
	}
	if !claimed {
		return
	}

	loadCtx, loadCancel := context.WithTimeout(context.WithoutCancel(logCtx), 5*time.Second)
	task, err := m.store.FindOne(loadCtx, taskID)
	loadCancel()
	if err != nil {
		m.finishTask(logCtx, taskID, model.ExportTaskResult{
			Status:       model.ExportTaskStatusFailed,
			ErrorMessage: "读取导出任务失败，请重新发起导出",
		})
		logx.WithContext(logCtx).Errorf("load export task failed: %v", err)
		return
	}
	logCtx = logx.ContextWithFields(logCtx,
		logx.Field("ledger_type", task.LedgerType),
		logx.Field("format", task.Format),
	)
	if taskCtx.Err() != nil {
		reason := m.stopMessage(taskCtx)
		m.finishTask(logCtx, taskID, model.ExportTaskResult{
			Status:       model.ExportTaskStatusStopped,
			UpdateUser:   task.CreateUser,
			ErrorMessage: reason,
		})
		logx.WithContext(logCtx).Infof("export task stopped before run reason=%s", reason)
		return
	}

	result := m.runTask(taskCtx, task)
	if result.UpdateUser == "" {
		result.UpdateUser = task.CreateUser
	}
	if taskCtx.Err() != nil && result.Status != model.ExportTaskStatusSucceeded && result.Status != model.ExportTaskStatusStopped {
		result.Status = model.ExportTaskStatusStopped
		result.ErrorMessage = m.stopMessage(taskCtx)
		result.FilePath = ""
		result.FileSize = 0
		result.ExpiresAt = time.Time{}
	}
	m.finishTask(logCtx, taskID, result)
	switch result.Status {
	case model.ExportTaskStatusFailed:
		logx.WithContext(logCtx).Infof("export task failed error=%s", result.ErrorMessage)
	case model.ExportTaskStatusStopped:
		logx.WithContext(logCtx).Infof("export task stopped rows=%d", result.Exported)
	default:
		logx.WithContext(logCtx).Infof("export task succeeded rows=%d size=%d", result.Exported, result.FileSize)
	}
}

// stopMessage 根据任务 context 的取消 cause 区分进程停服与用户手动停止，写入错误信息便于排查原因。
func (m *Manager) stopMessage(ctx context.Context) string {
	if errors.Is(context.Cause(ctx), taskx.ErrManagerStopped) {
		return stopMessageShutdown
	}
	return stopMessageUser
}

func (m *Manager) finishTask(logCtx context.Context, taskID string, result model.ExportTaskResult) {
	finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.store.Finish(finishCtx, taskID, result); err != nil {
		logx.WithContext(logCtx).Errorf("finish export task failed: %v", err)
		if result.Status == model.ExportTaskStatusSucceeded && result.FilePath != "" {
			if _, fullPath, resolveErr := filex.ResolveStoredPath(m.rootPath, result.FilePath); resolveErr == nil {
				_ = os.Remove(fullPath)
			}
		}
	}
}

// exportRun 单次导出任务执行上下文，封装进度、文件与结果组装状态。
type exportRun struct {
	m        *Manager
	ctx      context.Context
	task     *model.IecExportTask
	headers  []string
	format   string
	fileName string
	filter   model.ExportFilter
	maxRows  int64

	total    int64
	exported int64

	relPath  string
	fullPath string
	tmpPath  string
	writer   exportx.Writer
	progress *progressUpdater
}

func (m *Manager) runTask(ctx context.Context, task *model.IecExportTask) model.ExportTaskResult {
	run := &exportRun{m: m, ctx: ctx, task: task}
	return run.execute()
}

func (r *exportRun) execute() model.ExportTaskResult {
	if r.ctx.Err() != nil {
		return r.stoppedResult(0, 0)
	}
	if result, ok := r.prepare(); !ok {
		return result
	}
	if result, ok := r.countRows(); !ok {
		return result
	}
	if result, ok := r.prepareFile(); !ok {
		return result
	}
	defer r.writer.Close()
	if r.ctx.Err() != nil {
		return r.stoppedResult(r.total, 0)
	}
	r.progress = newProgressUpdater(r.m.store, r.task.Id)
	defer r.progress.Close()
	r.progress.Report(model.ExportProgress{Total: r.total, Exported: 0})
	if result, ok := r.writeRows(); !ok {
		return result
	}
	return r.completeFile()
}

func (r *exportRun) prepare() (model.ExportTaskResult, bool) {
	headers, ok := exportHeaders(r.task.LedgerType)
	if !ok {
		return r.failedResult("不支持的台账类型"), false
	}
	filter, err := model.DecodeExportFilter(r.task.FilterJSON)
	if err != nil {
		logx.WithContext(r.ctx).Errorf("decode export filter failed: %v", err)
		return r.failedResult("导出筛选条件不合法"), false
	}
	format := strings.TrimSpace(r.task.Format)
	if format == "" {
		format = model.ExportFormatCSV
	}
	if format != model.ExportFormatXLSX && format != model.ExportFormatCSV {
		return r.failedResult("不支持的导出格式"), false
	}
	fileName := strings.TrimSpace(r.task.FileName)
	if fileName == "" {
		return r.failedResult("导出文件名不能为空"), false
	}
	r.headers = headers
	r.filter = filter
	r.format = format
	r.fileName = fileName
	return model.ExportTaskResult{}, true
}

func (r *exportRun) countRows() (model.ExportTaskResult, bool) {
	var countErr error
	switch r.task.LedgerType {
	case model.ImportLedgerTypeDevice:
		r.total, countErr = r.m.deviceStore.CountExport(r.ctx, r.filter)
	case model.ImportLedgerTypePoint:
		r.total, countErr = r.m.mappingStore.CountExport(r.ctx, r.filter)
	}
	if r.ctx.Err() != nil {
		return r.stoppedResult(r.total, 0), false
	}
	if countErr != nil {
		logx.WithContext(r.ctx).Errorf("count export rows failed: %v", countErr)
		return r.failedResult("读取关系库失败，请稍后重试或联系管理员"), false
	}
	r.maxRows = int64(r.m.cfg.EffectiveMaxRows())
	if r.total > r.maxRows {
		return r.failedResult(fmt.Sprintf("导出行数超过上限（%d 行），请缩小筛选范围或按场站分批导出", r.maxRows)), false
	}
	if r.format == model.ExportFormatXLSX && r.total > maxXLSXDataRows {
		return r.failedResult(fmt.Sprintf("导出行数超过 Excel 单表上限（%d 行），请改用 CSV 格式导出", maxXLSXDataRows)), false
	}
	return model.ExportTaskResult{}, true
}

func (r *exportRun) prepareFile() (model.ExportTaskResult, bool) {
	relPath, err := filex.JoinStoredPath(r.m.cfg.EffectivePathPrefix(), carbonx.NowDateCompact(), r.fileName)
	if err != nil {
		logx.WithContext(r.ctx).Errorf("build export file path failed: %v", err)
		return r.failedResult("生成导出文件路径失败"), false
	}
	_, fullPath, err := filex.ResolveStoredPath(r.m.rootPath, relPath)
	if err != nil {
		logx.WithContext(r.ctx).Errorf("resolve export file path failed: %v", err)
		return r.failedResult("生成导出文件路径失败"), false
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		if r.ctx.Err() != nil {
			return r.stoppedResult(r.total, 0), false
		}
		logx.WithContext(r.ctx).Errorf("create export directory failed: %v", err)
		return r.failedResult("创建导出目录失败"), false
	}
	// 临时文件保留目标扩展名，excelize SaveAs 会按扩展名校验格式。
	tmpPath := filepath.Join(filepath.Dir(fullPath), "."+r.task.Id+".tmp."+r.format)
	writer, err := exportx.NewWriter(r.format, tmpPath, r.headers)
	if err != nil {
		logx.WithContext(r.ctx).Errorf("init export writer failed: %v", err)
		return r.failedResult("初始化导出文件失败"), false
	}
	r.relPath = relPath
	r.fullPath = fullPath
	r.tmpPath = tmpPath
	r.writer = writer
	return model.ExportTaskResult{}, true
}

func (r *exportRun) writeRows() (model.ExportTaskResult, bool) {
	var streamErr error
	switch r.task.LedgerType {
	case model.ImportLedgerTypeDevice:
		streamErr = r.m.deviceStore.StreamExport(r.ctx, r.filter, r.m.batchSize(), r.writeDeviceBatch)
	case model.ImportLedgerTypePoint:
		streamErr = r.m.mappingStore.StreamExport(r.ctx, r.filter, r.m.batchSize(), r.writePointBatch)
	}
	if streamErr != nil {
		if r.ctx.Err() != nil {
			return r.stoppedResult(r.total, r.exported), false
		}
		switch {
		case errors.Is(streamErr, errExportRowLimit):
			return r.failedResult(streamErr.Error()), false
		case errors.Is(streamErr, errExportWriteRow):
			logx.WithContext(r.ctx).Errorf("write export file failed: %v", streamErr)
			return r.failedResult("写入导出文件失败，请稍后重试或联系管理员"), false
		default:
			logx.WithContext(r.ctx).Errorf("stream export rows failed: %v", streamErr)
			return r.failedResult("读取关系库失败，请稍后重试或联系管理员"), false
		}
	}
	if r.ctx.Err() != nil {
		return r.stoppedResult(r.total, r.exported), false
	}
	return model.ExportTaskResult{}, true
}

func (r *exportRun) writeDeviceBatch(rows []model.IecDevice) error {
	for _, row := range rows {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if err := r.writer.Write(deviceExportRow(row)); err != nil {
			return fmt.Errorf("%w: %v", errExportWriteRow, err)
		}
	}
	return r.recordExported(int64(len(rows)))
}

func (r *exportRun) writePointBatch(rows []model.IecDevicePointMapping) error {
	for _, row := range rows {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if err := r.writer.Write(pointExportRow(row)); err != nil {
			return fmt.Errorf("%w: %v", errExportWriteRow, err)
		}
	}
	return r.recordExported(int64(len(rows)))
}

func (r *exportRun) recordExported(count int64) error {
	r.exported += count
	if r.exported > r.maxRows {
		return fmt.Errorf("%w（%d 行）", errExportRowLimit, r.maxRows)
	}
	r.progress.Report(model.ExportProgress{Total: r.total, Exported: r.exported})
	return nil
}

func (r *exportRun) completeFile() model.ExportTaskResult {
	if err := r.writer.Complete(); err != nil {
		if r.ctx.Err() != nil {
			return r.stoppedResult(r.total, r.exported)
		}
		logx.WithContext(r.ctx).Errorf("complete export file failed: %v", err)
		return r.failedResult("写入导出文件失败，请稍后重试或联系管理员")
	}
	if r.ctx.Err() != nil {
		return r.stoppedResult(r.total, r.exported)
	}
	if err := os.Rename(r.tmpPath, r.fullPath); err != nil {
		if r.ctx.Err() != nil {
			return r.stoppedResult(r.total, r.exported)
		}
		logx.WithContext(r.ctx).Errorf("save export file failed: %v", err)
		return r.failedResult("保存导出文件失败，请稍后重试或联系管理员")
	}
	if r.ctx.Err() != nil {
		_ = os.Remove(r.fullPath)
		return r.stoppedResult(r.total, r.exported)
	}
	_ = os.Chmod(r.fullPath, 0o644)
	stat, err := os.Stat(r.fullPath)
	if err != nil {
		_ = os.Remove(r.fullPath)
		logx.WithContext(r.ctx).Errorf("stat export file failed: %v", err)
		return r.failedResult("保存导出文件失败，请稍后重试或联系管理员")
	}
	total := r.total
	if r.exported > total {
		total = r.exported
	}
	result := r.baseResult()
	result.Status = model.ExportTaskStatusSucceeded
	result.Total = total
	result.Exported = r.exported
	result.FileSize = stat.Size()
	result.FilePath = r.relPath
	result.ExpiresAt = time.Now().Add(r.m.cfg.EffectiveFileRetention())
	return result
}

func (r *exportRun) baseResult() model.ExportTaskResult {
	return model.ExportTaskResult{UpdateUser: r.task.CreateUser}
}

func (r *exportRun) failedResult(message string) model.ExportTaskResult {
	result := r.baseResult()
	result.Status = model.ExportTaskStatusFailed
	result.ErrorMessage = truncateErrorMessage(message)
	return result
}

func (r *exportRun) stoppedResult(total, exported int64) model.ExportTaskResult {
	result := r.baseResult()
	result.Status = model.ExportTaskStatusStopped
	result.ErrorMessage = r.m.stopMessage(r.ctx)
	result.Total = total
	result.Exported = exported
	return result
}

func (m *Manager) batchSize() int {
	if size := m.cfg.EffectiveBatchSize(); size > 0 {
		return size
	}
	return defaultExportBatchSize
}

// progressUpdater 异步合并并持久化任务进度，避免进度写入阻塞导出主流程。
// 后台协程由 done 通道控制生命周期，Close 负责通知退出并等待最终进度落库。
type progressUpdater struct {
	store  *model.IecExportTaskStore
	taskID string

	mu        sync.Mutex
	latest    *model.ExportProgress
	closed    bool
	closeOnce sync.Once
	wake      chan struct{}
	done      chan struct{}
	wg        sync.WaitGroup
}

func newProgressUpdater(store *model.IecExportTaskStore, taskID string) *progressUpdater {
	updater := &progressUpdater{
		store:  store,
		taskID: taskID,
		wake:   make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	updater.wg.Add(1)
	go updater.loop()
	return updater
}

func (u *progressUpdater) Report(progress model.ExportProgress) {
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return
	}
	u.latest = &progress
	u.mu.Unlock()
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

func (u *progressUpdater) Close() {
	u.closeOnce.Do(func() {
		u.mu.Lock()
		u.closed = true
		u.mu.Unlock()
		close(u.done)
	})
	u.wg.Wait()
}

func (u *progressUpdater) loop() {
	defer u.wg.Done()
	for {
		select {
		case <-u.done:
			u.flushLatest()
			return
		default:
		}
		select {
		case <-u.done:
			u.flushLatest()
			return
		case <-u.wake:
			u.flushLatest()
		}
	}
}

func (u *progressUpdater) flushLatest() {
	for {
		u.mu.Lock()
		progress := u.latest
		u.latest = nil
		u.mu.Unlock()
		if progress == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := u.store.UpdateProgress(ctx, u.taskID, *progress)
		cancel()
		if err != nil {
			logCtx := logx.ContextWithFields(context.Background(), logx.Field("task_id", u.taskID))
			logx.WithContext(logCtx).Errorf("update export task progress failed: %v", err)
		}
	}
}

func truncateErrorMessage(message string) string {
	message = strings.TrimSpace(message)
	runes := []rune(message)
	if len(runes) <= 500 {
		return message
	}
	return string(runes[:500]) + "..."
}
