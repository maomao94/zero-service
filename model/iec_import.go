package model

import (
	"context"
	"errors"
	"time"

	"zero-service/common/dbx"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"

	"github.com/doug-martin/goqu/v9"
	"gorm.io/gorm"
)

const (
	// importBatchSize 台账批量 upsert 单批行数。
	importBatchSize = 500
	// importQueryChunk 批量预查已有记录时单条 IN 查询的元素上限。
	importQueryChunk = 500
)

// ImportValidationError 台账内容校验失败（行号/字段/设备引用等），属于用户可读错误。
type ImportValidationError struct {
	Message string
}

func (e *ImportValidationError) Error() string { return e.Message }

// DeviceImportRow 设备表台账解析后的单行数据。
type DeviceImportRow struct {
	RowNumber  int
	RawValues  []string
	Station    string
	DeviceID   string
	DeviceName string
	DeptCode   string
}

// PointImportRow 点表台账解析后的单行数据。
type PointImportRow struct {
	// RowNumber 台账文件中的原始行号，用于错误提示与问题明细导出。
	RowNumber int
	// RawValues 按台账模板列顺序整理的原始单元格值，用于问题明细导出。
	RawValues    []string
	Station      string
	LinkKey      string
	LinkID       string
	Host         string
	Port         int
	Coa          int
	Ioa          int
	PointID      string
	DeviceID     string
	PointName    string
	BusinessType string
	PointType    int
	// EnablePush 为 nil 表示台账未填写，新增默认 1、更新保留原值。
	EnablePush  *int
	Description string
	Ext1        string
	Ext2        string
	Ext3        string
	Ext4        string
	Ext5        string
	DeptCode    string
}

// ImportIssue 单行台账校验失败信息，导入时跳过该行并写入问题明细文件。
type ImportIssue struct {
	RowNumber int
	Values    []string
	Reason    string
}

// ImportCallbacks 导入过程的异常行、进度与提交前回调。
type ImportCallbacks struct {
	OnIssue    func(ImportIssue) error
	OnProgress func(ImportProgress)
	// OnBeforeCommit 在全部批次写入完成、事务提交前调用；返回错误会使导入整体回滚。
	OnBeforeCommit func() error
}

// ImportProgress 台账导入过程中按批累计的进度统计。
// Total = Created + Updated + Skipped + Ignored。
type ImportProgress struct {
	Total   int64
	Created int64
	Updated int64
	Skipped int64
	Ignored int64
}

type importStreamOptions[T any, K comparable] struct {
	keyOf func(T) K
	// filter 校验并过滤单行非法数据，返回可继续写入的行与问题列表。
	filter func(tx *gorm.DB, rows []T) ([]T, []ImportIssue, error)
	// prepare 负责一批去重后行的已有记录预查与写入，返回写入前已存在的业务键。
	prepare func(tx *gorm.DB, rows []T) (existing map[K]struct{}, err error)
}

type importAbortError struct {
	err error
}

func (e *importAbortError) Error() string { return e.err.Error() }
func (e *importAbortError) Unwrap() error { return e.err }

