package importer

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/internal/config"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/common/importx"
	"zero-service/common/taskx"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// cacheClearQueueSize 异步缓存清理任务队列容量；导入成功后投递，队列满时仅记录错误日志。
	cacheClearQueueSize = 256
	// cacheClearChunk 单次调用 ieccaller 清理缓存的点位/设备数量上限，避免大台账触发超大 RPC。
	cacheClearChunk = 5000
	// cacheClearCallTimeout 单个缓存清理 RPC 的超时时间，各分片独立计时，避免前慢拖累后续分片。
	cacheClearCallTimeout = 2 * time.Minute
	// stopMessageUser 用户调用停止接口主动停止任务时的错误信息。
	stopMessageUser = "用户手动停止任务"
	// stopMessageShutdown 进程优雅停服收尾任务时的错误信息，用于与用户手动停止区分。
	stopMessageShutdown = "服务停服，任务已中断"
)

// PointMappingCacheClearer 清理 ieccaller 点位映射内存缓存（并负责集群广播）。
type PointMappingCacheClearer interface {
	ClearPointMappingCache(ctx context.Context, req *ieccaller.ClearPointMappingCacheReq) error
}

// Manager 导入中心后台任务管理器：任务持久化在关系库，创建任务的实例按并发上限执行任务。
// 任务运行上下文按 taskID 登记，停止请求可在本实例直接取消，也可通过 MQTT 广播按 taskID 路由到所属实例取消。
type Manager struct {
	*taskx.Manager
	cfg          config.ImportConfig
	rootPath     string
	store        *model.IecImportTaskStore
	importStore  *importStore
	downloader   *Downloader
	cacheClearer PointMappingCacheClearer

	cacheQueue chan cacheClearJob
}

// cacheClearJob 导入成功后的异步缓存清理任务。
type cacheClearJob struct {
	taskID      string
	pointKeys   []string
	deviceInfos []*ieccaller.DeviceInfo
}

// NewManager 创建并启动导入任务 worker。
func NewManager(
	cfg config.ImportConfig,
	rootPath string,
	store *model.IecImportTaskStore,
	db *gormx.DB,
	cacheClearer PointMappingCacheClearer,
) (*Manager, error) {
	if store == nil || db == nil {
		return nil, errors.New("导入中心依赖未初始化")
	}
	downloader, err := NewDownloader(cfg)
	if err != nil {
		return nil, err
	}
	m := &Manager{
		Manager:      taskx.New(taskx.WithMaxConcurrent(cfg.EffectiveMaxConcurrent())),
		cfg:          cfg,
		rootPath:     rootPath,
		store:        store,
		importStore:  newImportStore(db),
		downloader:   downloader,
		cacheClearer: cacheClearer,
		cacheQueue:   make(chan cacheClearJob, cacheClearQueueSize),
	}
	m.Go(m.sweepLoop)
	m.Go(m.cacheWorkerLoop)
	return m, nil
}

// ResolveDownloadURL 校验台账下载地址，仅允许 http/https 绝对地址。
func (m *Manager) ResolveDownloadURL(raw string) (string, error) {
	if m == nil || m.downloader == nil {
		return "", errors.New("导入下载器未初始化")
	}
	target, err := m.downloader.ResolveURL(raw)
	if err != nil {
		return "", err
	}
	return target.String(), nil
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
			m.cleanupExpiredFiles(sweepCtx)
			cancel()
		}
	}
}

func (m *Manager) failStaleTasks(ctx context.Context) {
	cutoff := time.Now().Add(-m.cfg.EffectiveStaleAfter())
	rows, err := m.store.FailStaleActive(ctx, cutoff)
	if err != nil {
		if m.Context().Err() == nil {
			logx.WithContext(ctx).Errorf("fail stale import tasks failed: %v", err)
		}
		return
	}
	if rows > 0 {
		logx.WithContext(ctx).Infof("marked %d stale import tasks as failed", rows)
	}
}

