package taskx

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/panjf2000/ants/v2"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
)

var (
	// ErrManagerStopped 管理器停服（或 Close）取消任务时写入的 context cause。
	// 用户按 taskID 主动停止任务时使用 context.Canceled 作为 cause，两者可通过 context.Cause 区分。
	ErrManagerStopped = errors.New("taskx: manager stopped")
	// ErrPoolFull 任务并发数已达上限，提交被拒绝。
	ErrPoolFull = errors.New("taskx: task pool is full")
	// ErrTaskExists 同一 taskID 已存在。
	ErrTaskExists = errors.New("taskx: task already exists")
	// ErrInvalidTask 任务参数不合法。
	ErrInvalidTask = errors.New("taskx: invalid task")
)

// defaultMaxConcurrent 未显式配置并发上限时的默认最大并发任务数。
const defaultMaxConcurrent = 5

// Option 配置 Manager。
type Option func(*options)

type options struct {
	maxConcurrent int
}

// WithMaxConcurrent 限制同时执行的任务数量；未设置或 <=0 时使用默认值 5。
// 并发已满时 Start 立即返回 ErrPoolFull，任务不会排队或阻塞调用方。
func WithMaxConcurrent(limit int) Option {
	return func(o *options) {
		if limit > 0 {
			o.maxConcurrent = limit
		}
	}
}

// Manager 进程内异步任务生命周期管理器：按 taskID 登记任务，
// 支持按 taskID 取消并等待收尾、停服统一取消并等待全部任务和后台协程结束。
//
// 任务统一通过非阻塞 ants 协程池执行，默认并发上限 5（可通过 WithMaxConcurrent 调整）；
// 并发已满时 Start 立即返回 ErrPoolFull，不阻塞 RPC 请求也不堆积等待队列。
//
// tasks 使用 sync.Map 保存运行中任务句柄；startMu/once 串行化启动与停服，
// 保证 WaitGroup 的 Add 不会与 Wait 并发。
type Manager struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	once   sync.Once

	startMu sync.Mutex
	stopped bool
	wg      sync.WaitGroup
	tasks   sync.Map // map[string]*taskHandle

	pool *ants.Pool
}

type taskHandle struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
}

// New 创建任务生命周期管理器，并与 mqttx.MustNewClient 一致自动注册进程停服 wrap-up 回调：
// 进程收到退出信号时取消并收尾全部任务与后台协程。
func New(opts ...Option) *Manager {
	o := &options{maxConcurrent: defaultMaxConcurrent}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	pool, err := ants.NewPool(o.maxConcurrent, ants.WithNonblocking(true))
	logx.Must(err)
	m := &Manager{
		ctx:    ctx,
		cancel: cancel,
		pool:   pool,
	}
	proc.AddWrapUpListener(func() {
		m.Stop()
	})
	return m
}

// Context 返回管理器根上下文，停服或 Stop 时取消。
func (m *Manager) Context() context.Context {
	if m == nil {
		return context.Background()
	}
	return m.ctx
}

// Go 启动受管理器生命周期管理的后台协程，停服时取消上下文并等待退出。
// Go 用于管理器自身的后台循环，不受任务并发上限限制。
func (m *Manager) Go(fn func(ctx context.Context)) bool {
	if m == nil || fn == nil {
		return false
	}
	m.startMu.Lock()
	if m.stopped {
		m.startMu.Unlock()
		return false
	}
	m.wg.Add(1)
	m.startMu.Unlock()

	go func() {
		defer m.wg.Done()
		fn(m.ctx)
	}()
	return true
}

// Start 按 taskID 启动任务；同一 taskID 重复启动返回 ErrTaskExists，管理器已停止返回 ErrManagerStopped。
// 池满时立即返回 ErrPoolFull，不阻塞调用方。任务上下文自动注入 task_id 日志字段。
func (m *Manager) Start(taskID string, fn func(ctx context.Context)) error {
	if m == nil || fn == nil {
		return ErrInvalidTask
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return ErrInvalidTask
	}
	m.startMu.Lock()
	if m.stopped {
		m.startMu.Unlock()
		return ErrManagerStopped
	}
	if _, exists := m.tasks.Load(taskID); exists {
		m.startMu.Unlock()
		return ErrTaskExists
	}
	taskCtx, cancel := context.WithCancelCause(m.ctx)
	taskCtx = logx.ContextWithFields(taskCtx, logx.Field("task_id", taskID))
	handle := &taskHandle{cancel: cancel, done: make(chan struct{})}
	m.tasks.Store(taskID, handle)
	m.wg.Add(1)
	err := m.pool.Submit(func() {
		m.runTask(taskID, handle, taskCtx, fn)
	})
	if err != nil {
		m.wg.Done()
		m.tasks.CompareAndDelete(taskID, handle)
		close(handle.done)
		cancel(context.Canceled)
		m.startMu.Unlock()
		if errors.Is(err, ants.ErrPoolOverload) {
			return ErrPoolFull
		}
		return fmt.Errorf("taskx: submit task failed: %w", err)
	}
	m.startMu.Unlock()
	return nil
}

// StopTask 取消本实例上指定任务并等待其收尾完成；任务不在本实例时返回 (false, nil)，
// 等待期间调用方上下文超时或取消直接返回上下文错误。
func (m *Manager) StopTask(ctx context.Context, taskID string) (bool, error) {
	if m == nil {
		return false, nil
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return false, nil
	}
	value, ok := m.tasks.Load(taskID)
	if !ok {
		return false, nil
	}
	handle, ok := value.(*taskHandle)
	if !ok || handle == nil {
		return false, nil
	}
	handle.cancel(context.Canceled)
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-handle.done:
		return true, nil
	case <-ctx.Done():
		return true, ctx.Err()
	}
}

// Stop 停止全部后台协程与任务并等待收尾完成，可重复调用。
func (m *Manager) Stop() {
	if m == nil {
		return
	}
	m.once.Do(func() {
		m.startMu.Lock()
		m.stopped = true
		m.cancel(ErrManagerStopped)
		m.startMu.Unlock()
		m.wg.Wait()
		m.pool.Release()
	})
}

func (m *Manager) runTask(taskID string, handle *taskHandle, taskCtx context.Context, fn func(context.Context)) {
	defer m.wg.Done()
	defer func() {
		// 任务结束后释放子上下文，避免父上下文 m.ctx 长期保留已结束任务的 cancelCtx。
		handle.cancel(context.Canceled)
		m.tasks.CompareAndDelete(taskID, handle)
		close(handle.done)
	}()
	fn(taskCtx)
}
