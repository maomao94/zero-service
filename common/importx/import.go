package importx

import (
	"context"
	"errors"

	"zero-service/common/gormx"

	"gorm.io/gorm"
)

const (
	// DefaultBatchSize 流式批量导入单批行数。
	DefaultBatchSize = 500
)

// ValidationError 导入内容校验失败（行号/字段/业务引用等），属于用户可读错误。
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// Issue 单行导入校验失败信息，导入时跳过该行并写入问题明细。
type Issue struct {
	RowNumber int
	Values    []string
	Reason    string
}

// Callbacks 导入过程的异常行、进度与提交前回调。
type Callbacks struct {
	OnIssue    func(Issue) error
	OnProgress func(Progress)
	// OnBeforeCommit 在全部批次提交完成后调用；返回错误会使任务失败，但已提交批次保留。
	OnBeforeCommit func() error
}

// Progress 流式批量导入过程中按批累计的进度统计。
// Total = Created + Updated + Skipped + Ignored。
type Progress struct {
	Total   int64
	Created int64
	Updated int64
	Skipped int64
	Ignored int64
}

// Source 提供待导入数据流；emit 提交一行有效数据，reject 上报单行非法数据。
type Source[T any] func(emit func(T) error, reject func(Issue) error) error

// Options 描述某一类数据导入的业务规则。
type Options[T any, K comparable] struct {
	// BatchSize 单批提交行数，未设置或 <=0 时使用 DefaultBatchSize。
	BatchSize int
	// KeyOf 提取业务唯一键，用于批内去重、跨批重复统计与已有记录判定。
	KeyOf func(T) K
	// Filter 校验并过滤单行非法数据，返回可继续写入的行与问题列表。
	Filter func(tx *gorm.DB, rows []T) ([]T, []Issue, error)
	// Prepare 负责一批去重后行的已有记录预查与写入，返回写入前已存在的业务键。
	Prepare func(tx *gorm.DB, rows []T) (existing map[K]struct{}, err error)
}

type importAbortError struct {
	err error
}

func (e *importAbortError) Error() string { return e.err.Error() }
func (e *importAbortError) Unwrap() error { return e.err }

// Stream 流式批量导入公共引擎：边解析边按批过滤、去重并写入，每批独立事务提交。
// 单行非法数据通过 reject 或 Filter 跳过并计入 Ignored，不会中断其他有效行；
// 同批重复业务键保留最后一行；跨批重复业务键仍按最后一行刷新数据，但所有重复行都计入 Skipped。
// 某批数据库错误只回滚当前批并终止导入，此前已提交批次的数据和统计保留。
// 仅文件结构、解析格式或数据库错误会返回 error 并使任务失败。
func Stream[T any, K comparable](
	ctx context.Context,
	db *gormx.DB,
	source Source[T],
	options Options[T, K],
	callbacks Callbacks,
) (Progress, error) {
	if source == nil {
		return Progress{}, nil
	}
	batchSize := options.BatchSize
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	runner := &streamer[T, K]{
		ctx:       ctx,
		db:        db,
		options:   options,
		callbacks: callbacks,
		batchSize: batchSize,
		batch:     make([]T, 0, batchSize),
		seen:      make(map[K]struct{}),
	}
	return runner.run(source)
}

// SourceFromSlice 将切片适配为流式导入数据源。
func SourceFromSlice[T any](rows []T) Source[T] {
	return func(emit func(T) error, reject func(Issue) error) error {
		for _, row := range rows {
			if err := emit(row); err != nil {
				return err
			}
		}
		return nil
	}
}

type streamer[T any, K comparable] struct {
	ctx       context.Context
	db        *gormx.DB
	options   Options[T, K]
	callbacks Callbacks
	batchSize int

	seen           map[K]struct{}
	batch          []T
	processed      int
	pendingIgnored int64
	stats          Progress
}