func (m *Manager) processTask(taskCtx context.Context, taskID string) {
	logCtx := taskCtx
	claimCtx, claimCancel := context.WithTimeout(context.WithoutCancel(logCtx), 5*time.Second)
	claimed, err := m.store.Claim(claimCtx, taskID)
	claimCancel()
	if err != nil {
		if m.Context().Err() == nil {
			logx.WithContext(logCtx).Errorf("claim import task failed: %v", err)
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
		m.finishTask(logCtx, taskID, model.ImportTaskResult{
			Status:       model.ImportTaskStatusFailed,
			ErrorMessage: "读取导入任务失败，请重新提交导入",
		})
		logx.WithContext(logCtx).Errorf("load import task failed: %v", err)
		return
	}
	logCtx = logx.ContextWithFields(logCtx,
		logx.Field("ledger_type", task.LedgerType),
		logx.Field("file_name", task.FileName),
	)
	if taskCtx.Err() != nil {
		reason := m.stopMessage(taskCtx)
		m.finishTask(logCtx, taskID, model.ImportTaskResult{
			Status:       model.ImportTaskStatusStopped,
			UpdateUser:   task.CreateUser,
			ErrorMessage: reason,
		})
		logx.WithContext(logCtx).Infof("import task stopped before run reason=%s", reason)
		return
	}

	result := m.runTask(taskCtx, task)
	if result.UpdateUser == "" {
		result.UpdateUser = task.CreateUser
	}
	if taskCtx.Err() != nil && result.Status != model.ImportTaskStatusSucceeded && result.Status != model.ImportTaskStatusStopped {
		result.Status = model.ImportTaskStatusStopped
		result.ErrorMessage = m.stopMessage(taskCtx)
	}
	m.finishTask(logCtx, taskID, result)
	switch result.Status {
	case model.ImportTaskStatusFailed:
		logx.WithContext(logCtx).Infof("import task failed error=%s", result.ErrorMessage)
	case model.ImportTaskStatusStopped:
		logx.WithContext(logCtx).Infof("import task stopped total=%d created=%d updated=%d skipped=%d ignored=%d",
			result.Total, result.Created, result.Updated, result.Skipped, result.Ignored)
	default:
		logx.WithContext(logCtx).Infof("import task succeeded total=%d created=%d updated=%d skipped=%d ignored=%d",
			result.Total, result.Created, result.Updated, result.Skipped, result.Ignored)
	}
}

// stopMessage 根据任务 context 的取消 cause 区分进程停服与用户手动停止，写入错误信息便于排查原因。
func (m *Manager) stopMessage(ctx context.Context) string {
	if errors.Is(context.Cause(ctx), taskx.ErrManagerStopped) {
		return stopMessageShutdown
	}
	return stopMessageUser
}

func (m *Manager) finishTask(logCtx context.Context, taskID string, result model.ImportTaskResult) {
	finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.store.Finish(finishCtx, taskID, result); err != nil {
		logx.WithContext(logCtx).Errorf("finish import task failed: %v", err)
	}
}

func (m *Manager) prepareLedgerSourceFile(ctx context.Context, task *model.IecImportTask) (string, string) {
	// 所有台账地址统一流式下载到共享卷归档目录后再解析，不区分网关地址与外部地址。
	relPath, fullPath, archiveErr := m.archiveImportSource(ctx, task)
	if archiveErr != nil {
		var writeErr *fileWriteError
		if errors.As(archiveErr, &writeErr) {
			logx.WithContext(ctx).Errorf("save import source file failed: %v", archiveErr)
			return "", "保存导入源文件失败，请稍后重试或联系管理员"
		}
		return "", downloadFailureMessage(archiveErr)
	}
	if updateErr := m.store.UpdateSourceFilePath(ctx, task.Id, relPath); updateErr != nil {
		_ = removeImportStoredFile(m.rootPath, relPath)
		logx.WithContext(ctx).Errorf("update import source file path failed: %v", updateErr)
		return "", "保存导入源文件信息失败，请稍后重试或联系管理员"
	}
	task.SourceFilePath = model.NullableString(relPath)
	return fullPath, ""
}

func downloadFailureMessage(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if !strings.HasPrefix(message, "下载台账文件失败") {
		message = "下载台账文件失败：" + message
	}
	return message
}

// importRun 单次导入任务执行上下文，集中维护回调、问题明细与结果统计。
type importRun struct {
	m              *Manager
	ctx            context.Context
	task           *model.IecImportTask
	operator       string
	maxRows        int
	sourceFilePath string
	progress       *progressUpdater
	errorFile      *importErrorWriter
	errorFileErr   error
	errorPath      string
}

func (m *Manager) runTask(ctx context.Context, task *model.IecImportTask) model.ImportTaskResult {
	run := &importRun{
		m:        m,
		ctx:      ctx,
		task:     task,
		operator: strings.TrimSpace(task.CreateUser),
		maxRows:  m.cfg.EffectiveMaxRows(),
	}
	return run.execute()
}

func (r *importRun) execute() model.ImportTaskResult {
	if r.ctx.Err() != nil {
		return r.stoppedResult(importx.Progress{})
	}
	sourceFilePath, sourceErrMessage := r.m.prepareLedgerSourceFile(r.ctx, r.task)
	if r.ctx.Err() != nil {
		return r.stoppedResult(importx.Progress{})
	}
	if sourceErrMessage != "" {
		return r.failedResult(sourceErrMessage)
	}
	r.sourceFilePath = sourceFilePath

	r.progress = newProgressUpdater(r.m.store, r.task.Id)
	defer r.progress.Close()
	errorFile, err := newImportErrorWriter(r.m.rootPath, r.m.cfg, r.task.LedgerType, r.task.Id)
	if err != nil {
		logx.WithContext(r.ctx).Errorf("init import error file failed: %v", err)
		if r.ctx.Err() != nil {
			return r.stoppedResult(importx.Progress{})
		}
		return r.failedResult("初始化问题明细文件失败")
	}
	r.errorFile = errorFile

	callbacks := importx.Callbacks{
		OnIssue:        r.writeIssue,
		OnProgress:     r.progress.Report,
		OnBeforeCommit: r.completeErrorFile,
	}
	switch r.task.LedgerType {
	case model.ImportLedgerTypeDevice:
		return r.importDevices(callbacks)
	case model.ImportLedgerTypePoint:
		return r.importPointMappings(callbacks)
	default:
		r.errorFile.Discard()
		return r.failedResult("不支持的台账类型")
	}
}

func (r *importRun) importDevices(callbacks importx.Callbacks) model.ImportTaskResult {
	deviceCache := make(map[string]*ieccaller.DeviceInfo)
	stats, importErr := r.m.importStore.importDevicesStream(r.ctx, r.operator,
		func(emit func(DeviceImportRow) error, reject func(importx.Issue) error) error {
			return ScanDeviceLedgerFile(r.task.FileName, r.sourceFilePath, r.maxRows,
				func(row DeviceImportRow) error {
					if err := r.ctx.Err(); err != nil {
						return err
					}
					key := row.Station + "\x00" + row.DeviceID
					if _, exists := deviceCache[key]; !exists {
						deviceCache[key] = &ieccaller.DeviceInfo{Station: row.Station, DeviceId: row.DeviceID}
					}
					return emit(row)
				},
				func(issue importx.Issue) error {
					if err := r.ctx.Err(); err != nil {
						return err
					}
					return reject(issue)
				})
		}, callbacks)
	deviceInfos := deviceInfoValues(deviceCache)
	if importErr != nil {
		if stats.Created+stats.Updated > 0 {
			r.m.enqueueCacheClear(r.task.Id, nil, deviceInfos)
		}
		return r.importErrorResult("devices", stats, importErr)
	}
	if r.ctx.Err() != nil {
		r.m.enqueueCacheClear(r.task.Id, nil, deviceInfos)
		r.errorFile.Discard()
		return r.stoppedResult(stats)
	}
	return r.successResult(stats, nil, deviceInfos)
}

func (r *importRun) importPointMappings(callbacks importx.Callbacks) model.ImportTaskResult {
	pointCache := make(map[string]struct{})
	stats, importErr := r.m.importStore.importPointMappingsStream(r.ctx, r.operator,
		func(emit func(PointImportRow) error, reject func(importx.Issue) error) error {
			return ScanPointLedgerFile(r.task.FileName, r.sourceFilePath, r.maxRows,
				func(row PointImportRow) error {
					if err := r.ctx.Err(); err != nil {
						return err
					}
					pointID := row.PointID
					if pointID == "" {
						pointID = util.PointID(row.LinkID, uint32(row.Coa), int64(row.Ioa))
					}
					if pointID != "" {
						pointCache[pointID] = struct{}{}
					}
					return emit(row)
				},
				func(issue importx.Issue) error {
					if err := r.ctx.Err(); err != nil {
						return err
					}
					return reject(issue)
				})
		}, callbacks)
	pointKeys := stringSetValues(pointCache)
	if importErr != nil {
		if stats.Created+stats.Updated > 0 {
			r.m.enqueueCacheClear(r.task.Id, pointKeys, nil)
		}
		return r.importErrorResult("point mappings", stats, importErr)
	}
	if r.ctx.Err() != nil {
		r.m.enqueueCacheClear(r.task.Id, pointKeys, nil)
		r.errorFile.Discard()
		return r.stoppedResult(stats)
	}
	return r.successResult(stats, pointKeys, nil)
}

func (r *importRun) writeIssue(issue importx.Issue) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if err := r.errorFile.WriteIssue(issue); err != nil {
		if r.errorFileErr == nil {
			r.errorFileErr = err
		}
		return err
	}
	return nil
}

