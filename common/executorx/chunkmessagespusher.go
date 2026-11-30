package executorx

import (
	"sync"

	"github.com/zeromicro/go-zero/core/executors"
)

// ChunkPusher 是带单 sender 的有界批处理队列。
//
// sender 在 PeriodicalExecutor 的后台协程中串行执行，chunk 内按入队顺序处理，
// 因此同一个 ChunkPusher 实例内消息严格有序。不同通道必须各自持有独立实例，
// 避免一个通道的慢发送阻塞其它通道。
type ChunkPusher[T any] struct {
	inserter *executors.ChunkExecutor
	sizeOf   func(T) int
	mu       sync.Mutex
}

// NewChunkPusher 创建泛型批处理队列。
//
// sizeOf 返回单条消息的计费大小，用于触发 chunk 刷写；chunkBytes 为单批上限，单位字节（如 1MB = 1048576）。
// opts 可直接使用 go-zero executors 的 ChunkOption，例如 executors.WithFlushInterval。
func NewChunkPusher[T any](
	sender func([]T),
	sizeOf func(T) int,
	chunkBytes int,
	opts ...executors.ChunkOption,
) *ChunkPusher[T] {
	p := &ChunkPusher[T]{sizeOf: sizeOf}
	execOpts := make([]executors.ChunkOption, 0, len(opts)+1)
	execOpts = append(execOpts, executors.WithChunkBytes(chunkBytes))
	execOpts = append(execOpts, opts...)
	p.inserter = executors.NewChunkExecutor(func(vals []any) {
		msgs := make([]T, 0, len(vals))
		for _, val := range vals {
			msgs = append(msgs, val.(T))
		}
		sender(msgs)
	}, execOpts...)
	return p
}

// Write 入队一条消息。批次凑满时会等待上一批 sender 完成，调用方需自行评估阻塞风险。
func (p *ChunkPusher[T]) Write(val T) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inserter.Add(val, p.sizeOf(val))
}

// Flush 立即刷写当前批次。
func (p *ChunkPusher[T]) Flush() {
	p.inserter.Flush()
}

// Wait 刷写并等待所有已入队消息处理完成。
func (p *ChunkPusher[T]) Wait() {
	p.inserter.Wait()
}

// Close 刷写并等待队列排空，用于停机或测试断言。
func (p *ChunkPusher[T]) Close() {
	p.inserter.Wait()
}

// ChunkMessagesPusher 保留字符串载荷的原有命名，兼容既有调用方。
type ChunkMessagesPusher = ChunkPusher[string]

// NewChunkMessagesPusher 创建字符串载荷的批处理队列。
// opts 透传给 ChunkPusher，例如 executors.WithFlushInterval。
func NewChunkMessagesPusher(sender func([]string), chunkBytes int, opts ...executors.ChunkOption) *ChunkMessagesPusher {
	return NewChunkPusher(sender, func(s string) int { return len(s) }, chunkBytes, opts...)
}
