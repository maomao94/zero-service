package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// ClearStableDataLogic 超表数据清空。
type ClearStableDataLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewClearStableDataLogic 创建超表数据清空。
func NewClearStableDataLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ClearStableDataLogic {
	return &ClearStableDataLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ClearStableData 按超表名执行 DELETE FROM <stable>，清空该超表下所有子表的数据。
//
// 使用单条超表级 DELETE，不枚举 information_schema 子表，避免几十万点位时
// 产生海量查询与 DROP 语句；TDengine 会删除全部子表数据，同时保留超表、
// 子表结构与标签，写入侧无需重启即可继续写入。
func (l *ClearStableDataLogic) ClearStableData(in *iecscope.ClearStableDataReq) (*iecscope.ClearStableDataRes, error) {
	stable := strings.TrimSpace(in.GetStable())
	if stable == "" {
		return nil, paramMissing("stable 不能为空")
	}
	if _, err := findSchema(stable); err != nil {
		return nil, err
	}

	statement, err := buildClearStableStatement(l.svcCtx.DB.DBName(), stable)
	if err != nil {
		return nil, err
	}
	deletedRows, err := l.svcCtx.DB.ExecSQL(l.ctx, statement)
	if err != nil {
		return nil, dbMutationError(err)
	}
	l.Infof("clear stable data | stable=%s deletedRows=%d", stable, deletedRows)
	return &iecscope.ClearStableDataRes{
		Stable:      stable,
		DeletedRows: deletedRows,
	}, nil
}