func (r *importRun) completeErrorFile() error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	path, err := r.errorFile.Complete()
	if err != nil {
		r.errorFileErr = err
		return err
	}
	r.errorPath = path
	return nil
}

func (r *importRun) baseResult() model.ImportTaskResult {
	return model.ImportTaskResult{UpdateUser: r.task.CreateUser}
}

func (r *importRun) failedResult(message string) model.ImportTaskResult {
	return r.failedResultWithStats(importx.Progress{}, message)
}

func (r *importRun) failedResultWithStats(stats importx.Progress, message string) model.ImportTaskResult {
	result := r.baseResult()
	result.Status = model.ImportTaskStatusFailed
	result.ErrorMessage = truncateErrorMessage(message)
	applyImportStats(&result, stats)
	return result
}

func (r *importRun) stoppedResult(stats importx.Progress) model.ImportTaskResult {
	result := r.baseResult()
	result.Status = model.ImportTaskStatusStopped
	result.ErrorMessage = r.m.stopMessage(r.ctx)
	applyImportStats(&result, stats)
	return result
}

func (r *importRun) successResult(stats importx.Progress, pointKeys []string, deviceInfos []*ieccaller.DeviceInfo) model.ImportTaskResult {
	r.m.enqueueCacheClear(r.task.Id, pointKeys, deviceInfos)
	result := r.baseResult()
	result.Status = model.ImportTaskStatusSucceeded
	result.ErrorFilePath = r.errorPath
	applyImportStats(&result, stats)
	return result
}

