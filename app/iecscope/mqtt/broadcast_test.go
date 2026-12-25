package mqtt

import (
	"context"
	"errors"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/mqttx/broadcast"

	"google.golang.org/protobuf/encoding/protojson"
)

type fakeImportStopper struct {
	handled bool
	err     error
	called  bool
}

func (f *fakeImportStopper) StopTask(context.Context, string) (bool, error) {
	f.called = true
	return f.handled, f.err
}

type fakeExportStopper struct {
	handled bool
	err     error
	called  bool
}

func (f *fakeExportStopper) StopTask(context.Context, string) (bool, error) {
	f.called = true
	return f.handled, f.err
}

func TestBroadcastStopImportTaskExecutor(t *testing.T) {
	payload, err := protojson.Marshal(&iecscope.StopImportTaskReq{Id: "task-1"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	stopper := &fakeImportStopper{handled: false}
	b := NewBroadcast(stopper, nil)
	if _, err := b.stopImportTask(context.Background(), iecscope.IecScope_StopImportTask_FullMethodName, payload); !errors.Is(err, broadcast.ErrSkipAck) {
		t.Fatalf("stopImportTask not owned err = %v, want ErrSkipAck", err)
	}
	if !stopper.called {
		t.Fatal("import stopper was not called")
	}
	stopper.handled = true
	if _, err := b.stopImportTask(context.Background(), iecscope.IecScope_StopImportTask_FullMethodName, payload); err != nil {
		t.Fatalf("stopImportTask owned err = %v", err)
	}
}

func TestBroadcastStopExportTaskExecutor(t *testing.T) {
	payload, err := protojson.Marshal(&iecscope.StopExportTaskReq{Id: "task-2"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	stopper := &fakeExportStopper{handled: false}
	b := NewBroadcast(nil, stopper)
	if _, err := b.stopExportTask(context.Background(), iecscope.IecScope_StopExportTask_FullMethodName, payload); !errors.Is(err, broadcast.ErrSkipAck) {
		t.Fatalf("stopExportTask not owned err = %v, want ErrSkipAck", err)
	}
	if !stopper.called {
		t.Fatal("export stopper was not called")
	}
	stopper.handled = true
	if _, err := b.stopExportTask(context.Background(), iecscope.IecScope_StopExportTask_FullMethodName, payload); err != nil {
		t.Fatalf("stopExportTask owned err = %v", err)
	}
}

func TestBroadcastStopTaskExecutorReturnsStopError(t *testing.T) {
	payload, err := protojson.Marshal(&iecscope.StopImportTaskReq{Id: "task-3"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	wantErr := context.DeadlineExceeded
	b := NewBroadcast(&fakeImportStopper{handled: true, err: wantErr}, nil)
	if _, err := b.stopImportTask(context.Background(), iecscope.IecScope_StopImportTask_FullMethodName, payload); !errors.Is(err, wantErr) {
		t.Fatalf("stopImportTask err = %v, want %v", err, wantErr)
	}
}

func TestBroadcastStopTaskExecutorRejectsMalformedPayload(t *testing.T) {
	b := NewBroadcast(&fakeImportStopper{handled: true}, &fakeExportStopper{handled: true})
	if _, err := b.stopImportTask(context.Background(), iecscope.IecScope_StopImportTask_FullMethodName, []byte("{")); err == nil {
		t.Fatal("malformed import payload err = nil")
	}
	if _, err := b.stopExportTask(context.Background(), iecscope.IecScope_StopExportTask_FullMethodName, []byte("{")); err == nil {
		t.Fatal("malformed export payload err = nil")
	}
}