func (s *streamer[T, K]) run(source Source[T]) (Progress, error) {
	if err := source(s.emit, s.reject); err != nil {
		var abort *importAbortError
		if errors.As(err, &abort) {
			return s.stats, abort.err
		}
		return s.stats, &ValidationError{Message: err.Error()}
	}
	if err := s.flush(); err != nil {
		return s.stats, err
	}
	if s.callbacks.OnBeforeCommit != nil {
		if err := s.callbacks.OnBeforeCommit(); err != nil {
			return s.stats, err
		}
	}
	return s.stats, nil
}

func (s *streamer[T, K]) emit(row T) error {
	s.batch = append(s.batch, row)
	s.processed++
	if s.processed < s.batchSize {
		return nil
	}
	if err := s.flush(); err != nil {
		return &importAbortError{err: err}
	}
	return nil
}

func (s *streamer[T, K]) reject(issue Issue) error {
	if s.callbacks.OnIssue != nil {
		if err := s.callbacks.OnIssue(issue); err != nil {
			return &importAbortError{err: err}
		}
	}
	s.pendingIgnored++
	s.processed++
	if s.processed >= s.batchSize {
		if err := s.flush(); err != nil {
			return &importAbortError{err: err}
		}
	}
	return nil
}

func (s *streamer[T, K]) flush() error {
	if len(s.batch) == 0 && s.processed == 0 {
		return nil
	}
	batchStats := s.stats
	batchStats.Ignored += s.pendingIgnored
	batchSeen := make([]K, 0, len(s.batch))
	txErr := s.db.DB.WithContext(s.ctx).Transaction(func(tx *gorm.DB) error {
		validRows := s.batch
		if s.options.Filter != nil && len(s.batch) > 0 {
			filtered, issues, err := s.options.Filter(tx, s.batch)
			if err != nil {
				return err
			}
			for _, issue := range issues {
				if s.callbacks.OnIssue != nil {
					if err := s.callbacks.OnIssue(issue); err != nil {
						return err
					}
				}
				batchStats.Ignored++
			}
			validRows = filtered
		}
		if len(validRows) > 0 {
			rows, keys, duplicateCounts := collapseBatch(validRows, s.options.KeyOf)
			existing, err := s.options.Prepare(tx, rows)
			if err != nil {
				return err
			}
			for i, key := range keys {
				batchStats.Skipped += duplicateCounts[i]
				if _, seenBefore := s.seen[key]; seenBefore {
					// 该批次已按最后一行刷新，但相对更早批次仍属于重复行。
					batchStats.Skipped++
					continue
				}
				batchSeen = append(batchSeen, key)
				if _, exists := existing[key]; exists {
					batchStats.Updated++
				} else {
					batchStats.Created++
				}
			}
		}
		return nil
	})
	if txErr != nil {
		return txErr
	}
	for _, key := range batchSeen {
		s.seen[key] = struct{}{}
	}
	s.stats = batchStats
	s.batch = s.batch[:0]
	s.processed = 0
	s.pendingIgnored = 0
	s.stats.Total = s.stats.Created + s.stats.Updated + s.stats.Skipped + s.stats.Ignored
	if s.callbacks.OnProgress != nil {
		s.callbacks.OnProgress(s.stats)
	}
	return nil
}

// collapseBatch 合并批次内重复业务键，保留最后一行并记录被覆盖的重复行数。
func collapseBatch[T any, K comparable](batch []T, keyOf func(T) K) (rows []T, keys []K, duplicateCounts []int64) {
	rows = make([]T, 0, len(batch))
	keys = make([]K, 0, len(batch))
	duplicateCounts = make([]int64, 0, len(batch))
	indexByKey := make(map[K]int, len(batch))
	for _, row := range batch {
		key := keyOf(row)
		if index, ok := indexByKey[key]; ok {
			rows[index] = row
			duplicateCounts[index]++
			continue
		}
		indexByKey[key] = len(rows)
		rows = append(rows, row)
		keys = append(keys, key)
		duplicateCounts = append(duplicateCounts, 0)
	}
	return rows, keys, duplicateCounts
}
