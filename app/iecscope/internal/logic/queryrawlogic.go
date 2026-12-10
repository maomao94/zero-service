package logic

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/errx"
	"zero-service/common/tool"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// maxRawSQLLength 自定义 SQL 最大长度。
	maxRawSQLLength = 8 * 1024
	// defaultRawRows / maxRawRows 自定义 SQL 默认/最大返回行数。
	defaultRawRows = 500
	maxRawRows     = 5000
	// defaultRawTimeout / maxRawTimeout 自定义 SQL 默认/最大超时。
	defaultRawTimeout = 5 * time.Second
	maxRawTimeout     = 30 * time.Second
	// maxRawCellChars 单个单元格裁剪上限，0 表示不裁剪。
	maxRawCellChars = 8000
)

var (
	// forbiddenSQL 自定义 SQL 中禁止出现的写操作/管理关键字。
	forbiddenSQL = regexp.MustCompile(`(?i)\b(insert|update|delete|drop|alter|create|truncate|replace|grant|revoke|call|exec|attach|detach|show|describe|use|set|into)\b`)
	// tableRefSQL 匹配 FROM / JOIN 后的表名。
	tableRefSQL = regexp.MustCompile("(?i)\\b(?:from|join)\\s+([`A-Za-z0-9_.]+)")
	// systemSchemaSQL 禁止访问的系统库。
	systemSchemaSQL = regexp.MustCompile(`(?i)\b(information_schema|performance_schema|log)\s*\.`)
)

// QueryRawLogic 自定义只读 SQL 查询。
type QueryRawLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryRawLogic 创建自定义只读 SQL 查询。
func NewQueryRawLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryRawLogic {
	return &QueryRawLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryRaw 执行一条经过白名单校验的只读 SELECT。
//
// 参数按「越界即按上限执行」归一化而不是报错，避免前端因为传大值直接失败：
// max_rows 默认 500、上限 5000；timeout_ms 默认 5s、上限 30s；
// cell_max_chars 默认 0（不裁剪）、上限 8000。
func (l *QueryRawLogic) QueryRaw(in *iecscope.QueryRawReq) (*iecscope.QueryRawRes, error) {
	if !l.svcCtx.Config.RawQueryEnabled {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_FORBIDDEN, "自定义 SQL 查询未开启")
	}
	statement, err := validateRawSQL(in.GetSql(), l.svcCtx.DB.DBName())
	if err != nil {
		return nil, err
	}
	maxRows := normalizeRawRows(int(in.GetMaxRows()))
	timeout := normalizeRawTimeout(in.GetTimeoutMs())
	cellMaxChars := normalizeRawCellChars(int(in.GetCellMaxChars()))

	ctx, cancel := context.WithTimeout(l.ctx, timeout)
	defer cancel()
	started := time.Now()
	result, err := l.svcCtx.DB.QueryRaw(ctx, statement, maxRows, cellMaxChars)
	if err != nil {
		return nil, dbError(err)
	}
	elapsed := time.Since(started).Milliseconds()

	queryID := newRawQueryID()
	executedAt := carbonx.FormatDateTime(time.Now())
	l.Infof("raw query | queryId=%s sql=%q rows=%d truncated=%v cellsTruncated=%v elapsed=%dms",
		queryID, statement, len(result.Rows), result.Truncated, result.CellsTruncated, elapsed)

	columns := make([]*iecscope.RawColumn, 0, len(result.Columns))
	for _, column := range result.Columns {
		columns = append(columns, &iecscope.RawColumn{
			Name:     column.Name,
			Type:     rawColumnTypeOf(column.Type),
			TypeName: column.Type,
		})
	}
	rows := make([]*iecscope.RawRow, 0, len(result.Rows))
	for _, row := range result.Rows {
		cells := make([]*iecscope.RawCell, 0, len(row))
		for _, cell := range row {
			cells = append(cells, &iecscope.RawCell{
				Value:     cell.Value,
				IsNull:    cell.IsNull,
				Truncated: cell.Truncated,
			})
		}
		rows = append(rows, &iecscope.RawRow{Cells: cells})
	}

	return &iecscope.QueryRawRes{
		QueryId:    queryID,
		Database:   l.svcCtx.DB.DBName(),
		Columns:    columns,
		Rows:       rows,
		RowCount:   int32(len(rows)),
		RowLimit:   int32(maxRows),
		Truncated:  result.Truncated,
		ElapsedMs:  elapsed,
		ExecutedAt: executedAt,
		Warnings:   rawWarnings(result.Truncated, result.CellsTruncated, maxRows, cellMaxChars),
	}, nil
}

// normalizeRawRows 归一化行数上限。
func normalizeRawRows(value int) int {
	if value <= 0 {
		return defaultRawRows
	}
	if value > maxRawRows {
		return maxRawRows
	}
	return value
}

