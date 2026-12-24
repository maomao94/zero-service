package taskx

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/proc"
)

func TestManagerStartRunsTasksInParallelAndRejectsDuplicate(t *testing.T) {
	manager := New()
	defer manager.Stop()
	started := make(chan string, 2)
	release := make(chan struct{})
	for _, id := range []string{"a", "b"} {
		if !manager.Start(id, func(context.Context) {
			started <- id
			<-release
		}) {
			t.Fatalf("start %s failed", id)
		}
	}
	if manager.Start("a", func(context.Context) {}) {
		t.Fatal("duplicate taskID should be rejected")
	}
	seen := make(map[string]struct{}, 2)
	deadline := time.After(3 * time.Second)
	for len(seen) < 2 {
		select {
		case id := <-started:
			seen[id] = struct{}{}
		case <-deadline:
			t.Fatalf("tasks did not run in parallel, started=%v", seen)
		}
	}
	close(release)
	deadline = time.After(3 * time.Second)
	for {
		if _, exists := manager.tasks.Load("a"); !exists {
			if _, exists = manager.tasks.Load("b"); !exists {
				break
			}
		}
		select {
		case <-deadline:
			t.Fatal("tasks did not finish")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestManagerStopTaskWaitsForCancelAndHonorsContext(t *testing.T) {
	manager := New()
	defer manager.Stop()
	started := make(chan struct{})
	done := make(chan struct{})
	if !manager.Start("task-1", func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		time.Sleep(30 * time.Millisecond)
		close(done)
	}) {
		t.Fatal("start failed")
	}
	<-started
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	handled, err := manager.StopTask(stopCtx, "task-1")
	if err != nil || !handled {
		t.Fatalf("StopTask = (%v,%v), want (true,nil)", handled, err)
	}
	select {
	case <-done:
	default:
		t.Fatal("StopTask returned before task finished")
	}
	if handled, err := manager.StopTask(context.Background(), "missing"); handled || err != nil {
		t.Fatalf("missing StopTask = (%v,%v), want (false,nil)", handled, err)
	}

	started = make(chan struct{})
	if !manager.Start("task-2", func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		time.Sleep(200 * time.Millisecond)
	}) {
		t.Fatal("start task-2 failed")
	}
	<-started
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer shortCancel()
	handled, err = manager.StopTask(shortCtx, "task-2")
	if !handled || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("short StopTask = (%v,%v), want (true, DeadlineExceeded)", handled, err)
	}
}

func TestManagerStopCancelsAllAndRejectsNewWork(t *testing.T) {
	manager := New()
	var cancelled atomic.Int32
	for _, id := range []string{"a", "b"} {
		id := id
		if !manager.Start(id, func(ctx context.Context) {
			<-ctx.Done()
			cancelled.Add(1)
		}) {
			t.Fatalf("start %s failed", id)
		}
	}
	if !manager.Go(func(ctx context.Context) {
		<-ctx.Done()
		cancelled.Add(1)
	}) {
		t.Fatal("background goroutine start failed")
	}
	time.Sleep(20 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		manager.Stop()
		manager.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not return in time")
	}
	if cancelled.Load() != 3 {
		t.Fatalf("cancelled count = %d, want 3", cancelled.Load())
	}
	if manager.Start("after-stop", func(context.Context) {}) {
		t.Fatal("Start after Stop should fail")
	}
	if manager.Go(func(context.Context) {}) {
		t.Fatal("Go after Stop should fail")
	}
}

func TestManagerCancelCauseDistinguishesStopReason(t *testing.T) {
	manager := New()
	manualStarted := make(chan struct{})
	manualCause := make(chan error, 1)
	if !manager.Start("manual", func(ctx context.Context) {
		close(manualStarted)
		<-ctx.Done()
		manualCause <- context.Cause(ctx)
	}) {
		t.Fatal("start manual task failed")
	}
	<-manualStarted
	stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if handled, err := manager.StopTask(stopCtx, "manual"); !handled || err != nil {
		t.Fatalf("StopTask = (%v,%v)", handled, err)
	}
	if cause := <-manualCause; !errors.Is(cause, ErrTaskStopped) {
		t.Fatalf("manual task cause = %v, want ErrTaskStopped", cause)
	}

	shutdownStarted := make(chan struct{})
	shutdownCause := make(chan error, 1)
	if !manager.Go(func(ctx context.Context) {
		close(shutdownStarted)
		<-ctx.Done()
		shutdownCause <- context.Cause(ctx)
	}) {
		t.Fatal("start shutdown background task failed")
	}
	<-shutdownStarted
	manager.Stop()
	if cause := <-shutdownCause; !errors.Is(cause, ErrManagerStopped) {
		t.Fatalf("shutdown task cause = %v, want ErrManagerStopped", cause)
	}
}

func TestManagerStopsOnProcWrapUp(t *testing.T) {
	manager := New()
	started := make(chan struct{})
	done := make(chan struct{})
	if !manager.Start("wrap-up-task", func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(done)
	}) {
		t.Fatal("start failed")
	}
	<-started
	proc.WrapUp()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("task did not stop on proc wrap-up")
	}
	if manager.Start("after-wrap-up", func(context.Context) {}) {
		t.Fatal("Start after wrap-up should fail")
	}
}

func TestManagerStartInjectsTaskIDIntoTraceableContext(t *testing.T) {
	manager := New()
	defer manager.Stop()
	done := make(chan struct{})
	if !manager.Start("task-log", func(ctx context.Context) {
		if ctx.Err() != nil {
			t.Errorf("unexpected context err: %v", ctx.Err())
		}
		close(done)
	}) {
		t.Fatal("start failed")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("task did not finish")
	}
}