// importStream 流式批量导入的公共骨架：边解析边按批过滤、去重并写入，整个导入在同一事务内完成。
// 单行非法数据通过 reject 或 filter 跳过并计入 Ignored，不会中断其他有效行；
// 同批重复业务键保留最后一行；跨批重复业务键仍按最后一行刷新数据，但所有重复行都计入 Skipped。
// 仅文件结构、解析格式或数据库错误会返回 error 并使任务失败。
func importStream[T any, K comparable](
	ctx context.Context,
	db *gormx.DB,
	source func(emit func(T) error, reject func(ImportIssue) error) error,
	options importStreamOptions[T, K],
	callbacks ImportCallbacks,
) (stats ImportProgress, err error) {
	if source == nil {
		return stats, nil
	}
	err = db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		seen := make(map[K]struct{})
		batch := make([]T, 0, importBatchSize)
		processed := 0

		flush := func() error {
			if len(batch) == 0 && processed == 0 {
				return nil
			}
			validRows := batch
			if options.filter != nil && len(batch) > 0 {
				filtered, issues, filterErr := options.filter(tx, batch)
				if filterErr != nil {
					return filterErr
				}
				for _, issue := range issues {
					if callbacks.OnIssue != nil {
						if issueErr := callbacks.OnIssue(issue); issueErr != nil {
							return issueErr
						}
					}
					stats.Ignored++
				}
				validRows = filtered
			}
			if len(validRows) > 0 {
				rows, keys, duplicateCounts := collapseImportBatch(validRows, options.keyOf)
				existing, prepareErr := options.prepare(tx, rows)
				if prepareErr != nil {
					return prepareErr
				}
				for i, key := range keys {
					stats.Skipped += duplicateCounts[i]
					if _, seenBefore := seen[key]; seenBefore {
						// 该批次已按最后一行刷新，但相对更早批次仍属于重复行。
						stats.Skipped++
						continue
					}
					seen[key] = struct{}{}
					if _, exists := existing[key]; exists {
						stats.Updated++
					} else {
						stats.Created++
					}
				}
			}
			batch = batch[:0]
			processed = 0
			stats.Total = stats.Created + stats.Updated + stats.Skipped + stats.Ignored
			if callbacks.OnProgress != nil {
				callbacks.OnProgress(stats)
			}
			return nil
		}
		emit := func(row T) error {
			batch = append(batch, row)
			processed++
			if processed < importBatchSize {
				return nil
			}
			if flushErr := flush(); flushErr != nil {
				return &importAbortError{err: flushErr}
			}
			return nil
		}
		reject := func(issue ImportIssue) error {
			if callbacks.OnIssue != nil {
				if issueErr := callbacks.OnIssue(issue); issueErr != nil {
					return &importAbortError{err: issueErr}
				}
			}
			stats.Ignored++
			processed++
			if processed >= importBatchSize {
				if flushErr := flush(); flushErr != nil {
					return &importAbortError{err: flushErr}
				}
			}
			return nil
		}
		if srcErr := source(emit, reject); srcErr != nil {
			var abort *importAbortError
			if errors.As(srcErr, &abort) {
				return abort.err
			}
			return &ImportValidationError{Message: srcErr.Error()}
		}
		if flushErr := flush(); flushErr != nil {
			return flushErr
		}
		if callbacks.OnBeforeCommit != nil {
			return callbacks.OnBeforeCommit()
		}
		return nil
	})
	if err != nil {
		return ImportProgress{}, err
	}
	return stats, nil
}

// collapseImportBatch 合并批次内重复业务键，保留最后一行并记录被覆盖的重复行数。
func collapseImportBatch[T any, K comparable](batch []T, keyOf func(T) K) (rows []T, keys []K, duplicateCounts []int64) {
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

// sliceImportSource 将切片入口适配为流式导入数据源。
func sliceImportSource[T any](rows []T) func(emit func(T) error, reject func(ImportIssue) error) error {
	return func(emit func(T) error, reject func(ImportIssue) error) error {
		for _, row := range rows {
			if err := emit(row); err != nil {
				return err
			}
		}
		return nil
	}
}

func uniqueImportValues[T comparable](items []T) []T {
	out := make([]T, 0, len(items))
	seen := make(map[T]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func assignedImportValue(value string) bool {
	return value != "" && value != util.Unassigned
}

func newImportBaseModel(now time.Time) gormx.LegacyStringBaseModel {
	return gormx.LegacyStringBaseModel{
		LegacyTimeMixin: gormx.LegacyTimeMixin{
			CreateTime: now,
			UpdateTime: now,
		},
	}
}

func nullableImportString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

type batchUpdateColumn[T any] struct {
	name  string
	value func(T) any
}

// batchUpdateByID 使用 CASE id WHEN ... 批量更新，兼容 openGauss/MySQL/PostgreSQL/SQLite。
// 更新表达式由 goqu 生成，最终通过 GORM 标准 Updates 链路执行，保留日志、脱敏和追踪配置。
// model 与 column.name 仅接受代码内常量，不能传入外部输入。
func batchUpdateByID[T any](
	tx *gorm.DB,
	model any,
	updates []T,
	idOf func(T) string,
	columns []batchUpdateColumn[T],
	operator string,
	now time.Time,
) error {
	if len(updates) == 0 {
		return nil
	}
	updatesBySet := make(map[string]any, len(columns)+4)
	for _, column := range columns {
		caseExpr := goqu.Case().Value(goqu.C("id"))
		for _, update := range updates {
			caseExpr = caseExpr.When(idOf(update), column.value(update))
		}
		caseExpr = caseExpr.Else(goqu.C(column.name))
		exprSQL, args, err := dbx.GoquExpressionSQL(tx, caseExpr)
		if err != nil {
			return err
		}
		updatesBySet[column.name] = gorm.Expr(exprSQL, args...)
	}
	if operator != "" {
		updatesBySet["update_user"] = operator
	}
	updatesBySet["update_time"] = now
	updatesBySet["is_deleted"] = 0
	updatesBySet["delete_time"] = nil

	ids := make([]string, 0, len(updates))
	for _, update := range updates {
		ids = append(ids, idOf(update))
	}
	return tx.Unscoped().
		Session(&gorm.Session{SkipHooks: true}).
		Model(model).
		Where("id IN ?", ids).
		Updates(updatesBySet).Error
}