// normalizeRawTimeout 归一化超时时间。
func normalizeRawTimeout(value int32) time.Duration {
	if value <= 0 {
		return defaultRawTimeout
	}
	timeout := time.Duration(value) * time.Millisecond
	if timeout > maxRawTimeout {
		return maxRawTimeout
	}
	return timeout
}

// normalizeRawCellChars 归一化单元格字符上限。
func normalizeRawCellChars(value int) int {
	if value <= 0 {
		return 0
	}
	if value > maxRawCellChars {
		return maxRawCellChars
	}
	return value
}

// rawWarnings 生成非致命提示，前端按提示引导用户收窄查询。
func rawWarnings(truncated, cellsTruncated bool, maxRows, cellMaxChars int) []string {
	warnings := make([]string, 0, 2)
	if truncated {
		warnings = append(warnings, "结果已达到 "+strconv.Itoa(maxRows)+" 行上限，请缩小时间范围或补充 WHERE 条件")
	}
	if cellsTruncated {
		warnings = append(warnings, "部分单元格超过 "+strconv.Itoa(cellMaxChars)+" 字符已被裁剪，可调大 cellMaxChars 查看完整值")
	}
	return warnings
}

// newRawQueryID 生成查询审计 id，生成失败时退化为时间戳。
func newRawQueryID() string {
	if id, err := tool.SimpleUUID(); err == nil {
		return "raw-" + id
	}
	return "raw-" + strconv.FormatInt(time.Now().UnixNano(), 10)
}

// rawColumnTypeOf 把数据库类型名映射为契约枚举。
func rawColumnTypeOf(name string) iecscope.RawColumnType {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "BOOL", "BOOLEAN":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_BOOL
	case "TINYINT":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_TINYINT
	case "SMALLINT":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_SMALLINT
	case "INT", "INTEGER":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_INT
	case "BIGINT":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_BIGINT
	case "UTINYINT", "TINYINT UNSIGNED":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_UTINYINT
	case "USMALLINT", "SMALLINT UNSIGNED":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_USMALLINT
	case "UINT", "INT UNSIGNED":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_UINT
	case "UBIGINT", "BIGINT UNSIGNED":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_UBIGINT
	case "FLOAT":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_FLOAT
	case "DOUBLE":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_DOUBLE
	case "BINARY":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_BINARY
	case "VARBINARY":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_VARBINARY
	case "VARCHAR":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_VARCHAR
	case "NCHAR":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_NCHAR
	case "JSON":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_JSON
	case "TIMESTAMP":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_TIMESTAMP
	case "GEOMETRY":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_GEOMETRY
	case "DECIMAL":
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_DECIMAL
	default:
		return iecscope.RawColumnType_RAW_COLUMN_TYPE_UNSPECIFIED
	}
}

// validateRawSQL 校验自定义 SQL：只允许单条 SELECT，只允许访问配置库的 iec_* 表。
// dbName 来自连接配置而非硬编码，保证校验口径与实际执行库一致。
func validateRawSQL(statement, dbName string) (string, error) {
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return "", paramMissing("sql 不能为空")
	}
	if len(statement) > maxRawSQLLength {
		return "", paramRange("sql 长度不能超过 %d 字节", maxRawSQLLength)
	}
	if strings.Contains(statement, ";") {
		return "", paramInvalid("sql 只允许单条语句，不能包含分号")
	}
	if strings.Contains(statement, "--") || strings.Contains(statement, "/*") || strings.Contains(statement, "*/") {
		return "", paramInvalid("sql 不允许包含注释")
	}
	if !strings.HasPrefix(strings.ToUpper(statement), "SELECT") {
		return "", paramInvalid("sql 只允许 SELECT 查询")
	}
	if forbiddenSQL.MatchString(statement) {
		return "", paramInvalid("sql 包含禁止的写操作或管理关键字")
	}
	if systemSchemaSQL.MatchString(statement) {
		return "", paramInvalid("sql 不允许访问系统库")
	}
	matches := tableRefSQL.FindAllStringSubmatch(statement, -1)
	if len(matches) == 0 {
		return "", paramInvalid("sql 未找到可查询的 iec_* 表")
	}
	for _, match := range matches {
		table := strings.Trim(strings.TrimSpace(match[1]), "`")
		parts := strings.Split(table, ".")
		for i := range parts {
			parts[i] = strings.Trim(parts[i], "`")
		}
		if len(parts) == 2 && parts[0] != dbName {
			return "", paramInvalid("sql 只允许访问 %s 库", dbName)
		}
		name := parts[len(parts)-1]
		if !strings.HasPrefix(name, "iec_") {
			return "", paramInvalid("sql 只允许查询 iec_* 表")
		}
	}
	return statement, nil
}