func applyImportStats(result *model.ImportTaskResult, stats importx.Progress) {
	result.Total = stats.Total
	result.Created = stats.Created
	result.Updated = stats.Updated
	result.Skipped = stats.Skipped
	result.Ignored = stats.Ignored
}

func (r *importRun) importErrorResult(ledgerName string, stats importx.Progress, importErr error) model.ImportTaskResult {
	r.errorFile.Discard()
	if r.ctx.Err() != nil {
		return r.stoppedResult(stats)
	}
	if r.errorFileErr != nil {
		logx.WithContext(r.ctx).Errorf("save import error file failed: %v", r.errorFileErr)
		return r.failedResultWithStats(stats, "保存问题明细文件失败，请稍后重试或联系管理员")
	}
	var validationErr *importx.ValidationError
	if errors.As(importErr, &validationErr) {
		return r.failedResultWithStats(stats, validationErr.Error())
	}
	logx.WithContext(r.ctx).Errorf("import %s failed: %v", ledgerName, importErr)
	if ledgerName == "devices" {
		return r.failedResultWithStats(stats, "写入设备关系库失败，请稍后重试或联系管理员")
	}
	return r.failedResultWithStats(stats, "写入点位映射关系库失败，请稍后重试或联系管理员")
}

// enqueueCacheClear 将导入成功后的缓存清理投递到独立 worker 异步执行，不阻塞导入任务完成。
func (m *Manager) enqueueCacheClear(taskID string, pointKeys []string, deviceInfos []*ieccaller.DeviceInfo) {
	if len(pointKeys) == 0 && len(deviceInfos) == 0 {
		return
	}
	logCtx := logx.ContextWithFields(m.Context(), logx.Field("task_id", taskID))
	if m.Context().Err() != nil {
		logx.WithContext(logCtx).Errorf("import manager stopped, skip cache clear")
		return
	}
	select {
	case m.cacheQueue <- cacheClearJob{taskID: taskID, pointKeys: pointKeys, deviceInfos: deviceInfos}:
	default:
		logx.WithContext(logCtx).Errorf("import cache clear queue full, skip cache clear point_keys=%d devices=%d",
			len(pointKeys), len(deviceInfos))
	}
}

