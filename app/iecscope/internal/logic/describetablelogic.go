package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/core/logx"
)

// describeDDLTimeout 读取 CREATE STABLE 的超时，DDL 只是详情增强，失败不影响结构返回。
const describeDDLTimeout = 3 * time.Second

// DescribeTableLogic 超表详情查询。
type DescribeTableLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDescribeTableLogic 创建超表详情查询。
func NewDescribeTableLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DescribeTableLogic {
	return &DescribeTableLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DescribeTable 返回单张超表的列/标签定义、业务注释与 CREATE STABLE 语句。
// 结构来自 rawpoint 的内置定义，DDL 来自 TDengine 元数据；DDL 不可用时降级为空串。
func (l *DescribeTableLogic) DescribeTable(in *iecscope.DescribeTableReq) (*iecscope.DescribeTableRes, error) {
	stable := strings.TrimSpace(in.GetStable())
	if stable == "" {
		return nil, paramMissing("stable 不能为空")
	}
	schema, err := findSchema(stable)
	if err != nil {
		return nil, err
	}
	return &iecscope.DescribeTableRes{
		Database: l.svcCtx.DB.DBName(),
		Summary:  tableSummaryOf(schema),
		Columns:  tableColumnsOf(schema.Columns, schema.ValueColumn),
		Tags:     tableColumnsOf(schema.Tags, schema.ValueColumn),
		Ddl:      l.loadDDL(stable),
	}, nil
}

// loadDDL 读取超表的 CREATE STABLE 语句。
// SHOW CREATE STABLE 在部分 TDengine 版本不可用，失败时回退 SHOW CREATE TABLE。
func (l *DescribeTableLogic) loadDDL(stable string) string {
	statements := []string{
		fmt.Sprintf("SHOW CREATE STABLE `%s`", stable),
		fmt.Sprintf("SHOW CREATE TABLE `%s`", stable),
	}
	ctx, cancel := context.WithTimeout(l.ctx, describeDDLTimeout)
	defer cancel()
	for _, statement := range statements {
		rows, err := l.svcCtx.DB.QuerySQL(ctx, statement)
		if err != nil {
			l.Infof("describe table | DDL 查询失败，尝试下一条 statement=%s err=%v", statement, err)
			continue
		}
		if ddl := pickDDLValue(rows); ddl != "" {
			return ddl
		}
	}
	return ""
}

// pickDDLValue 从 SHOW CREATE 结果中挑选 DDL 文本。
// TDengine 返回的列名随版本变化（可能同时包含表名与 DDL），因此优先取含 CREATE 的值，
// 都比不上时退回最长字符串，避免把表名当成 DDL 返回。
func pickDDLValue(rows []tsdbx.Row) string {
	if len(rows) == 0 {
		return ""
	}
	best := ""
	for _, value := range rows[0] {
		text := stringValue(value)
		if text == "" {
			continue
		}
		if strings.Contains(strings.ToUpper(text), "CREATE ") {
			return text
		}
		if len(text) > len(best) {
			best = text
		}
	}
	return best
}

// stringValue 把驱动返回值转换为字符串，非文本类型返回空串。
func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case []byte:
		return strings.TrimSpace(string(typed))
	default:
		return ""
	}
}
