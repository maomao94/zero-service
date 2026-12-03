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

// ListTables 返回全部超表及其列/标签结构，供自定义 SQL 管理器渲染对象树。
// 数据源直接使用 rawpoint.Schemas()，与写入侧保持同一份定义，避免手工维护漂移。
func (l *ListTablesLogic) ListTables(in *iecscope.ListTablesReq) (*iecscope.ListTablesRes, error) {
	stable := strings.TrimSpace(in.GetStable())
	schemas := rawpoint.Schemas()
	tables := make([]*iecscope.TableSchema, 0, len(schemas))
	for _, schema := range schemas {
		if stable != "" && schema.Stable != stable {
			continue
		}
		table := &iecscope.TableSchema{
			Stable:  schema.Stable,
			Columns: make([]*iecscope.TableColumn, 0, len(schema.Columns)),
			Tags:    make([]*iecscope.TableColumn, 0, len(schema.Tags)),
		}
		for _, column := range schema.Columns {
			table.Columns = append(table.Columns, &iecscope.TableColumn{
				Name: column.Name,
				Kind: string(column.Kind),
			})
		}
		for _, tag := range schema.Tags {
			table.Tags = append(table.Tags, &iecscope.TableColumn{
				Name: tag.Name,
				Kind: string(tag.Kind),
			})
		}
		tables = append(tables, table)
	}
	return &iecscope.ListTablesRes{Tables: tables}, nil
}
