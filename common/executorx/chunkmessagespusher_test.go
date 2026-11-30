package executorx

import (
	"sync"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/executors"
)

// TestChunkPusherPreservesOrder 校验同一实例内消息按入队顺序串行处理。
func TestChunkPusherPreservesOrder(t *testing.T) {
	var (
		mu  sync.Mutex
		got []int
	)
	p := NewChunkPusher[int](
		func(vals []int) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, vals...)
		},
		func(int) int { return 1 },
		2,
		executors.WithFlushInterval(10*time.Millisecond),
	)

	for i := range 10 {
		if err := p.Write(i); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	p.Close()

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 10 {
		t.Fatalf("got %d messages, want 10", len(got))
	}
	for i, v := range got {
		if v != i {
			t.Fatalf("order mismatch at %d: got %d", i, v)
		}
	}
}

// TestChunkMessagesPusherCompatibility 校验字符串载荷的兼容构造仍然可用，
// 并且可以透传 executors.ChunkOption（如自定义攒批延迟）。
func TestChunkMessagesPusherCompatibility(t *testing.T) {
	var got []string
	p := NewChunkMessagesPusher(func(vals []string) {
		got = append(got, vals...)
	}, 1024, executors.WithFlushInterval(10*time.Millisecond))
	if err := p.Write("a"); err != nil {
		t.Fatalf("write: %v", err)
	}
	p.Close()

	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("unexpected messages: %v", got)
	}
}
