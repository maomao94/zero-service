package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListTablesLogic 超表目录查询。
type ListTablesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListTablesLogic 创建超表目录查询。
func NewListTablesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListTablesLogic {
	return &ListTablesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListTables 返回超表摘要列表，供 SQL 管理器渲染对象树首屏。
// 数据源直接使用 rawpoint.Schemas()，与写入侧保持同一份定义，避免手工维护漂移。
// keyword 命中表名、注释、列名或标签名时返回该超表；空关键字返回全部。
func (l *ListTablesLogic) ListTables(in *iecscope.ListTablesReq) (*iecscope.ListTablesRes, error) {
	keyword := strings.TrimSpace(in.GetKeyword())
	schemas := rawpoint.Schemas()
	tables := make([]*iecscope.TableSummary, 0, len(schemas))
	for _, schema := range schemas {
		if keyword != "" && !schemaMatchKeyword(schema, keyword) {
			continue
		}
		tables = append(tables, tableSummaryOf(schema))
	}
	return &iecscope.ListTablesRes{
		Database: l.svcCtx.DB.DBName(),
		Tables:   tables,
	}, nil
}
