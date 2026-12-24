package taskx

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
)

var (
	// ErrManagerStopped 管理器停服（或 Close）取消任务时写入的 context cause。
	ErrManagerStopped = errors.New("taskx: manager stopped")
	// ErrTaskStopped 用户按 taskID 主动停止任务时写入的 context cause。
	ErrTaskStopped = errors.New("taskx: task stopped")
)

// Manager 进程内异步任务生命周期管理器：按 taskID 登记独立协程并行执行，
// 支持按 taskID 取消并等待收尾、停服统一取消并等待全部任务和后台协程结束。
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
}

type taskHandle struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
}

// New 创建任务生命周期管理器，并与 mqttx.MustNewClient 一致自动注册进程停服 wrap-up 回调：
// 进程收到退出信号时取消并收尾全部任务与后台协程。
func New() *Manager {
	ctx, cancel := context.WithCancelCause(context.Background())
	m := &Manager{
		ctx:    ctx,
		cancel: cancel,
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

// Start 按 taskID 启动独立任务协程；不限制并发数量，同一 taskID 重复启动或管理器已停止时返回 false。
// 任务上下文自动注入 task_id 日志字段。
func (m *Manager) Start(taskID string, fn func(ctx context.Context)) bool {
	if m == nil || strings.TrimSpace(taskID) == "" || fn == nil {
		return false
	}
	m.startMu.Lock()
	if m.stopped {
		m.startMu.Unlock()
		return false
	}
	if _, exists := m.tasks.Load(taskID); exists {
		m.startMu.Unlock()
		return false
	}
	taskCtx, cancel := context.WithCancelCause(m.ctx)
	taskCtx = logx.ContextWithFields(taskCtx, logx.Field("task_id", taskID))
	handle := &taskHandle{cancel: cancel, done: make(chan struct{})}
	m.tasks.Store(taskID, handle)
	m.wg.Add(1)
	m.startMu.Unlock()

	go func() {
		defer m.wg.Done()
		defer func() {
			m.tasks.CompareAndDelete(taskID, handle)
			close(handle.done)
		}()
		fn(taskCtx)
	}()
	return true
}

// StopTask 取消本实例上指定任务并等待其收尾完成；任务不在本实例时返回 (false, nil)，
// 等待期间调用方上下文超时或取消直接返回上下文错误。
func (m *Manager) StopTask(ctx context.Context, taskID string) (bool, error) {
	if m == nil || strings.TrimSpace(taskID) == "" {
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
	handle.cancel(ErrTaskStopped)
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
	})
}
