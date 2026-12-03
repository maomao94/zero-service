package carbonx

import (
	"database/sql"
	"time"

	"github.com/dromara/carbon/v2"
)

func init() {
	// 设置 Carbon 的全局默认配置。
	carbon.SetDefault(carbon.Default{
		Layout:       carbon.DateTimeLayout,
		Timezone:     carbon.Shanghai,
		Locale:       "zh-CN",
		WeekStartsAt: carbon.Monday,
		WeekendDays:  []carbon.Weekday{carbon.Saturday, carbon.Sunday},
	})
}

// NowStartOfSecond 返回清除秒以下精度的当前时间。
func NowStartOfSecond() *carbon.Carbon {
	return carbon.Now().StartOfSecond()
}

// NowDateTime 返回 Carbon 默认时区下的当前秒级日期时间文本。
func NowDateTime() string {
	return carbon.Now().ToDateTimeString()
}

// NowDateTimeMilli 返回 Carbon 默认时区下的当前毫秒级日期时间文本。
func NowDateTimeMilli() string {
	return carbon.Now().ToDateTimeMilliString()
}

// NowDateTimeMicro 返回 Carbon 默认时区下的当前微秒级日期时间文本。
func NowDateTimeMicro() string {
	return carbon.Now().ToDateTimeMicroString()
}

// NowDate 返回 Carbon 默认时区下的当前日期文本（yyyy-mm-dd）。
func NowDate() string {
	return carbon.Now().Format("Y-m-d")
}

// NowDateCompact 返回 Carbon 默认时区下的当前紧凑日期文本（yyyymmdd）。
func NowDateCompact() string {
	return carbon.Now().Format("Ymd")
}

// NowDateTimeCompact 返回 Carbon 默认时区下的当前紧凑日期时间文本（yyyymmddHHmmss）。
func NowDateTimeCompact() string {
	return carbon.Now().Format("YmdHis")
}

// NowAdd 返回 Carbon 全局默认时区（Asia/Shanghai）下的当前时间偏移 d 的时刻。
// 用于构造要与库内会话时区对齐的“当前时间”边界（如活跃点位窗口起点），
// 避免使用裸 time.Now()——其时区取决于进程运行环境，容器默认 UTC 时
// 拼出的时间字面量会被会话时区错误解释，边界整体平移 8 小时。
func NowAdd(d time.Duration) time.Time {
	return carbon.Now().StdTime().Add(d)
}

// FromTime 创建 Carbon 值；未指定 timezone 时保留 value 的时区，指定时转换同一时刻。
// timezone 无效时，错误记录在返回值的 Error 字段中。
func FromTime(value time.Time, timezone ...string) *carbon.Carbon {
	return carbon.CreateFromStdTime(value, timezone...)
}

// FromTimeStartOfSecond 创建 Carbon 值并清除秒以下精度，时区行为与 FromTime 一致。
func FromTimeStartOfSecond(value time.Time, timezone ...string) *carbon.Carbon {
	return FromTime(value, timezone...).StartOfSecond()
}

// FormatDateTime 以秒精度格式化 value；默认保留原时区，指定 timezone 时转换同一时刻。
// timezone 或 Carbon 输入无效时，返回 Carbon 定义的空字符串。
func FormatDateTime(value time.Time, timezone ...string) string {
	return FromTime(value, timezone...).ToDateTimeString()
}

// FormatDateTimeMilli 使用 Carbon 的毫秒日期时间格式输出 value。
// 默认保留原时区；timezone 或 Carbon 输入无效时返回 Carbon 定义的空字符串。
func FormatDateTimeMilli(value time.Time, timezone ...string) string {
	return FromTime(value, timezone...).ToDateTimeMilliString()
}

// FormatDateTimeMicro 使用 Carbon 的微秒日期时间格式输出 value。
// 默认保留原时区；timezone 或 Carbon 输入无效时返回 Carbon 定义的空字符串。
func FormatDateTimeMicro(value time.Time, timezone ...string) string {
	return FromTime(value, timezone...).ToDateTimeMicroString()
}

// FormatUnixMicro 把 Unix 微秒时间戳按 Carbon 默认时区（Asia/Shanghai）格式化为微秒精度文本。
// 默认时区由本包 init 统一设置，业务 main 需 blank import 本包。
func FormatUnixMicro(value int64) string {
	return carbon.CreateFromTimestampMicro(value).ToDateTimeMicroString()
}

// FormatDate 以日期格式（yyyy-mm-dd）格式化 value。
// 默认保留原时区；timezone 或 Carbon 输入无效时返回 Carbon 定义的空字符串。
func FormatDate(value time.Time, timezone ...string) string {
	return FromTime(value, timezone...).Format("Y-m-d")
}

// FormatDateCompact 以紧凑日期格式（yyyymmdd）格式化 value。
// 默认保留原时区；timezone 或 Carbon 输入无效时返回 Carbon 定义的空字符串。
func FormatDateCompact(value time.Time, timezone ...string) string {
	return FromTime(value, timezone...).Format("Ymd")
}

// FormatDateTimeCompact 以紧凑日期时间格式（yyyymmddHHmmss）格式化 value。
// 默认保留原时区；timezone 或 Carbon 输入无效时返回 Carbon 定义的空字符串。
func FormatDateTimeCompact(value time.Time, timezone ...string) string {
	return FromTime(value, timezone...).Format("YmdHis")
}

// FormatDateTimeMicroOrEmpty 以微秒精度格式化 value，Go 零时间返回空字符串。
func FormatDateTimeMicroOrEmpty(value time.Time, timezone ...string) string {
	if value.IsZero() {
		return ""
	}
	return FormatDateTimeMicro(value, timezone...)
}

// FormatDateTimeOrEmpty 以秒精度格式化 value，Go 零时间返回空字符串。
func FormatDateTimeOrEmpty(value time.Time, timezone ...string) string {
	if value.IsZero() {
		return ""
	}
	return FormatDateTime(value, timezone...)
}

// FormatNullDateTime 以秒精度格式化有效的 SQL 时间，仅以 Valid 判断是否为空。
// Valid 为 true 的 Go 零时间仍按有效值格式化。
func FormatNullDateTime(value sql.NullTime, timezone ...string) string {
	if !value.Valid {
		return ""
	}
	return FormatDateTime(value.Time, timezone...)
}

// ToNullTime 将 Go 零时间转换为无效 SQL 时间，非零时间保持原值并标记有效。
func ToNullTime(value time.Time) sql.NullTime {
	return sql.NullTime{Time: value, Valid: !value.IsZero()}
}

// NowUnix 返回当前 Unix 秒时间戳。
func NowUnix() int64 {
	return time.Now().Unix()
}

// NowUnixMilli 返回当前 Unix 毫秒时间戳。
func NowUnixMilli() int64 {
	return time.Now().UnixMilli()
}

// NowUnixMicro 返回当前 Unix 微秒时间戳。
func NowUnixMicro() int64 {
	return time.Now().UnixMicro()
}

// ParseDateTime 以 Carbon 默认布局（yyyy-MM-dd HH:mm:ss）解析秒级日期时间文本为 Go 时间。
// 默认按 Carbon 全局时区解释，显式传入 timezone 时按指定时区解释（如 "Local" 表示服务器本地时区）。
// 解析失败或文本为空时返回错误与零值时间。
func ParseDateTime(value string, timezone ...string) (time.Time, error) {
	c := carbon.Parse(value, timezone...)
	if c.Error != nil {
		return time.Time{}, c.Error
	}
	if c.IsEmpty() {
		return time.Time{}, carbon.ErrFailedParse(value)
	}
	return c.StdTime(), nil
}