func (m *Manager) cacheWorkerLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-m.cacheQueue:
			if ctx.Err() != nil {
				return
			}
			m.clearImportCaches(ctx, job)
		}
	}
}

func (m *Manager) clearImportCaches(ctx context.Context, job cacheClearJob) {
	if ctx.Err() != nil {
		return
	}
	logCtx := logx.ContextWithFields(ctx, logx.Field("task_id", job.taskID))
	if m.cacheClearer == nil {
		logx.WithContext(logCtx).Errorf("import cache clearer not configured, skip clearing point mapping cache")
		return
	}
	for start := 0; start < len(job.pointKeys); start += cacheClearChunk {
		if ctx.Err() != nil {
			return
		}
		end := min(start+cacheClearChunk, len(job.pointKeys))
		callCtx, cancel := context.WithTimeout(ctx, cacheClearCallTimeout)
		err := m.cacheClearer.ClearPointMappingCache(callCtx, &ieccaller.ClearPointMappingCacheReq{
			Keys: job.pointKeys[start:end],
		})
		cancel()
		if err != nil {
			logx.WithContext(logCtx).Errorf("clear point mapping cache keys failed: %v", err)
		}
	}
	for start := 0; start < len(job.deviceInfos); start += cacheClearChunk {
		if ctx.Err() != nil {
			return
		}
		end := min(start+cacheClearChunk, len(job.deviceInfos))
		callCtx, cancel := context.WithTimeout(ctx, cacheClearCallTimeout)
		err := m.cacheClearer.ClearPointMappingCache(callCtx, &ieccaller.ClearPointMappingCacheReq{
			DeviceInfos: job.deviceInfos[start:end],
		})
		cancel()
		if err != nil {
			logx.WithContext(logCtx).Errorf("clear point mapping cache devices failed: %v", err)
		}
	}
	logx.WithContext(logCtx).Infof("import point mapping cache cleared point_keys=%d devices=%d",
		len(job.pointKeys), len(job.deviceInfos))
}

func stringSetValues(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for value := range set {
		out = append(out, value)
	}
	return out
}

func deviceInfoValues(set map[string]*ieccaller.DeviceInfo) []*ieccaller.DeviceInfo {
	if len(set) == 0 {
		return nil
	}
	out := make([]*ieccaller.DeviceInfo, 0, len(set))
	for _, value := range set {
		out = append(out, value)
	}
	return out
}

// progressUpdater 异步合并并持久化任务进度，避免进度写入阻塞导入事务。
// 后台协程由 done 通道控制生命周期，Close 负责通知退出并等待最终进度落库。
type progressUpdater struct {
	store  *model.IecImportTaskStore
	taskID string

	mu        sync.Mutex
	latest    *importx.Progress
	closed    bool
	closeOnce sync.Once
	wake      chan struct{}
	done      chan struct{}
	wg        sync.WaitGroup
}

func newProgressUpdater(store *model.IecImportTaskStore, taskID string) *progressUpdater {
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

func (u *progressUpdater) Report(progress importx.Progress) {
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
			logx.WithContext(logCtx).Errorf("update import task progress failed: %v", err)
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
