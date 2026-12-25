package gormx

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fullSQLKey struct{}
type skipSQLTraceKey struct{}
type skipRecordNotFoundKey struct{}

func WithFullSQL(ctx context.Context) context.Context {
	return context.WithValue(ctx, fullSQLKey{}, true)
}

// WithoutSQLTrace 关闭当前上下文的 SQL 流水（trace）日志：成功查询和 record not found 的
// info 流水都不再打印；错误日志与慢 SQL 日志仍会输出。
func WithoutSQLTrace(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipSQLTraceKey{}, true)
}

// WithoutRecordNotFound 关闭当前上下文 record not found 的 error 日志，只收敛这一类未命中错误，
// 不影响其它 SQL 错误，也不影响 info 流水日志。
// 适用于点位映射等可选配置查询：未命中属于常态，只需保留真实 SQL 错误日志。
func WithoutRecordNotFound(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipRecordNotFoundKey{}, true)
}

type LoggerConfig struct {
	SlowThreshold             time.Duration
	LogLevel                  logger.LogLevel
	ParameterizedQueries      bool
	IgnoreRecordNotFoundError bool
}

type gormLogger struct {
	cfg    LoggerConfig
	driver string
}

func NewGormLogger(cfg LoggerConfig) logger.Interface {
	return &gormLogger{cfg: cfg}
}

// withDriver 返回附带驱动名字段的日志器副本，不修改共享原实例。
func (c *gormLogger) withDriver(driver string) logger.Interface {
	if c == nil {
		return c
	}
	clone := *c
	clone.driver = driver
	return &clone
}

// logger 返回附带驱动名字段的日志器，便于在混合数据库日志中定位来源。
func (c *gormLogger) logger(ctx context.Context) logx.Logger {
	l := logx.WithContext(ctx)
	if c.driver != "" {
		return l.WithFields(logx.Field("driver", c.driver))
	}
	return l
}

func DefaultGormLogger() logger.Interface {
	return NewGormLogger(LoggerConfig{
		LogLevel:             logger.Error,
		SlowThreshold:        200 * time.Millisecond,
		ParameterizedQueries: true,
	})
}

func QuietGormLogger() logger.Interface {
	return NewGormLogger(LoggerConfig{LogLevel: logger.Silent})
}

func (c *gormLogger) LogMode(level logger.LogLevel) logger.Interface {
	return &gormLogger{
		cfg: LoggerConfig{
			LogLevel:                  level,
			SlowThreshold:             c.cfg.SlowThreshold,
			ParameterizedQueries:      c.cfg.ParameterizedQueries,
			IgnoreRecordNotFoundError: c.cfg.IgnoreRecordNotFoundError,
		},
		driver: c.driver,
	}
}

func (c *gormLogger) ParamsFilter(ctx context.Context, sql string, params ...any) (string, []any) {
	// WithFullSQL 优先级最高：生产开启 ParameterizedQueries 后仍可临时按上下文打印完整参数。
	if _, ok := ctx.Value(fullSQLKey{}).(bool); ok {
		return sql, params
	}
	if c.cfg.ParameterizedQueries {
		return sql, nil
	}
	return sql, params
}

func (c *gormLogger) Info(ctx context.Context, msg string, data ...any) {
	if c.cfg.LogLevel >= logger.Info {
		c.logger(ctx).Infof("[gorm] "+msg, data...)
	}
}

func (c *gormLogger) Warn(ctx context.Context, msg string, data ...any) {
	if c.cfg.LogLevel >= logger.Warn {
		c.logger(ctx).Slowf("[gorm] "+msg, data...)
	}
}

func (c *gormLogger) Error(ctx context.Context, msg string, data ...any) {
	if c.cfg.LogLevel >= logger.Error {
		c.logger(ctx).Errorf("[gorm] "+msg, data...)
	}
}

func (c *gormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if c.cfg.LogLevel <= logger.Silent {
		return
	}
	elapsed := time.Since(begin)
	slow := isSlowSQL(elapsed, c.cfg.SlowThreshold)
	traceDisabled := isSQLTraceDisabled(ctx)
	recordNotFoundIgnored := c.cfg.IgnoreRecordNotFoundError || isRecordNotFoundLogDisabled(ctx)

	// 保持原有判断：WithoutRecordNotFound 只收敛 record not found 的 error 日志，
	// WithoutSQLTrace 只收敛 trace/info 流水（含 record not found 的 info 行）。
	shouldLogError := err != nil && c.cfg.LogLevel >= logger.Error && (!errors.Is(err, gorm.ErrRecordNotFound) || !recordNotFoundIgnored)
	shouldLogRecordNotFound := err != nil && errors.Is(err, gorm.ErrRecordNotFound) && c.cfg.LogLevel >= logger.Info && !traceDisabled
	shouldLogSlow := slow && c.cfg.LogLevel >= logger.Error
	shouldLogInfo := err == nil && c.cfg.LogLevel >= logger.Info && !traceDisabled
	if !shouldLogError && !shouldLogRecordNotFound && !shouldLogSlow && !shouldLogInfo {
		return
	}

	sql, rows := fc()
	logger := c.logger(ctx)
	if shouldLogError {
		logger.WithDuration(elapsed).Errorf("[gorm] [rows:%s] %s error: %v", formatRows(rows), sql, err)
	}
	if shouldLogRecordNotFound {
		logger.WithDuration(elapsed).Infof("[gorm] [rows:%s] %s record not found", formatRows(rows), sql)
	}
	if shouldLogSlow {
		logger.WithDuration(elapsed).Slowf("[gorm] [rows:%s] [SLOW] %s", formatRows(rows), sql)
	}
	if shouldLogInfo {
		logger.WithDuration(elapsed).Infof("[gorm] [rows:%s] %s", formatRows(rows), sql)
	}
}

func isSQLTraceDisabled(ctx context.Context) bool {
	skip, ok := ctx.Value(skipSQLTraceKey{}).(bool)
	return ok && skip
}

func isRecordNotFoundLogDisabled(ctx context.Context) bool {
	skip, ok := ctx.Value(skipRecordNotFoundKey{}).(bool)
	return ok && skip
}

func isSlowSQL(elapsed time.Duration, threshold time.Duration) bool {
	return threshold != 0 && elapsed > threshold
}

func formatRows(rows int64) string {
	if rows == -1 {
		return "-"
	}
	return fmt.Sprintf("%d", rows)
}
